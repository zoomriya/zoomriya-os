package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// idAsked is ZOOMRIYA ID in front of fakeID, keeping what it was asked.
type idAsked struct {
	mu   sync.Mutex
	asks []*http.Request
	// over: every session is over.
	over bool
}

func (a *idAsked) find(method, path string) *http.Request {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, r := range a.asks {
		if r.Method == method && strings.HasSuffix(r.URL.Path, path) {
			return r
		}
	}
	return nil
}

func (a *idAsked) wait(t *testing.T, method, path string) *http.Request {
	t.Helper()
	for i := 0; i < 100; i++ {
		if r := a.find(method, path); r != nil {
			return r
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("ZOOMRIYA ID was never asked %s %s", method, path)
	return nil
}

const device = "0123456789abcdef0123456789abcdef"

func boxWithID(t *testing.T) (*testBox, *idAsked) {
	b := newBox(t)
	asked := &idAsked{}
	id := fakeID(t)
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.mu.Lock()
		asked.asks = append(asked.asks, r.Clone(r.Context()))
		over := asked.over
		asked.mu.Unlock()
		path := strings.TrimPrefix(r.URL.Path, "/id/api/v1")
		switch {
		case over:
			w.WriteHeader(http.StatusUnauthorized)
		case path == "/auth/me/sessions":
			json.NewEncoder(w).Encode([]any{map[string]any{"id": device, "browser": "Chrome"}})
		case r.Method == "DELETE" && path != "/users/1":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == "PATCH" && path == "/users/7":
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]any{"detail": "x", "code": "password_too_common"})
		default:
			id.Config.Handler.ServeHTTP(w, r)
		}
	}))
	t.Cleanup(front.Close)
	b.srv.ID = NewZoomriyaID(front.URL + "/id/api/v1")
	return b, asked
}

func TestZoomriyaIDHearsWhoSignsIn(t *testing.T) {
	b, asked := boxWithID(t)
	b.signIn()
	r := asked.find("POST", "/auth/login")
	if !strings.HasPrefix(r.UserAgent(), "ZOOMRIYA-Box-Desktop") || r.Header.Get("X-Forwarded-For") != "192.168.1.20" {
		t.Errorf("home: %q from %q", r.UserAgent(), r.Header.Get("X-Forwarded-For"))
	}
	b, asked = boxWithID(t)
	b.atScreen()
	b.signIn()
	r = asked.find("POST", "/auth/login")
	if r.UserAgent() != "ZOOMRIYA-Box-Screen" || r.Header.Get("X-Forwarded-For") != "" {
		t.Errorf("screen: %q from %q", r.UserAgent(), r.Header.Get("X-Forwarded-For"))
	}
}

func TestSigningOutEndsThisSessionOnly(t *testing.T) {
	b, asked := boxWithID(t)
	b.signIn()
	b.do("POST", "/api/sign-out", map[string]any{})
	r := asked.wait(t, "POST", "/auth/logout")
	c, err := r.Cookie(SessionCookie)
	if err != nil || c.Value != "idsession-ada" || r.URL.RawQuery != "" {
		t.Errorf("cookie %v (%v), query %q", c, err, r.URL.RawQuery)
	}
	// Ran out: ZOOMRIYA ID keeps the session if an app still uses it.
	b, asked = boxWithID(t)
	now := time.Now()
	b.srv.Sessions.Now = func() time.Time { return now }
	b.signIn()
	now = now.Add(31 * time.Minute)
	b.do("GET", "/api/session", nil)
	if r := asked.wait(t, "POST", "/auth/logout"); r.URL.RawQuery != "idle=true" {
		t.Errorf("ran out: query %q", r.URL.RawQuery)
	}
}

func TestDeletingAnAccountNeedsThePassword(t *testing.T) {
	b, asked := boxWithID(t)
	b.signIn()
	if _, a := b.do("DELETE", "/api/people/3", map[string]any{}); a["code"] != "password_needed" {
		t.Errorf("no password: %v", a)
	}
	if _, a := b.do("DELETE", "/api/people/3", map[string]any{"password": "wrong"}); a["code"] != "not_your_password" {
		t.Errorf("wrong password: %v", a)
	}
	if asked.find("DELETE", "/users/3") != nil {
		t.Fatal("deleted without the password")
	}
	if w, a := b.do("DELETE", "/api/people/3", map[string]any{"password": "right"}); w.Code != 200 {
		t.Fatalf("%d %v", w.Code, a)
	}
	if asked.find("DELETE", "/users/3") == nil {
		t.Error("ZOOMRIYA ID wasn't asked")
	}
	if last := b.lines[len(b.lines)-1]; last["ZOOMRIYA_OP"] != "people-delete" {
		t.Errorf("journal: %v", last)
	}
}

func TestMyDevices(t *testing.T) {
	b, asked := boxWithID(t)
	if w, _ := b.do("GET", "/api/me/sessions", nil); w.Code != 401 {
		t.Errorf("signed out: %d", w.Code)
	}
	b.signIn()
	if w, _ := b.do("GET", "/api/me/sessions", nil); w.Code != 200 || !strings.Contains(w.Body.String(), device) {
		t.Errorf("%d %s", w.Code, w.Body)
	}
	if w, _ := b.do("DELETE", "/api/me/sessions/not-one", map[string]any{}); w.Code != 400 {
		t.Errorf("not a session: %d", w.Code)
	}
	if w, _ := b.do("DELETE", "/api/me/sessions/"+device, map[string]any{}); w.Code != 200 || asked.find("DELETE", device) == nil {
		t.Errorf("signing one out: %d", w.Code)
	}
}

func TestAnEasyPasswordIsSaidByItsCode(t *testing.T) {
	b, _ := boxWithID(t)
	b.signIn()
	fields := map[string]any{"fields": map[string]any{"password": "password1", "temporary": false}, "password": "right"}
	if _, a := b.do("PATCH", "/api/people/7", fields); a["code"] != "password_too_common" {
		t.Errorf("%v", a)
	}
}

func TestASessionEndedElsewhereClosesTheDesktop(t *testing.T) {
	b, asked := boxWithID(t)
	b.signIn()
	signedIn := func() any {
		_, a := b.do("GET", "/api/session", nil)
		return a["signed_in"]
	}
	b.srv.Sessions.endOver(time.Now())
	if signedIn() != true {
		t.Fatal("signed out while ZOOMRIYA ID says it's on")
	}
	asked.mu.Lock()
	asked.over = true
	asked.mu.Unlock()
	// Nobody at it: not asked, so the session can still run out there.
	b.srv.Sessions.endOver(time.Now().Add(10 * time.Minute))
	if signedIn() != true {
		t.Fatal("asked about a sign-in nobody uses")
	}
	b.srv.Sessions.endOver(time.Now())
	if signedIn() != false {
		t.Error("still signed in after its session ended")
	}
}
