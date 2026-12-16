package main

import (
	"archive/tar"
	"bytes"
	"crypto/ed25519"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"zoomriya.com/os/zoomriya-agent/zapp"
)

// pagesTar is an app's pages: index.html and one more file, plus extra entries.
func pagesTar(t *testing.T, version string, extra ...*tar.Header) string {
	t.Helper()
	var buf bytes.Buffer
	w := tar.NewWriter(&buf)
	for name, body := range map[string]string{"./index.html": "Family Hub " + version, "./_app/start.js": "go()"} {
		_ = w.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: int64(len(body)), Typeflag: tar.TypeReg})
		_, _ = w.Write([]byte(body))
	}
	for _, h := range extra {
		_ = w.WriteHeader(h)
	}
	_ = w.Close()
	file := filepath.Join(t.TempDir(), "pages.tar")
	if err := os.WriteFile(file, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return file
}

// hubPackage is a pages-only app that stays on the launcher, as a file
// named hub-<version>.zapp.
func hubPackage(t *testing.T, key ed25519.PrivateKey, version string, extra ...*tar.Header) string {
	t.Helper()
	m := zapp.Manifest{ID: "hub", Name: "Family Hub", Version: version, Publisher: "ZOOMRIYA", MinOS: 1,
		Description: "Where the family starts", Pages: "pages.tar", Dock: true}
	file := filepath.Join(t.TempDir(), "hub-"+version+".zapp")
	f, err := os.Create(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := zapp.PackSources(f, m, key, zapp.Sources{Pages: pagesTar(t, version, extra...)}); err != nil {
		t.Fatal(err)
	}
	return file
}

// appWith packs app id onto the stick, coming with the packages given.
func appWith(t *testing.T, box *fakeBox, key ed25519.PrivateKey, id, version string, with ...string) string {
	t.Helper()
	dir := t.TempDir()
	image := filepath.Join(dir, "image.tar")
	api := filepath.Join(dir, "zoomriya-"+id+"-api@.service")
	for p, body := range map[string]string{image: id + " " + version, api: "[Service]\n"} {
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	m := zapp.Manifest{ID: id, Name: strings.ToUpper(id[:1]) + id[1:], Version: version, Publisher: "ZOOMRIYA", MinOS: 1,
		Image: "image.tar", Start: []string{"zoomriya-" + id + "-api@.service"}}
	var buf bytes.Buffer
	if err := zapp.PackSources(&buf, m, key, zapp.Sources{Image: image, Units: []string{api}, With: with}); err != nil {
		t.Fatal(err)
	}
	file := id + "-" + version + ".zapp"
	box.write(filepath.Join(usbMount, usbAppsFolder, file), buf.String())
	return file
}

func TestAnAppComesWithAnother(t *testing.T) {
	agent, box, key, _ := appsBox(t)
	pages := filepath.Join(box.root, appPagesRoot, "hub")

	// The first app brings Family Hub: pages only, put where the gateway serves them.
	if _, err := agent.installApp("/dev/sdb1", appWith(t, box, key, "notes", "1.0.0", hubPackage(t, key, "1.0.0")), "Emma"); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(pages, "index.html")); err != nil || string(data) != "Family Hub 1.0.0" {
		t.Fatalf("hub's pages: %q %v", data, err)
	}
	if info, _ := os.Stat(filepath.Join(pages, "_app", "start.js")); info == nil || info.Mode().Perm() != 0o644 {
		t.Errorf("hub's files aren't readable by the gateway: %v", info)
	}
	apps := listed(t, agent)
	hub := apps["hub"]
	if hub.Version != "1.0.0" || !hub.Dock || hub.Health != "running" || strings.Join(hub.NeededBy, ",") != "Notes" {
		t.Errorf("hub: %+v", hub)
	}
	if len(ran(box, "machinectl")) != 1 {
		t.Errorf("pages only, yet imported an image: %v", ran(box, "machinectl"))
	}
	// Where the gateway serves each.
	if got := route(t, box, "hub"); got != `{"api":false,"id":"hub","pages":true,"route":"/hub/"}` {
		t.Errorf("hub's route: %s", got)
	}
	if got := route(t, box, "notes"); got != `{"api":true,"id":"notes","pages":false,"route":"/notes/"}` {
		t.Errorf("notes' route: %s", got)
	}

	// Another app with an older Hub leaves it; one with a newer Hub updates it.
	if _, err := agent.installApp("/dev/sdb1", appWith(t, box, key, "diary", "1.0.0", hubPackage(t, key, "0.9.0")), "Emma"); err != nil {
		t.Fatal(err)
	}
	if v := listed(t, agent)["hub"].Version; v != "1.0.0" {
		t.Errorf("an older Hub replaced 1.0.0: %s", v)
	}
	if _, err := agent.installApp("/dev/sdb1", appWith(t, box, key, "diary", "1.1.0", hubPackage(t, key, "1.1.0")), "Emma"); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(pages, "index.html")); string(data) != "Family Hub 1.1.0" {
		t.Errorf("hub wasn't updated: %q", data)
	}
	if h := listed(t, agent)["hub"]; h.Version != "1.1.0" || h.Previous != "1.0.0" || strings.Join(h.NeededBy, ",") != "Diary,Notes" {
		t.Errorf("hub after the update: %+v", h)
	}
	// Restore puts the earlier pages back.
	if err := agent.restoreApp("hub", "Emma"); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(pages, "index.html")); string(data) != "Family Hub 1.0.0" {
		t.Errorf("restore: %q", data)
	}

	// Hub stays while an app that came with it is here, and goes with the last.
	if err := agent.removeApp("hub", "Emma", false); err == nil || !strings.Contains(err.Error(), "comes with Diary, Notes") {
		t.Errorf("removed hub while needed: %v", err)
	}
	if err := agent.removeApp("notes", "Emma", false); err != nil {
		t.Fatal(err)
	}
	if _, here := listed(t, agent)["hub"]; !here {
		t.Error("hub went while Diary still came with it")
	}
	if err := agent.removeApp("diary", "Emma", false); err != nil {
		t.Fatal(err)
	}
	if left := listed(t, agent); len(left) != 0 {
		t.Errorf("left: %v", left)
	}
	if _, err := os.Stat(pages); !os.IsNotExist(err) {
		t.Errorf("hub's pages are still there: %v", err)
	}
	if left, _ := os.ReadDir(filepath.Join(box.root, appRoutesDir)); len(left) != 0 {
		t.Errorf("routes left: %v", left)
	}
}

