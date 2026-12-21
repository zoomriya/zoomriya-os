package main

import (
	"context"
	"sync"
	"testing"
	"time"
)

// goes reports whether a Take finishes within a short wait.
func goes(t *testing.T, turns *Turns, priority, member string) (func(), bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()
	release, err := turns.Take(ctx, priority, member)
	return release, err == nil
}

func TestTurnsGoByPriorityThenOrder(t *testing.T) {
	turns := NewTurns(1, 1)
	turns.IdleBeforeOvernight = 0
	release, _ := turns.Take(context.Background(), Interactive, "emma")

	var mu sync.Mutex
	var order []string
	var wg sync.WaitGroup
	ask := func(name, priority, member string) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			done, err := turns.Take(context.Background(), priority, member)
			if err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			order = append(order, name)
			mu.Unlock()
			done()
		}()
		time.Sleep(20 * time.Millisecond) // asked in this order
	}
	ask("overnight", Overnight, "")
	ask("background 1", Background, "")
	ask("member", Interactive, "sam")
	ask("background 2", Background, "")
	release()
	wg.Wait()
	want := []string{"member", "background 1", "background 2", "overnight"}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("went in %v, want %v", order, want)
		}
	}
}

func TestThreeMembersAtOnceTheFourthWaits(t *testing.T) {
	turns := NewTurns(6, 3)
	var releases []func()
	for _, member := range []string{"emma", "sam", "maya"} {
		release, ok := goes(t, turns, Interactive, member)
		if !ok {
			t.Fatalf("%s waited with fewer than 3 members answered", member)
		}
		releases = append(releases, release)
	}
	if _, ok := goes(t, turns, Interactive, "mike"); ok {
		t.Fatal("a fourth member went with 3 answered")
	}
	releases[0]()
	release, ok := goes(t, turns, Interactive, "mike")
	if !ok {
		t.Fatal("the fourth member still waits after one finished")
	}
	release()
	for _, r := range releases[1:] {
		r()
	}
	if turns.Busy() {
		t.Error("busy after every answer ended")
	}
}

func TestBackgroundOneAtATimeAndOnlyWhenNoMemberWaits(t *testing.T) {
	turns := NewTurns(6, 1)
	app, ok := goes(t, turns, Background, "")
	if !ok {
		t.Fatal("background waited on an idle model")
	}
	if _, ok := goes(t, turns, Background, ""); ok {
		t.Error("a second background job went beside the first")
	}
	app()

	member, _ := goes(t, turns, Interactive, "emma")
	// Sam waits (one member at a time here); background must wait behind him.
	samWent := make(chan func())
	go func() {
		release, _ := turns.Take(context.Background(), Interactive, "sam")
		samWent <- release
	}()
	time.Sleep(20 * time.Millisecond)
	if _, ok := goes(t, turns, Background, ""); ok {
		t.Error("background went while a member was waiting")
	}
	member()
	(<-samWent)()
	if release, ok := goes(t, turns, Background, ""); !ok {
		t.Error("background still waits with no member waiting")
	} else {
		release()
	}
}

func TestAMemberWithAnAnswerUnderWayLetsOthersFirst(t *testing.T) {
	turns := NewTurns(6, 2)
	emma1, _ := goes(t, turns, Interactive, "emma")
	sam1, _ := goes(t, turns, Interactive, "sam")

	var mu sync.Mutex
	var order []string
	var wg sync.WaitGroup
	ask := func(member string) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			done, _ := turns.Take(context.Background(), Interactive, member)
			mu.Lock()
			order = append(order, member)
			mu.Unlock()
			time.Sleep(10 * time.Millisecond)
			done()
		}()
		time.Sleep(20 * time.Millisecond)
	}
	ask("emma") // Emma asks again first…
	ask("maya") // …but Maya has nothing under way
	sam1()
	time.Sleep(30 * time.Millisecond)
	emma1()
	wg.Wait()
	if len(order) != 2 || order[0] != "maya" {
		t.Errorf("went in %v, want maya first", order)
	}
}

func TestNoOneGoesPastTheSlots(t *testing.T) {
	turns := NewTurns(2, 2)
	a, _ := goes(t, turns, Interactive, "emma")
	b, _ := goes(t, turns, Interactive, "sam")
	if _, ok := goes(t, turns, Background, ""); ok {
		t.Error("background went with every slot taken")
	}
	a()
	b()
}

func TestTakeAllWaitsForEveryAnswerAndKeepsOthersOut(t *testing.T) {
	turns := NewTurns(6, 3)
	a, _ := goes(t, turns, Interactive, "emma")
	b, _ := goes(t, turns, Background, "")
	got := make(chan func())
	go func() {
		release, _ := turns.TakeAll(context.Background())
		got <- release
	}()
	time.Sleep(20 * time.Millisecond)
	if _, ok := goes(t, turns, Interactive, "sam"); ok {
		t.Error("a member went while the model was being switched")
	}
	a()
	select {
	case <-got:
		t.Fatal("took the whole model with an answer under way")
	case <-time.After(30 * time.Millisecond):
	}
	b()
	all := <-got
	if _, ok := goes(t, turns, Interactive, "sam"); ok {
		t.Error("a member went while the whole model was held")
	}
	all()
	if release, ok := goes(t, turns, Interactive, "sam"); !ok {
		t.Error("still held after the switch")
	} else {
		release()
	}
}

func TestOvernightWaitsForAQuietModel(t *testing.T) {
	turns := NewTurns(6, 3)
	turns.IdleBeforeOvernight = 150 * time.Millisecond
	release, _ := turns.Take(context.Background(), Interactive, "emma")
	release()
	start := time.Now()
	done, err := turns.Take(context.Background(), Overnight, "")
	if err != nil {
		t.Fatal(err)
	}
	done()
	if waited := time.Since(start); waited < 100*time.Millisecond {
		t.Errorf("an overnight job went after %v, before the model was quiet", waited)
	}
}

func TestGivingUpLeavesTheQueue(t *testing.T) {
	turns := NewTurns(1, 1)
	release, _ := turns.Take(context.Background(), Interactive, "emma")
	ctx, cancel := context.WithCancel(context.Background())
	gaveUp := make(chan error)
	go func() {
		_, err := turns.Take(ctx, Interactive, "sam")
		gaveUp <- err
	}()
	time.Sleep(20 * time.Millisecond)
	cancel()
	if err := <-gaveUp; err == nil {
		t.Fatal("a cancelled wait took the model")
	}
	release()
	next, err := turns.Take(context.Background(), Background, "")
	if err != nil {
		t.Fatal(err)
	}
	next()
	if _, err := turns.Take(context.Background(), "urgent", ""); err == nil {
		t.Error("an unknown priority was accepted")
	}
}
