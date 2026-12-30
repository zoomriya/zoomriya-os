// Restoring a backup (design §6.10, Box Desktop: Storage Manager ›
// Backups › Bring a backup back), once the apps are installed: never in the
// first setup.
//
// The admin plugs the drive in, picks a backup, and types the backup key.
// "check" opens it and says what would come back: each part, whether its app
// is installed (if not, App Center first) and new enough, and the admins in
// it. "restore" (with the password again) runs as zoomriya-restore: for each
// part, ZOOMRIYA ID first, stop it, open its archive, put its data folder and
// its listed files together (each checked against its SHA-256, from the copy on
// the drive, its older versions or Deleted), load its databases beside the
// ones there now, and only when all of that worked, swap them in and start it
// again. Anything that fails, up to its start, leaves the box with what it had.
//
// The accounts come back as they were: every password, second sign-in step
// and signed-in device; the admin made at the first setup goes. An admin who
// forgot their old password names their account and a new one: the backup
// key proves the backup is theirs, as the setup code does at the box. Every
// restore is in the accounts' activity and on the bell.
package main

import (
	"archive/tar"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
)

// What a restore would do with one part of a backup.
type RestorePart struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Version   string `json:"version"`
	Installed string `json:"installed"`
	// "ready", "not-installed" (App Center first), "update-first" (the
	// backup is from a newer version than the one installed) or
	// "other-install" (App Center's on one box, by hand on the other: their
	// data is kept in different folders).
	State string `json:"state"`
	// Copies: files it has on the drive as they are (photos, documents).
	Copies int `json:"copies"`
}

type restoreAccount struct {
	Username string `json:"username"`
	Name     string `json:"name"`
}

// The restore's request, kept for its unit in a root-only file, never on a
// command line.
type restoreOrder struct {
	Device   string   `json:"device"`
	FSType   string   `json:"fstype"`
	Set      string   `json:"set"`
	Key      string   `json:"key"`
	Include  []string `json:"include"`
	Username string   `json:"username,omitempty"`
	Password string   `json:"password,omitempty"`
	By       string   `json:"by"`
}

// openSet: a backup on a mounted drive, once the key is checked.
func openSet(root, name string, key []byte) (BackupSet, error) {
	if err := keyMatches(root, key); err != nil {
		return BackupSet{}, err
	}
	for _, set := range readBackupSets(root) {
		if set.Name == name {
			return set, nil
		}
	}
	return BackupSet{}, refuse("That backup isn't on the drive any more.")
}

func (a *Agent) restoreParts(set BackupSet) ([]RestorePart, error) {
	apps := map[string]backupPart{}
	installed, err := a.backupApps()
	if err != nil {
		return nil, err
	}
	for _, p := range installed {
		apps[p.ID] = p
	}
	parts := []RestorePart{}
	for _, p := range set.Parts {
		rp := RestorePart{ID: p.ID, Name: p.Name, Version: p.Version, Copies: p.Copies, State: "ready"}
		if p.ID == idPart {
			rp.Installed = "built in"
		} else if app, ok := apps[p.ID]; !ok {
			rp.State = "not-installed"
		} else {
			rp.Installed = app.Version
			if app.ByHand != p.ByHand {
				rp.State = "other-install"
			} else if compareVersions(p.Version, app.Version) > 0 {
				rp.State = "update-first"
			}
		}
		parts = append(parts, rp)
	}
	return parts, nil
}

func (a *Agent) restoreCheck(device, name, typed string) (Response, error) {
	if job := a.runningBackupJob(); job != nil {
		return nil, refuse("Wait for the %s to finish first.", job.Action)
	}
	if !setPattern.MatchString(name) {
		return nil, refuse("Which backup?")
	}
	key, err := parseBackupKey(typed)
	if err != nil {
		return nil, refuse("That isn't a backup key: it's 24 letters and digits, like 7KQ2-M9XA-….")
	}
	drive, err := a.findBackupDrive(device)
	if err != nil {
		return nil, err
	}
	var resp Response
	err = a.withBackupDrive(drive.Device, drive.FSType, false, func(dir string) error {
		root := filepath.Join(dir, backupFolder)
		set, err := openSet(root, name, key)
		if err != nil {
			return err
		}
		accounts := []restoreAccount{}
		if sealed, err := os.ReadFile(filepath.Join(root, backupSets, name, "accounts.zbak")); err == nil {
			if plain, err := openBytes(key, sealed); err == nil {
				_ = json.Unmarshal(plain, &accounts)
			}
		}
		parts, err := a.restoreParts(set)
		if err != nil {
			return err
		}
		resp = Response{"backup": set, "parts": parts, "accounts": accounts,
			"same_box": set.Box != "" && set.Box == a.serial()}
		return nil
	})
	return resp, err
}

