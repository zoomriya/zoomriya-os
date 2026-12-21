// os-update (design §6.8): ZOOMRIYA OS's own updates from apt.zoomriya.com,
// only when an admin asks. Control Panel › OS Update asks for the state, a
// check, or the install of the update the check found; the check and the
// install run as their own units (`zoomriya-agent os-update check|install`),
// since the agent itself has no internet sockets and is replaced by the
// update.
//
// A release is one package, zoomriya-os, that needs exact versions of our
// packages, so they arrive together as they were tested. What's new is in its
// entry in the signed package list.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	osPackage       = "zoomriya-os"
	osUpdateCheck   = "zoomriya-os-update-check.service"
	osUpdateInstall = "zoomriya-os-update.service"
	osUpdateDir     = "var/lib/zoomriya-os-update"
	osUpdateState   = osUpdateDir + "/state.json"
)

// osRelease is an update the repository offers.
type osRelease struct {
	// Package is dpkg's version (13.0.1), Version the one people see (1.0.1).
	Package string   `json:"package"`
	Version string   `json:"version"`
	NotesEn []string `json:"notes_en"`
	NotesFr []string `json:"notes_fr"`
	// Debian is the point release it was tested with: the box moves to it
	// too, as long as that is still Debian's own latest.
	Debian string `json:"debian,omitempty"`
	// Needs: our packages it brings.
	Needs []string `json:"needs,omitempty"`
}

// osUpdates is what the jobs found, for the page. On @, so restoring the OS
// brings back what it knew then.
type osUpdates struct {
	Checked   string     `json:"checked,omitempty"`
	Installed string     `json:"installed,omitempty"`
	Available *osRelease `json:"available,omitempty"`
	// Problem: "unreachable", "untrusted", "check-failed", "install-failed",
	// or "unhealthy" (installed, but a service isn't running).
	Problem string `json:"problem,omitempty"`
}

func (a *Agent) osUpdates() osUpdates {
	var s osUpdates
	_ = json.Unmarshal([]byte(a.readTrimmed(osUpdateState)), &s)
	return s
}

func (a *Agent) saveOSUpdates(s osUpdates) error {
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	path := a.path(osUpdateState)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path+".new", data, 0o644); err != nil {
		return err
	}
	return os.Rename(path+".new", path)
}

// unitRunning: a oneshot service is "activating" for as long as it works.
func (a *Agent) unitRunning(unit string) bool {
	out, _ := a.Run("systemctl", "is-active", unit)
	state := strings.TrimSpace(string(out))
	return state == "active" || state == "activating"
}

// osPackageVersion is the installed release: zoomriya-os once an update
// brought it, zoomriya-base on a box as it left the factory.
func (a *Agent) osPackageVersion() string {
	for _, pkg := range []string{osPackage, "zoomriya-base"} {
		out, err := a.Run("dpkg-query", "--show", "--showformat=${db:Status-Status} ${Version}", pkg)
		if status, version, _ := strings.Cut(strings.TrimSpace(string(out)), " "); err == nil && status == "installed" {
			return version
		}
	}
	return ""
}

// shownVersion: Debian's major, which dpkg's version starts with, is ours
// plus twelve (13 is ZOOMRIYA OS 1, design §9): 13.0.1 is shown as 1.0.1.
func shownVersion(pkg string) string {
	major, rest, found := strings.Cut(pkg, ".")
	n, err := strconv.Atoi(major)
	if !found || err != nil || n <= 12 {
		return pkg
	}
	return strconv.Itoa(n-12) + "." + rest
}

func (a *Agent) osUpdate(action *string) (Response, error) {
	s := a.osUpdates()
	if action == nil {
		return Response{
			"version":    shownVersion(a.osPackageVersion()),
			"checking":   a.unitRunning(osUpdateCheck),
			"installing": a.unitRunning(osUpdateInstall),
			"checked":    s.Checked, "installed": s.Installed,
			"available": s.Available, "problem": s.Problem,
		}, nil
	}
	if *action != "check" && *action != "install" {
		return nil, refuse("There's no OS update action called %q.", *action)
	}
	if a.internetChoice().AllOffline {
		return nil, refuse("Everything offline is on. Turn it off in Security first.")
	}
	for _, unit := range []string{osUpdateCheck, osUpdateInstall} {
		if a.unitRunning(unit) {
			return nil, refuse("The box is already busy with an OS update.")
		}
	}
	unit := osUpdateCheck
	if *action == "install" {
		if s.Available == nil {
			return nil, refuse("No update was found. Check for updates first.")
		}
		// The update would go onto the OS that's being replaced.
		if a.readTrimmed(restorePending) != "" || a.readTrimmed(resetPending) != "" {
			return nil, refuse("A restore or a reset is waiting. Restart the box first.")
		}
		unit = osUpdateInstall
	}
	if _, err := a.Run("systemctl", "start", "--no-block", unit); err != nil {
		return nil, err
	}
	return Response{"started": true}, nil
}

