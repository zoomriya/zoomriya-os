package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// twoVolumes: the OS running (from) and the restored one (to), as
// restore-snapshot has them side by side.
func twoVolumes(t *testing.T) (from, to string, write func(root, rel, content string)) {
	t.Helper()
	from, to = t.TempDir(), t.TempDir()
	write = func(root, rel, content string) {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, root := range []string{from, to} {
		write(root, "etc/passwd", "root:x:0:0:root:/root:/bin/bash\n")
		write(root, "etc/group", "root:x:0:\nzoomriya-tls:x:980:caddy\n")
		write(root, "etc/shadow", "root:!::0:::::\n")
		write(root, "etc/gshadow", "root:!::\nzoomriya-tls:!::caddy\n")
	}
	add := func(rel, line string) {
		data, _ := os.ReadFile(filepath.Join(from, rel))
		write(from, rel, string(data)+line+"\n")
	}
	add("etc/passwd", "zoomriya-notes:x:991:991::/:/usr/sbin/nologin")
	add("etc/group", "zoomriya-notes:x:991:")
	add("etc/shadow", "zoomriya-notes:!:20000::::::")
	add("etc/gshadow", "zoomriya-notes:!::")
	write(from, "etc/zoomriya/health.key", "Health's key")
	write(from, "etc/zoomriya/myira.env", "SETTING=now")
	write(from, internetState, `{"apps_offline": true}`)
	write(from, tlsCAKey, "the authority")
	write(from, appsState, `{"notes": {"id": "notes", "name": "Notes", "active": "1.2.0",
		"releases": {"1.2.0": {"version": "1.2.0", "units": ["zoomriya-notes-api@.service"], "start": ["zoomriya-notes-api@.service"]}}}}`)
	write(from, filepath.Join(unitDir, "zoomriya-notes-api@.service"), "[Service]\n")
	wants := filepath.Join(from, unitDir, "multi-user.target.wants")
	if err := os.MkdirAll(wants, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, unit := range []string{"zoomriya-notes-api@1.2.0.service", "something-else.service"} {
		if err := os.Symlink("/"+unitDir+"/x", filepath.Join(wants, unit)); err != nil {
			t.Fatal(err)
		}
	}
	write(to, "etc/zoomriya/health.key", "a factory key")
	return from, to, write
}

func TestTheAppsAndTheirKeysStayThroughAReset(t *testing.T) {
	from, to, _ := twoVolumes(t)
	if err := carryOver(from, to); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"etc/zoomriya/health.key", "etc/zoomriya/myira.env", internetState, tlsCAKey, appsState,
		filepath.Join(unitDir, "zoomriya-notes-api@.service")} {
		want, _ := os.ReadFile(filepath.Join(from, rel))
		if got, err := os.ReadFile(filepath.Join(to, rel)); err != nil || string(got) != string(want) {
			t.Errorf("%s: %q, %v", rel, got, err)
		}
	}
	wants := filepath.Join(to, unitDir, "multi-user.target.wants")
	if _, err := os.Readlink(filepath.Join(wants, "zoomriya-notes-api@1.2.0.service")); err != nil {
		t.Error("the app doesn't start with the box:", err)
	}
	if _, err := os.Lstat(filepath.Join(wants, "something-else.service")); err == nil {
		t.Error("a unit that isn't an app's came along")
	}
	for rel, want := range map[string]string{"etc/passwd": "zoomriya-notes:x:991:991:", "etc/group": "zoomriya-notes:x:991:",
		"etc/shadow": "zoomriya-notes:!:", "etc/gshadow": "zoomriya-notes:!:"} {
		data, _ := os.ReadFile(filepath.Join(to, rel))
		if strings.Count(string(data), want) != 1 || !strings.HasPrefix(string(data), "root:") {
			t.Errorf("%s:\n%s", rel, data)
		}
	}
	// Once more changes nothing.
	if err := carryOver(from, to); err != nil {
		t.Error("a second time:", err)
	}
}

func TestAnAccountsNumberTakenStopsTheRestore(t *testing.T) {
	from, to, write := twoVolumes(t)
	write(to, "etc/passwd", "root:x:0:0:root:/root:/bin/bash\nsomeone:x:991:991::/:/bin/sh\n")
	if err := carryOver(from, to); err == nil || !strings.Contains(err.Error(), "belongs to someone") {
		t.Errorf("err = %v", err)
	}
}

func TestADamagedListOfAppsGivesWayToTheRestorePoints(t *testing.T) {
	from, to, write := twoVolumes(t)
	write(from, appsState, `{"notes": {"id"`)
	write(to, appsState, `{}`)
	if err := carryOver(from, to); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(to, appsState)); string(got) != "{}" {
		t.Errorf("list: %q", got)
	}
	if got, _ := os.ReadFile(filepath.Join(to, "etc/zoomriya/health.key")); string(got) != "Health's key" {
		t.Error("the keys didn't stay")
	}
}