func (a *Agent) restoreStart(req Request) (Response, error) {
	if job := a.runningBackupJob(); job != nil {
		return nil, refuse("Wait for the %s to finish first.", job.Action)
	}
	order := restoreOrder{Device: deref(req.Device), Set: deref(req.Name), Key: deref(req.Key), By: req.By}
	check, err := a.restoreCheck(order.Device, order.Set, order.Key)
	if err != nil {
		return nil, err
	}
	parts := check["parts"].([]RestorePart)
	ready := map[string]RestorePart{}
	for _, p := range parts {
		ready[p.ID] = p
	}
	include := req.Include
	if len(include) == 0 {
		for _, p := range parts {
			if p.State == "ready" {
				include = append(include, p.ID)
			}
		}
	}
	for _, id := range include {
		p, ok := ready[id]
		switch {
		case !ok:
			return nil, refuse("That backup has no %s.", id)
		case p.State == "not-installed":
			return nil, refuse("Install %s from App Center first, then restore its backup.", p.Name)
		case p.State == "other-install":
			return nil, refuse("%s is installed another way than on the box this backup is from, so it can't be restored here.", p.Name)
		case p.State == "update-first":
			return nil, refuse("The backup of %s is from version %s: update it to that version or newer first.", p.Name, p.Version)
		}
	}
	if len(include) == 0 {
		return nil, refuse("There's nothing in that backup to restore yet: install its apps first.")
	}
	if !contains(include, idPart) && !check["same_box"].(bool) {
		return nil, refuse("Restore the accounts (ZOOMRIYA ID) too: this box's accounts aren't the ones in the backup.")
	}
	order.Include = include
	if req.Username != nil || req.Password != nil {
		if !contains(include, idPart) {
			return nil, refuse("A new password comes with restoring the accounts.")
		}
		order.Username, order.Password = strings.TrimSpace(deref(req.Username)), deref(req.Password)
		known := false
		for _, account := range check["accounts"].([]restoreAccount) {
			known = known || account.Username == order.Username
		}
		if !known {
			return nil, refuse("There's no admin called %s in that backup.", order.Username)
		}
		if n := utf8.RuneCountInString(order.Password); n < minPassword || n > 256 || strings.ContainsAny(order.Password, "\r\n") {
			return nil, refuse("The password must be %d to 256 characters.", minPassword)
		}
		// Asked now: refused after the restore, they'd be left without it.
		if err := a.idRun(order.Password, "app.password_rules", order.Username); isWeakPassword(err) {
			return nil, refuse(weakPassword)
		}
	}
	drive, err := a.findBackupDrive(order.Device)
	if err != nil {
		return nil, err
	}
	order.FSType = drive.FSType
	data, _ := json.Marshal(order)
	if err := os.MkdirAll(filepath.Dir(a.path(restoreSecrets)), 0o755); err != nil {
		return nil, err
	}
	if err := writeFileAtomic(a.path(restoreSecrets), data, 0o600); err != nil {
		return nil, err
	}
	set := check["backup"].(BackupSet)
	a.writeBackupJob(BackupJob{Action: "restore", Step: "Starting", By: req.By, From: set.Date,
		Started: a.now().UTC().Format(time.RFC3339), Problems: []string{}})
	if _, err := a.Run("systemd-run", "--quiet", "--collect", "--unit="+restoreUnit, "--property=Type=oneshot",
		"--description=Restore a ZOOMRIYA backup", "--", agentPath, "backup-job", "restore"); err != nil {
		_ = os.Remove(a.path(restoreSecrets))
		_ = os.Remove(a.path(backupJobFile))
		return nil, err
	}
	return a.backups(), nil
}

