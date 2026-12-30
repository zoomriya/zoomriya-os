// What the box keeps through a restore point or Reset the system (design §4,
// §6.1). Both put another OS volume (@) in the place of the one running, but
// the family's data, the databases and the app images stay as they are now. So
// what belongs to them has to stay too: without the box keys nothing can read
// Health's records or the everyday documents, and without the list of apps
// their services never start.
//
// restore-snapshot runs `zoomriya-agent carry-over OLD NEW` before the new
// volume is used, and goes back to OLD if it fails. Erase everything carries
// nothing over.
//
// | Kept as it is now | Why |
// | --- | --- |
// | The box keys and the services' settings | They open the data and the databases |
// | The list of apps, their units, pages and routes | The images are the ones of now |
// | The apps' accounts and groups | Their data belongs to those numbers |
// | The backup's drive and key | The nightly backup goes on |
// | The box's certificate authority | Nobody has to trust the box again |
// | What may reach the internet | A blocked app stays blocked |
//
// Everything else is the restored OS's.
package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

// carried: kept from OLD, by pattern; what NEW has in its place goes.
var carried = []string{
	"etc/zoomriya/*.key",
	"etc/zoomriya/*.env",
	appsByHandDir,
	appRoutesDir,
	"etc/zoomriya/backup.d",
	tlsDir,
	internetState,
	appsState,
	appsDir,
	backupConfig,
	backupLast,
	tlsState,
}

// carriedIfMissing: kept only where the restored OS has none of that name (the
// OS's own come from its packages).
var carriedIfMissing = []string{outboundDir + "/*.json"}

// The accounts' files, in the order they are put together: a user's group
// first. idField: where the number is (none in the shadow files).
var accountFiles = []struct {
	name    string
	idField int
}{{"etc/group", 2}, {"etc/gshadow", -1}, {"etc/passwd", 2}, {"etc/shadow", -1}}

// carryOverMain is `zoomriya-agent carry-over OLD NEW`.
func carryOverMain(from, to string) int {
	if err := carryOver(from, to); err != nil {
		fmt.Fprintln(os.Stderr, "Couldn't keep the apps and their keys:", err)
		return 1
	}
	return 0
}

func carryOver(from, to string) error {
	// Only the files are read: nothing is asked of the running services.
	old := &Agent{Root: from}
	patterns := carried
	apps, err := old.loadApps()
	if err != nil {
		// A damaged list isn't worth keeping: the restored OS has the list from
		// its time, which is how an admin gets a readable one back.
		fmt.Fprintln(os.Stderr, "The list of apps can't be read, so the restore point's is used:", err)
		patterns = keep(patterns, func(p string) bool { return p != appsState && p != appsDir })
	}
	if err := carryAccounts(from, to); err != nil {
		return err
	}
	for _, pattern := range patterns {
		if err := carryMatches(from, to, pattern, true); err != nil {
			return err
		}
	}
	for _, pattern := range carriedIfMissing {
		if err := carryMatches(from, to, pattern, false); err != nil {
			return err
		}
	}
	units := map[string]bool{}
	for id, app := range apps {
		for _, u := range app.Releases[app.Active].Units {
			units[u] = true
		}
		if app.Releases[app.Active].Pages {
			if err := carry(from, to, filepath.Join(appPagesRoot, id)); err != nil {
				return err
			}
		}
	}
	for _, app := range old.appsByHand() {
		for _, u := range append(slices.Clone(app.Units), app.Uses...) {
			units[unitFile(u)] = true
		}
		for _, p := range append(slices.Clone(app.Files), app.Data...) {
			p = strings.TrimPrefix(p, "/")
			// The data and the images are on their own volumes.
			if !strings.HasPrefix(p, "data/") && !strings.HasPrefix(p, machinesDir+"/") {
				if err := carry(from, to, p); err != nil {
					return err
				}
			}
		}
	}
	return carryUnits(from, to, units)
}

func carryMatches(from, to, pattern string, replace bool) error {
	found, err := filepath.Glob(filepath.Join(from, pattern))
	if err != nil {
		return err
	}
	for _, path := range found {
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		if !replace {
			if _, err := os.Lstat(filepath.Join(to, rel)); err == nil {
				continue
			}
		}
		if err := carry(from, to, rel); err != nil {
			return err
		}
	}
	return nil
}

// carry copies one file, link or folder, with its owners and modes, over what
// is there. What OLD doesn't have is left.
func carry(from, to, rel string) error {
	src, dest := filepath.Join(from, rel), filepath.Join(to, rel)
	if _, err := os.Lstat(src); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	if err := carryParents(from, to, filepath.Dir(rel)); err != nil {
		return err
	}
	if err := os.RemoveAll(dest); err != nil {
		return err
	}
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		within, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		return carryOne(path, filepath.Join(dest, within), d)
	})
}

// carryParents makes the folders above it that NEW doesn't have, as OLD's.
func carryParents(from, to, rel string) error {
	if rel == "." || rel == "/" {
		return nil
	}
	if _, err := os.Stat(filepath.Join(to, rel)); err == nil {
		return nil
	}
	if err := carryParents(from, to, filepath.Dir(rel)); err != nil {
		return err
	}
	src := filepath.Join(from, rel)
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	return carryOne(src, filepath.Join(to, rel), fs.FileInfoToDirEntry(info))
}

