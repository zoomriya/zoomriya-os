package main

// App Center's Add from file (design §6.9): an admin chooses a .zapp on their
// computer or phone, the page sends it here as it is, and it is kept in
// UploadDir (/data/zoomriya-uploads, only box-desktop's) under a random
// name. The install that follows names that upload; the agent reads it from
// there, checks it as it checks any package, and deletes it. One never
// installed goes after a day (tmpfiles).

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"syscall"
)

// No size limit of its own (design §6.9): the room on the disk decides, less
// a margin the box keeps for itself. The request's own limit is only a
// backstop; the handler checks the room.
const (
	maxUpload = 1 << 40
	keepFree  = 2 << 30
)

// rawBodies: the requests whose body is a file, not JSON, and how big.
var rawBodies = map[string]int64{"/api/apps/upload": maxUpload}

// room: what the disk under dir can take now, keeping keepFree.
var room = func(dir string) int64 {
	var fs syscall.Statfs_t
	if syscall.Statfs(dir, &fs) != nil {
		return 0
	}
	return int64(fs.Bavail)*int64(fs.Bsize) - keepFree
}

// uploadName: a package's name as the agent accepts it.
var uploadName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,100}\.zapp$`)

func (s *Server) appsUpload(w http.ResponseWriter, r *http.Request, l Listener, se *Session) {
	name := r.URL.Query().Get("name")
	if !uploadName.MatchString(name) {
		writeProblem(w, problem(http.StatusBadRequest, "not_a_package"))
		return
	}
	if err := os.MkdirAll(s.Cfg.UploadDir, 0o700); err != nil {
		writeProblem(w, problem(http.StatusInternalServerError, "upload_failed"))
		return
	}
	free := room(s.Cfg.UploadDir)
	if r.ContentLength > free || free <= 0 {
		writeProblem(w, problem(http.StatusInsufficientStorage, "no_room"))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, free)
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		writeProblem(w, problem(http.StatusInternalServerError, "upload_failed"))
		return
	}
	id := hex.EncodeToString(b[:])
	part := filepath.Join(s.Cfg.UploadDir, id+".part")
	f, err := os.OpenFile(part, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		writeProblem(w, problem(http.StatusInternalServerError, "upload_failed"))
		return
	}
	_, err = io.Copy(f, r.Body)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(part, filepath.Join(s.Cfg.UploadDir, id+".zapp"))
	}
	if err != nil {
		_ = os.Remove(part)
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeProblem(w, problem(http.StatusInsufficientStorage, "no_room"))
			return
		}
		// A dropped connection, or a disk error: nothing kept, try again.
		writeProblem(w, problem(http.StatusBadRequest, "upload_stopped"))
		return
	}
	// The upload as the agent takes it: its file's name in UploadDir.
	writeJSON(w, http.StatusOK, map[string]string{"upload": id + ".zapp", "name": name})
}