// runRestore is the restore's unit.
func (a *Agent) runRestore() error {
	job := BackupJob{Action: "restore", Problems: []string{}}
	if asked := a.readBackupJob(backupJobFile); asked != nil {
		job.By, job.From = asked.By, asked.From
	}
	job.Started = a.now().UTC().Format(time.RFC3339)
	step := func(s string) {
		job.Step = s
		a.writeBackupJob(job)
	}
	finish := func(err error) error {
		job.Done, job.Ended, job.Step = true, a.now().UTC().Format(time.RFC3339), ""
		job.OK = err == nil && len(job.Problems) == 0
		if err != nil {
			job.Error = err.Error()
			var r errRequest
			if !errors.As(err, &r) {
				job.Error = "The backup wasn't restored: " + err.Error()
			}
			a.notify("backup", "error", job.Error)
		}
		a.writeBackupJob(job)
		a.recordOSFiles()
		NewJournal().Record(AuditEntry{Op: "backup-restore", By: job.By, Detail: job.From,
			Result: map[bool]string{true: "restored", false: "failed"}[job.OK]})
		return err
	}
	step("Starting")
	back := 0
	data, err := os.ReadFile(a.path(restoreSecrets))
	_ = os.Remove(a.path(restoreSecrets))
	var order restoreOrder
	if err != nil || json.Unmarshal(data, &order) != nil {
		return finish(refuse("The restore was asked for, but what to restore was lost. Try again."))
	}
	key, err := parseBackupKey(order.Key)
	if err != nil {
		return finish(err)
	}
	stage := a.path(backupStage)
	_ = os.RemoveAll(stage)
	if err := os.MkdirAll(stage, 0o711); err != nil {
		return finish(err)
	}
	defer os.RemoveAll(stage)

	err = a.withBackupDrive(order.Device, order.FSType, false, func(dir string) error {
		root := filepath.Join(dir, backupFolder)
		set, err := openSet(root, order.Set, key)
		if err != nil {
			return err
		}
		job.From = set.Date
		// ZOOMRIYA ID first: every app's data names its accounts.
		ordered := []BackupSetPart{}
		for _, p := range set.Parts {
			if p.ID == idPart && contains(order.Include, p.ID) {
				ordered = append([]BackupSetPart{p}, ordered...)
			} else if contains(order.Include, p.ID) {
				ordered = append(ordered, p)
			}
		}
		for _, p := range ordered {
			step("Restoring " + p.Name)
			if err := a.restorePart(p, root, filepath.Join(root, backupSets, set.Name), key); err != nil {
				if p.ID == idPart {
					return refuse("The accounts couldn't be restored (%s), so nothing else was.", err.Error())
				}
				job.Problems = append(job.Problems, fmt.Sprintf("%s: %s", p.Name, err.Error()))
				continue
			}
			back++
			if p.ID == idPart {
				job.AccountsIn = true
				a.writeBackupJob(job)
			}
		}
		return nil
	})
	if err != nil {
		return finish(err)
	}
	when := job.From
	if t, err := time.Parse(time.RFC3339, job.From); err == nil {
		when = t.Local().Format("2 January 2006")
	}
	if job.AccountsIn {
		if order.Username != "" {
			step("Giving " + order.Username + " a new password")
			if err := a.idRun(order.Password, "app.recover_admin", order.Username); err != nil {
				job.Problems = append(job.Problems, fmt.Sprintf(
					"%s's new password wasn't set: sign in with the old one, or use Can't sign in? at the box.", order.Username))
			}
		}
		_ = a.idRun("", "app.restored", "--date", when, "--by", order.By)
	}
	if back > 0 {
		// Every member is told in the apps: what they added since isn't there.
		note, _ := json.Marshal(restoredFrom{From: job.From, At: a.now().UTC().Format(time.RFC3339)})
		_ = writeFileAtomic(a.path(restoredFile), note, 0o600)
		a.publishBackups()
	}
	a.notify("backup", "warning", fmt.Sprintf("This box was restored from the backup of %s by %s.", when, order.By))
	return finish(nil)
}

// idRun runs one of ZOOMRIYA ID's commands as its own account, with input on
// standard input (a password never shows in the list of processes).
func (a *Agent) idRun(input string, module string, args ...string) error {
	runInput := a.RunInput
	if runInput == nil {
		runInput = runWithInput
	}
	_, err := runInput(input, "systemd-run", append([]string{"--quiet", "--pipe", "--wait", "--collect",
		"--property=User=zoomriya-id", "--property=EnvironmentFile=/etc/zoomriya/id.env",
		"--property=WorkingDirectory=/opt/zoomriya/id/backend",
		"--", idPython, "-m", module}, args...)...)
	return err
}

