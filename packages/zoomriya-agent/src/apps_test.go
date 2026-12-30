package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"zoomriya.com/os/zoomriya-agent/zapp"
)

// appsBox: a box with ZOOMRIYA's app key, a USB stick, and units that run
// unless named in failing.
func appsBox(t *testing.T) (*Agent, *fakeBox, ed25519.PrivateKey, map[string]bool) {
	agent, box, _ := accessBox(t)
	box.answers = map[string]string{"sticks": sticksJSON}
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	box.write(appKeys, "# ZOOMRIYA's app key\ned25519 "+base64.StdEncoding.EncodeToString(pub)+" zoomriya-apps-2026\n")
	box.write("usr/lib/os-release", "NAME=\"ZOOMRIYA OS\"\nVERSION_ID=1\n")
	failing := map[string]bool{}
	inner := agent.Run
	agent.Run = func(name string, args ...string) ([]byte, error) {
		if name == "systemctl" && len(args) == 2 && args[0] == "is-active" {
			box.ran = append(box.ran, append([]string{name}, args...))
			if args[1] == appJobUnit+".service" {
				return []byte("inactive\n"), nil
			}
			if failing[args[1]] {
				return []byte("failed\n"), nil
			}
			return []byte("active\n"), nil
		}
		return inner(name, args...)
	}
	return agent, box, priv, failing
}

