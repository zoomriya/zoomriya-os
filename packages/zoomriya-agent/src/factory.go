package main

// The factory's apps (design §6.9, "boxes we ship have the apps installed"):
// a factory image (scripts/build-image.sh --factory-apps) carries signed
// .zapp packages in /data/zoomriya-factory, and at the box's first start
// zoomriya-factory-apps.service installs each one through App Center's own
// steps: the same signature check, the same release, units and pages. Each
// package is deleted once it is installed, so a family's disk doesn't keep
// them; one that fails stays, and the next start tries it again. The OS
// names no app: it installs whatever packages are there.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const factoryDir = "data/zoomriya-factory"

// factoryBy is who App Center shows as having installed them.
const factoryBy = "ZOOMRIYA"

// factoryApps installs the factory's packages; an error names those that failed.
func (a *Agent) factoryApps() error {
	dir := a.path(factoryDir)
	files, _ := filepath.Glob(filepath.Join(dir, "*.zapp"))
	sort.Strings(files)
	var failed []string
	for _, file := range files {
		if _, err := a.installLocal(file, factoryBy); err != nil {
			var r errRequest
			// Already on the box (a start cut short after installing it): done.
			if errors.As(err, &r) && strings.Contains(err.Error(), "is already on the box") {
				_ = os.Remove(file)
				continue
			}
			failed = append(failed, fmt.Sprintf("%s: %s", filepath.Base(file), err.Error()))
			continue
		}
		if err := os.Remove(file); err != nil {
			return err
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("not installed, tried again at the next start: %s", strings.Join(failed, "; "))
	}
	// Nothing left: the folder goes too.
	if left, _ := os.ReadDir(dir); len(left) == 0 {
		_ = os.Remove(dir)
	}
	return nil
}