// restorePart brings one part back. Its folders, databases and box keys are
// put together beside the current ones first, and swapped in only once all of
// it read back right; if the part then doesn't start, they are swapped back.
func (a *Agent) restorePart(p BackupSetPart, root, setDir string, key []byte) error {
	part, err := a.currentPart(p.ID)
	if err != nil {
		return err
	}
	if part.ByHand != p.ByHand {
		return refuse("it's installed another way than on the box this backup is from")
	}
	archive, err := openParts(filepath.Join(setDir, p.ID+".zbak"))
	if err != nil {
		return refuse("its backup isn't complete on the drive")
	}
	defer archive.Close()
	opened, err := newOpenReader(archive, key)
	if err != nil {
		return refuse("its backup isn't readable")
	}

	// Each folder is put together beside the one there now.
	folders := []*restoreFolder{}
	for _, t := range part.trees() {
		target := a.path(t.Dir)
		f := &restoreFolder{prefix: t.Prefix + "/", target: target, fresh: target + ".restoring",
			owner: ownerOf(target), topUID: -1, topGID: -1}
		_ = os.RemoveAll(f.fresh)
		if err := os.MkdirAll(f.fresh, 0o700); err != nil {
			return err
		}
		defer os.RemoveAll(f.fresh)
		folders = append(folders, f)
	}

	// Stopped first, so nothing writes while it's brought back.
	a.stopPart(part)
	started := false
	defer func() {
		if !started {
			_ = a.startPart(part)
		}
	}()

	listed := []listedFile{}
	dumps := map[string]string{}
	keys := map[string][]byte{}
	tr := tar.NewReader(opened)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			if errors.Is(err, errWrongKey) {
				return refuse("its backup was changed or is damaged")
			}
			return refuse("its backup isn't readable")
		}
		switch {
		case h.Name == "files.json":
			if err := json.NewDecoder(tr).Decode(&listed); err != nil {
				return refuse("its list of files isn't readable")
			}
		case strings.HasPrefix(h.Name, "databases/") && strings.HasSuffix(h.Name, ".dump"):
			db := strings.TrimSuffix(strings.TrimPrefix(h.Name, "databases/"), ".dump")
			if !contains(part.Databases, db) {
				continue
			}
			folder := filepath.Join(a.path(backupStage), db)
			if err := os.MkdirAll(folder, 0o700); err != nil {
				return err
			}
			file := filepath.Join(folder, db+".dump")
			if err := writeFrom(tr, file, 0o600); err != nil {
				return err
			}
			_, _ = a.Run("chown", "-R", "postgres", folder)
			dumps[db] = file
		case strings.HasPrefix(h.Name, "keys/") && contains(boxKeyNames(p.ID), strings.TrimPrefix(h.Name, "keys/")):
			// The backup's box key replaces the new box's: the data coming
			// back was sealed with it.
			data, err := io.ReadAll(io.LimitReader(tr, 4096))
			if err != nil {
				return refuse("its backup was changed or is damaged")
			}
			keys[strings.TrimPrefix(h.Name, "keys/")] = data
		default:
			for _, f := range folders {
				if h.Name == f.prefix {
					f.topUID, f.topGID, f.found = h.Uid, h.Gid, true
					_ = os.Chmod(f.fresh, os.FileMode(h.Mode).Perm())
				} else if rel, ok := strings.CutPrefix(h.Name, f.prefix); ok {
					if !safeRelative(strings.TrimSuffix(rel, "/")) {
						return refuse("its backup names a file outside its folder")
					}
					if err := extractEntry(tr, h, f.fresh, filepath.Join(f.fresh, filepath.FromSlash(rel)), mapOwner(h, f.topUID, f.topGID, f.owner)); err != nil {
						return err
					}
				}
			}
		}
	}
	if _, err := io.Copy(io.Discard, opened); err != nil {
		return refuse("its backup was changed or is damaged")
	}

	// A folder that isn't in the backup keeps what it has.
	folders = keep(folders, func(f *restoreFolder) bool { return f.found })

	// Its files kept as they are, each checked.
	missing := 0
	for _, l := range listed {
		if !listedPathValid(l.Path) || (len(folders) == 0 && !filepath.IsAbs(l.Path)) {
			continue
		}
		// In the app's folder: into the new one. On the library drives: in
		// place, unless the same file is already there.
		dest := a.path(l.Path)
		if !filepath.IsAbs(l.Path) {
			dest = filepath.Join(folders[0].fresh, filepath.FromSlash(l.Path))
		} else {
			if sum, err := fileSHA256(dest); err == nil && sum == l.SHA256 {
				continue
			}
		}
		if !filepath.IsAbs(l.Path) && throughLink(folders[0].fresh, dest) {
			return refuse("its backup names a file outside its folder")
		}
		owner := ownerOf(nearestFolder(filepath.Dir(dest)))
		if !restoreCopy(root, l, dest) {
			missing++
			continue
		}
		_ = os.Lchown(dest, owner[0], owner[1])
		_ = os.Chmod(dest, 0o640)
	}
	if missing > 0 {
		return refuse("%d of its files aren't on the drive any more", missing)
	}

	// Loaded beside the databases there now: a damaged dump or a full disk
	// stops here, with nothing changed.
	for _, db := range part.Databases {
		file, ok := dumps[db]
		if !ok {
			return refuse("its database %s isn't in the backup", db)
		}
		defer a.dropDatabase(db + dbRestoring)
		if err := a.loadDatabase(db, file); err != nil {
			return err
		}
	}

	// All of it is good: swapped in, each step with the way back.
	var undo []func()
	back := func() {
		for _, step := range slices.Backward(undo) {
			step()
		}
	}
	for _, db := range part.Databases {
		if err := a.swapDatabase(db); err != nil {
			back()
			return err
		}
		undo = append(undo, func() { a.unswapDatabase(db) })
	}
	for _, f := range folders {
		before := f.target + ".before-restore"
		_ = os.RemoveAll(before)
		had := false
		if _, err := os.Lstat(f.target); err == nil {
			if err := os.Rename(f.target, before); err != nil {
				back()
				return err
			}
			had = true
		}
		undo = append(undo, func() {
			_ = os.RemoveAll(f.target)
			if had {
				_ = os.Rename(before, f.target)
			}
		})
		if err := os.Rename(f.fresh, f.target); err != nil {
			back()
			return err
		}
		_ = os.Chown(f.target, f.owner[0], f.owner[1])
	}
	// The box keys last: until here, the ones there open what is there.
	for name, data := range keys {
		undoKey, err := a.replaceKey(name, data)
		if err != nil {
			back()
			return refuse("its box key couldn't be restored")
		}
		undo = append(undo, undoKey)
	}
	if err := a.startPart(part); err != nil {
		a.stopPart(part)
		back()
		return refuse("it didn't start with the backup's data, so it has the data from before again")
	}
	started = true
	for _, db := range part.Databases {
		a.dropDatabase(db + dbBefore)
	}
	for _, f := range folders {
		_ = os.RemoveAll(f.target + ".before-restore")
	}
	return nil
}