// onStick packs an app and puts it where Add from file leaves it, signed by key.
func onStick(t *testing.T, box *fakeBox, key ed25519.PrivateKey, version string) string {
	t.Helper()
	dir := t.TempDir()
	image := filepath.Join(dir, "image.tar")
	api := filepath.Join(dir, "zoomriya-notes-api@.service")
	migrate := filepath.Join(dir, "zoomriya-notes-migrate@.service")
	for p, body := range map[string]string{image: "image " + version, api: "[Service]\n", migrate: "[Service]\n"} {
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	m := zapp.Manifest{ID: "notes", Name: "Notes", Version: version, Publisher: "ZOOMRIYA", MinOS: 1,
		Description: "The family's notes", Image: "image.tar", Start: []string{"zoomriya-notes-api@.service"},
		Migrate: "zoomriya-notes-migrate@.service", Data: true, Databases: []string{"notes"}}
	var buf bytes.Buffer
	if err := zapp.Pack(&buf, m, key, image, []string{api, migrate}); err != nil {
		t.Fatal(err)
	}
	file := "notes-" + version + ".zapp"
	box.write(filepath.Join(appUploads, file), buf.String())
	return file
}

func TestInstallFromAFile(t *testing.T) {
	agent, box, key, _ := appsBox(t)
	file := onStick(t, box, key, "1.2.0")

	// Install starts the job, with the upload's name and the one shown.
	if _, err := agent.Handle(Request{Op: "apps", Action: str("install"), Upload: str(file), Name: str("Notes.zapp"), By: "laura"}); err != nil {
		t.Fatal(err)
	}
	if !ranCommand(box, "systemd-run --quiet --collect --unit=zoomriya-app-job --property=Type=oneshot --description=Install a ZOOMRIYA app -- /usr/lib/zoomriya-agent/zoomriya-agent app-job install "+file+" Notes.zapp laura") {
		t.Errorf("ran %v", box.ran)
	}
	// The job does the work.
	if name, err := agent.installUpload(file, "Notes.zapp", "laura"); err != nil || name != "Notes 1.2.0" {
		t.Fatal(name, err)
	}
	for _, want := range []string{
		"machinectl import-tar --read-only " + filepath.Join(box.root, appsDir, "incoming/files/image.tar") + " zoomriya-notes-1.2.0",
		"systemctl daemon-reload",
		"systemctl start zoomriya-notes-migrate@1.2.0.service",
		"systemctl start zoomriya-notes-api@1.2.0.service",
		"systemctl enable zoomriya-notes-api@1.2.0.service",
	} {
		if !ranCommand(box, want) {
			t.Errorf("didn't run %s", want)
		}
	}
	if _, err := os.Stat(filepath.Join(box.root, unitDir, "zoomriya-notes-api@.service")); err != nil {
		t.Error("unit not installed:", err)
	}
	for _, gone := range []string{filepath.Join(appsDir, "incoming"), filepath.Join(appUploads, file)} {
		if _, err := os.Stat(filepath.Join(box.root, gone)); !os.IsNotExist(err) {
			t.Errorf("%s is still there", gone)
		}
	}
	resp, _ := agent.Handle(Request{Op: "apps"})
	apps := resp["apps"].([]AppStatus)
	if len(apps) != 1 || apps[0].Version != "1.2.0" || apps[0].Health != "running" || apps[0].By != "laura" {
		t.Errorf("apps = %+v", apps)
	}
	if job := resp["job"].(*AppJob); !job.Done || !job.OK || job.Name != "Notes" {
		t.Errorf("job = %+v", job)
	}

	// The same again is refused, and its upload goes; a stranger's package never installs.
	again := onStick(t, box, key, "1.2.0")
	if _, err := agent.installUpload(again, "", "laura"); err == nil || !strings.Contains(err.Error(), "already on the box") {
		t.Errorf("installed the same version twice: %v", err)
	}
	if _, err := os.Stat(filepath.Join(box.root, appUploads, again)); !os.IsNotExist(err) {
		t.Error("a refused upload stayed")
	}
	_, stranger, _ := ed25519.GenerateKey(rand.Reader)
	box.ran = nil
	if _, err := agent.installUpload(onStick(t, box, stranger, "9.9.9"), "", "laura"); err == nil || !strings.Contains(err.Error(), "isn't a ZOOMRIYA app") {
		t.Errorf("stranger: %v", err)
	}
	if len(ran(box, "machinectl")) > 0 {
		t.Errorf("a stranger's package got as far as %v", ran(box, "machinectl"))
	}
}

func TestUpdateRollsBackAndRestore(t *testing.T) {
	agent, box, key, failing := appsBox(t)
	if _, err := agent.installUpload(onStick(t, box, key, "1.2.0"), "", "laura"); err != nil {
		t.Fatal(err)
	}

	// 1.3.0 doesn't run: the box goes back to 1.2.0 and drops 1.3.0.
	failing["zoomriya-notes-api@1.3.0.service"] = true
	box.ran = nil
	_, err := agent.installUpload(onStick(t, box, key, "1.3.0"), "", "laura")
	if err == nil || !strings.Contains(err.Error(), "went back to 1.2.0") {
		t.Fatalf("err = %v", err)
	}
	if !ranCommand(box, "machinectl remove zoomriya-notes-1.3.0") || !ranCommand(box, "systemctl start zoomriya-notes-api@1.2.0.service") {
		t.Errorf("ran %v", box.ran)
	}
	if app := loadedApp(t, agent, "notes"); app.Active != "1.2.0" || app.Previous != "" {
		t.Errorf("app = %+v", app)
	}

	// 1.3.1 runs; then Restore previous version goes back to 1.2.0.
	if _, err := agent.installUpload(onStick(t, box, key, "1.3.1"), "", "laura"); err != nil {
		t.Fatal(err)
	}
	if app := loadedApp(t, agent, "notes"); app.Active != "1.3.1" || app.Previous != "1.2.0" {
		t.Errorf("after update %+v", app)
	}
	if _, err := agent.Handle(Request{Op: "apps", Action: str("restore"), Name: str("notes"), By: "laura"}); err != nil {
		t.Fatal(err)
	}
	if app := loadedApp(t, agent, "notes"); app.Active != "1.2.0" || app.Previous != "1.3.1" {
		t.Errorf("after restore %+v", app)
	}

	// A third release drops the oldest.
	if _, err := agent.installUpload(onStick(t, box, key, "1.4.0"), "", "laura"); err != nil {
		t.Fatal(err)
	}
	app := loadedApp(t, agent, "notes")
	if len(app.Releases) != 2 || !ranCommand(box, "machinectl remove zoomriya-notes-1.3.1") {
		t.Errorf("releases %v", app.Releases)
	}
}

func TestRemoveApp(t *testing.T) {
	agent, box, key, _ := appsBox(t)
	if _, err := agent.installUpload(onStick(t, box, key, "1.2.0"), "", "laura"); err != nil {
		t.Fatal(err)
	}
	box.write(filepath.Join(appDataRoot, "notes", "a-note.txt"), "milk")

	// Kept data by default.
	if _, err := agent.Handle(Request{Op: "apps", Action: str("remove"), Name: str("notes"), By: "laura"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(box.root, appDataRoot, "notes", "a-note.txt")); err != nil {
		t.Error("the data went, though kept")
	}
	if _, err := os.Stat(filepath.Join(box.root, unitDir, "zoomriya-notes-api@.service")); !os.IsNotExist(err) {
		t.Error("the unit is still there")
	}
	if !ranCommand(box, "machinectl remove zoomriya-notes-1.2.0") || ranCommand(box, "runuser -u postgres -- dropdb --if-exists notes") {
		t.Errorf("ran %v", box.ran)
	}

	// With its data.
	if _, err := agent.installUpload(onStick(t, box, key, "1.2.0"), "", "laura"); err != nil {
		t.Fatal(err)
	}
	if _, err := agent.Handle(Request{Op: "apps", Action: str("remove"), Name: str("notes"), Include: []string{"data"}, By: "laura"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(box.root, appDataRoot, "notes")); !os.IsNotExist(err) {
		t.Error("the data is still there")
	}
	if !ranCommand(box, "runuser -u postgres -- dropdb --if-exists notes") {
		t.Errorf("ran %v", box.ran)
	}
	if resp, _ := agent.Handle(Request{Op: "apps"}); len(resp["apps"].([]AppStatus)) != 0 {
		t.Errorf("apps %v", resp["apps"])
	}
}

func TestNoKeyNoApps(t *testing.T) {
	agent, box, key, _ := appsBox(t)
	file := onStick(t, box, key, "1.2.0")
	box.write(appKeys, "# none yet\n")
	if _, err := agent.installUpload(file, "", "laura"); err == nil {
		t.Error("installed with no key on the box")
	}
	// Only a package's name in the upload folder: never a path, never one that isn't there.
	box.write(filepath.Join(appUploads, "here.zapp"), "x")
	for _, bad := range []string{"../../etc/shadow", "notes.tar", "", "missing.zapp", "../zoomriya-uploads/here.zapp"} {
		if _, err := agent.Handle(Request{Op: "apps", Action: str("install"), Upload: str(bad)}); err == nil {
			t.Errorf("install %q accepted", bad)
		}
	}
	if _, err := agent.Handle(Request{Op: "apps", Action: str("install"), Upload: str("here.zapp"), Name: str("../x.zapp")}); err == nil {
		t.Error("a name that isn't a package's accepted")
	}
}

// loadedApp is an app as the box's list has it.
func loadedApp(t *testing.T, agent *Agent, id string) *InstalledApp {
	t.Helper()
	apps, err := agent.loadApps()
	if err != nil {
		t.Fatal(err)
	}
	return apps[id]
}
