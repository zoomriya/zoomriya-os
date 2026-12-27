package main

// Apps installed by hand are in the backup like App Center's (they were left
// out until 26 December 2026): their folders, their databases, and what they
// say stays out.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newByHandFake(t *testing.T) *backupFake {
	f := newBackupFake(t)
	f.box.write(appsState, `{}`)
	f.box.write("etc/zoomriya/apps.d/photos.json", `{"id": "photos", "name": "Family Photos", "version": "1.4.0",
		"units": ["zoomriya-photos-migrate@r1.service", "zoomriya-photos-api@r1.service"],
		"data": ["/data/zoomriya/media", "/data/zoomriya/slideshows", "/data/zoomriya/uploads", "/opt/zoomriya/.env"],
		"databases": ["photos"], "backup_list": "zoomriya-photos-backup-list.service",
		"not_backed_up": ["/data/zoomriya/uploads", "/data/zoomriya/media/thumbnails"]}`)
	f.box.write("etc/zoomriya/apps.d/settings.json", `{"id": "settings", "name": "General Settings", "units": ["zoomriya-gateway.service"]}`)
	f.box.write("data/zoomriya/media/originals/ab/abcd.jpg", "a photo of Grandma")
	f.box.write("data/zoomriya/media/faces/1/2.webp", "a face")
	f.box.write("data/zoomriya/media/thumbnails/ab/abcd.webp", "small Grandma")
	f.box.write("data/zoomriya/slideshows/1.mp4", "a slideshow")
	f.box.write("data/zoomriya/uploads/half", "half an upload")
	f.box.write("data/zoomriya/media/backup/files.jsonl",
		`{"path": "originals/ab/abcd.jpg", "as": "Photos/Sarah/2026/2026-11/Grandma.jpg"}`+"\n")
	return f
}

func (f *backupFake) backUp(t *testing.T) string {
	t.Helper()
	resp, err := f.agent.Handle(Request{Op: "backups", Action: ptr("setup"), Device: ptr("/dev/sdb1"), By: "sarah"})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.agent.runBackup(); err != nil {
		t.Fatal(err)
	}
	if last := f.agent.readBackupJob(backupLast); !last.OK {
		t.Fatalf("backup %+v", last)
	}
	return resp["key"].(string)
}

func TestAppsInstalledByHandAreBackedUpAndComeBack(t *testing.T) {
	f := newByHandFake(t)
	a := f.agent
	key := f.backUp(t)

	// Box Desktop lists it with its switch; pages alone have nothing to back up.
	apps := a.backups()["apps"].([]BackupAppChoice)
	if len(apps) != 2 || apps[1].ID != "photos" || !apps[1].In {
		t.Fatalf("apps in the backup %+v", apps)
	}
	if got, _ := os.ReadFile(filepath.Join(f.drive(), "Photos/Sarah/2026/2026-11/Grandma.jpg")); string(got) != "a photo of Grandma" {
		t.Errorf("Grandma's photo on the drive: %q", got)
	}

	// The box loses it all. This box's own settings aren't the backup's.
	for _, gone := range []string{"data/zoomriya/media", "data/zoomriya/slideshows"} {
		os.RemoveAll(filepath.Join(f.box.root, gone))
	}
	f.box.write("opt/zoomriya/.env", "the new box's password")
	f.databases = map[string]string{}
	f.box.ran = nil
	if _, err := a.Handle(Request{Op: "backups", Action: ptr("restore"), Device: ptr("/dev/sdb1"), Name: ptr("2026-11-22 0400"),
		Key: ptr(key), By: "mike"}); err != nil {
		t.Fatal(err)
	}
	if err := a.runRestore(); err != nil {
		t.Fatal(err)
	}
	if job := a.readBackupJob(backupJobFile); !job.OK {
		t.Fatalf("restore %+v", job)
	}
	for rel, want := range map[string]string{
		"data/zoomriya/media/originals/ab/abcd.jpg":   "a photo of Grandma",
		"data/zoomriya/media/faces/1/2.webp":          "a face",
		"data/zoomriya/slideshows/1.mp4":              "a slideshow",
		"data/zoomriya/media/thumbnails/ab/abcd.webp": "", // made again by Photos
		"data/zoomriya/uploads/half":                  "half an upload",
		"opt/zoomriya/.env":                           "the new box's password",
	} {
		if got := f.read(rel); got != want {
			t.Errorf("%s: %q, want %q", rel, got, want)
		}
	}
	if f.databases["photos"] != "albums v1" {
		t.Errorf("databases %v", f.databases)
	}
	for _, action := range []string{"stop", "start"} {
		if !ranCommand(f.box, "systemctl "+action+" zoomriya-photos-migrate@r1.service zoomriya-photos-api@r1.service") {
			t.Errorf("its units weren't asked to %s", action)
		}
	}
}

