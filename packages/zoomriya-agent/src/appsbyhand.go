package main

// Apps installed by hand (design §6.9): put on a box without App Center, such
// as over SSH with an app's own install script, which then leaves a record in
// /etc/zoomriya/apps.d/<id>.json. App Center lists them with their running
// state, marked "by hand", and can remove them; it can't restore them, as it
// keeps no earlier release. The OS knows no app: it reads whatever records
// are there.
//
//	{"id": "chat", "name": "Family Chat", "description": "…",
//	 "version": "1.0.0", "installed": "2026-12-15T18:00:00Z",
//	 "units": ["zoomriya-chat.service", "zoomriya-chat.socket"],
//	 "uses": [], "dock": false, "route": "/chat/",
//	 "files": ["/opt/zoomriya/chat", "/opt/zoomriya/chat-web"],
//	 "data": ["/data/zoomriya/chat", "/etc/zoomriya/chat.env"],
//	 "databases": ["zoomriya_chat"],
//	 "not_backed_up": ["/data/zoomriya/chat/private"],
//	 "backup_list": "zoomriya-chat-backup-list.service"}
//
// units: its own, shown and, on removal, stopped and disabled, their unit
// files (and drop-in folders) removed. uses: shown, but left running (Family
// General Settings' gateway). files: removed with it. data and databases: removed only
// when the admin asks for its data to go too. The backup (backuprun.go) takes
// its databases and every folder in data under /data, but not_backed_up;
// backup_list lists the files it copies as they are. "dock": true puts the app on
// Box Desktop's launcher, first in its menu. "route": /<id>/ (also when left
// out), or "/" for the box's front page. A path that isn't one an app may
// own is dropped from the record, not removed. An app App Center installed
// with the same id is listed as App Center's, not twice.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const appsByHandDir = "etc/zoomriya/apps.d"

var (
	appID    = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)
	unitName = regexp.MustCompile(`^[A-Za-z0-9@_.:-]{1,120}\.(service|socket|timer)$`)
	// What an app may have put on, and so what its removal may remove.
	appFilePath = regexp.MustCompile(`^(/opt/[A-Za-z0-9._-]+(/[A-Za-z0-9._-]+)*` +
		`|/var/lib/machines/zoomriya-[a-z0-9-]+` +
		`|/etc/zoomriya/backup\.d/[a-z0-9-]+\.conf` +
		`|/etc/zoomriya/outbound\.d/[a-z0-9-]+\.json` +
		`|/etc/systemd/system/[A-Za-z0-9@_.:-]+\.(service|socket|timer)(\.d)?)$`)
	appDataPath = regexp.MustCompile(`^(/data/[A-Za-z0-9._-]+(/[A-Za-z0-9._-]+)*` +
		`|/opt/zoomriya/[A-Za-z0-9._-]+` +
		`|/etc/zoomriya/[a-z0-9-]+\.(env|key))$`)
	byHandDatabase = regexp.MustCompile(`^[a-z][a-z0-9_]{1,40}$`)
)

// Folders shared by every app, never removed with one.
var sharedPaths = []string{"/opt/zoomriya", "/opt/zoomriya/gateway", "/data/apps", "/data/zoomriya",
	"/data/models", "/data/backup", "/data/maps"}

type appByHand struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Version     string   `json:"version"`
	Installed   string   `json:"installed"`
	Units       []string `json:"units"`
	Uses        []string `json:"uses"`
	Dock        bool     `json:"dock"`
	Route       string   `json:"route"`
	Files       []string `json:"files"`
	Data        []string `json:"data"`
	Databases   []string `json:"databases"`
	NotBackedUp []string `json:"not_backed_up"`
	BackupList  string   `json:"backup_list"`
}

// backupFolders: what the backup takes of its data. Its settings (.env) stay:
// they hold this box's own database password. Its box key goes by its name
// (boxKeyNames).
func (app appByHand) backupFolders() []string {
	return keep(app.Data, func(p string) bool {
		return strings.HasPrefix(p, "/data/") && !slices.Contains(app.NotBackedUp, p)
	})
}

// ownable: p is a path of a kind an app may own, as written (no . or ..
// parts, no slash at the end), and not a folder every app shares.
func ownable(p string, kind *regexp.Regexp) bool {
	return kind.MatchString(p) && path.Clean(p) == p && !strings.Contains(p, "/..") &&
		!strings.Contains(p, "/./") && !slices.Contains(sharedPaths, p)
}

