// The watcher (box-desktop.md §3, notifications): `zoomriya-agent watch`,
// every quarter of an hour, after each security update and after each check
// of the library, compares the box with what it saw last time and writes what
// an admin should hear about into the journal as a notification. The
// notifications request reads them back for Box Desktop's bell.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	watchState = "var/lib/zoomriya-agent/watch.json"
	// How far back the bell looks, and how many it shows.
	notificationsSince = "-30d"
	notificationsMax   = 50
)

// The kinds of notification, which each admin can turn off.
var notificationKinds = []string{"drive", "update", "restart", "check", "network", "secure", "signin", "access", "apps", "backup"}

// Notifier writes a notification; the journal on the box, a list in tests.
type Notifier interface {
	Notify(kind, level, message string)
}

// What the watcher saw last time.
type watched struct {
	Drives       map[string]string `json:"drives"` // serial: health
	Restart      string            `json:"restart"`
	LastUpdate   string            `json:"last_update"`
	CheckStarted string            `json:"check_started"`
	AppsDown     map[string]string `json:"apps_down"`       // id: name
	BackupRemind string            `json:"backup_reminder"` // when the next one is due
}

func (a *Agent) watch(n Notifier) error {
	var last watched
	first := true
	if data, err := os.ReadFile(a.path(watchState)); err == nil && json.Unmarshal(data, &last) == nil {
		first = false
	}
	now := watched{Drives: map[string]string{}}

	// A drive's health: news when it changes, or when a drive that isn't
	// healthy is first seen.
	if resp, err := a.diskHealth(); err == nil {
		for _, d := range resp["drives"].([]Drive) {
			if d.Serial == "" || d.Health == "unknown" {
				continue
			}
			now.Drives[d.Serial] = d.Health
			before, seen := last.Drives[d.Serial]
			if before == d.Health || (!seen && d.Health == "healthy") {
				continue
			}
			name := d.Model
			if d.System {
				name = "The system drive (" + d.Model + ")"
			}
			switch d.Health {
			case "replace-now":
				n.Notify("drive", "error", fmt.Sprintf("%s should be replaced now. %s", name, strings.Join(d.Reasons, " ")))
			case "check-soon":
				n.Notify("drive", "warning", fmt.Sprintf("%s should be checked soon. %s", name, strings.Join(d.Reasons, " ")))
			case "healthy":
				n.Notify("drive", "info", fmt.Sprintf("%s is healthy again.", name))
			}
		}
	}

	// A restart planned: once for each new set of reasons.
	if reasons := a.restartReasons(); len(reasons) > 0 {
		now.Restart = strings.Join(reasons, ", ")
		if now.Restart != last.Restart {
			at := a.plannedRestart().Format("15:04")
			n.Notify("restart", "info", fmt.Sprintf("The box will restart by itself at %s to finish: %s.", at, now.Restart))
		}
	}

	// Security fixes installed.
	if m, ok := a.lastSecurityFixes().(string); ok {
		now.LastUpdate = m
		if m != last.LastUpdate && !first {
			text := "Security fixes were installed."
			if pkgs := a.lastUpgraded(); pkgs != "" {
				text = "Security fixes were installed: " + pkgs + "."
			}
			n.Notify("update", "info", text)
		}
	}

	// The library's check, once it's over.
	if lib, err := a.library(); err == nil && lib != nil {
		c := lib.Check
		now.CheckStarted = last.CheckStarted
		if (c.Finished || c.Paused) && c.Started != "" && c.Started != last.CheckStarted {
			now.CheckStarted = c.Started
			// With two drives the check repairs one copy from the other; with
			// one (OS-4) it finds damage only.
			switch {
			case c.Errors > 0 && lib.Mirror:
				n.Notify("check", "error", fmt.Sprintf("The library's check found %d issue(s) between its two copies. Open Storage Manager.", c.Errors))
			case c.Errors > 0:
				n.Notify("check", "error", fmt.Sprintf("The library's check found %d damaged file(s). Open Storage Manager.", c.Errors))
			case c.Finished && lib.Mirror:
				n.Notify("check", "info", "The library's check finished: both copies match.")
			case c.Finished:
				n.Notify("check", "info", "The library's check finished: no damage found.")
			}
		}
	}

	now.AppsDown = a.watchApps(n, last.AppsDown)
	now.BackupRemind = a.remindBackup(n, last.BackupRemind)

	data, _ := json.Marshal(now)
	if err := writeFileAtomic(a.path(watchState), data, 0o600); err != nil {
		return err
	}
	a.publishBackups()
	return a.publishNotices()
}

// How long an app may take to come back before the admins hear about it.
const appDownWait = time.Minute

// appsDown: the apps that aren't running, by id, with their names.
func (a *Agent) appsDown() map[string]string {
	down := map[string]string{}
	list, err := a.appsList()
	if err != nil {
		// Damaged, or unreadable: App Center says what to do.
		down["apps-list"] = "The list of apps"
		return down
	}
	for _, app := range list["apps"].([]AppStatus) {
		if app.Health != "running" {
			down[app.ID] = app.Name
		}
	}
	return down
}

