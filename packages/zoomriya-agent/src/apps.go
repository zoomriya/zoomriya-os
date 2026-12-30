// App Center (design §6.9, box-desktop.md §4): ZOOMRIYA's apps, installed by
// an admin from the store or a file. Only packages signed by ZOOMRIYA's app
// key (zoomriya-base's app-keys) install; anything else is refused before
// anything changes. Installing runs as its own unit (`zoomriya-agent app-job`),
// as it can take minutes: copy the package, check every file, import the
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
	appKeys    = "usr/share/zoomriya-base/app-keys"
	appsState  = "var/lib/zoomriya-agent/apps.json"
	appsDir    = "var/lib/zoomriya-agent/apps" // <id>/<version>/units/, and incoming/
	appJobFile = "run/zoomriya/app-job.json"
	appJobUnit = "zoomriya-app-job"
	// App Center's Add from file: packages a browser sent, which Box Desktop
	// keeps here under a random name until they are installed (then deleted).
	appUploads  = "data/zoomriya-uploads"
	machinesDir = "var/lib/machines"
	unitDir     = "etc/systemd/system"
	appDataRoot = "data/apps"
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
	// Dock: on Box Desktop's launcher by default (its manifest says so).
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

// loadApps: the apps on the box, none when there is no list yet. A list that
// can't be read is an error, never "no apps": saving would write over it.
func (a *Agent) loadApps() (map[string]*InstalledApp, error) {
	apps := map[string]*InstalledApp{}
	data, err := os.ReadFile(a.path(appsState))
	if errors.Is(err, os.ErrNotExist) {
		return apps, nil
	}
	if err != nil {
		return nil, fmt.Errorf("the list of apps couldn't be read: %w", err)
	}
	if err := json.Unmarshal(data, &apps); err != nil || apps == nil {
		return nil, refuse("The box's list of apps is damaged. Go back to an earlier restore point to repair it; the apps' data is kept.")
	}
	for id, app := range apps {
		if app == nil {
			delete(apps, id)
		}
	}
	return apps, nil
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
		return a.appsList()
	case "install":
		// A package uploaded with Add from file (Box Desktop's apps_upload.go):
		// only a name in that one folder, never a path.
		upload, name := str(req.Upload), str(req.Name)
		if name == "" {
			name = upload
		}
		if !packageFile.MatchString(upload) || !packageFile.MatchString(name) {
			return nil, refuse("Which app package?")
		}
		if info, err := os.Lstat(a.path(filepath.Join(appUploads, upload))); err != nil || !info.Mode().IsRegular() {
			return nil, refuse("%s isn't on the box. Add it again.", name)
		}
		if job := a.runningJob(); job != nil {
			return nil, refuse("App Center is busy with %s. Try again when it's done.", job.Name)
		}
		job := AppJob{Action: "install", Name: name, Step: "Starting", By: req.By,
			Started: a.now().UTC().Format(time.RFC3339)}
		if err := a.writeJob(job); err != nil {
			return nil, err
		}
		if _, err := a.Run("systemd-run", "--quiet", "--collect", "--unit="+appJobUnit, "--property=Type=oneshot",
			"--description=Install a ZOOMRIYA app", "--", agentPath, "app-job", "install",
			upload, name, req.By); err != nil {
			_ = os.Remove(a.path(appJobFile))
			return nil, err
		}
		return a.appsList()
	case "restore":
		if job := a.runningJob(); job != nil {
			return nil, refuse("App Center is busy with %s. Try again when it's done.", job.Name)
		}
		if err := a.restoreApp(str(req.Name), req.By); err != nil {
			return nil, err
		}
		return a.appsList()
	case "remove":
		if job := a.runningJob(); job != nil {
			return nil, refuse("App Center is busy with %s. Try again when it's done.", job.Name)
		}
		if err := a.removeApp(str(req.Name), req.By, contains(req.Include, "data")); err != nil {
			return nil, err
		}
		return a.appsList()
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
	// ByHand: installed without App Center (appsbyhand.go); no Restore or Remove.
	ByHand bool `json:"by_hand,omitempty"`
	// Dock: on Box Desktop's launcher by default, first in the main menu's apps;
	// the app's record says so (General Settings' does). The OS names no app.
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

func (a *Agent) appsList() (Response, error) {
	apps, err := a.loadApps()
	if err != nil {
		return nil, err
	}
	list := []AppStatus{}
	for _, app := range apps {
		r := app.Releases[app.Active]
		list = append(list, AppStatus{ID: app.ID, Name: app.Name, Description: app.Description, Version: app.Active,
			Previous: app.Previous, Installed: r.Installed, By: r.By, Health: a.appHealth(app.ID, r), Data: app.Data,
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
	return resp, nil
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
	name, err := a.installUpload(args[1], args[2], args[3])
	a.recordOSFiles()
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

// installUpload installs a package uploaded with Add from file (upload, in
// appUploads; name as the admin chose it), step by step, writing each step
// to the job file Box Desktop reads. The upload goes afterwards, whatever
// happened: Add from file again to try again.
func (a *Agent) installUpload(upload, name, by string) (string, error) {
	path := a.path(filepath.Join(appUploads, upload))
	defer os.Remove(path)
	if name == "" {
		name = upload
	}
	return a.installPackage(name, by, "Copying it", func(copied string) error {
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() {
			return refuse("%s isn't on the box any more. Add it again.", name)
		}
		return copyDurably(path, copied)
	})
}

// installLocal installs a package already on the box (the factory's,
// factory.go): the same checks and steps as from a USB stick.
func (a *Agent) installLocal(path, by string) (string, error) {
	file := filepath.Base(path)
	return a.installPackage(file, by, "Copying it", func(copied string) error {
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() {
			return refuse("%s isn't there any more.", file)
		}
		return copyDurably(path, copied)
	})
}

// installPackage checks and installs the package fetch copies in (named file).
func (a *Agent) installPackage(file, by, copying string, fetch func(copied string) error) (string, error) {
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

	// Copied in first, so what's checked is what's installed.
	step(copying)
	copied := filepath.Join(incoming, "package.zapp")
	err := fetch(copied)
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
	// The apps it comes with first (General Settings): each checked on its own,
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
			if apps, err := a.loadApps(); err == nil && apps[id] != nil && len(neededBy(id, apps)) == 0 {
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

	apps, err := a.loadApps()
	if err != nil {
		return err
	}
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
	apps, err := a.loadApps()
	if err != nil {
		return false, err
	}
	have := apps[inner.ID]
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
	// Its first number (1 of 1.4.0). Before 1.0.0 every app may be tried.
	major, _, _ := strings.Cut(a.osRelease()["VERSION_ID"], ".")
	if have, _ := strconv.Atoi(major); have > 0 && m.MinOS > have {
		return refuse("%s %s needs ZOOMRIYA OS %d or newer. Update the box first.", m.Name, m.Version, m.MinOS)
	}
	apps, err := a.loadApps()
	if err != nil {
		return err
	}
	if app := apps[m.ID]; app != nil {
		if _, have := app.Releases[m.Version]; have {
			return refuse("%s %s is already on the box.", m.Name, m.Version)
		}
	}
	if m.Route == "/" {
		for id, app := range apps {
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
//
// A release that updates the databases has them dumped first, while nothing
// writes to them: the release before can't use a database the new one changed,
// so going back puts both back.
func (a *Agent) switchRelease(app *InstalledApp, from string, to Release) error {
	old, hadOld := app.Releases[from]
	// Its account is blocked, or allowed, before it runs.
	if err := a.internetApply(); err != nil {
		return refuse("The firewall didn't take the app's rules, so nothing was changed.")
	}
	var dumps map[string]string
	if hadOld {
		a.stopRelease(old)
		if to.Migrate != "" {
			var err error
			if dumps, err = a.dumpBeforeUpdate(app.Databases); err != nil {
				_ = os.RemoveAll(a.path(updateDumps))
				if a.startRelease(app.ID, old) != nil {
					return fmt.Errorf("its databases couldn't be saved first (%w), and %s didn't start again", err, old.Version)
				}
				return refuse("%s wasn't updated: its databases couldn't be saved first. Is the box full?", app.Name)
			}
		}
	}
	if err := a.startRelease(app.ID, to); err != nil {
		a.stopRelease(to)
		if hadOld {
			for db, file := range dumps {
				if back := a.restoreDatabase(db, file); back != nil {
					// The dumps stay, for support: they are all there is of it.
					return fmt.Errorf("%w And its database %s from before the update couldn't be put back; it is kept in /%s", err, db, updateDumps)
				}
			}
			_ = os.RemoveAll(a.path(updateDumps))
			if a.startRelease(app.ID, old) != nil {
				return fmt.Errorf("%s: and %s didn't start again either", err.Error(), old.Version)
			}
			return refuse("%s %s didn't start, so the box went back to %s. %s", app.Name, to.Version, old.Version, err.Error())
		}
		return err
	}
	_ = os.RemoveAll(a.path(updateDumps))
	return nil
}

// updateDumps: an app's databases as they were before its update, while it
// runs. Only root and postgres reach them.
const updateDumps = "var/lib/zoomriya-agent/update-dumps"

// dumpBeforeUpdate dumps the databases there are, whole (private chats too:
// it never leaves the box and goes when the update worked).
func (a *Agent) dumpBeforeUpdate(databases []string) (map[string]string, error) {
	_ = os.RemoveAll(a.path(updateDumps))
	dumps := map[string]string{}
	for _, db := range databases {
		out, err := a.Run("runuser", "-u", "postgres", "--", "psql", "-qtAc", "SELECT datname FROM pg_database WHERE datname = '"+db+"'")
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(string(out)) == "" {
			continue // new in this release
		}
		folder := filepath.Join(a.path(updateDumps), db)
		if _, err := a.Run("install", "-d", "-o", "postgres", "-m", "0700", folder); err != nil {
			return nil, err
		}
		file := filepath.Join(folder, db+".dump")
		if err := a.asPostgres("pg_dump", "-Fc", "-f", file, db); err != nil {
			return nil, err
		}
		dumps[db] = file
	}
	return dumps, nil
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
	apps, err := a.loadApps()
	if err != nil {
		return err
	}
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
	apps, err := a.loadApps()
	if err != nil {
		return err
	}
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
	if err := a.internetApply(); err != nil {
		return fmt.Errorf("%s was removed, but the firewall didn't take the change: %w", app.Name, err)
	}
	kept := " Its data is kept."
	if data {
		kept = " Its data was deleted."
	}
	a.notify("apps", "info", fmt.Sprintf("%s was removed by %s.%s", app.Name, by, kept))
	// An app it came with goes with the last app that came with it.
	for _, w := range app.With {
		left, err := a.loadApps()
		if err != nil {
			return err
		}
		if left[w] != nil && len(neededBy(w, left)) == 0 {
			if err := a.removeApp(w, by, data); err != nil {
				return err
			}
		}
	}
	return nil
}

// --- what's on the sticks -----------------------------------------------------------