func carryOne(src, dest string, d fs.DirEntry) error {
	info, err := d.Info()
	if err != nil {
		return err
	}
	switch {
	case info.IsDir():
		if err := os.Mkdir(dest, 0o700); err != nil {
			return err
		}
	case info.Mode()&fs.ModeSymlink != 0:
		target, err := os.Readlink(src)
		if err != nil {
			return err
		}
		if err := os.Symlink(target, dest); err != nil {
			return err
		}
	case info.Mode().IsRegular():
		if err := carryFile(src, dest); err != nil {
			return err
		}
	default:
		return nil // sockets and pipes
	}
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		if err := os.Lchown(dest, int(st.Uid), int(st.Gid)); err != nil {
			return err
		}
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		return nil
	}
	return os.Chmod(dest, info.Mode().Perm()|info.Mode()&(fs.ModeSetgid|fs.ModeSticky))
}

func carryFile(src, dest string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if err == nil {
		err = out.Sync()
	}
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	return err
}

// carryUnits copies the apps' unit files and drop-ins, and the links that
// start them (<target>.wants/…).
func carryUnits(from, to string, units map[string]bool) error {
	for u := range units {
		for _, name := range []string{u, u + ".d"} {
			if err := carry(from, to, filepath.Join(unitDir, name)); err != nil {
				return err
			}
		}
	}
	for _, kind := range []string{"*.wants/*", "*.requires/*"} {
		links, err := filepath.Glob(filepath.Join(from, unitDir, kind))
		if err != nil {
			return err
		}
		for _, link := range links {
			if !units[unitFile(filepath.Base(link))] {
				continue
			}
			rel, err := filepath.Rel(from, link)
			if err != nil {
				return err
			}
			if err := carry(from, to, rel); err != nil {
				return err
			}
		}
	}
	return nil
}

// carryAccounts adds the services' accounts and groups the restored OS doesn't
// have, with the numbers they have now: the apps' data belongs to those. A
// number the restored OS gave to another account stops the restore, before
// one app could read another's data.
func carryAccounts(from, to string) error {
	added := map[string]bool{} // names added to passwd and group
	for _, file := range accountFiles {
		oldLines, err := readLines(filepath.Join(from, file.name))
		if err != nil {
			return err
		}
		path := filepath.Join(to, file.name)
		newLines, err := readLines(path)
		if err != nil {
			return err
		}
		have, taken := map[string][]string{}, map[string]string{}
		for _, line := range newLines {
			f := strings.Split(line, ":")
			have[f[0]] = f
			if file.idField >= 0 && len(f) > file.idField {
				taken[f[file.idField]] = f[0]
			}
		}
		changed := false
		for _, line := range oldLines {
			f := strings.Split(line, ":")
			mine, there := have[f[0]]
			if file.idField < 0 { // gshadow, shadow: only for those added
				if added[file.name+f[0]] && !there {
					newLines, changed = append(newLines, line), true
				}
				continue
			}
			if len(f) <= file.idField {
				continue
			}
			id := f[file.idField]
			if !appAccount(f[0]) {
				continue // the OS's own
			}
			if there {
				if mine[file.idField] != id {
					return fmt.Errorf("the account %s has another number in the restored OS", f[0])
				}
				continue
			}
			if other := taken[id]; other != "" {
				return fmt.Errorf("the number of the account %s belongs to %s in the restored OS", f[0], other)
			}
			newLines, changed = append(newLines, line), true
			added[map[string]string{"etc/group": "etc/gshadow", "etc/passwd": "etc/shadow"}[file.name]+f[0]] = true
		}
		if file.name == "etc/group" || file.name == "etc/gshadow" {
			if carryMembers(oldLines, newLines) {
				changed = true
			}
		}
		if !changed {
			continue
		}
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		owner := ownerOf(path)
		if err := writeFileAtomic(path, []byte(strings.Join(newLines, "\n")+"\n"), info.Mode().Perm()); err != nil {
			return err
		}
		if err := os.Chown(path, owner[0], owner[1]); err != nil {
			return err
		}
	}
	return nil
}

// carryMembers keeps who is in the groups both have (the last field of group
// and gshadow): an app's account may read the certificates through one.
func carryMembers(oldLines, newLines []string) bool {
	members := map[string][]string{}
	for _, line := range oldLines {
		if f := strings.Split(line, ":"); len(f) == 4 && f[3] != "" {
			members[f[0]] = strings.Split(f[3], ",")
		}
	}
	changed := false
	for i, line := range newLines {
		f := strings.Split(line, ":")
		if len(f) != 4 {
			continue
		}
		have := keep(strings.Split(f[3], ","), func(m string) bool { return m != "" })
		before := len(have)
		for _, m := range members[f[0]] {
			// People's own rights (sudo) are the restored OS's to give.
			if appAccount(m) && !slices.Contains(have, m) {
				have = append(have, m)
			}
		}
		if len(have) != before {
			f[3], changed = strings.Join(have, ","), true
			newLines[i] = strings.Join(f, ":")
		}
	}
	return changed
}

func readLines(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return keep(strings.Split(string(data), "\n"), func(l string) bool { return l != "" }), nil
}