// replaceKey puts the backup's box key in the place of this box's, which it
// can put back.
func (a *Agent) replaceKey(name string, data []byte) (undo func(), err error) {
	path := a.path(filepath.Join(boxKeysDir, name))
	owner := ownerOf(path)
	old, err := os.ReadFile(path)
	missing := errors.Is(err, os.ErrNotExist)
	if missing {
		owner = ownerOf(a.path(boxKeysDir))
	} else if err != nil {
		return nil, err
	}
	put := func(data []byte) error {
		if err := writeFileAtomic(path, data, 0o400); err != nil {
			return err
		}
		return os.Chown(path, owner[0], owner[1])
	}
	undo = func() {
		if missing {
			_ = os.Remove(path)
		} else {
			_ = put(old)
		}
	}
	if err := put(data); err != nil {
		undo()
		return nil, err
	}
	return undo, nil
}

// restoreFolder is one folder of a part coming back.
type restoreFolder struct {
	prefix, target, fresh string
	owner                 [2]int // this box's owner of it
	topUID, topGID        int    // the backup's
	found                 bool   // it's in the backup
}

// currentPart: the part as this box has it now.
func (a *Agent) currentPart(id string) (backupPart, error) {
	if id == idPart {
		return backupPart{ID: idPart, Name: "ZOOMRIYA ID", Data: idDataDir, Databases: []string{idDatabase}}, nil
	}
	installed, err := a.backupApps()
	if err != nil {
		return backupPart{}, err
	}
	for _, part := range installed {
		if part.ID == id {
			return part, nil
		}
	}
	return backupPart{}, refuse("it isn't installed")
}

