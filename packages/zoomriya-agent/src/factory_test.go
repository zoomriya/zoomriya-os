package main

import (
	"crypto/ed25519"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTheFactorysAppsInstallOnce(t *testing.T) {
	agent, box, key, _ := appsBox(t)
	dir := filepath.Join(box.root, factoryDir)
	// Packed as for a stick, then moved where a factory image keeps them.
	place := func(file string) {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(filepath.Join(box.root, appUploads, file), filepath.Join(dir, file)); err != nil {
			t.Fatal(err)
		}
	}
	place(appWith(t, box, key, "notes", "1.0.0", settingsPackage(t, key, "1.0.0")))
	place(appWith(t, box, key, "diary", "2.0.0", settingsPackage(t, key, "1.0.0")))
	_, stranger, _ := ed25519.GenerateKey(nil)
	place(appWith(t, box, stranger, "other", "1.0.0"))

	err := agent.factoryApps()
	if err == nil || !strings.Contains(err.Error(), "other-1.0.0.zapp") {
		t.Errorf("a stranger's package: %v", err)
	}
	apps := listed(t, agent)
	for _, id := range []string{"notes", "diary", "settings"} {
		if apps[id].Health != "running" || apps[id].By != factoryBy {
			t.Errorf("%s: %+v", id, apps[id])
		}
	}
	if _, here := apps["other"]; here {
		t.Error("installed a stranger's package")
	}
	// The installed ones are gone; the one that failed waits for the next start.
	left, _ := os.ReadDir(dir)
	if len(left) != 1 || left[0].Name() != "other-1.0.0.zapp" {
		t.Errorf("left: %v", left)
	}

	// Once nothing is left, the folder goes too.
	_ = os.Remove(filepath.Join(dir, "other-1.0.0.zapp"))
	if err := agent.factoryApps(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("the folder is still there: %v", err)
	}
}
