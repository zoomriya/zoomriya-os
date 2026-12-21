package main

import (
	"strings"
	"testing"
	"time"
)

func (n *notes) said() string {
	out := []string{}
	for _, x := range n.list {
		out = append(out, x.level+": "+x.message)
	}
	n.list = nil
	return strings.Join(out, " | ")
}

func TestWatchTellsAboutAppsThatStayDown(t *testing.T) {
	agent, box := newFakeBox(t)
	box.write(appsState, `{"photos": {"id": "photos", "name": "Family Photos", "active": "1", "releases": {"1": {"version": "1", "start": ["photos.service"]}}},
		"chat": {"id": "chat", "name": "Family Chat", "active": "1", "releases": {"1": {"version": "1", "start": ["chat.service"]}}}}`)
	state := map[string]string{"photos.service": "active", "chat.service": "active"}
	agent.Run = func(name string, args ...string) ([]byte, error) {
		if name == "systemctl" && args[0] == "is-active" {
			return []byte(state[args[1]] + "\n"), nil
		}
		return box.run(name, args...)
	}
	comesBack := false
	agent.Sleep = func(time.Duration) {
		if comesBack {
			state["photos.service"] = "active"
		}
	}
	n := &notes{}
	look := func(want string) {
		t.Helper()
		if err := agent.watch(n); err != nil {
			t.Fatal(err)
		}
		if got := n.said(); got != want {
			t.Errorf("said %q, want %q", got, want)
		}
	}
	look("")
	// Restarting: back within the minute.
	state["photos.service"], comesBack = "activating", true
	look("")
	// Down and staying down: told once.
	state["photos.service"], comesBack = "failed", false
	look("error: Family Photos isn't working. Open App Center.")
	look("")
	// One back while the other is down: the one still down is told again.
	state["chat.service"] = "failed"
	look("error: Family Chat isn't working. Open App Center.")
	state["photos.service"] = "active"
	look("info: Family Photos is working again. | error: Family Chat isn't working. Open App Center.")
	// An OS update stops apps on purpose.
	state[osUpdateInstall], state["photos.service"] = "activating", "inactive"
	look("")
	state[osUpdateInstall], state["photos.service"], state["chat.service"] = "inactive", "active", "active"
	look("info: Family Chat is working again.")
}

func TestWatchRemindsAboutBackup(t *testing.T) {
	agent, box := newFakeBox(t)
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	agent.Now = func() time.Time { return at }
	n := &notes{}
	look := func(when time.Time, want bool) {
		t.Helper()
		at = when
		if err := agent.watch(n); err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(n.said(), "Backup isn't set up."); got != want {
			t.Errorf("%s: reminded %v, want %v", when, got, want)
		}
	}
	look(at, false) // still being set up
	look(at.AddDate(0, 0, 5), false)
	box.write(setupDoneFile, "")
	look(at, false)
	look(at.Add(25*time.Hour), true)
	look(at.Add(time.Hour), false)
	look(at.AddDate(0, 1, 1), true)
	if err := agent.saveBackupSettings(BackupSettings{Drive: &BackupDrive{UUID: "1234-ABCD"}}); err != nil {
		t.Fatal(err)
	}
	look(at.AddDate(0, 2, 0), false)
}

func TestMonthlyCheck(t *testing.T) {
	ran := func(box *fakeBox) string {
		out := ""
		for _, r := range box.ran {
			out += strings.Join(r, " ") + "\n"
		}
		return out
	}
	// No library drive: the box's own disk, and quiet when it's clean.
	agent, box := newFakeBox(t)
	box.answers = map[string]string{"btrfs scrub status /data": "Status:           finished\nError summary:    no errors found\n"}
	n := &notes{}
	if err := agent.monthlyCheck(n); err != nil || n.said() != "" {
		t.Fatalf("clean: %v", err)
	}
	if got := ran(box); !strings.Contains(got, "btrfs scrub start -B /data") || strings.Contains(got, "systemd-run") {
		t.Errorf("ran %s", got)
	}
	box.answers["btrfs scrub status /data"] = "Status:           finished\nError summary:    csum=3\n"
	if err := agent.monthlyCheck(n); err != nil {
		t.Fatal(err)
	}
	if got := n.said(); !strings.HasPrefix(got, "error: The monthly check found 3 damaged") {
		t.Errorf("said %q", got)
	}
	// With one: its check starts too, unless it runs already.
	agent, box = libraryBox(t, "Status:           finished\nError summary:    no errors found\n")
	if err := agent.monthlyCheck(n); err != nil || !strings.Contains(ran(box), "btrfs scrub start -B "+libraryPath) {
		t.Errorf("library: %v\n%s", err, ran(box))
	}
	agent, box = libraryBox(t, scrubRunning)
	if err := agent.monthlyCheck(n); err != nil || strings.Contains(ran(box), "systemd-run") {
		t.Errorf("started a second check: %v", err)
	}
}
