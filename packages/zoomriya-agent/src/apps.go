// App Center (design §6.9, box-desktop.md §4): ZOOMRIYA's apps, installed by
// an admin from a USB stick, for now. Only packages signed by ZOOMRIYA's app
// key (zoomriya-base's app-keys) install; anything else is refused before
// anything changes. Installing runs as its own unit (`zoomriya-agent app-job`),
// as it can take minutes: copy from the stick, check every file, import the
// image, migrate, start, check it runs, and go back to the release before if
// it doesn't. The current and the previous release of each app are kept, for
// Restore previous version.
package main

import (
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"zoomriya.com/os/zoomriya-agent/zapp"
)

const (
	appKeys       = "usr/share/zoomriya-base/app-keys"
	appsState     = "var/lib/zoomriya-agent/apps.json"
	appsDir       = "var/lib/zoomriya-agent/apps" // <id>/<version>/units/, and incoming/
	appJobFile    = "run/zoomriya/app-job.json"
	appJobUnit    = "zoomriya-app-job"
	usbAppsFolder = "zoomriya/apps"
	machinesDir   = "var/lib/machines"
	unitDir       = "etc/systemd/system"
	appDataRoot   = "data/apps"
	// Where an app's pages are put, for the gateway to serve at its route.
	appPagesRoot = "opt/zoomriya"
	// The apps' routes, one <id>.json each, for the apps' gateway (when the
	// apps are installed) to serve; the OS itself serves none of them.
	appRoutesDir = "etc/zoomriya/routes.d"
	// How long a started release has to be running before it counts as working.
	appSettle = 8 * time.Second
	// Room an install needs beyond the image: the package's copy and the import.
	appSpare = 512 << 20
)