// stopPart: a hand-installed app's units stop all together, its migration
// too, so it runs again on the database that comes back.
func (a *Agent) stopPart(part backupPart) {
	switch {
	case part.Release != nil:
		a.stopRelease(*part.Release)
	case part.ByHand:
		if len(part.Units) > 0 {
			_, _ = a.Run("systemctl", append([]string{"stop"}, part.Units...)...)
		}
	default:
		_, _ = a.Run("systemctl", "stop", idService)
	}
}

func (a *Agent) startPart(part backupPart) error {
	switch {
	case part.Release != nil:
		return a.startRelease(part.ID, *part.Release)
	case part.ByHand:
		if len(part.Units) == 0 {
			return nil
		}
		_, err := a.Run("systemctl", append([]string{"start"}, part.Units...)...)
		return err
	}
	_, err := a.Run("systemctl", "start", idService)
	return err
}

// Beside a database while it is brought back: the new one until all of it is
// in, and the old one until the part runs again.
const (
	dbRestoring = "_restoring"
	dbBefore    = "_before_restore"
)

// asPostgres runs one of PostgreSQL's programs as its own account.
func (a *Agent) asPostgres(args ...string) error {
	_, err := a.Run("runuser", append([]string{"-u", "postgres", "--"}, args...)...)
	return err
}

func (a *Agent) dropDatabase(db string) {
	_ = a.asPostgres("dropdb", "--if-exists", "--force", db)
}

func renameDatabase(from, to string) string {
	return `ALTER DATABASE "` + from + `" RENAME TO "` + to + `"`
}

// swapDatabase puts the loaded database in the place of the one there now,
// kept as <db>_before_restore: both renamed, or neither.
func (a *Agent) swapDatabase(db string) error {
	a.dropDatabase(db + dbBefore)
	if err := a.renameDatabases(db, [2]string{db, db + dbBefore}, [2]string{db + dbRestoring, db}); err != nil {
		return refuse("its database %s couldn't be put in place", db)
	}
	return nil
}

func (a *Agent) unswapDatabase(db string) {
	_ = a.renameDatabases(db, [2]string{db, db + dbRestoring}, [2]string{db + dbBefore, db})
}

// renameDatabases renames in one transaction, once nobody is connected: a
// connection left from the part just stopped would refuse it.
func (a *Agent) renameDatabases(db string, names ...[2]string) error {
	sql := "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname IN ('" + db + "', '" + db + dbRestoring + "', '" + db + dbBefore + "') AND pid <> pg_backend_pid()"
	if err := a.asPostgres("psql", "-v", "ON_ERROR_STOP=1", "-qtAc", sql); err != nil {
		return err
	}
	args := []string{"psql", "-v", "ON_ERROR_STOP=1", "--single-transaction", "-q"}
	for _, n := range names {
		args = append(args, "-c", renameDatabase(n[0], n[1]))
	}
	return a.asPostgres(args...)
}

// restoreDatabase puts a dump in the place of a database: loaded first,
// swapped after, so the one there now stays when the dump doesn't load.
func (a *Agent) restoreDatabase(db, dump string) error {
	defer a.dropDatabase(db + dbRestoring)
	if err := a.loadDatabase(db, dump); err != nil {
		return err
	}
	if err := a.swapDatabase(db); err != nil {
		return err
	}
	a.dropDatabase(db + dbBefore)
	return nil
}

