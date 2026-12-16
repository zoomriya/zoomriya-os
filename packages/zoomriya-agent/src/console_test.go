package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const consoleHash = "$y$j9T$Q1Fv0bXk$8mJcV4Uu2lCqPa0oF6dYbS9nWzR3eT7hK5gL1iM2xN0"

func consoleBox(t *testing.T) (*Agent, *fakeBox, *sentNotes) {
	agent, box, sent := accessBox(t)
	box.answers = map[string]string{
		"getent shadow admin":                  "admin:" + consoleHash + ":20430:0:99999:7:::\n",
		"loginctl list-sessions --output=json": `[{"session":"4","user":"admin","tty":"tty2"},{"session":"7","user":"admin","tty":"pts/0"},{"session":"9","user":"box-desktop","tty":"tty1"}]`,
	}
	return agent, box, sent
}

func TestConsole(t *testing.T) {
	agent, box, sent := consoleBox(t)

	for _, bad := range []string{"", "short", "has a: colon", "two\nlines here", strings.Repeat("x", 257)} {
		if _, err := agent.Handle(Request{Op: "advanced-access", Action: str("console-on"), Password: str(bad), By: "laura"}); err == nil {
			t.Errorf("turned on with %q", bad)
		}
	}
	if len(box.inputs) != 0 {
		t.Fatalf("chpasswd ran for a refused password: %q", box.inputs)
	}

	resp, err := agent.Handle(Request{Op: "advanced-access", Action: str("console-on"), Password: str("a long console password"), By: "laura"})
	if err != nil {
		t.Fatal(err)
	}
	if box.inputs[0] != "admin:a long console password\n" || !ranCommand(box, "chpasswd") {
		t.Errorf("chpasswd given %q, ran %v", box.inputs, box.ran)
	}
	if ranCommand(box, "systemctl start getty@tty2.service") {
		t.Error("tty2's sign-in started: the terminal is a window")
	}
	if c := resp["console"].(Response); c["on"] != true || c["by"] != "laura" || c["tty"] != "tty2" {
		t.Errorf("console = %v", c)
	}
	if resp["on"] != false {
		t.Error("the console turned SSH on")
	}
	if data, _ := os.ReadFile(filepath.Join(box.root, consoleState)); !strings.Contains(string(data), consoleHash) ||
		strings.Contains(string(data), "a long console password") {
		t.Errorf("state = %s", data)
	}
	if info, _ := os.Stat(filepath.Join(box.root, consoleState)); info.Mode().Perm() != 0o600 {
		t.Errorf("state mode = %v", info.Mode().Perm())
	}
	if len(sent.sent) != 1 || !strings.Contains(sent.sent[0], "access warning: The terminal on the box's screen was turned on by laura") {
		t.Errorf("notes = %q", sent.sent)
	}
	if status, _ := agent.Handle(Request{Op: "status"}); status["advanced_access"] != true {
		t.Error("status doesn't say advanced access is on")
	}

	// On again: a new password, the first turning on kept.
	if _, err := agent.Handle(Request{Op: "advanced-access", Action: str("console-on"), Password: str("another long one"), By: "sam"}); err != nil {
		t.Fatal(err)
	}
	if on := agent.consoleIsOn(); on.By != "laura" || !strings.Contains(sent.sent[1], "password was changed by sam") {
		t.Errorf("on = %+v, notes = %q", on, sent.sent)
	}

	// Each start puts the password back from the kept hash.
	box.ran, box.inputs = nil, nil
	if err := agent.sshApply(); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(box.inputs, "admin:"+consoleHash+"\n") || !ranCommand(box, "chpasswd -e") || ranCommand(box, "systemctl start getty@tty2.service") {
		t.Errorf("apply: inputs %q, ran %v", box.inputs, box.ran)
	}

	// Off: no password, no sign-in, admin's tty2 session ended (not SSH's).
	box.ran, box.inputs = nil, nil
	resp, err = agent.Handle(Request{Op: "advanced-access", Action: str("console-off"), By: "laura"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(box.inputs, "admin:!*\n") || !ranCommand(box, "systemctl stop getty@tty2.service") ||
		!ranCommand(box, "loginctl terminate-session 4") || ranCommand(box, "loginctl terminate-session 7") || ranCommand(box, "loginctl terminate-session 9") {
		t.Errorf("off: inputs %q, ran %v", box.inputs, box.ran)
	}
	if resp["console"].(Response)["on"] != false || agent.consoleIsOn() != nil {
		t.Error("still on")
	}
	if status, _ := agent.Handle(Request{Op: "status"}); status["advanced_access"] != false {
		t.Error("status still says advanced access is on")
	}
}

// Turning the terminal on starts no text console: the window is the only
// way in (Ctrl+Alt+F2 can't reach tty2).
func TestConsoleOnStartsNoTextConsole(t *testing.T) {
	agent, box, _ := consoleBox(t)
	if _, err := agent.Handle(Request{Op: "advanced-access", Action: str("console-on"), Password: str("a long console password"), By: "laura"}); err != nil {
		t.Fatal(err)
	}
	if err := agent.sshApply(); err != nil {
		t.Fatal(err)
	}
	if ranCommand(box, "systemctl start getty@tty2.service") {
		t.Errorf("started tty2's sign-in: %v", box.ran)
	}
}

// When the password can't be read back, the console stays off and admin
// without a password.
func TestConsoleOnFails(t *testing.T) {
	agent, box, sent := consoleBox(t)
	box.answers["getent shadow admin"] = "admin:!*:20430::::::\n"
	if _, err := agent.Handle(Request{Op: "advanced-access", Action: str("console-on"), Password: str("a long console password"), By: "laura"}); err == nil {
		t.Fatal("turned on")
	}
	if agent.consoleIsOn() != nil || box.inputs[len(box.inputs)-1] != "admin:!*\n" || ranCommand(box, "systemctl start getty@tty2.service") || len(sent.sent) != 0 {
		t.Errorf("inputs %q, ran %v, notes %q", box.inputs, box.ran, sent.sent)
	}
}

// Reset the system turns the console off too.
func TestConsoleReset(t *testing.T) {
	agent, box, _ := consoleBox(t)
	if _, err := agent.Handle(Request{Op: "advanced-access", Action: str("console-on"), Password: str("a long console password"), By: "laura"}); err != nil {
		t.Fatal(err)
	}
	if err := agent.accessReset(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(box.root, consoleDir)); !os.IsNotExist(err) || agent.consoleIsOn() != nil {
		t.Error("the console's state is still there")
	}
	if box.inputs[len(box.inputs)-1] != "admin:!*\n" {
		t.Errorf("inputs %q", box.inputs)
	}
}
