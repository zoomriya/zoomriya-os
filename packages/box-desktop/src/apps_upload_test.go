package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// put sends body as a file (Add from file), signed in or not.
func (b *testBox) put(path, contentType, body string) (*httptest.ResponseRecorder, map[string]any) {
	b.t.Helper()
	r := httptest.NewRequest("PUT", path, strings.NewReader(body))
	r.Host, r.RemoteAddr = b.host, b.remote
	r.Header.Set("Origin", b.origin)
	r.Header.Set("Content-Type", contentType)
	if b.cookie != "" {
		r.Header.Set("Cookie", b.cookie)
	}
	if b.token != "" {
		r.Header.Set(tokenHeader, b.token)
	}
	w := httptest.NewRecorder()
	b.home.ServeHTTP(w, r)
	var answer map[string]any
	json.Unmarshal(w.Body.Bytes(), &answer)
	return w, answer
}

func TestAddFromFile(t *testing.T) {
	b := newBox(t)
	b.srv.Cfg.UploadDir = filepath.Join(t.TempDir(), "uploads")
	const url = "/api/apps/upload?name=notes-1.2.0.zapp"

	// Signed out: nothing kept.
	if w, a := b.put(url, "application/octet-stream", "pkg"); a["code"] != "signed_out" {
		t.Errorf("signed out: %d %v", w.Code, a)
	}
	b.signIn()
	for name, c := range map[string]struct{ url, kind, code string }{
		"JSON's type":   {url, "application/json", "file_only"},
		"not a package": {"/api/apps/upload?name=notes.tar", "application/octet-stream", "not_a_package"},
		"a path":        {"/api/apps/upload?name=../../x.zapp", "application/octet-stream", "not_a_package"},
		"no name":       {"/api/apps/upload", "application/octet-stream", "not_a_package"},
	} {
		if w, a := b.put(c.url, c.kind, "pkg"); a["code"] != c.code {
			t.Errorf("%s: %d %v", name, w.Code, a)
		}
	}
	if left, _ := os.ReadDir(b.srv.Cfg.UploadDir); len(left) != 0 {
		t.Errorf("kept %v", left)
	}

	// A package: kept under a random name, only box-desktop's.
	w, a := b.put(url, "application/octet-stream", "the package")
	id, _ := a["upload"].(string)
	if w.Code != 200 || len(id) != 37 || !strings.HasSuffix(id, ".zapp") || a["name"] != "notes-1.2.0.zapp" {
		t.Fatalf("upload: %d %v", w.Code, a)
	}
	path := filepath.Join(b.srv.Cfg.UploadDir, id)
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "the package" {
		t.Fatalf("kept %q %v", data, err)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", info.Mode().Perm())
	}
	// No room for it: refused before anything is kept.
	room = func(string) int64 { return 5 }
	defer func() { room = func(string) int64 { return 1 << 40 } }()
	if w, a := b.put(url, "application/octet-stream", "too big for five"); a["code"] != "no_room" {
		t.Errorf("no room: %d %v", w.Code, a)
	}
	room = func(string) int64 { return 1 << 40 }
	// Another one has another name.
	if _, a2 := b.put(url, "application/octet-stream", "again"); a2["upload"] == id {
		t.Error("the same name twice")
	}
}
