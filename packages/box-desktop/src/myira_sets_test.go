package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

var appsOnTheBox = map[string]string{
	"apps":         `{"ok":true,"apps":[{"id":"photos","name":"Family Photos"},{"id":"planner","name":"Family Planner"}]}`,
	"setup-status": `{"ok":true,"region":"CA","zone":"America/Toronto"}`,
	"keyboard":     `{"ok":true,"layout":"us","layouts":[{"id":"us","name":"English (US)"},{"id":"ca:fr","name":"French (Canada)"}]}`,
}

// stepOf runs a tool through the panel's route, and gives its step.
func stepOf(t *testing.T, b *testBox, question, name string, args map[string]any) map[string]any {
	t.Helper()
	w, _ := b.do("POST", "/api/myira/tool", map[string]any{"question": question, "app": "box", "name": name, "arguments": args})
	for _, ev := range events(t, w) {
		if ev["type"] == "step" {
			return ev
		}
	}
	t.Fatalf("%s: no step", name)
	return nil
}

func TestMyiraOpensPagesAndApps(t *testing.T) {
	b := myiraBox(t, &fakeModel{loaded: true}, &fakeApp{})
	b.agent.answers = appsOnTheBox
	for _, c := range []struct{ question, picked, page string }{
		{"open resource monitor", "resources/overview", "resources/overview"},
		{"open the control panel", "control/control panel", "control/network"},
		{"Open Photos", "apps/file", "app:photos"},
		{"ouvre Photos", "photos", "app:photos"},
		{"turn on ssh", "control/advanced_access", "control/access"},
		{"show me the system log", "logs/events", "logs/system"},
		// What is risky: its page, with how to do it, and nothing done.
		{"remove the Photos app", "apps/installed", "apps/installed"},
		{"remove the Photos app", "Photos", "apps/installed"},
	} {
		step := stepOf(t, b, c.question, "open_page", map[string]any{"page": c.picked})
		if got := step["arguments"].(map[string]any)["page"]; got != c.page || step["is_error"] == true {
			t.Errorf("%s: opened %v, not %s (%v)", c.question, got, c.page, step["result"])
		}
	}
	for _, seen := range b.agent.seen {
		if op := seen["op"]; op != "apps" && op != "setup-status" {
			t.Errorf("opening a page asked the agent %v", seen)
		}
	}
	step := stepOf(t, b, "remove the Photos app", "open_page", map[string]any{"page": "apps/installed"})
	if said := step["result"].(string); !strings.Contains(said, "Remove asks whether") || !strings.Contains(said, "nothing_was_changed") {
		t.Errorf("she doesn't say how: %s", said)
	}
}

func TestMyiraNeverOpensAFolder(t *testing.T) {
	b := myiraBox(t, &fakeModel{loaded: true}, &fakeApp{})
	for _, q := range []string{"open the documents folder", "open the directory", "show me /data", "ouvre le dossier photos"} {
		if step := stepOf(t, b, q, "open_page", map[string]any{"page": "storage/overview"}); step["is_error"] != true {
			t.Errorf("%s: %v", q, step)
		}
	}
}

func TestMyiraHasNoRiskyTool(t *testing.T) {
	for _, tool := range boxTools {
		if !tool.Writes {
			continue
		}
		for _, risky := range []string{"remove", "erase", "reset", "restore", "restart", "shut", "ssh", "offline", "remote", "address", "admin", "password"} {
			if strings.Contains(strings.ToLower(tool.Name+" "+tool.Description), risky) && tool.Name != "set_maintenance_hour" {
				t.Errorf("%s changes something risky (%s)", tool.Name, risky)
			}
		}
	}
	for name, page := range toolPages {
		if findTool(toolApp, name) == nil || pageFor(page) == nil {
			t.Errorf("%s or its page %s isn't there", name, page)
		}
	}
	for _, page := range boxPages {
		if !slices.ContainsFunc(boxGuide, func(g guideTopic) bool { return g.Where == page.Where }) {
			t.Errorf("%s isn't in Myira's guide", page.Where)
		}
	}
}

