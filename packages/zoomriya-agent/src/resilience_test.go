package main

// What must hold when something goes wrong halfway: a dump that doesn't load,
// a file deleted during a backup, an update that fails, a clock that was
// wrong, a list cut short by a power cut.

import (
	"archive/tar"
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// failing makes the agent's commands containing any of the words fail.
func failing(a *Agent, words ...string) {
	inner := a.Run
	a.Run = func(name string, args ...string) ([]byte, error) {
		line := strings.Join(append([]string{name}, args...), " ")
		for _, w := range words {
			if strings.Contains(line, w) {
				return nil, errors.New(w + " failed")
			}
		}
		return inner(name, args...)
	}
}

// restoreAll backs the box up, changes its data, and brings the backup back.
func restoreAll(t *testing.T, f *backupFake, before func()) *BackupJob {
	t.Helper()
	a := f.agent
	resp, err := a.Handle(Request{Op: "backups", Action: ptr("setup"), Device: ptr("/dev/sdb1"), By: "sarah"})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.runBackup(); err != nil {
		t.Fatal(err)
	}
	list, err := a.Handle(Request{Op: "backups", Action: ptr("list"), Device: ptr("/dev/sdb1")})
	if err != nil {
		t.Fatal(err)
	}
	f.databases["photos"] = "albums of today"
	f.box.write("data/apps/photos/originals/ab/abcd.jpg", "today's photo")
	f.box.write("etc/zoomriya/photos.key", "today's key")
	if _, err := a.Handle(Request{Op: "backups", Action: ptr("restore"), Device: ptr("/dev/sdb1"),
		Name: ptr(list["backups"].([]BackupSet)[0].Name), Key: ptr(resp["key"].(string)), By: "sarah"}); err != nil {
		t.Fatal(err)
	}
	before()
	_ = a.runRestore()
	return a.readBackupJob(backupJobFile)
}

func photosAsToday(t *testing.T, f *backupFake) {
	t.Helper()
	if f.databases["photos"] != "albums of today" {
		t.Errorf("databases %v", f.databases)
	}
	if got := f.read("data/apps/photos/originals/ab/abcd.jpg"); got != "today's photo" {
		t.Errorf("photo %q", got)
	}
	if got := f.read("etc/zoomriya/photos.key"); got != "today's key" {
		t.Errorf("key %q", got)
	}
}

func TestADumpThatDoesNotLoadChangesNothing(t *testing.T) {
	f := newBackupFake(t)
	job := restoreAll(t, f, func() { failing(f.agent, "pg_restore") })
	if job == nil || job.OK {
		t.Errorf("job %+v", job)
	}
	photosAsToday(t, f)
}

func TestAPartThatDoesNotStartGoesBack(t *testing.T) {
	f := newBackupFake(t)
	started := 0
	job := restoreAll(t, f, func() {
		inner := f.agent.Run
		f.agent.Run = func(name string, args ...string) ([]byte, error) {
			line := strings.Join(append([]string{name}, args...), " ")
			if strings.HasPrefix(line, "systemctl start zoomriya-photos-api@") {
				if started++; started == 1 {
					return nil, errors.New("it stopped")
				}
			}
			return inner(name, args...)
		}
	})
	if job == nil || job.OK || started < 2 {
		t.Errorf("job %+v, started %d times", job, started)
	}
	photosAsToday(t, f)
	for db := range f.databases {
		if strings.HasSuffix(db, dbRestoring) || strings.HasSuffix(db, dbBefore) {
			t.Errorf("%s was left", db)
		}
	}
}

func TestAFileDeletedDuringABackupIsLeftOut(t *testing.T) {
	dir := t.TempDir()
	for i := range 20 {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("f%02d", i)), make([]byte, 64<<10), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	r, w := io.Pipe()
	done := make(chan error, 1)
	go func() {
		tw := tar.NewWriter(w)
		err := tarTree(tw, dir, "data", "data", nil)
		if err == nil {
			err = tw.Close()
		}
		w.Close()
		done <- err
	}()
	files := 0
	for tr := tar.NewReader(r); ; {
		h, err := tr.Next()
		if err != nil {
			break
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		files++
		if files == 1 { // the archive is still near its start
			_ = os.Remove(filepath.Join(dir, "f15"))
			_ = os.Truncate(filepath.Join(dir, "f16"), 10)
		}
		if n, err := io.Copy(io.Discard, tr); err != nil || n != h.Size {
			t.Errorf("%s: %d of %d, %v", h.Name, n, h.Size, err)
		}
	}
	if err := <-done; err != nil || files != 19 {
		t.Errorf("%d files, %v", files, err)
	}
}

func TestAListedFileDeletedDoesNotFailTheBackup(t *testing.T) {
	f := newBackupFake(t)
	if _, err := f.agent.Handle(Request{Op: "backups", Action: ptr("setup"), Device: ptr("/dev/sdb1"), By: "sarah"}); err != nil {
		t.Fatal(err)
	}
	f.box.write("data/apps/photos/originals/ab/other.jpg", "still there")
	_ = os.Remove(filepath.Join(f.box.root, "data/apps/photos/originals/ab/abcd.jpg"))
	if err := f.agent.runBackup(); err != nil {
		t.Fatal(err)
	}
	if last := f.agent.readBackupJob(backupLast); last == nil || !last.OK {
		t.Errorf("last %+v", last)
	}
	// The library drive isn't there: that isn't a deletion, so its copies stay.
	copied := filepath.Join(f.drive(), "Photos/Mike/2026/2026-01/Snow.jpg")
	_ = os.RemoveAll(filepath.Join(f.box.root, "data/zoomriya/volumes/library"))
	_ = os.MkdirAll(filepath.Join(f.box.root, "data/zoomriya/volumes/library"), 0o755)
	_ = f.agent.runBackup()
	if last := f.agent.readBackupJob(backupLast); last == nil || last.OK {
		t.Errorf("a missing drive went unnoticed: %+v", last)
	}
	if _, err := os.Stat(copied); err != nil {
		t.Error("the copy on the backup drive went:", err)
	}
}

func TestAnArchiveCannotWriteThroughItsOwnLink(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	_ = tw.WriteHeader(&tar.Header{Name: "x", Typeflag: tar.TypeReg, Size: 3, Mode: 0o600})
	_, _ = tw.Write([]byte("bad"))
	tw.Close()
	if err := os.Symlink(outside, filepath.Join(root, "way")); err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(&buf)
	h, _ := tr.Next()
	if err := extractEntry(tr, h, root, filepath.Join(root, "way", "x"), [2]int{os.Getuid(), os.Getgid()}); err == nil {
		t.Error("written through a link")
	}
	if _, err := os.Stat(filepath.Join(outside, "x")); err == nil {
		t.Error("a file landed outside")
	}
}

func TestAFailedUpdatePutsTheDatabaseBack(t *testing.T) {
	agent, box, key, down := appsBox(t)
	if _, err := agent.installUpload(onStick(t, box, key, "1.2.0"), "", "laura"); err != nil {
		t.Fatal(err)
	}
	box.answers["runuser -u postgres -- psql -qtAc SELECT datname FROM pg_database WHERE datname = 'notes'"] = "notes\n"
	box.answers["runuser -u postgres -- psql -qtAc SELECT pg_catalog.pg_get_userbyid(datdba) FROM pg_database WHERE datname = 'notes'"] = "notes\n"
	down["zoomriya-notes-api@1.3.0.service"] = true
	box.ran = nil
	if _, err := agent.installUpload(onStick(t, box, key, "1.3.0"), "", "laura"); err == nil {
		t.Fatal("the update worked")
	}
	order := []string{"systemctl disable --now zoomriya-notes-api@1.2.0.service", " pg_dump -Fc -f ", "systemctl start zoomriya-notes-migrate@1.3.0.service",
		" pg_restore ", `ALTER DATABASE "notes_restoring" RENAME TO "notes"`, "systemctl start zoomriya-notes-api@1.2.0.service"}
	for _, cmd := range box.ran {
		if len(order) > 0 && strings.Contains(strings.Join(cmd, " "), order[0]) {
			order = order[1:]
		}
	}
	if len(order) > 0 {
		t.Errorf("never came to %q in %v", order[0], box.ran)
	}

	// No room for the dump: nothing is changed, and the app runs again.
	failing(agent, "pg_dump")
	box.ran = nil
	if _, err := agent.installUpload(onStick(t, box, key, "1.4.0"), "", "laura"); err == nil || !strings.Contains(err.Error(), "wasn't updated") {
		t.Errorf("err = %v", err)
	}
	if ranCommand(box, "systemctl start zoomriya-notes-migrate@1.4.0.service") || !ranCommand(box, "systemctl start zoomriya-notes-api@1.2.0.service") {
		t.Errorf("ran %v", box.ran)
	}
}

func TestADamagedListOfAppsIsNeverWrittenOver(t *testing.T) {
	agent, box, key, _ := appsBox(t)
	const cut = `{"photos":{"id":"photos"`
	box.write(appsState, cut)
	if _, err := agent.Handle(Request{Op: "apps"}); err == nil || !strings.Contains(err.Error(), "damaged") {
		t.Errorf("err = %v", err)
	}
	if _, err := agent.installUpload(onStick(t, box, key, "1.2.0"), "", "laura"); err == nil {
		t.Error("installed over a damaged list")
	}
	if data, _ := os.ReadFile(agent.path(appsState)); string(data) != cut {
		t.Errorf("list: %s", data)
	}
	if down := agent.appsDown(); len(down) != 1 {
		t.Errorf("the admins aren't told: %v", down)
	}
}

func TestADamagedInternetChoiceLetsNothingOut(t *testing.T) {
	agent, box := newFakeBox(t)
	box.write("etc/passwd", testPasswd)
	box.write(internetState, `{"all_off`)
	if err := agent.internetApply(); err != nil {
		t.Fatal(err)
	}
	if rules := policyRules(box); len(rules) != 4 || strings.Contains(rules[0], "skuid {") {
		t.Errorf("rules %q", rules)
	}
	if len(ran(box, "nft")) != 1 {
		t.Errorf("not in one step: %v", ran(box, "nft"))
	}
}

func TestTheAuthorityOutlivesAWrongClock(t *testing.T) {
	agent, box := newFakeBox(t)
	clock := "NTP=yes\nNTPSynchronized=no\n"
	box.answers = map[string]string{}
	set := func(s string) { box.answers["timedatectl show --property=NTP --property=NTPSynchronized"] = s }
	set(clock)
	gid := os.Getgid()
	day := func(y int) func() time.Time {
		return func() time.Time { return time.Date(y, 6, 1, 0, 0, 0, 0, time.UTC) }
	}
	agent.Now = day(2030)
	ca, key, err := agent.makeCA("box.local", gid)
	if err != nil {
		t.Fatal(err)
	}
	if err := agent.makeOwn(ca, key, "box.local", nil, gid); err != nil {
		t.Fatal(err)
	}
	agent.Now = day(2026)
	if agent.ownCurrent(ca, "box.local", nil) {
		t.Error("a certificate from 2030 passes for current in 2026")
	}
	if _, _, err := agent.loadCA(); err != nil {
		t.Error("the clock isn't sure, yet the authority would be remade:", err)
	}
	set("NTP=yes\nNTPSynchronized=yes\n")
	if _, _, err := agent.loadCA(); !errors.Is(err, errNoCA) {
		t.Errorf("an authority from the future stays: %v", err)
	}
	// A file that can't be read isn't a missing one.
	agent.Now = day(2030)
	_ = os.Remove(agent.path(tlsCAKey))
	_ = os.Mkdir(agent.path(tlsCAKey), 0o700)
	if _, _, err := agent.loadCA(); err == nil || errors.Is(err, errNoCA) {
		t.Errorf("err = %v", err)
	}
}

func TestLooksAreAnsweredDuringAChange(t *testing.T) {
	agent, box := newFakeBox(t)
	box.write("run/reboot-required", "")
	socket := filepath.Join(t.TempDir(), "agent.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go serve(agent, &recorder{}, conn.(*net.UnixConn), func(*syscall.Ucred) bool { return true })
		}
	}()
	ask := func(request string, wait time.Duration) error {
		conn, err := net.Dial("unix", socket)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		_, _ = conn.Write([]byte(request + "\n"))
		_ = conn.SetReadDeadline(time.Now().Add(wait))
		line, err := bufio.NewReader(conn).ReadBytes('\n')
		if err == nil && !json.Valid(line) {
			t.Errorf("answer %q", line)
		}
		return err
	}
	changing.Lock() // a change that takes long
	if err := ask(`{"op": "maintenance-hour"}`, 5*time.Second); err != nil {
		t.Error("a look waited for a change:", err)
	}
	if err := ask(`{"op": "maintenance-hour", "hour": "04:00"}`, 200*time.Millisecond); err == nil {
		t.Error("two changes at once")
	}
	changing.Unlock()
}

func TestAStickIsOpenForOneAtATime(t *testing.T) {
	agent, _ := newFakeBox(t)
	agent.Sleep = func(time.Duration) {}
	release, err := agent.holdMount(usbMount)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := agent.holdMount(usbMount); err == nil {
		t.Error("held twice")
	}
	release()
	again, err := agent.holdMount(usbMount)
	if err != nil {
		t.Fatal(err)
	}
	again()
}
