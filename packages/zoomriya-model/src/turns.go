// Several answers at once, most urgent first. llama-server keeps Slots
// requests active together and writes them in one batch, so a few members
// each get words at the same time, each a little more slowly than alone.
//
// Who goes:
//   - Members (interactive): up to Members at once, in the order they asked.
//     A member who already has an answer under way waits behind other
//     members who are waiting (fair share: one at a time each while others
//     wait).
//   - An app's own work (background: Photos' descriptions, summaries): one
//     at a time, and only while no member is waiting.
//   - Overnight jobs: one at a time, only when no member or app is waiting
//     or answered, and the model has been quiet for IdleBeforeOvernight.
//
// Nothing goes past Slots in all. Priority only decides who goes next: an
// answer under way is never cut short.
package main

import (
	"context"
	"fmt"
	"sync"
	"time"
)

const (
	Interactive = "interactive"
	Background  = "background"
	Overnight   = "overnight"
)

var priorities = []string{Interactive, Background, Overnight}

func rank(priority string) (int, error) {
	for i, p := range priorities {
		if p == priority {
			return i, nil
		}
	}
	return 0, fmt.Errorf("unknown priority: %s", priority)
}

// whole: the rank of TakeAll, which waits for every answer to end and lets
// no one in until it is released (a model switch).
const whole = -1

type waiter struct {
	rank, ticket int
	member       string
}

// Turns hands out the model: release, err := turns.Take(ctx, Background, "").
type Turns struct {
	// Slots: answers at once in all (llama-server's --parallel).
	Slots int
	// Members: members answered at once.
	Members int
	// IdleBeforeOvernight: how long the model must have been quiet.
	IdleBeforeOvernight time.Duration
	Now                 func() time.Time

	mu       sync.Mutex
	running  [3]int         // answers under way, per rank
	holding  map[string]int // answers under way, per member
	all      bool           // TakeAll holds the model
	waiting  []waiter
	tickets  int
	lastUsed time.Time
	// changed is closed (and replaced) whenever someone may go.
	changed chan struct{}
}

func NewTurns(slots, members int) *Turns {
	slots = max(1, slots)
	members = min(max(1, members), slots)
	return &Turns{
		Slots: slots, Members: members,
		IdleBeforeOvernight: time.Minute, Now: time.Now,
		holding: map[string]int{}, changed: make(chan struct{}),
	}
}

func (t *Turns) wake() {
	close(t.changed)
	t.changed = make(chan struct{})
}

func (t *Turns) total() int { return t.running[0] + t.running[1] + t.running[2] }

// ahead: other must go before w, by rank, then fair share, then order.
func (t *Turns) ahead(other, w waiter) bool {
	if other.rank != w.rank {
		return other.rank < w.rank
	}
	if w.rank == 0 {
		mine, theirs := t.holding[w.member] > 0, t.holding[other.member] > 0
		if mine != theirs {
			return !theirs
		}
	}
	return other.ticket < w.ticket
}

// mayGo: zero when w may go now; else how long to wait, or -1 to wait
// until woken.
func (t *Turns) mayGo(w waiter) time.Duration {
	if t.all {
		return -1
	}
	if w.rank == whole {
		if t.total() > 0 {
			return -1
		}
		return 0
	}
	if t.total() >= t.Slots {
		return -1
	}
	for _, other := range t.waiting {
		if other != w && (other.rank == whole || t.ahead(other, w)) {
			return -1
		}
	}
	switch w.rank {
	case 0:
		if t.running[0] >= t.Members {
			return -1
		}
		return 0
	case 1:
		if t.running[1] >= 1 {
			return -1
		}
		return 0
	}
	// Overnight: only on a quiet model.
	if t.running[0]+t.running[1]+t.running[2] > 0 {
		return -1
	}
	if t.lastUsed.IsZero() {
		return 0
	}
	quiet := t.Now().Sub(t.lastUsed)
	if quiet >= t.IdleBeforeOvernight {
		return 0
	}
	return t.IdleBeforeOvernight - quiet
}

func (t *Turns) remove(w waiter) {
	for i, other := range t.waiting {
		if other == w {
			t.waiting = append(t.waiting[:i], t.waiting[i+1:]...)
			return
		}
	}
}

// Take waits for a slot; release gives it back. member is who asked (their
// ZOOMRIYA ID), or "" for an app's own work. A cancelled ctx (the asker
// went away) leaves the queue, so the next may go.
func (t *Turns) Take(ctx context.Context, priority, member string) (release func(), err error) {
	r, err := rank(priority)
	if err != nil {
		return nil, err
	}
	return t.take(ctx, waiter{rank: r, member: member})
}

// TakeAll waits until no answer is under way and keeps everyone out until
// released: for replacing the model.
func (t *Turns) TakeAll(ctx context.Context) (release func(), err error) {
	return t.take(ctx, waiter{rank: whole})
}

func (t *Turns) take(ctx context.Context, w waiter) (func(), error) {
	t.mu.Lock()
	t.tickets++
	w.ticket = t.tickets
	t.waiting = append(t.waiting, w)
	for {
		wait := t.mayGo(w)
		if wait == 0 {
			break
		}
		changed := t.changed
		t.mu.Unlock()
		var timer <-chan time.Time
		if wait > 0 {
			timer = time.After(wait)
		}
		select {
		case <-ctx.Done():
			t.mu.Lock()
			t.remove(w)
			t.wake()
			t.mu.Unlock()
			return nil, ctx.Err()
		case <-changed:
		case <-timer:
		}
		t.mu.Lock()
	}
	t.remove(w)
	if w.rank == whole {
		t.all = true
	} else {
		t.running[w.rank]++
		if w.member != "" {
			t.holding[w.member]++
		}
	}
	// Others may go too (another slot is still free).
	t.wake()
	t.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			t.mu.Lock()
			defer t.mu.Unlock()
			if w.rank == whole {
				t.all = false
				t.wake()
				return
			}
			t.running[w.rank]--
			if w.member != "" {
				if t.holding[w.member]--; t.holding[w.member] == 0 {
					delete(t.holding, w.member)
				}
			}
			if w.rank < 2 {
				t.lastUsed = t.Now()
			}
			t.wake()
		})
	}, nil
}

// Busy: an answer is under way.
func (t *Turns) Busy() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.total() > 0 || t.all
}