// route is the route record the agent wrote for app id.
func route(t *testing.T, box *fakeBox, id string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(box.root, appRoutesDir, id+".json"))
	if err != nil {
		return err.Error()
	}
	return strings.TrimSpace(string(data))
}

// pack writes a package of m onto the stick from the sources given.
func pack(t *testing.T, box *fakeBox, key ed25519.PrivateKey, m zapp.Manifest, src zapp.Sources) string {
	t.Helper()
	var buf bytes.Buffer
	if err := zapp.PackSources(&buf, m, key, src); err != nil {
		t.Fatal(err)
	}
	file := m.ID + "-" + m.Version + ".zapp"
	box.write(filepath.Join(usbMount, usbAppsFolder, file), buf.String())
	return file
}

func TestPagesBesideAService(t *testing.T) {
	agent, box, key, _ := appsBox(t)
	dir := t.TempDir()
	image, api := filepath.Join(dir, "image.tar"), filepath.Join(dir, "zoomriya-notes-api@.service")
	_ = os.WriteFile(image, []byte("notes"), 0o644)
	_ = os.WriteFile(api, []byte("[Service]\n"), 0o644)
	m := zapp.Manifest{ID: "notes", Name: "Notes", Version: "1.0.0", Publisher: "ZOOMRIYA", MinOS: 1,
		Start: []string{"zoomriya-notes-api@.service"}}
	file := pack(t, box, key, m, zapp.Sources{Image: image, Pages: pagesTar(t, "notes"), Units: []string{api}})
	if _, err := agent.installApp("/dev/sdb1", file, "Emma"); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(box.root, appPagesRoot, "notes", "index.html")); string(data) != "Family Hub notes" {
		t.Errorf("its pages: %q", data)
	}
	if len(ran(box, "machinectl")) != 1 || listed(t, agent)["notes"].Health != "running" {
		t.Errorf("its service: %v %+v", ran(box, "machinectl"), listed(t, agent)["notes"])
	}
	if got := route(t, box, "notes"); got != `{"api":true,"id":"notes","pages":true,"route":"/notes/"}` {
		t.Errorf("route: %s", got)
	}
	if err := agent.removeApp("notes", "Emma", false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(box.root, appPagesRoot, "notes")); !os.IsNotExist(err) {
		t.Error("its pages are still there")
	}
	if got := route(t, box, "notes"); !strings.Contains(got, "no such file") {
		t.Errorf("route after removing: %s", got)
	}
}