// watchApps tells the admins once about an app that isn't running and still
// isn't a minute later, and again when it's back. While App Center, a backup,
// a restore or an OS update is at work, apps stop on purpose.
func (a *Agent) watchApps(n Notifier, before map[string]string) map[string]string {
	if a.runningJob() != nil || a.runningBackupJob() != nil || a.unitRunning(osUpdateInstall) {
		return before
	}
	down := a.appsDown()
	if len(down) > 0 {
		a.sleep(appDownWait)
		still := a.appsDown()
		for id := range down {
			if still[id] == "" {
				delete(down, id)
			}
		}
	}
	back := false
	for _, id := range slices.Sorted(maps.Keys(before)) {
		if down[id] == "" {
			back = true
			n.Notify("apps", "info", before[id]+" is working again.")
		}
	}
	// An app back answers its kind's problems (currentProblems), so one
	// still down is told again after it.
	for _, id := range slices.Sorted(maps.Keys(down)) {
		if before[id] == "" || back {
			n.Notify("apps", "error", down[id]+" isn't working. Open App Center.")
		}
	}
	return down
}

// remindBackup tells the admins that no backup drive is chosen: a day after
// the setup, then once a month, until one is. It gives the next time.
func (a *Agent) remindBackup(n Notifier, next string) string {
	if !a.setupFinished() || a.loadBackupSettings().Drive != nil {
		return ""
	}
	due, err := time.Parse(time.RFC3339, next)
	switch {
	case err != nil:
		return a.now().UTC().Add(24 * time.Hour).Format(time.RFC3339)
	case a.now().Before(due):
		return next
	}
	n.Notify("backup", "info", "Backup isn't set up. Connect a backup drive, then open Storage Manager › Backups.")
	return a.now().UTC().AddDate(0, 1, 0).Format(time.RFC3339)
}

// boxNotices: the box's problems now, for anyone on the box to read (0644):
// the apps' box service shows them to admins in General Settings (Box Desktop
// BD-3). The agent's own words about the box, never family content; the
// apps never ask the agent for them.
const (
	boxNotices    = "run/zoomriya/box-notices.json"
	boxNoticesMax = 10
)

// currentProblems: the last month's warnings and errors that nothing has
// answered since. A kind's later "info" (a drive healthy again, the check
// finished clean) answers every earlier one of that kind.
func currentProblems(newestFirst []Notification) []Notification {
	answered := map[string]bool{}
	out := []Notification{}
	for _, n := range newestFirst {
		switch {
		case n.Level != "error" && n.Level != "warning":
			answered[n.Kind] = true
		case !answered[n.Kind] && len(out) < boxNoticesMax:
			out = append(out, n)
		}
	}
	return out
}

// publishNotices writes the box's problems now (after each watch).
func (a *Agent) publishNotices() error {
	resp, err := a.notifications()
	if err != nil {
		return err
	}
	data, err := json.Marshal(map[string]any{
		"updated": a.now().UTC().Format(time.RFC3339),
		"notices": currentProblems(resp["notifications"].([]Notification)),
	})
	if err != nil {
		return err
	}
	return writeFileAtomic(a.path(boxNotices), append(data, '\n'), 0o644)
}

// lastUpgraded is unattended-upgrades' last list of upgraded packages.
func (a *Agent) lastUpgraded() string {
	found := ""
	for _, line := range strings.Split(a.readTrimmed("var/log/unattended-upgrades/unattended-upgrades.log"), "\n") {
		if _, rest, ok := strings.Cut(line, "Packages that were upgraded: "); ok {
			found = strings.TrimSpace(rest)
		}
	}
	if len(found) > 300 {
		found = found[:300] + "…"
	}
	return found
}

// Notify writes a notification to the journal, for the bell.
func (Journal) Notify(kind, level, message string) {
	priority := map[string]string{"error": "3", "warning": "4"}[level]
	if priority == "" {
		priority = "5"
	}
	fields := []string{
		"MESSAGE=" + clean(message),
		"PRIORITY=" + priority,
		"SYSLOG_IDENTIFIER=zoomriya-agent",
		"ZOOMRIYA_NOTIFY=1",
		"ZOOMRIYA_KIND=" + kind,
		"ZOOMRIYA_LEVEL=" + level,
	}
	writeJournal(fields, message)
}

type Notification struct {
	ID      string `json:"id"`
	Time    string `json:"time"`
	Kind    string `json:"kind"`
	Level   string `json:"level"`
	Message string `json:"message"`
}

// notifications are the last month's, newest first.
func (a *Agent) notifications() (Response, error) {
	out, err := a.Run("journalctl", "--output=json", "--no-pager", "--quiet", "--reverse",
		"--lines="+strconv.Itoa(notificationsMax), "--since="+notificationsSince, "ZOOMRIYA_NOTIFY=1")
	if err != nil {
		return nil, err
	}
	list := []Notification{}
	for _, line := range bytes.Split(out, []byte("\n")) {
		var fields map[string]json.RawMessage
		if json.Unmarshal(line, &fields) != nil {
			continue
		}
		e := logEntry(fields)
		list = append(list, Notification{
			ID:      e.Cursor,
			Time:    e.Time,
			Kind:    journalField(fields["ZOOMRIYA_KIND"]),
			Level:   journalField(fields["ZOOMRIYA_LEVEL"]),
			Message: e.Message,
		})
	}
	return Response{"notifications": list, "kinds": notificationKinds}, nil
}