// loadDatabase loads a dump into <db>_restoring, owned by the role that owns
// <db> now. Its extensions (Photos' and Myira's vector) are made first, as
// PostgreSQL's own account: only that may, and the dump is read as the owner.
func (a *Agent) loadDatabase(db, dump string) error {
	out, err := a.Run("runuser", "-u", "postgres", "--", "psql", "-qtAc",
		"SELECT pg_catalog.pg_get_userbyid(datdba) FROM pg_database WHERE datname = '"+db+"'")
	owner := strings.TrimSpace(string(out))
	if err != nil || owner == "" {
		return refuse("its database %s isn't on this box", db)
	}
	out, err = a.Run("runuser", "-u", "postgres", "--", "psql", "-d", db, "-qtAc",
		"SELECT extname FROM pg_extension WHERE extname <> 'plpgsql' ORDER BY oid")
	if err != nil {
		return refuse("its database %s couldn't be read", db)
	}
	fresh := db + dbRestoring
	steps := [][]string{
		{"dropdb", "--if-exists", "--force", fresh},
		{"createdb", "-O", owner, fresh},
	}
	for _, extension := range strings.Fields(string(out)) {
		if extensionName.MatchString(extension) {
			steps = append(steps, []string{"psql", "-d", fresh, "-v", "ON_ERROR_STOP=1", "-qc", `CREATE EXTENSION "` + extension + `"`})
		}
	}
	steps = append(steps, []string{"pg_restore", "--no-owner", "--no-comments", "--role=" + owner,
		"--exit-on-error", "--single-transaction", "-d", fresh, dump})
	for _, args := range steps {
		if err := a.asPostgres(args...); err != nil {
			return refuse("its database %s couldn't be restored", db)
		}
	}
	return nil
}

// restoreCopy finds a listed file on the drive by its SHA-256: its copy, or
// one kept in Older versions or Deleted, and copies it to dest.
func restoreCopy(root string, l listedFile, dest string) bool {
	as := filepath.FromSlash(l.As)
	candidates := []string{filepath.Join(root, as)}
	for _, kind := range []string{backupOlder, backupDeleted} {
		days, _ := os.ReadDir(filepath.Join(root, kind))
		for i := len(days) - 1; i >= 0; i-- {
			candidates = append(candidates, filepath.Join(root, kind, days[i].Name(), as))
		}
	}
	for _, c := range candidates {
		if sum, err := fileSHA256(c); err == nil && (l.SHA256 == "" || sum == l.SHA256) {
			if _, err := copyChecked(c, dest); err == nil {
				return true
			}
		}
	}
	return false
}

// nearestFolder: the folder itself, or the nearest one above it that exists.
func nearestFolder(dir string) string {
	for {
		if _, err := os.Stat(dir); err == nil || dir == filepath.Dir(dir) {
			return dir
		}
		dir = filepath.Dir(dir)
	}
}

// ownerOf: a file's owner and group, or root's when it isn't there.
func ownerOf(path string) [2]int {
	info, err := os.Stat(path)
	if err != nil {
		return [2]int{0, 0}
	}
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return [2]int{int(st.Uid), int(st.Gid)}
	}
	return [2]int{0, 0}
}

// mapOwner: the backup's owner of the app's folder becomes this box's (an
// account's number may differ on a new box); any other owner stays.
func mapOwner(h *tar.Header, topUID, topGID int, owner [2]int) [2]int {
	uid, gid := h.Uid, h.Gid
	if uid == topUID {
		uid = owner[0]
	}
	if gid == topGID {
		gid = owner[1]
	}
	return [2]int{uid, gid}
}

// throughLink: a folder on the way from root down to dest is a link. An entry
// is never written through one: it could lead anywhere on the box.
func throughLink(root, dest string) bool {
	for dir := filepath.Dir(dest); len(dir) > len(root); dir = filepath.Dir(dir) {
		if info, err := os.Lstat(dir); err == nil && info.Mode()&os.ModeSymlink != 0 {
			return true
		}
	}
	return false
}

func extractEntry(tr *tar.Reader, h *tar.Header, root, dest string, owner [2]int) error {
	if throughLink(root, dest) {
		return refuse("its backup names a file outside its folder")
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
		return err
	}
	switch h.Typeflag {
	case tar.TypeDir:
		if err := os.MkdirAll(dest, 0o700); err != nil {
			return err
		}
		_ = os.Chmod(dest, os.FileMode(h.Mode).Perm())
	case tar.TypeSymlink:
		if err := os.Symlink(h.Linkname, dest); err != nil {
			return err
		}
	case tar.TypeReg:
		if err := writeFrom(tr, dest, os.FileMode(h.Mode).Perm()); err != nil {
			return err
		}
		_ = os.Chtimes(dest, h.ModTime, h.ModTime)
	default:
		return nil
	}
	_ = os.Lchown(dest, owner[0], owner[1])
	return nil
}

func writeFrom(r io.Reader, dest string, mode os.FileMode) error {
	f, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, r)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if errors.Is(err, errWrongKey) {
		return refuse("its backup was changed or is damaged")
	}
	return err
}