func TestOneFrontPage(t *testing.T) {
	agent, box, key, _ := appsBox(t)
	front := func(id string) string {
		return pack(t, box, key, zapp.Manifest{ID: id, Name: strings.ToUpper(id[:1]) + id[1:], Version: "1.0.0",
			Publisher: "ZOOMRIYA", MinOS: 1, Route: "/"}, zapp.Sources{Pages: pagesTar(t, id)})
	}
	if _, err := agent.installApp("/dev/sdb1", front("hub"), "Emma"); err != nil {
		t.Fatal(err)
	}
	if got := route(t, box, "hub"); got != `{"api":false,"id":"hub","pages":true,"route":"/"}` {
		t.Errorf("route: %s", got)
	}
	if r := listed(t, agent)["hub"].Route; r != "/" {
		t.Errorf("listed at %s", r)
	}
	if _, err := agent.installApp("/dev/sdb1", front("lobby"), "Emma"); err == nil || !strings.Contains(err.Error(), "Hub is the box's front page") {
		t.Errorf("a second front page: %v", err)
	}
}

func TestBadPagesStopTheInstall(t *testing.T) {
	agent, box, key, _ := appsBox(t)
	link := &tar.Header{Name: "./secrets", Linkname: "/etc/shadow", Typeflag: tar.TypeSymlink}
	file := appWith(t, box, key, "notes", "1.0.0", hubPackage(t, key, "1.0.0", link))
	if _, err := agent.installApp("/dev/sdb1", file, "Emma"); err == nil || !strings.Contains(err.Error(), "isn't a plain file") {
		t.Errorf("installed pages with a link: %v", err)
	}
	if apps := listed(t, agent); len(apps) != 0 {
		t.Errorf("installed: %v", apps)
	}
	if _, err := os.Stat(filepath.Join(box.root, appPagesRoot, "hub")); !os.IsNotExist(err) {
		t.Error("the pages were put in place")
	}

	// A package that comes with a stranger's app: refused before anything.
	_, stranger, _ := ed25519.GenerateKey(nil)
	file = appWith(t, box, key, "notes", "1.0.0", hubPackage(t, stranger, "1.0.0"))
	if _, err := agent.installApp("/dev/sdb1", file, "Emma"); err == nil || !strings.Contains(err.Error(), "isn't right") {
		t.Errorf("came with a stranger's app: %v", err)
	}
	if apps := listed(t, agent); len(apps) != 0 {
		t.Errorf("installed: %v", apps)
	}
}

func TestAFailedAppTakesItsNewHubAway(t *testing.T) {
	agent, box, key, failing := appsBox(t)
	failing["zoomriya-notes-api@1.0.0.service"] = true
	if _, err := agent.installApp("/dev/sdb1", appWith(t, box, key, "notes", "1.0.0", hubPackage(t, key, "1.0.0")), "Emma"); err == nil {
		t.Fatal("installed an app that doesn't run")
	}
	if apps := listed(t, agent); len(apps) != 0 {
		t.Errorf("left: %v", apps)
	}
	if _, err := os.Stat(filepath.Join(box.root, appPagesRoot, "hub")); !os.IsNotExist(err) {
		t.Error("hub's pages are still there")
	}
}

func TestHubInstalledByHandIsLeftAlone(t *testing.T) {
	agent, box, key, _ := appsBox(t)
	box.write(appsByHandDir+"/hub.json", `{"id": "hub", "name": "Family Hub", "units": [], "dock": true}`)
	if _, err := agent.installApp("/dev/sdb1", appWith(t, box, key, "notes", "1.0.0", hubPackage(t, key, "1.0.0")), "Emma"); err != nil {
		t.Fatal(err)
	}
	apps := listed(t, agent)
	if !apps["hub"].ByHand || apps["notes"].Version != "1.0.0" {
		t.Errorf("apps: %+v", apps)
	}
	if _, err := os.Stat(filepath.Join(box.root, appPagesRoot, "hub")); !os.IsNotExist(err) {
		t.Error("replaced the pages put on by hand")
	}
}
