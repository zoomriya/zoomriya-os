package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func listed(t *testing.T, a *Agent) map[string]AppStatus {
	t.Helper()
	out := map[string]AppStatus{}
	list, err := a.appsList()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range list["apps"].([]AppStatus) {
		out[s.ID] = s
	}
	return out
}

func TestAppsInstalledByHand(t *testing.T) {
	agent, box, key, failing := appsBox(t)
	box.write(appsByHandDir+"/vault.json", `{"id": "vault", "name": "Family Vault", "version": "1.0.0",
		"installed": "2026-12-15T18:00:00Z", "units": ["zoomriya-vault.service", "zoomriya-vault.socket"], "dock": true}`)
	box.write(appsByHandDir+"/planner.json", `{"id": "planner", "name": "Family Planner", "units": ["zoomriya-planner.service"], "route": "/vault/"}`)
	box.write(appsByHandDir+"/settings.json", `{"id": "settings", "name": "General Settings", "units": [], "route": "/"}`)
	// Skipped: the id doesn't match the file, bad JSON, an id that isn't plain.
	box.write(appsByHandDir+"/chat.json", `{"id": "health", "name": "Mixed up"}`)
	box.write(appsByHandDir+"/broken.json", `{"id": "broken",`)
	box.write(appsByHandDir+"/Bad.json", `{"id": "Bad"}`)
	// A unit name that isn't one is dropped, not run.
	box.write(appsByHandDir+"/tracker.json", `{"id": "tracker", "name": "Family Tracker", "units": ["x; rm -rf /", "zoomriya-tracker.service"]}`)
	failing["zoomriya-planner.service"] = true

	apps := listed(t, agent)
	if len(apps) != 4 {
		t.Fatalf("listed %v, want vault, planner, tracker and settings", apps)
	}
	// Where each is: /<id>/, whatever else a record says, or the front page.
	if apps["vault"].Route != "/vault/" || apps["planner"].Route != "/planner/" || apps["settings"].Route != "/" {
		t.Errorf("routes: %s %s %s", apps["vault"].Route, apps["planner"].Route, apps["settings"].Route)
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

	// Restore has nothing to go back to.
	if err := agent.restoreApp("vault", "Emma"); err == nil || !strings.Contains(err.Error(), "installed by hand") {
		t.Errorf("restore: %v", err)
	}
	if !listed(t, agent)["vault"].ByHand {
		t.Error("vault went from the list")
	}

	// App Center's own install of the same id is the one listed.
	box.write(appsByHandDir+"/notes.json", `{"id": "notes", "name": "Notes by hand", "units": []}`)
	file := onStick(t, box, key, "1.2.0")
	if _, err := agent.installUpload(file, "", "Emma"); err != nil {
		t.Fatal(err)
	}
	notes := listed(t, agent)["notes"]
	if notes.ByHand || notes.Name != "Notes" {
		t.Errorf("notes: %+v, want App Center's", notes)
	}
}

func TestRemoveAnAppInstalledByHand(t *testing.T) {
	agent, box, _, _ := appsBox(t)
	for _, f := range []string{"opt/zoomriya/chat/app.py", "opt/zoomriya/chat-web/index.html", "data/zoomriya/chat/a.db",
		"etc/zoomriya/chat.env", "etc/systemd/system/zoomriya-chat.service", "etc/systemd/system/zoomriya-chat.socket",
		"etc/systemd/system/zoomriya-chatworker@.service", "etc/systemd/system/zoomriya-chatworker@.service.d/image.conf",
		"opt/zoomriya/settings/index.html", "etc/zoomriya/id.env", "data/zoomriya/vault/v.db"} {
		box.write(f, "x")
	}
	box.write(appsByHandDir+"/chat.json", `{"id": "chat", "name": "Family Chat",
		"units": ["zoomriya-chat.service", "zoomriya-chat.socket", "zoomriya-chatworker@fast.service"], "uses": ["valkey-server.service"],
		"files": ["/opt/zoomriya/chat", "/opt/zoomriya/chat-web", "/opt/zoomriya", "/opt/zoomriya/../../etc", "/etc/passwd", "/data/zoomriya"],
		"data": ["/data/zoomriya/chat", "/etc/zoomriya/chat.env", "/data/zoomriya", "/etc/zoomriya/id.env/../x"],
		"databases": ["zoomriya_chat", "x; drop"]}`)
	box.write(appsByHandDir+"/settings.json", `{"id": "settings", "name": "General Settings", "uses": ["zoomriya-gateway.service"],
		"files": ["/opt/zoomriya/settings"], "route": "/", "dock": true}`)
	apps := listed(t, agent)
	if !apps["chat"].Data || apps["settings"].Data {
		t.Errorf("data: chat %v, settings %v", apps["chat"].Data, apps["settings"].Data)
	}

	// Its data kept: units stopped and their files gone, its files gone.
	if err := agent.removeApp("chat", "Emma", false); err != nil {
		t.Fatal(err)
	}
	exists := func(f string) bool { _, err := os.Stat(filepath.Join(box.root, f)); return err == nil }
	for _, gone := range []string{"opt/zoomriya/chat", "opt/zoomriya/chat-web", "etc/systemd/system/zoomriya-chat.service",
		"etc/systemd/system/zoomriya-chat.socket", "etc/systemd/system/zoomriya-chatworker@.service",
		"etc/systemd/system/zoomriya-chatworker@.service.d", appsByHandDir + "/chat.json"} {
		if exists(gone) {
			t.Errorf("%s is still there", gone)
		}
	}
	for _, kept := range []string{"data/zoomriya/chat/a.db", "etc/zoomriya/chat.env", "opt/zoomriya/settings/index.html",
		"etc/zoomriya/id.env", "data/zoomriya/vault/v.db"} {
		if !exists(kept) {
			t.Errorf("%s went", kept)
		}
	}
	if !ranCommand(box, "systemctl disable --now zoomriya-chat.service zoomriya-chat.socket zoomriya-chatworker@fast.service") {
		t.Errorf("units not stopped: %v", box.ran)
	}
	for _, r := range box.ran {
		if (strings.Contains(strings.Join(r, " "), "valkey") && r[1] != "is-active") || r[0] == "runuser" {
			t.Errorf("ran %v", r)
		}
	}
	if _, here := listed(t, agent)["chat"]; here {
		t.Error("chat is still listed")
	}

	// With its data: that goes too, and its database; never a shared folder.
	box.write(appsByHandDir+"/chat.json", `{"id": "chat", "name": "Family Chat", "data": ["/data/zoomriya/chat", "/etc/zoomriya/chat.env", "/data/zoomriya"],
		"databases": ["zoomriya_chat", "x; drop"]}`)
	if err := agent.removeApp("chat", "Emma", true); err != nil {
		t.Fatal(err)
	}
	if exists("data/zoomriya/chat") || exists("etc/zoomriya/chat.env") || !exists("data/zoomriya/vault/v.db") {
		t.Error("data: wrong files removed")
	}
	if !ranCommand(box, "runuser -u postgres -- dropdb --if-exists zoomriya_chat") || len(ran(box, "runuser")) != 1 {
		t.Errorf("databases: %v", ran(box, "runuser"))
	}

	// General Settings: its pages go; the gateway it uses keeps running.
	if err := agent.removeApp("settings", "Emma", false); err != nil {
		t.Fatal(err)
	}
	if exists("opt/zoomriya/settings") || !exists("opt/zoomriya") {
		t.Error("settings's pages")
	}
	for _, r := range box.ran {
		if strings.Contains(strings.Join(r, " "), "gateway") && r[1] != "is-active" {
			t.Errorf("touched the gateway: %v", r)
		}
	}
}
