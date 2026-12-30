package main

import (
	"errors"
	"strings"
	"testing"
)

const releaseShown = `Package: zoomriya-os
Version: 13.0.2.1
Depends: zoomriya-base (= 13.0.2.1), zoomriya-agent (= 13.0.2.1)
Filename: pool/zoomriya-os_13.0.1_all.deb
Zoomriya-Notes-En: One. | Two: more.
Zoomriya-Notes-Fr: Un. | Deux.
Zoomriya-Debian: 13.9

Package: zoomriya-os
Version: 13.0.2.10
Depends: zoomriya-base (= 13.0.2.10)
Filename: pool/zoomriya-os_13.0.10_all.deb
Zoomriya-Notes-En: Newest.

Package: zoomriya-os
Version: 13.0.2.11
Status: install ok installed
`

// updateBox answers as apt and dpkg would: installed is the version on it,
// fail the command (by a part of it) that fails, and how.
func updateBox(t *testing.T, installed, shown, fail, how string) (*Agent, *[]string, *notes) {
	t.Helper()
	agent, _ := newFakeBox(t)
	var ran []string
	said := &notes{}
	agent.Notes = said
	agent.Run = func(name string, args ...string) ([]byte, error) {
		line := strings.Join(append([]string{name}, args...), " ")
		ran = append(ran, line)
		switch {
		case fail != "" && strings.Contains(line, fail):
			return nil, errors.New(how)
		case name == "dpkg-query":
			return []byte("installed " + installed), nil
		case name == "apt-cache":
			return []byte(shown), nil
		case name == "systemctl" && args[0] == "is-active" && !strings.Contains(args[1], "zoomriya-os-update"):
			return []byte("active\n"), nil
		case name == "apt-get" && strings.Contains(line, "install zoomriya-os="):
			installed = line[strings.LastIndex(line, "=")+1:]
		}
		return nil, nil
	}
	return agent, &ran, said
}

func action(s string) *string { return &s }

func TestShownVersion(t *testing.T) {
	for pkg, want := range map[string]string{"13.0.2.0": "0.2.0", "14.1.0.3": "1.0.3", "13.0.0": "13.0.0", "": "", "odd": "odd"} {
		if got := shownVersion(pkg); got != want {
			t.Errorf("%q is shown as %q, not %q", pkg, got, want)
		}
	}
}

func TestNewestRelease(t *testing.T) {
	r := newestRelease(releaseShown)
	if r == nil || r.Package != "13.0.2.10" || r.Version != "0.2.10" || len(r.NotesEn) != 1 {
		t.Fatalf("got %+v", r)
	}
	first := newestRelease(strings.SplitN(releaseShown, "\n\n", 2)[0])
	if first.Debian != "13.9" || strings.Join(first.NotesEn, "/") != "One./Two: more." ||
		strings.Join(first.Needs, " ") != "zoomriya-base zoomriya-agent" {
		t.Errorf("got %+v", first)
	}
}

func TestOSUpdateCheck(t *testing.T) {
	agent, ran, _ := updateBox(t, "13.0.2.0", releaseShown, "", "")
	if err := agent.checkOSUpdate(); err != nil {
		t.Fatal(err)
	}
	if s := agent.osUpdates(); s.Available == nil || s.Available.Version != "0.2.10" || s.Checked == "" || s.Problem != "" {
		t.Errorf("found %+v", s)
	}
	// Our server alone: a check tells nobody else.
	if !strings.Contains((*ran)[0], "Dir::Etc::SourceParts=/dev/null") {
		t.Errorf("ran %s", (*ran)[0])
	}

	agent, _, _ = updateBox(t, "13.0.2.10", releaseShown, "", "")
	if err := agent.checkOSUpdate(); err != nil {
		t.Fatal(err)
	}
	if s := agent.osUpdates(); s.Available != nil || s.Checked == "" {
		t.Errorf("up to date, but found %+v", s)
	}
}

func TestOSUpdateCheckFails(t *testing.T) {
	for how, want := range map[string]string{
		"Could not resolve 'apt.zoomriya.com'":               "unreachable",
		"The repository 'https://x InRelease' is not signed": "untrusted",
	} {
		agent, _, _ := updateBox(t, "13.0.2.0", "", "update", how)
		if agent.checkOSUpdate() == nil {
			t.Errorf("%s: no error", how)
		}
		if got := agent.osUpdates().Problem; got != want {
			t.Errorf("%s: %q, not %q", how, got, want)
		}
	}
}

func TestOSUpdateInstall(t *testing.T) {
	agent, ran, said := updateBox(t, "13.0.2.0", releaseShown, "", "")
	if _, err := agent.osUpdate(action("install")); err == nil {
		t.Error("installed before anything was found")
	}
	if err := agent.checkOSUpdate(); err != nil {
		t.Fatal(err)
	}
	if _, err := agent.osUpdate(action("install")); err != nil {
		t.Fatal(err)
	}
	if last := (*ran)[len(*ran)-1]; last != "systemctl start --no-block "+osUpdateInstall {
		t.Errorf("ran %q", last)
	}
	if err := agent.installOSUpdate(); err != nil {
		t.Fatal(err)
	}
	if s := agent.osUpdates(); s.Available != nil || s.Problem != "" || s.Installed == "" {
		t.Errorf("after the update: %+v", s)
	}
	all := strings.Join(*ran, "\n")
	if !strings.Contains(all, "--no-remove") || strings.Contains(all, " upgrade") {
		t.Errorf("ran:\n%s", all)
	}
	if len(said.list) != 1 || said.list[0].level != "info" {
		t.Errorf("said %v", said.list)
	}
}

func TestOSUpdateInstallFails(t *testing.T) {
	agent, ran, said := updateBox(t, "13.0.2.0", releaseShown, "install zoomriya-os=", "no space left")
	_ = agent.checkOSUpdate()
	if agent.installOSUpdate() == nil {
		t.Error("no error")
	}
	if s := agent.osUpdates(); s.Problem != "install-failed" || s.Available == nil {
		t.Errorf("after it failed: %+v", s)
	}
	if !strings.Contains(strings.Join(*ran, "\n"), "dpkg --configure -a") || len(said.list) != 1 {
		t.Errorf("ran %v, said %v", *ran, said.list)
	}
}

func TestOSUpdateRefusals(t *testing.T) {
	agent, box := newFakeBox(t)
	box.write(internetState, `{"all_offline": true}`)
	if _, err := agent.osUpdate(action("check")); err == nil {
		t.Error("checked with everything offline")
	}
	agent, box = newFakeBox(t)
	box.answers = map[string]string{"systemctl is-active " + osUpdateInstall: "activating\n"}
	if _, err := agent.osUpdate(action("check")); err == nil {
		t.Error("checked while installing")
	}
	agent, box = newFakeBox(t)
	if err := agent.saveOSUpdates(osUpdates{Available: &osRelease{Package: "13.0.1"}}); err != nil {
		t.Fatal(err)
	}
	box.write(restorePending, "3\n")
	if _, err := agent.osUpdate(action("install")); err == nil {
		t.Error("installed onto an OS about to be replaced")
	}
	if _, err := agent.osUpdate(action("remove")); err == nil {
		t.Error("took an unknown action")
	}
}