func TestWhatTheAppsKnowOfTheBackups(t *testing.T) {
	f := newByHandFake(t)
	a := f.agent
	read := func() publicBackups {
		var p publicBackups
		if err := json.Unmarshal([]byte(f.read(backupsPublic)), &p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	a.publishBackups()
	if p := read(); p.SetUp || p.Restored != nil {
		t.Errorf("before a drive is chosen %+v", p)
	}
	key := f.backUp(t)
	off := false
	if _, err := a.Handle(Request{Op: "backups", Action: ptr("app"), Name: ptr("photos"), On: &off}); err != nil {
		t.Fatal(err)
	}
	p := read()
	if !p.SetUp || !p.LastOK || p.LastEnd == "" || !p.DriveHere || len(p.Apps) != 2 || p.Apps[1].In {
		t.Errorf("after a backup %+v", p)
	}
	for _, private := range []string{key, "Family backup", "AB12-CD34", "sarah"} {
		if strings.Contains(f.read(backupsPublic), private) {
			t.Errorf("%q is in what every app may read", private)
		}
	}
	if _, err := a.Handle(Request{Op: "backups", Action: ptr("restore"), Device: ptr("/dev/sdb1"), Name: ptr("2026-11-22 0400"),
		Key: ptr(key), By: "mike"}); err != nil {
		t.Fatal(err)
	}
	if err := a.runRestore(); err != nil {
		t.Fatal(err)
	}
	if p := read(); p.Restored == nil || p.Restored.From != "2026-11-22T04:00:00Z" {
		t.Errorf("after a restore %+v", p.Restored)
	}
}

func TestABackupFromAnotherKindOfInstallIsRefused(t *testing.T) {
	f := newByHandFake(t)
	key := f.backUp(t)
	os.Remove(filepath.Join(f.box.root, "etc/zoomriya/apps.d/photos.json"))
	f.box.write(appsState, `{"photos": {"id": "photos", "name": "Family Photos", "active": "1.4.0",
		"releases": {"1.4.0": {"version": "1.4.0"}}, "data": true, "databases": ["photos"]}}`)
	_, err := f.agent.Handle(Request{Op: "backups", Action: ptr("restore"), Device: ptr("/dev/sdb1"), Name: ptr("2026-11-22 0400"),
		Key: ptr(key), Include: []string{"id", "photos"}})
	if err == nil || !strings.Contains(err.Error(), "installed another way") {
		t.Errorf("got %v", err)
	}
}

func TestAMissingFolderFailsTheAppByName(t *testing.T) {
	f := newByHandFake(t)
	os.RemoveAll(filepath.Join(f.box.root, "data/zoomriya/slideshows"))
	f.agent.Handle(Request{Op: "backups", Action: ptr("setup"), Device: ptr("/dev/sdb1"), By: "sarah"})
	if err := f.agent.runBackup(); err != nil {
		t.Fatal(err)
	}
	last := f.agent.readBackupJob(backupLast)
	if last.OK || len(last.Problems) != 1 || !strings.Contains(last.Problems[0], "/data/zoomriya/slideshows is missing") {
		t.Errorf("last %+v", last)
	}
}