func keep[T any](list []T, ok func(T) bool) []T {
	out := []T{}
	for _, v := range list {
		if ok(v) {
			out = append(out, v)
		}
	}
	return out
}

// appsByHand reads the records, skipping any that are unreadable or don't
// name a plain id, and dropping any unit, path or database that isn't plain.
func (a *Agent) appsByHand() map[string]appByHand {
	found := map[string]appByHand{}
	files, _ := filepath.Glob(filepath.Join(a.path(appsByHandDir), "*.json"))
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil || len(data) > 16<<10 {
			continue
		}
		var app appByHand
		if json.Unmarshal(data, &app) != nil || !appID.MatchString(app.ID) ||
			strings.TrimSuffix(filepath.Base(file), ".json") != app.ID {
			continue
		}
		app.Units = keep(app.Units, unitName.MatchString)
		app.Uses = keep(app.Uses, unitName.MatchString)
		app.Files = keep(app.Files, func(p string) bool { return ownable(p, appFilePath) })
		app.Data = keep(app.Data, func(p string) bool { return ownable(p, appDataPath) })
		app.Databases = keep(app.Databases, byHandDatabase.MatchString)
		app.NotBackedUp = keep(app.NotBackedUp, func(p string) bool { return ownable(p, appDataPath) })
		if !unitName.MatchString(app.BackupList) {
			app.BackupList = ""
		}
		app.Name = strings.TrimSpace(app.Name)
		if app.Name == "" {
			app.Name = app.ID
		}
		found[app.ID] = app
	}
	return found
}

// byHandStatus is a hand-installed app as App Center lists it.
func (a *Agent) byHandStatus(app appByHand) AppStatus {
	return AppStatus{ID: app.ID, Name: app.Name, Description: app.Description, Version: app.Version,
		Installed: app.Installed, By: "hand", ByHand: true, Dock: app.Dock, Route: appRoute(app.ID, app.Route),
		Data: len(app.Data)+len(app.Databases) > 0, Health: a.health(Release{Start: append(app.Units, app.Uses...)})}
}

// refuseByHand: Restore can't go back to what App Center didn't keep.
func (a *Agent) refuseByHand(id string) error {
	if app, ok := a.appsByHand()[id]; ok {
		return refuse("%s was installed by hand, so App Center has no earlier version of it.", app.Name)
	}
	return nil
}

// unitFile is the file a unit comes from: a template's for an instance.
func unitFile(unit string) string {
	if at := strings.Index(unit, "@"); at >= 0 {
		if dot := strings.LastIndex(unit, "."); dot > at {
			return unit[:at+1] + unit[dot:]
		}
	}
	return unit
}

// removeByHand removes an app installed by hand: its own units stopped,
// disabled and their files gone, then its files; with data, its data and
// databases too. Then App Center forgets it.
func (a *Agent) removeByHand(app appByHand, by string, data bool) error {
	if len(app.Units) > 0 {
		_, _ = a.Run("systemctl", append([]string{"disable", "--now"}, app.Units...)...)
	}
	for _, u := range app.Units {
		for _, f := range []string{unitFile(u), unitFile(u) + ".d"} {
			if err := os.RemoveAll(a.path(filepath.Join(unitDir, f))); err != nil {
				return err
			}
		}
	}
	for _, f := range app.Files {
		if err := os.RemoveAll(a.path(strings.TrimPrefix(f, "/"))); err != nil {
			return err
		}
	}
	_, _ = a.Run("systemctl", "daemon-reload")
	if data {
		for _, f := range app.Data {
			if err := os.RemoveAll(a.path(strings.TrimPrefix(f, "/"))); err != nil {
				return err
			}
		}
		for _, db := range app.Databases {
			if _, err := a.Run("runuser", "-u", "postgres", "--", "dropdb", "--if-exists", db); err != nil {
				return refuse("Its database %s couldn't be deleted.", db)
			}
		}
	}
	if err := os.Remove(a.path(filepath.Join(appsByHandDir, app.ID+".json"))); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	kept := " Its data is kept."
	if data {
		kept = " Its data was deleted."
	} else if len(app.Data)+len(app.Databases) == 0 {
		kept = ""
	}
	a.notify("apps", "info", fmt.Sprintf("%s was removed by %s.%s", app.Name, by, kept))
	return nil
}