// aptOptions: our source beside Debian's, for this one run. apt never reads it
// otherwise, so the nightly security fixes never contact us.
func (a *Agent) aptOptions() []string {
	return []string{"-q", "-o", "Dir::Etc::SourceList=" + a.path(ourSource), "-o", "APT::Update::Error-Mode=any",
		"-o", "DPkg::Lock::Timeout=900"}
}

// oursAlone: our source and nothing else, with its own lists, for a check.
func (a *Agent) oursAlone() []string {
	return append(a.aptOptions(), "-o", "Dir::Etc::SourceParts=/dev/null",
		"-o", "Dir::State::Lists="+a.path(osUpdateDir+"/lists"),
		"-o", "Dir::Cache::pkgcache=", "-o", "Dir::Cache::srcpkgcache=")
}

func with(options []string, args ...string) []string {
	return append(append([]string{}, options...), args...)
}

var untrusted = regexp.MustCompile(`(?i)NO_PUBKEY|not signed|signature|keyring|Signed-By`)

// checkOSUpdate is the check's job.
func (a *Agent) checkOSUpdate() error {
	s := a.osUpdates()
	s.Problem = ""
	err := os.MkdirAll(a.path(osUpdateDir+"/lists"), 0o755)
	if err == nil {
		_, err = a.Run("apt-get", with(a.oursAlone(), "update")...)
	}
	if err != nil {
		s.Problem = "unreachable"
		if untrusted.MatchString(err.Error()) {
			s.Problem = "untrusted"
		}
		return errors.Join(err, a.saveOSUpdates(s))
	}
	out, err := a.Run("apt-cache", with(a.oursAlone(), "show", osPackage)...)
	if err != nil {
		s.Problem = "check-failed"
		return errors.Join(err, a.saveOSUpdates(s))
	}
	s.Checked = a.now().UTC().Format(time.RFC3339)
	s.Available = newestRelease(string(out))
	if s.Available != nil && compareVersions(s.Available.Package, a.osPackageVersion()) <= 0 {
		s.Available = nil
	}
	return a.saveOSUpdates(s)
}

// newestRelease reads apt-cache's entries for zoomriya-os. Its installed
// entry, from dpkg, has no Filename: that isn't on offer.
func newestRelease(shown string) *osRelease {
	var newest *osRelease
	for _, stanza := range strings.Split(shown, "\n\n") {
		fields := map[string]string{}
		for _, line := range strings.Split(stanza, "\n") {
			if key, value, found := strings.Cut(line, ":"); found && !strings.HasPrefix(line, " ") {
				fields[key] = strings.TrimSpace(value)
			}
		}
		version := fields["Version"]
		if fields["Package"] != osPackage || version == "" || fields["Filename"] == "" ||
			newest != nil && compareVersions(version, newest.Package) <= 0 {
			continue
		}
		newest = &osRelease{Package: version, Version: shownVersion(version), Debian: fields["Zoomriya-Debian"],
			NotesEn: noteList(fields["Zoomriya-Notes-En"]), NotesFr: noteList(fields["Zoomriya-Notes-Fr"])}
		for _, need := range strings.Split(fields["Depends"], ",") {
			if f := strings.Fields(need); len(f) > 0 {
				newest.Needs = append(newest.Needs, f[0])
			}
		}
	}
	return newest
}

// noteList: one line in the package list, its items between " | ".
func noteList(line string) []string {
	list := []string{}
	for _, item := range strings.Split(line, " | ") {
		if item = strings.TrimSpace(item); item != "" {
			list = append(list, item)
		}
	}
	return list
}

