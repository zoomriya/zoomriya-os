package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func listed(t *testing.T, a *Agent) map[string]AppStatus {
	t.Helper()
	out := map[string]AppStatus{}
	for _, s := range a.appsList()["apps"].([]AppStatus) {
		out[s.ID] = s
	}
	return out
}

func TestAppsInstalledByHand(t *testing.T) {
	agent, box, key, failing := appsBox(t)
	box.write(appsByHandDir+"/vault.json", `{"id": "vault", "name": "Family Vault", "version": "1.0.0",
		"installed": "2026-12-15T18:00:00Z", "units": ["zoomriya-vault.service", "zoomriya-vault.socket"], "dock": true}`)
	box.write(appsByHandDir+"/planner.json", `{"id": "planner", "name": "Family Planner", "units": ["zoomriya-planner.service"], "route": "/vault/"}`)
	box.write(appsByHandDir+"/hub.json", `{"id": "hub", "name": "Family Hub", "units": [], "route": "/"}`)
	// Skipped: the id doesn't match the file, bad JSON, an id that isn't plain.
	box.write(appsByHandDir+"/chat.json", `{"id": "health", "name": "Mixed up"}`)
	box.write(appsByHandDir+"/broken.json", `{"id": "broken",`)
	box.write(appsByHandDir+"/Bad.json", `{"id": "Bad"}`)
	// A unit name that isn't one is dropped, not run.
	box.write(appsByHandDir+"/tracker.json", `{"id": "tracker", "name": "Family Tracker", "units": ["x; rm -rf /", "zoomriya-tracker.service"]}`)
	failing["zoomriya-planner.service"] = true

	apps := listed(t, agent)
	if len(apps) != 4 {
		t.Fatalf("listed %v, want vault, planner, tracker and hub", apps)
	}
	// Where each is: /<id>/, whatever else a record says, or the front page.
	if apps["vault"].Route != "/vault/" || apps["planner"].Route != "/planner/" || apps["hub"].Route != "/" {
		t.Errorf("routes: %s %s %s", apps["vault"].Route, apps["planner"].Route, apps["hub"].Route)
	}
	v := apps["vault"]
	if !v.ByHand || v.By != "hand" || v.Name != "Family Vault" || v.Version != "1.0.0" || v.Health != "running" || !v.Dock {
		t.Errorf("vault: %+v", v)
	}
	if apps["planner"].Health != "failed" || apps["planner"].Dock {
		t.Errorf("planner: %+v, want failed", apps["planner"])
	}
	for _, r := range box.ran {
		if strings.Contains(strings.Join(r, " "), "rm -rf") {
			t.Fatalf("ran a bad unit name: %v", r)
		}
	}
	data, _ := json.Marshal(v)
	if !strings.Contains(string(data), `"by_hand":true`) {
		t.Errorf("App Center doesn't get by_hand: %s", data)
	}

	// Restore and Remove say how it was installed, and change nothing.
	for name, err := range map[string]error{
		"restore": agent.restoreApp("vault", "Emma"),
		"remove":  agent.removeApp("vault", "Emma", true),
	} {
		if err == nil || !strings.Contains(err.Error(), "installed by hand") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if !listed(t, agent)["vault"].ByHand {
		t.Error("vault went from the list")
	}

	// App Center's own install of the same id is the one listed.
	box.write(appsByHandDir+"/notes.json", `{"id": "notes", "name": "Notes by hand", "units": []}`)
	file := onStick(t, box, key, "1.2.0")
	if _, err := agent.installApp("/dev/sdb1", file, "Emma"); err != nil {
		t.Fatal(err)
	}
	notes := listed(t, agent)["notes"]
	if notes.ByHand || notes.Name != "Notes" {
		t.Errorf("notes: %+v, want App Center's", notes)
	}
}