var packageFile = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,100}\.zapp$`)

type Release struct {
	Version   string   `json:"version"`
	Installed string   `json:"installed"`
	By        string   `json:"by"`
	Units     []string `json:"units"`
	Start     []string `json:"start"`
	Migrate   string   `json:"migrate,omitempty"`
	// BackupList: the unit that lists the files the backup copies as they are.
	BackupList string `json:"backup_list,omitempty"`
	// Pages: it has web pages, kept as pages.tar and put in /opt/zoomriya/<id>.
	// With no Start, it is pages only.
	Pages bool `json:"pages,omitempty"`
	// Route: where the gateway serves it, "/" for the front page.
	Route string `json:"route,omitempty"`
}

// pagesOnly: no image and no service, just pages.
func (r Release) pagesOnly() bool { return r.Pages && len(r.Start) == 0 }

type InstalledApp struct {
	ID          string             `json:"id"`
	Name        string             `json:"name"`
	Description string             `json:"description"`
	Active      string             `json:"active"`
	Previous    string             `json:"previous"`
	Releases    map[string]Release `json:"releases"`
	Data        bool               `json:"data"`
	Databases   []string           `json:"databases"`
	// Dock: on Box Desktop's launcher always (its manifest says so).
	Dock bool `json:"dock,omitempty"`
	// With: the apps it came with; each stays while an app that came with it
	// is installed, and goes with the last one.
	With []string `json:"with,omitempty"`
}

type AppJob struct {
	Action  string `json:"action"`
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version string `json:"version"`
	Step    string `json:"step"`
	By      string `json:"by"`
	Started string `json:"started"`
	Done    bool   `json:"done"`
	OK      bool   `json:"ok"`
	Error   string `json:"error,omitempty"`
}

func (a *Agent) appKeys() int { return len(a.trustedKeys()) }

func (a *Agent) loadApps() map[string]*InstalledApp {
	apps := map[string]*InstalledApp{}
	if data, err := os.ReadFile(a.path(appsState)); err == nil {
		_ = json.Unmarshal(data, &apps)
	}
	return apps
}

func (a *Agent) saveApps(apps map[string]*InstalledApp) error {
	data, _ := json.MarshalIndent(apps, "", "  ")
	return writeFileAtomic(a.path(appsState), data, 0o600)
}

func instances(templates []string, version string) []string {
	out := []string{}
	for _, t := range templates {
		out = append(out, strings.Replace(t, "@.", "@"+version+".", 1))
	}
	return out
}

// appsRequest: no action lists the apps and any job; "usb" lists the packages
// on the USB sticks plugged in; "install" (Device, Name: the package's file)
// starts installing one; "restore" (Name: the app) goes back to the release
// before; "remove" (Name, and Include "data" to delete its data too).
func (a *Agent) appsRequest(req Request) (Response, error) {
	str := func(p *string) string {
		if p == nil {
			return ""
		}
		return strings.TrimSpace(*p)
	}
	switch str(req.Action) {
	case "":
		return a.appsList(), nil
	case "usb":
		found, err := a.usbApps()
		if err != nil {
			return nil, err
		}
		return Response{"found": found, "keys": a.appKeys()}, nil
	case "install":
		if !packageFile.MatchString(str(req.Name)) || str(req.Device) == "" {
			return nil, refuse("Which app package, on which USB stick?")
		}
		if job := a.runningJob(); job != nil {
			return nil, refuse("App Center is busy with %s. Try again when it's done.", job.Name)
		}
		job := AppJob{Action: "install", Name: str(req.Name), Step: "Starting", By: req.By,
			Started: a.now().UTC().Format(time.RFC3339)}
		if err := a.writeJob(job); err != nil {
			return nil, err
		}
		if _, err := a.Run("systemd-run", "--quiet", "--collect", "--unit="+appJobUnit, "--property=Type=oneshot",
			"--description=Install a ZOOMRIYA app", "--", agentPath, "app-job", "install",
			str(req.Device), str(req.Name), req.By); err != nil {
			_ = os.Remove(a.path(appJobFile))
			return nil, err
		}
		return a.appsList(), nil
	case "restore":
		if job := a.runningJob(); job != nil {
			return nil, refuse("App Center is busy with %s. Try again when it's done.", job.Name)
		}
		if err := a.restoreApp(str(req.Name), req.By); err != nil {
			return nil, err
		}
		return a.appsList(), nil
	case "remove":
		if job := a.runningJob(); job != nil {
			return nil, refuse("App Center is busy with %s. Try again when it's done.", job.Name)
		}
		if err := a.removeApp(str(req.Name), req.By, contains(req.Include, "data")); err != nil {
			return nil, err
		}
		return a.appsList(), nil
	}
	return nil, refuse("List, install, restore or remove an app?")
}

type AppStatus struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Version     string `json:"version"`
	Previous    string `json:"previous"`
	Installed   string `json:"installed"`
	By          string `json:"by"`
	Health      string `json:"health"` // "running", "starting", "stopped" or "failed"
	Data        bool   `json:"data"`
	// Blocked: the version running is on the revocation list; update it.
	Blocked bool `json:"blocked"`
	// PreviousBlocked: Restore would go back to a blocked release.
	PreviousBlocked bool `json:"previous_blocked"`
	// ByHand: installed without App Center (appsbyhand.go); no Restore or Remove.
	ByHand bool `json:"by_hand,omitempty"`
	// Dock: always on Box Desktop's launcher, first in the main menu's apps;
	// the app's record says so (Family Hub's does). The OS names no app.
	Dock bool `json:"dock,omitempty"`
	// NeededBy: the apps it came with, so it has no Remove while they're here.
	NeededBy []string `json:"needed_by,omitempty"`
	// Route: where the gateway serves it, /<id>/ or "/" for the front page.
	Route string `json:"route"`
}

// appRoute: where the gateway serves app id; "/" only when its record says so.
func appRoute(id, route string) string {
	if route == "/" {
		return route
	}
	return "/" + id + "/"
}

func (a *Agent) appsList() Response {
	apps := a.loadApps()
	revoked := a.revoked()
	list := []AppStatus{}
	for _, app := range apps {
		r := app.Releases[app.Active]
		list = append(list, AppStatus{ID: app.ID, Name: app.Name, Description: app.Description, Version: app.Active,
			Previous: app.Previous, Installed: r.Installed, By: r.By, Health: a.appHealth(app.ID, r), Data: app.Data,
			Blocked: revoked.blocked(app.ID, app.Active), PreviousBlocked: revoked.blocked(app.ID, app.Previous),
			Dock: app.Dock, NeededBy: neededBy(app.ID, apps), Route: appRoute(app.ID, r.Route)})
	}
	for id, app := range a.appsByHand() {
		if apps[id] == nil {
			list = append(list, a.byHandStatus(app))
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	resp := Response{"apps": list, "job": nil, "keys": a.appKeys()}
	if job := a.readJob(); job != nil {
		resp["job"] = job
	}
	return resp
}

// appHealth: an app of pages only is running while its pages are in place.
func (a *Agent) appHealth(id string, r Release) string {
	if r.pagesOnly() {
		if _, err := os.Stat(a.path(filepath.Join(appPagesRoot, id, "index.html"))); err == nil {
			return "running"
		}
		return "stopped"
	}
	return a.health(r)
}

// neededBy names the installed apps that came with id, in order.
func neededBy(id string, apps map[string]*InstalledApp) []string {
	var names []string
	for other, app := range apps {
		if other != id && slices.Contains(app.With, id) {
			names = append(names, app.Name)
		}
	}
	sort.Strings(names)
	return names
}

func (a *Agent) health(r Release) string {
	states := map[string]bool{}
	for _, unit := range instances(r.Start, r.Version) {
		out, _ := a.Run("systemctl", "is-active", unit)
		states[strings.TrimSpace(string(out))] = true
	}
	switch {
	case states["failed"]:
		return "failed"
	case states["activating"] || states["reloading"]:
		return "starting"
	case len(states) == 1 && states["active"]:
		return "running"
	}
	return "stopped"
}

// --- the job ----------------------------------------------------------------------

func (a *Agent) readJob() *AppJob {
	data, err := os.ReadFile(a.path(appJobFile))
	if err != nil {
		return nil
	}
	var job AppJob
	if json.Unmarshal(data, &job) != nil {
		return nil
	}
	return &job
}

func (a *Agent) writeJob(job AppJob) error {
	data, _ := json.Marshal(job)
	return writeFileAtomic(a.path(appJobFile), data, 0o644)
}

// runningJob: a job not done whose unit still runs (one that died is over).
func (a *Agent) runningJob() *AppJob {
	job := a.readJob()
	if job == nil || job.Done {
		return nil
	}
	out, _ := a.Run("systemctl", "is-active", appJobUnit+".service")
	if state := strings.TrimSpace(string(out)); state == "active" || state == "activating" {
		return job
	}
	if job.Step == "Starting" {
		return job // just asked; its unit may not be up yet
	}
	job.Done, job.Error = true, "It stopped before it finished."
	_ = a.writeJob(*job)
	return nil
}

// appJob is `zoomriya-agent app-job install DEVICE FILE BY`.
func appJob(args []string) int {
	a := NewAgent()
	audit := NewJournal()
	if len(args) != 4 || args[0] != "install" {
		return 2
	}
	name, err := a.installApp(args[1], args[2], args[3])
	result := "installed " + name
	if err != nil {
		result = err.Error()
	}
	audit.Record(AuditEntry{Op: "app-install", By: args[3], Detail: args[2], Result: result})
	if err != nil {
		return 1
	}
	return 0
}

// installApp installs a package from a stick, step by step, writing each step
// to the job file Box Desktop reads.
func (a *Agent) installApp(device, file, by string) (string, error) {
	job := AppJob{Action: "install", Name: file, By: by, Started: a.now().UTC().Format(time.RFC3339)}
	step := func(s string) {
		job.Step = s
		_ = a.writeJob(job)
	}
	finish := func(err error) error {
		job.Done, job.OK = true, err == nil
		if err != nil {
			job.Error = err.Error()
			var r errRequest
			if !errors.As(err, &r) {
				job.Error = "The app couldn't be installed: " + err.Error()
			}
			a.notify("apps", "error", fmt.Sprintf("%s wasn't installed. %s", job.Name, job.Error))
		} else {
			a.notify("apps", "info", fmt.Sprintf("%s %s is installed and running.", job.Name, job.Version))
		}
		_ = a.writeJob(job)
		return err
	}
	keys := a.trustedKeys()
	if len(keys) == 0 {
		return "", finish(refuse("Apps can't be installed until the box is updated."))
	}

	incoming := a.path(filepath.Join(appsDir, "incoming"))
	_ = os.RemoveAll(incoming)
	if err := os.MkdirAll(incoming, 0o700); err != nil {
		return "", finish(err)
	}
	defer os.RemoveAll(incoming)

	// Copied off the stick first, so what's checked is what's installed.
	step("Copying from the USB stick")
	copied := filepath.Join(incoming, "package.zapp")
	err := a.withStick(device, false, func(dir string) error {
		src := filepath.Join(dir, usbAppsFolder, file)
		info, err := os.Lstat(src)
		if err != nil || !info.Mode().IsRegular() {
			return refuse("%s isn't on the USB stick any more.", file)
		}
		return copyDurably(src, copied)
	})
	if err != nil {
		return "", finish(err)
	}

	step("Checking it's a ZOOMRIYA app")
	f, err := os.Open(copied)
	if err != nil {
		return "", finish(err)
	}
	m, err := zapp.Extract(f, keys, filepath.Join(incoming, "files"))
	f.Close()
	_ = os.Remove(copied)
	if err != nil {
		if errors.Is(err, zapp.ErrNotZoomriya) {
			return "", finish(refuse("%s isn't a ZOOMRIYA app, so it can't be installed.", file))
		}
		return "", finish(refuse("%s can't be installed: %s.", file, err.Error()))
	}
	job.ID, job.Name, job.Version = m.ID, m.Name, m.Version
	if err := a.canInstall(m); err != nil {
		return "", finish(err)
	}
	// The apps it comes with first (Family Hub): each checked on its own,
	// installed if missing, updated if older, else left as it is.
	var added []string
	for _, w := range m.With {
		isNew, err := a.installWith(m, w, keys, filepath.Join(incoming, "files"), by, step)
		if err != nil {
			return "", finish(err)
		}
		if isNew {
			added = append(added, w.ID)
		}
	}
	if err := a.addRelease(m, filepath.Join(incoming, "files"), by, step); err != nil {
		// What came new with it goes again: nothing installed came with it.
		for _, id := range added {
			if apps := a.loadApps(); apps[id] != nil && len(neededBy(id, apps)) == 0 {
				_ = a.removeApp(id, by, false)
			}
		}
		return "", finish(err)
	}
	return m.Name + " " + m.Version, finish(nil)
}

// addRelease adds a checked package's release (its files under files) and
// switches to it, going back to the release before if it doesn't run.
func (a *Agent) addRelease(m zapp.Manifest, files, by string, step func(string)) error {
	step("Adding it to the box")
	machine := m.Machine()
	release := Release{Version: m.Version, Installed: a.now().UTC().Format(time.RFC3339), By: by,
		Start: m.Start, Migrate: m.Migrate, BackupList: m.BackupList, Pages: m.Pages != "", Route: m.Route}
	if release.Route == "" {
		release.Route = "/" + m.ID + "/"
	}
	if release.Pages {
		if err := copyDurably(filepath.Join(files, m.Pages), a.path(filepath.Join(appsDir, m.ID, m.Version, "pages.tar"))); err != nil {
			return err
		}
	}
	if m.Image != "" {
		if _, err := a.Run("machinectl", "import-tar", "--read-only",
			filepath.Join(files, filepath.FromSlash(m.Image)), machine); err != nil {
			return err
		}
	}
	keep := a.path(filepath.Join(appsDir, m.ID, m.Version, "units"))
	_ = os.RemoveAll(keep)
	for _, u := range m.Units {
		base := filepath.Base(u)
		if err := copyDurably(filepath.Join(files, filepath.FromSlash(u)), filepath.Join(keep, base)); err != nil {
			return err
		}
		release.Units = append(release.Units, base)
	}

	apps := a.loadApps()
	app := apps[m.ID]
	if app == nil {
		app = &InstalledApp{ID: m.ID, Releases: map[string]Release{}}
	}
	app.Name, app.Description, app.Data, app.Databases, app.Dock = m.Name, m.Description, m.Data, m.Databases, m.Dock
	app.With = nil
	for _, w := range m.With {
		app.With = append(app.With, w.ID)
	}
	if m.Data {
		_ = os.MkdirAll(a.path(filepath.Join(appDataRoot, m.ID)), 0o750)
	}

	step("Starting it")
	before := app.Active
	if err := a.switchRelease(app, before, release); err != nil {
		if m.Image != "" {
			_, _ = a.Run("machinectl", "remove", machine)
		}
		_ = os.RemoveAll(a.path(filepath.Join(appsDir, m.ID, m.Version)))
		if before == "" {
			_ = os.RemoveAll(a.path(filepath.Join(appsDir, m.ID)))
		}
		return err
	}
	app.Releases[m.Version] = release
	app.Previous, app.Active = before, m.Version
	_ = a.noteHighest(m.ID, m.Version)
	a.pruneReleases(app)
	apps[m.ID] = app
	if err := a.saveApps(apps); err != nil {
		return err
	}
	return a.writeRoute(m.ID, release)
}

// writeRoute tells the gateway where release r of app id is served: its
// pages, its API (/<route>api/* to /run/zoomriya/<id>.sock), or both.
func (a *Agent) writeRoute(id string, r Release) error {
	if r.Route == "" {
		r.Route = "/" + id + "/" // a release from before routes
	}
	data, err := json.Marshal(map[string]any{"id": id, "route": r.Route, "pages": r.Pages, "api": len(r.Start) > 0})
	if err != nil {
		return err
	}
	dir := a.path(appRoutesDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(dir, id+".json"), append(data, '\n'), 0o644)
}

// installWith installs the app m comes with, from its package inside m's:
// checked on its own, and only if the box hasn't it, or has an older one.
// isNew: the box hadn't it before.
func (a *Agent) installWith(m zapp.Manifest, w zapp.With, keys []ed25519.PublicKey, files, by string, step func(string)) (isNew bool, err error) {
	step("Checking it's a ZOOMRIYA app")
	f, err := os.Open(filepath.Join(files, filepath.FromSlash(w.File)))
	if err != nil {
		return false, err
	}
	dir := filepath.Join(files, "..", "with-"+w.ID)
	inner, err := zapp.Extract(f, keys, dir)
	f.Close()
	defer os.RemoveAll(dir)
	if err != nil || inner.ID != w.ID || len(inner.With) > 0 {
		return false, refuse("%s can't be installed: the app it comes with isn't right.", m.Name)
	}
	if _, byHand := a.appsByHand()[inner.ID]; byHand {
		return false, nil // put on by hand: left to the way it was installed
	}
	have := a.loadApps()[inner.ID]
	if have != nil && compareVersions(inner.Version, have.Active) <= 0 {
		return false, nil
	}
	if err := a.canInstall(inner); err != nil {
		return false, err
	}
	return have == nil, a.addRelease(inner, dir, by, step)
}

// canInstall: new to the box, or a release it hasn't got, on a ZOOMRIYA OS
// new enough, with the room for it.
func (a *Agent) canInstall(m zapp.Manifest) error {
	if have, _ := strconv.Atoi(a.osRelease()["VERSION_ID"]); have > 0 && m.MinOS > have {
		return refuse("%s %s needs ZOOMRIYA OS %d or newer. Update the box first.", m.Name, m.Version, m.MinOS)
	}
	if app := a.loadApps()[m.ID]; app != nil {
		if _, have := app.Releases[m.Version]; have {
			return refuse("%s %s is already on the box.", m.Name, m.Version)
		}
	}
	if _, _, why := a.stickRefusal(m); why != "" {
		return refuse("%s %s can't be installed. %s", m.Name, m.Version, why)
	}
	if m.Route == "/" {
		for id, app := range a.loadApps() {
			if r := app.Releases[app.Active]; id != m.ID && r.Route == "/" {
				return refuse("%s can't be installed: %s is the box's front page.", m.Name, app.Name)
			}
		}
	}
	need := uint64(m.Files[m.Image].Bytes+m.Files[m.Pages].Bytes) + appSpare
	var fs syscall.Statfs_t
	if err := os.MkdirAll(a.path(machinesDir), 0o700); err == nil && syscall.Statfs(a.path(machinesDir), &fs) == nil {
		if free := fs.Bavail * uint64(fs.Bsize); free < need {
			return refuse("There isn't room for %s: it needs %d MB, and %d MB is free.", m.Name, need>>20, free>>20)
		}
	}
	return nil
}

// switchRelease stops from (if any) and starts to, migrating first; if to
// doesn't run, it's stopped and from started again.
func (a *Agent) switchRelease(app *InstalledApp, from string, to Release) error {
	old, hadOld := app.Releases[from]
	if hadOld {
		a.stopRelease(old)
	}
	if err := a.startRelease(app.ID, to); err != nil {
		a.stopRelease(to)
		if hadOld {
			if a.startRelease(app.ID, old) != nil {
				return fmt.Errorf("%s: and %s didn't start again either", err.Error(), old.Version)
			}
			return refuse("%s %s didn't start, so the box went back to %s. %s", app.Name, to.Version, old.Version, err.Error())
		}
		return err
	}
	return nil
}

// startRelease puts the release's units in place, migrates and starts it,
// and checks it's still running a few seconds later.
func (a *Agent) startRelease(id string, r Release) error {
	if r.Pages {
		if err := a.publishPages(id, r.Version); err != nil || r.pagesOnly() {
			return err
		}
	}
	keep := a.path(filepath.Join(appsDir, id, r.Version, "units"))
	for _, u := range r.Units {
		if err := copyDurably(filepath.Join(keep, u), a.path(filepath.Join(unitDir, u))); err != nil {
			return err
		}
	}
	if _, err := a.Run("systemctl", "daemon-reload"); err != nil {
		return err
	}
	if r.Migrate != "" {
		if _, err := a.Run("systemctl", "start", instances([]string{r.Migrate}, r.Version)[0]); err != nil {
			return refuse("Its database update didn't work.")
		}
	}
	units := instances(r.Start, r.Version)
	if _, err := a.Run("systemctl", append([]string{"start"}, units...)...); err != nil {
		return refuse("It didn't start.")
	}
	a.sleep(appSettle)
	for _, u := range units {
		if out, _ := a.Run("systemctl", "is-active", u); strings.TrimSpace(string(out)) != "active" {
			return refuse("It stopped soon after starting.")
		}
	}
	_, _ = a.Run("systemctl", append([]string{"enable"}, units...)...)
	return nil
}

func (a *Agent) stopRelease(r Release) {
	if r.pagesOnly() {
		return // the next release's pages replace them in one step
	}
	units := instances(r.Start, r.Version)
	_, _ = a.Run("systemctl", append([]string{"disable", "--now"}, units...)...)
}

// pruneReleases keeps the active release and the one before.
func (a *Agent) pruneReleases(app *InstalledApp) {
	for v := range app.Releases {
		if v != app.Active && v != app.Previous {
			if !app.Releases[v].pagesOnly() {
				_, _ = a.Run("machinectl", "remove", zapp.Machine(app.ID, v))
			}
			_ = os.RemoveAll(a.path(filepath.Join(appsDir, app.ID, v)))
			delete(app.Releases, v)
		}
	}
}

// restoreApp goes back to the release before (design §6.2's Restore previous
// version), and keeps the newer one to go forward to.
func (a *Agent) restoreApp(id, by string) error {
	apps := a.loadApps()
	app := apps[id]
	if app == nil {
		if err := a.refuseByHand(id); err != nil {
			return err
		}
		return refuse("There's no such app.")
	}
	prev, ok := app.Releases[app.Previous]
	if !ok {
		return refuse("%s has no earlier version on the box.", app.Name)
	}
	if a.revoked().blocked(id, prev.Version) {
		return refuse("%s %s has a known problem, so the box won't go back to it.", app.Name, prev.Version)
	}
	if err := a.switchRelease(app, app.Active, prev); err != nil {
		return err
	}
	app.Active, app.Previous = app.Previous, app.Active
	if err := a.saveApps(apps); err != nil {
		return err
	}
	if err := a.writeRoute(id, prev); err != nil {
		return err
	}
	a.notify("apps", "info", fmt.Sprintf("%s went back to %s, as %s asked.", app.Name, app.Active, by))
	return nil
}

// removeApp stops the app and removes its releases and units; with data, its
// folder under /data/apps and its databases too.
func (a *Agent) removeApp(id, by string, data bool) error {
	apps := a.loadApps()
	app := apps[id]
	if app == nil {
		if hand, ok := a.appsByHand()[id]; ok {
			return a.removeByHand(hand, by, data)
		}
		return refuse("There's no such app.")
	}
	if needers := neededBy(id, apps); len(needers) > 0 {
		return refuse("%s comes with %s, so it stays while they are installed.", app.Name, strings.Join(needers, ", "))
	}
	units := map[string]bool{}
	for _, r := range app.Releases {
		a.stopRelease(r)
		for _, u := range r.Units {
			units[u] = true
		}
	}
	for u := range units {
		if err := os.Remove(a.path(filepath.Join(unitDir, u))); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	_, _ = a.Run("systemctl", "daemon-reload")
	for v := range app.Releases {
		_, _ = a.Run("machinectl", "remove", zapp.Machine(id, v))
	}
	if err := os.RemoveAll(a.path(filepath.Join(appsDir, id))); err != nil {
		return err
	}
	// Its route first, so the gateway never serves pages that are gone.
	if err := os.Remove(a.path(filepath.Join(appRoutesDir, id+".json"))); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, r := range app.Releases {
		if r.Pages {
			if err := os.RemoveAll(a.path(filepath.Join(appPagesRoot, id))); err != nil {
				return err
			}
			break
		}
	}
	if data {
		if app.Data {
			if err := os.RemoveAll(a.path(filepath.Join(appDataRoot, id))); err != nil {
				return err
			}
		}
		for _, db := range app.Databases {
			if _, err := a.Run("runuser", "-u", "postgres", "--", "dropdb", "--if-exists", db); err != nil {
				return err
			}
		}
	}
	delete(apps, id)
	if err := a.saveApps(apps); err != nil {
		return err
	}
	kept := " Its data is kept."
	if data {
		kept = " Its data was deleted."
	}
	a.notify("apps", "info", fmt.Sprintf("%s was removed by %s.%s", app.Name, by, kept))
	// An app it came with goes with the last app that came with it.
	for _, w := range app.With {
		if left := a.loadApps(); left[w] != nil && len(neededBy(w, left)) == 0 {
			if err := a.removeApp(w, by, data); err != nil {
				return err
			}
		}
	}
	return nil
}

// --- what's on the sticks -----------------------------------------------------------

type FoundApp struct {
	Device    string `json:"device"`
	Stick     string `json:"stick"`
	File      string `json:"file"`
	Size      int64  `json:"size_bytes"`
	ID        string `json:"id,omitempty"`
	Name      string `json:"name,omitempty"`
	Version   string `json:"version,omitempty"`
	About     string `json:"description,omitempty"`
	OK        bool   `json:"ok"`
	Problem   string `json:"problem,omitempty"`
	Installed string `json:"installed,omitempty"`
	// "new", "update" or "same", against what's installed; "older" than the
	// newest the box has had, or "blocked" by the revocation list.
	Kind   string `json:"kind,omitempty"`
	Newest string `json:"newest,omitempty"`
}

// usbApps reads the packages in zoomriya/apps/ on each stick: only their
// manifest and signature, so it's quick. Installing checks everything again.
func (a *Agent) usbApps() ([]FoundApp, error) {
	sticks, err := a.usbSticks()
	if err != nil {
		return nil, err
	}
	keys := a.trustedKeys()
	apps := a.loadApps()
	found := []FoundApp{}
	for _, stick := range sticks {
		_ = a.withStick(stick.Device, false, func(dir string) error {
			folder := filepath.Join(dir, usbAppsFolder)
			entries, _ := os.ReadDir(folder)
			for _, e := range entries {
				info, err := os.Lstat(filepath.Join(folder, e.Name()))
				if err != nil || !info.Mode().IsRegular() || !packageFile.MatchString(e.Name()) {
					continue
				}
				item := FoundApp{Device: stick.Device, Stick: stick.Label, File: e.Name(), Size: info.Size()}
				f, err := os.Open(filepath.Join(folder, e.Name()))
				if err != nil {
					continue
				}
				m, _, err := zapp.ReadHead(f, keys)
				f.Close()
				switch {
				case errors.Is(err, zapp.ErrNotZoomriya) || len(keys) == 0:
					item.Problem = "Not a ZOOMRIYA app."
				case err != nil:
					item.Problem = "Can't be read."
				default:
					item.OK, item.ID, item.Name, item.Version, item.About = true, m.ID, m.Name, m.Version, m.Description
					item.Kind = "new"
					if kind, newest, why := a.stickRefusal(m); why != "" {
						item.OK, item.Problem, item.Kind, item.Newest = false, why, kind, newest
					}
					if app := apps[m.ID]; app != nil && item.OK {
						item.Installed = app.Active
						switch c := compareVersions(m.Version, app.Active); {
						case c > 0:
							item.Kind = "update"
						case c < 0:
							item.Kind = "older"
						default:
							item.Kind = "same"
						}
					}
				}
				found = append(found, item)
			}
			return nil
		})
	}
	return found, nil
}