// installOSUpdate is the install's job. snapper's apt hook makes a restore
// point before and after.
func (a *Agent) installOSUpdate() error {
	s := a.osUpdates()
	if s.Available == nil {
		return errors.New("no update to install")
	}
	release := *s.Available
	// Until it is done, so a power cut leaves the truth behind.
	s.Problem = "install-failed"
	if err := a.saveOSUpdates(s); err != nil {
		return err
	}
	err := a.installRelease(release)
	if a.osPackageVersion() != release.Package {
		// Whatever dpkg was in the middle of.
		_, _ = a.Run("dpkg", "--configure", "-a")
		if err == nil {
			err = fmt.Errorf("%s %s isn't installed", osPackage, release.Package)
		}
		a.notify("update", "error", "The update to ZOOMRIYA OS "+release.Version+" didn't install. Open OS Update.")
		return err
	}
	s.Installed, s.Available, s.Problem = a.now().UTC().Format(time.RFC3339), nil, ""
	if failed := a.stoppedServices(); len(failed) > 0 {
		s.Problem = "unhealthy"
		err = errors.Join(err, fmt.Errorf("not running after the update: %s", strings.Join(failed, ", ")))
		a.notify("update", "error", "ZOOMRIYA OS was updated to "+release.Version+", but something isn't running. Open OS Update.")
	} else {
		a.notify("update", "info", "ZOOMRIYA OS was updated to "+release.Version+".")
	}
	return errors.Join(err, a.saveOSUpdates(s))
}

func (a *Agent) installRelease(release osRelease) error {
	// The package lists of the last nights may miss what it needs.
	if _, err := a.Run("apt-get", with(a.aptOptions(), "-o", "APT::Get::List-Cleanup=false", "update")...); err != nil {
		return err
	}
	// A restore holds back what it took away; the admin asks for it again.
	for _, h := range a.heldPackages() {
		if contains(release.Needs, h.Package) {
			if err := a.release(h.Package); err != nil {
				return err
			}
		}
	}
	install := with(a.aptOptions(), "-y", "--no-remove", "-o", "Dpkg::Options::=--force-confdef", "-o", "Dpkg::Options::=--force-confold")
	if _, err := a.Run("apt-get", with(install, "install", osPackage+"="+release.Package)...); err != nil {
		return err
	}
	// Debian's point release, when it is still the one we tested.
	if release.Debian != "" && release.Debian != a.readTrimmed("etc/debian_version") && a.debianArchiveVersion() == release.Debian {
		if _, err := a.Run("apt-get", with(install, "--with-new-pkgs", "upgrade")...); err != nil {
			return err
		}
	}
	return nil
}

// debianArchiveVersion is the point release Debian offers now.
func (a *Agent) debianArchiveVersion() string {
	files, _ := filepath.Glob(a.path("var/lib/apt/lists/deb.debian.org_debian_dists_*_InRelease"))
	for _, file := range files {
		data, _ := os.ReadFile(file)
		label, version := "", ""
		for _, line := range strings.Split(string(data), "\n") {
			if v, ok := strings.CutPrefix(line, "Suite: "); ok {
				label = v
			}
			if v, ok := strings.CutPrefix(line, "Version: "); ok && version == "" {
				version = v
			}
		}
		if version != "" && !strings.HasSuffix(label, "-updates") && !strings.HasSuffix(label, "-security") {
			return version
		}
	}
	return ""
}

// stoppedServices: what Box Desktop needs, given a moment to start again.
func (a *Agent) stoppedServices() []string {
	var stopped []string
	for try := 0; try < 12; try++ {
		stopped = nil
		for _, unit := range []string{"zoomriya-agent.socket", "zoomriya-id.service", "box-desktop.service"} {
			if out, _ := a.Run("systemctl", "is-active", unit); strings.TrimSpace(string(out)) != "active" {
				stopped = append(stopped, unit)
			}
		}
		if len(stopped) == 0 || a.Sleep == nil {
			break
		}
		a.Sleep(5 * time.Second)
	}
	return stopped
}

// osUpdateJob is `zoomriya-agent os-update check|install`.
func osUpdateJob(what string) int {
	agent := NewAgent()
	if agent.Sleep == nil {
		agent.Sleep = time.Sleep
	}
	var err error
	switch what {
	case "check":
		err = agent.checkOSUpdate()
	case "install":
		err = agent.installOSUpdate()
	default:
		err = fmt.Errorf("unknown job: %s", what)
	}
	if err != nil {
		log.Print(err)
		return 1
	}
	return 0
}