func TestMyiraChangesSettings(t *testing.T) {
	b := myiraBox(t, &fakeModel{loaded: true}, &fakeApp{})
	b.agent.answers = appsOnTheBox
	for _, c := range []struct {
		name string
		args map[string]any
		want string // the agent's request, or "" when the page or the store keeps it
	}{
		{"set_look", map[string]any{"style": "midnight", "accent": "green", "background": "ocean"}, ""},
		{"set_screen_times", map[string]any{"lock_after": 10}, ""},
		{"set_notifications", map[string]any{"kind": "update", "on": false}, ""},
		{"set_launcher", map[string]any{"app": "Photos", "on": true}, "apps"},
		{"set_mouse", map[string]any{"speed": "fast"}, ""},
		{"set_keyboard_layout", map[string]any{"layout": "french (canada)"}, "keyboard-set"},
		{"library_check", map[string]any{"action": "pause"}, "storage-check"},
	} {
		step := stepOf(t, b, "", c.name, c.args)
		if step["is_error"] == true {
			t.Errorf("%s: %v", c.name, step["result"])
		}
		if c.want != "" && !slices.ContainsFunc(b.agent.seen, func(r map[string]any) bool { return r["op"] == c.want }) {
			t.Errorf("%s never asked for %s", c.name, c.want)
		}
	}
	if box := b.srv.Store.Box(); box.Background != "ocean" || box.LockAfter != 10 {
		t.Errorf("the box's settings: %+v", box)
	}
	before := fmt.Sprint(b.srv.Store.Box())
	for name, args := range map[string]map[string]any{
		"set_look": {"background": "own"}, "set_screen_times": {"lock_after": 7}, "set_notifications": {"kind": "weather", "on": true},
		"set_launcher": {"app": "Chess", "on": true}, "set_mouse": {}, "set_language": {"language": "de"}, "set_time_zone": {"zone": "Atlantis"},
	} {
		if step := stepOf(t, b, "", name, args); step["is_error"] != true {
			t.Errorf("%s took %v", name, args)
		}
	}
	if fmt.Sprint(b.srv.Store.Box()) != before {
		t.Error("a wrong value changed the box")
	}
}

func TestALogWordThatIsntThereGivesTheNewest(t *testing.T) {
	b := myiraBox(t, &fakeModel{loaded: true}, &fakeApp{})
	b.agent.answers = map[string]string{"logs": `{"ok":true,"entries":[]}`, "setup-status": `{"ok":true,"zone":"America/Toronto"}`}
	stepOf(t, b, "who signed in yesterday?", "sign_ins", map[string]any{"search": "yesterday"})
	asked := []map[string]any{}
	for _, r := range b.agent.seen {
		if r["op"] == "logs" {
			asked = append(asked, r)
		}
	}
	if len(asked) != 2 || asked[0]["search"] != "yesterday" || asked[1]["search"] != nil {
		t.Errorf("the log was asked %v", asked)
	}
}

func TestTheGuideFindsTheTopic(t *testing.T) {
	for question, where := range map[string]string{
		"how do I pair my phone?": "Control Panel > Devices", "where is the serial number": "Control Panel > System Info",
		"how do I uninstall an app": "App Center > Installed", "set a fixed ip address": "Control Panel > Network",
	} {
		topics, _ := guideFor(question, "en")["topics"].([]map[string]any)
		if !slices.ContainsFunc(topics, func(m map[string]any) bool { return m["where"] == where }) {
			t.Errorf("%s: %v", question, topics)
		}
	}
}

func TestTimesInTheBoxsZone(t *testing.T) {
	b := myiraBox(t, &fakeModel{loaded: true}, &fakeApp{})
	b.agent.answers = map[string]string{"setup-status": `{"ok":true,"zone":"America/Toronto"}`,
		"logs": `{"ok":true,"entries":[{"time":"2026-12-18T15:30:00Z","message":"x"}]}`}
	if step := stepOf(t, b, "", "box_events", nil); !strings.Contains(step["result"].(string), "2026-12-18 10:30") {
		t.Errorf("the time: %v", step["result"])
	}
}
