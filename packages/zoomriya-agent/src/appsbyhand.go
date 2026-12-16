package main

// Apps installed by hand (design §6.9): put on a box without App Center, such
// as over SSH with an app's own install script, which then leaves a record in
// /etc/zoomriya/apps.d/<id>.json. App Center lists them with their running
// state, marked "by hand"; it can't restore or remove what it didn't install.
// The OS knows no app: it reads whatever records are there.
//
//	{"id": "vault", "name": "Family Vault", "description": "…",
//	 "version": "1.0.0", "installed": "2026-12-15T18:00:00Z",
//	 "units": ["zoomriya-vault.service"], "dock": false, "route": "/vault/"}
//
// "dock": true keeps the app on Box Desktop's launcher, first in its menu.
// "route" is where the gateway serves it: /<id>/ (also when left out), or "/"
// for the box's front page. An app App Center
// installed with the same id is listed as App Center's, not twice.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const appsByHandDir = "etc/zoomriya/apps.d"

var (
	appID    = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)
	unitName = regexp.MustCompile(`^[A-Za-z0-9@_.:-]{1,120}\.(service|socket|timer)$`)
)

type appByHand struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Version     string   `json:"version"`
	Installed   string   `json:"installed"`
	Units       []string `json:"units"`
	Dock        bool     `json:"dock"`
	Route       string   `json:"route"`
}

// appsByHand reads the records, skipping any that are unreadable or name
// anything but a plain id and unit names.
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
		units := []string{}
		for _, u := range app.Units {
			if unitName.MatchString(u) {
				units = append(units, u)
			}
		}
		app.Units = units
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
		Installed: app.Installed, By: "hand", ByHand: true, Dock: app.Dock, Route: appRoute(app.ID, app.Route), Health: a.health(Release{Start: app.Units})}
}

// refuseByHand: Restore and Remove can't undo what App Center didn't do.
func (a *Agent) refuseByHand(id string) error {
	if app, ok := a.appsByHand()[id]; ok {
		return refuse("%s was installed by hand, so App Center can't change it. Use the way it was installed.", app.Name)
	}
	return nil
}
