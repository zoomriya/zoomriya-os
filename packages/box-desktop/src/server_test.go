package main

import (
	"bufio"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeID is ZOOMRIYA ID with two people: ada, an admin (password "right"),
// and kid, who isn't. "temp" is a temporary password; "twostep" asks for a code.
func fakeID(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	body := func(r *http.Request) map[string]any {
		var b map[string]any
		json.NewDecoder(r.Body).Decode(&b)
		return b
	}
	answer := func(w http.ResponseWriter, status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(v)
	}
	login := func(w http.ResponseWriter, user string) {
		// As ZOOMRIYA ID does: the session at its own path, and one from
		// before (every app was sent it) taken away.
		http.SetCookie(w, &http.Cookie{Name: SessionCookie, Value: "idsession-" + user, Path: SessionCookiePath})
		http.SetCookie(w, &http.Cookie{Name: SessionCookie, Value: "", Path: "/", MaxAge: -1})
		answer(w, 200, map[string]any{"access_token": "token-" + user})
	}
	mux.HandleFunc("POST /id/api/v1/auth/login", func(w http.ResponseWriter, r *http.Request) {
		b := body(r)
		switch {
		case b["username"] == "ada" && b["password"] == "right", b["username"] == "kid" && b["password"] == "right",
			b["password"] == "twostep" && b["trusted_device"] == "TRUST":
			login(w, b["username"].(string))
		case b["password"] == "temp":
			answer(w, 403, map[string]any{"code": "new_password_needed"})
		case b["password"] == "twostep":
			answer(w, 403, map[string]any{"code": "second_step_needed", "ticket": "T1", "sent_to": "a•••@example.org"})
		case b["password"] == "locked":
			w.Header().Set("Retry-After", "900")
			answer(w, 429, map[string]any{})
		default:
			answer(w, 401, map[string]any{"detail": "no"})
		}
	})
	mux.HandleFunc("POST /id/api/v1/auth/login/second-step", func(w http.ResponseWriter, r *http.Request) {
		b := body(r)
		if b["code"] != "123456" {
			answer(w, 400, map[string]any{})
			return
		}
		trusted := ""
		if b["remember"] == true {
			trusted = "TRUST"
		}
		http.SetCookie(w, &http.Cookie{Name: SessionCookie, Value: "idsession-ada", Path: SessionCookiePath})
		answer(w, 200, map[string]any{"access_token": "token-ada", "trusted_device": trusted})
	})
	mux.HandleFunc("POST /id/api/v1/auth/login/second-step/resend", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "20")
		answer(w, 429, map[string]any{})
	})
	mux.HandleFunc("GET /id/api/v1/auth/me", func(w http.ResponseWriter, r *http.Request) {
		switch r.Header.Get("Authorization") {
		case "Bearer token-ada":
			answer(w, 200, map[string]any{"id": 1, "username": "ada", "display_name": "Ada", "role": "admin"})
		case "Bearer token-kid":
			answer(w, 200, map[string]any{"id": 2, "username": "kid", "role": "family"})
		default:
			answer(w, 401, map[string]any{})
		}
	})
	mux.HandleFunc("POST /id/api/v1/auth/me/confirm-password", func(w http.ResponseWriter, r *http.Request) {
		if body(r)["password"] == "right" {
			answer(w, 200, map[string]any{})
			return
		}
		answer(w, 401, map[string]any{"code": "wrong_password"})
	})
	mux.HandleFunc("POST /id/api/v1/auth/logout", func(w http.ResponseWriter, r *http.Request) { answer(w, 200, nil) })
	mux.HandleFunc("GET /id/api/v1/users", func(w http.ResponseWriter, r *http.Request) {
		answer(w, 200, []any{map[string]any{"id": 1, "username": "ada"}})
	})
	mux.HandleFunc("PATCH /id/api/v1/users/{id}", func(w http.ResponseWriter, r *http.Request) {
		answer(w, 200, map[string]any{"id": 3, "username": "bo", "display_name": "Bo"})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// fakeAgent answers every request ok, and keeps what it was asked.
type fakeAgent struct {
	mu   sync.Mutex
	seen []map[string]any
	// answers: what to answer for a request, by op (else ok).
	answers map[string]string
}

func (f *fakeAgent) last() map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.seen) == 0 {
		return nil
	}
	return f.seen[len(f.seen)-1]
}

func startAgent(t *testing.T, socket string) *fakeAgent {
	t.Helper()
	ln, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	f := &fakeAgent{}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			line, _ := bufio.NewReader(conn).ReadBytes('\n')
			var req map[string]any
			json.Unmarshal(line, &req)
			f.mu.Lock()
			f.seen = append(f.seen, req)
			answer, ok := f.answers[req["op"].(string)]
			f.mu.Unlock()
			if !ok {
				answer = `{"ok":true,"op":"` + req["op"].(string) + `"}`
			}
			conn.Write([]byte(answer + "\n"))
			conn.Close()
		}
	}()
	return f
}

type testBox struct {
	t      *testing.T
	srv    *Server
	agent  *fakeAgent
	lines  []map[string]string
	home   http.Handler
	screen http.Handler
	laptop http.Handler
	cookie string
	token  string
	side   Listener
	remote string
	host   string
	origin string
}

func newBox(t *testing.T) *testBox {
	t.Helper()
	dir := t.TempDir()
	id := fakeID(t)
	socket := filepath.Join(dir, "agent.sock")
	b := &testBox{t: t}
	b.agent = startAgent(t, socket)
	srv, err := NewServer(Config{
		TLSAddr: ":7443", ScreenAddr: "127.0.0.1:7444", CertsDir: filepath.Join(dir, "certs"),
		AdminDir: filepath.Join(dir, "admin"), IDAPI: id.URL + "/id/api/v1", Agent: socket,
		SetupDone: filepath.Join(dir, "setup-done"), StateDir: filepath.Join(dir, "state"),
	})
	if err != nil {
		t.Fatal(err)
	}
	srv.Journal = Journal{Lines: &b.lines}
	srv.Hardware = NewFakeHardware()
	srv.Certs.names = map[string]bool{"maplehouse.zoomriya.app": true}
	b.srv = srv
	b.home, b.screen = srv.Handler(ListenerHome), srv.Handler(ListenerScreen)
	b.laptop = srv.Handler(ListenerLaptop)
	b.atHome()
	return b
}

func (b *testBox) atHome() {
	b.side, b.remote, b.host = ListenerHome, "192.168.1.20:5555", "maplehouse.zoomriya.app:7443"
	b.origin = "https://" + b.host
}

func (b *testBox) atScreen() {
	b.side, b.remote, b.host = ListenerScreen, "127.0.0.1:5555", "maplehouse.zoomriya.app:7444"
	b.origin = "https://" + b.host
}

// atLaptop: a paired laptop, through connectd's socket (no address).
func (b *testBox) atLaptop() {
	b.side, b.remote, b.host = ListenerLaptop, "@", LaptopHost
	b.origin = "http://" + b.host
}

func (b *testBox) do(method, path string, body any) (*httptest.ResponseRecorder, map[string]any) {
	b.t.Helper()
	var rd *strings.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		rd = strings.NewReader(string(raw))
	} else {
		rd = strings.NewReader("")
	}
	r := httptest.NewRequest(method, path, rd)
	r.Host, r.RemoteAddr = b.host, b.remote
	if method != "GET" {
		r.Header.Set("Origin", b.origin)
		r.Header.Set("Content-Type", "application/json")
	}
	if b.cookie != "" {
		r.Header.Set("Cookie", b.cookie)
	}
	if b.token != "" {
		r.Header.Set(tokenHeader, b.token)
	}
	w := httptest.NewRecorder()
	switch b.side {
	case ListenerScreen:
		b.screen.ServeHTTP(w, r)
	case ListenerLaptop:
		b.laptop.ServeHTTP(w, r)
	default:
		b.home.ServeHTTP(w, r)
	}
	var answer map[string]any
	json.Unmarshal(w.Body.Bytes(), &answer)
	return w, answer
}

func (b *testBox) signIn() {
	b.t.Helper()
	w, a := b.do("POST", "/api/sign-in", map[string]string{"username": "ada", "password": "right"})
	if w.Code != 200 || a["signed_in"] != true {
		b.t.Fatalf("sign-in: %d %v", w.Code, a)
	}
	b.cookie = strings.SplitN(w.Header().Get("Set-Cookie"), ";", 2)[0]
	b.token = a["token"].(string)
}

func TestSignInSetsAStrictCookie(t *testing.T) {
	b := newBox(t)
	w, a := b.do("POST", "/api/sign-in", map[string]string{"username": "ada", "password": "right"})
	if w.Code != 200 || a["member"].(map[string]any)["name"] != "Ada" {
		t.Fatalf("%d %v", w.Code, a)
	}
	c := w.Header().Get("Set-Cookie")
	for _, want := range []string{"__Host-box-desktop=", "Path=/", "HttpOnly", "Secure", "SameSite=Strict"} {
		if !strings.Contains(c, want) {
			t.Errorf("cookie %q lacks %q", c, want)
		}
	}
	if len(b.lines) != 1 || b.lines[0]["MESSAGE"] != "ada signed in from 192.168.1.20" {
		t.Errorf("journal: %v", b.lines)
	}
	if strings.Contains(w.Body.String(), "token-ada") || strings.Contains(w.Body.String(), "idsession") {
		t.Error("ZOOMRIYA ID's token reached the page's script")
	}
	// ZOOMRIYA ID's session cookie, for the apps in Box Desktop's windows: at
	// its own path only, so no app's server (nor this one) is ever sent it.
	handed := false
	for _, c := range w.Result().Cookies() {
		if c.Name != SessionCookie {
			continue
		}
		if c.Value == "idsession-ada" && c.Path == SessionCookiePath && c.HttpOnly && c.Secure {
			handed = true
		} else if c.Value != "" || c.MaxAge >= 0 {
			t.Errorf("ZOOMRIYA ID's session cookie was set outside its path: %v", c)
		}
	}
	if !handed {
		t.Errorf("ZOOMRIYA ID's session cookie wasn't passed on: %v", w.Header()["Set-Cookie"])
	}
}

func TestSignInRefusals(t *testing.T) {
	b := newBox(t)
	for password, code := range map[string]string{
		"wrong": "wrong_password", "temp": "new_password_needed", "twostep": "second_step_needed", "locked": "locked",
	} {
		_, a := b.do("POST", "/api/sign-in", map[string]string{"username": "ada", "password": password})
		if a["code"] != code {
			t.Errorf("%s: %v, want %s", password, a, code)
		}
	}
	_, a := b.do("POST", "/api/sign-in", map[string]string{"username": "kid", "password": "right"})
	if a["code"] != "not_admin" {
		t.Errorf("not an admin: %v", a)
	}
}

func TestSecondStep(t *testing.T) {
	b := newBox(t)
	_, a := b.do("POST", "/api/sign-in", map[string]string{"username": "ada", "password": "twostep"})
	if a["ticket"] != "T1" {
		t.Fatalf("%v", a)
	}
	_, a = b.do("POST", "/api/sign-in/code", map[string]string{"ticket": "T1", "code": "000000"})
	if a["code"] != "wrong_code" {
		t.Errorf("%v", a)
	}
	if last := b.lines[len(b.lines)-1]; last["ZOOMRIYA_BY"] != "ada" {
		t.Errorf("the refusal's journal line: %v", last)
	}
	if _, a = b.do("POST", "/api/sign-in/code/resend", map[string]string{"ticket": "T1"}); a["code"] != "resend_soon" {
		t.Errorf("send again too soon: %v", a)
	}
	w, a := b.do("POST", "/api/sign-in/code", map[string]string{"ticket": "T1", "code": "123456"})
	if w.Code != 200 || a["signed_in"] != true {
		t.Fatalf("%d %v", w.Code, a)
	}
	// This browser is trusted now: the next sign-in skips the code.
	trusted := ""
	for _, c := range w.Result().Cookies() {
		if c.Name == TrustedCookie {
			trusted = c.Value
			if c.Path != "/api/sign-in" || !c.HttpOnly {
				t.Errorf("the trusted-device cookie: %+v", c)
			}
		}
	}
	if trusted != "TRUST" {
		t.Fatalf("no trusted-device cookie: %v", w.Header()["Set-Cookie"])
	}
	b.cookie = TrustedCookie + "=" + trusted
	if _, a = b.do("POST", "/api/sign-in", map[string]string{"username": "ada", "password": "twostep"}); a["signed_in"] != true {
		t.Errorf("a trusted browser: %v", a)
	}
}

func TestSecondStepSaysWhereTheCodeWent(t *testing.T) {
	b := newBox(t)
	_, a := b.do("POST", "/api/sign-in", map[string]string{"username": "ada", "password": "twostep"})
	if a["sent_to"] != "a•••@example.org" {
		t.Errorf("%v", a)
	}
}

func TestGuards(t *testing.T) {
	b := newBox(t)
	b.signIn()
	ask := map[string]any{"request": map[string]any{"op": "status"}}

	if w, _ := b.do("POST", "/api/agent", ask); w.Code != 200 {
		t.Fatalf("signed in: %d", w.Code)
	}
	b.origin = "https://evil.example"
	if w, a := b.do("POST", "/api/agent", ask); a["code"] != "wrong_origin" {
		t.Errorf("another site: %d %v", w.Code, a)
	}
	b.atHome()
	token := b.token
	b.token = ""
	if _, a := b.do("POST", "/api/agent", ask); a["code"] != "wrong_token" {
		t.Errorf("no token: %v", a)
	}
	b.token = token
	b.host = "evil.example:7443"
	if w, _ := b.do("GET", "/api/session", nil); w.Code != http.StatusMisdirectedRequest {
		t.Errorf("another name (DNS rebinding): %d", w.Code)
	}
	b.atHome()
	b.remote = "203.0.113.9:4000"
	if w, _ := b.do("GET", "/api/session", nil); w.Code != http.StatusForbidden {
		t.Errorf("from the internet: %d", w.Code)
	}
	b.atHome()
	b.host = "maplehouse.zoomriya.app:7444"
	if w, _ := b.do("GET", "/api/session", nil); w.Code != http.StatusMisdirectedRequest {
		t.Errorf("the screen's port on the home side: %d", w.Code)
	}
	b.atHome()
	// The home network's cookie means nothing on the box's screen's side.
	b.atScreen()
	if _, a := b.do("GET", "/api/session", nil); a["signed_in"] != false {
		t.Errorf("cookie crossed sides: %v", a)
	}
	w, _ := b.do("GET", "/", nil)
	if csp := w.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Errorf("CSP: %q", csp)
	}
	if cc := w.Header().Get("Cache-Control"); cc != "no-cache" {
		t.Errorf("Cache-Control: %q", cc)
	}
}

func TestAgentRules(t *testing.T) {
	b := newBox(t)
	b.signIn()
	// The page can't say who asked, nor ask for anything off the list.
	b.do("POST", "/api/agent", map[string]any{"request": map[string]any{"op": "status", "by": "mallory"}})
	if got := b.agent.last()["by"]; got != "ada" {
		t.Errorf("by: %v", got)
	}
	for _, op := range []string{"first-admin", "setup-finish", "admin-recover", "nonsense"} {
		if _, a := b.do("POST", "/api/agent", map[string]any{"request": map[string]any{"op": op}}); a["code"] != "not_allowed" {
			t.Errorf("%s: %v", op, a)
		}
	}
	// Risky ones ask for the password again.
	if _, a := b.do("POST", "/api/agent", map[string]any{"request": map[string]any{"op": "shutdown"}}); a["code"] != "password_needed" {
		t.Errorf("shutdown: %v", a)
	}
	wrong := "nope"
	if _, a := b.do("POST", "/api/agent", map[string]any{"request": map[string]any{"op": "shutdown"}, "password": wrong}); a["code"] != "not_your_password" {
		t.Errorf("shutdown, wrong password: %v", a)
	}
	if _, a := b.do("POST", "/api/agent", map[string]any{"request": map[string]any{"op": "advanced-access", "action": "on"}}); a["code"] != "password_needed" {
		t.Errorf("advanced access on: %v", a)
	}
	if w, _ := b.do("POST", "/api/agent", map[string]any{"request": map[string]any{"op": "advanced-access", "action": "off"}}); w.Code != 200 {
		t.Errorf("advanced access off needs no password: %d", w.Code)
	}
	// A restore, then its restart without asking again, once.
	if w, _ := b.do("POST", "/api/agent", map[string]any{"request": map[string]any{"op": "restore-point-restore", "number": 3}, "password": "right"}); w.Code != 200 {
		t.Fatalf("restore: %d", w.Code)
	}
	if w, _ := b.do("POST", "/api/agent", map[string]any{"request": map[string]any{"op": "restart"}}); w.Code != 200 {
		t.Errorf("restart after restore: %d", w.Code)
	}
	if _, a := b.do("POST", "/api/agent", map[string]any{"request": map[string]any{"op": "restart"}}); a["code"] != "password_needed" {
		t.Errorf("a second restart: %v", a)
	}
}

func TestRecoverAtTheBoxOnly(t *testing.T) {
	b := newBox(t)
	fields := map[string]string{"setup_code": "K7QM-4XRT", "username": "ada", "password": "new"}
	if _, a := b.do("POST", "/api/recover", fields); a["code"] != "at_the_box" {
		t.Errorf("home network: %v", a)
	}
	b.atScreen()
	if w, _ := b.do("POST", "/api/recover", fields); w.Code != 200 || b.agent.last()["op"] != "admin-recover" {
		t.Errorf("box's screen: %d %v", w.Code, b.agent.last())
	}
}

func TestPeopleRoleNeedsPasswordAndSignsOut(t *testing.T) {
	b := newBox(t)
	b.signIn()
	change := map[string]any{"fields": map[string]any{"role": "family"}}
	if _, a := b.do("PATCH", "/api/people/3", change); a["code"] != "password_needed" {
		t.Errorf("%v", a)
	}
	change["password"] = "right"
	if w, _ := b.do("PATCH", "/api/people/3", change); w.Code != 200 {
		t.Fatalf("%d", w.Code)
	}
	last := b.lines[len(b.lines)-1]
	if last["MESSAGE"] != "Removed Bo as admin" || last["ZOOMRIYA_OP"] != "people-role" {
		t.Errorf("journal: %v", last)
	}
	// Removing yourself as admin signs you out here.
	change["fields"] = map[string]any{"is_active": false}
	b.do("PATCH", "/api/people/1", change)
	if _, a := b.do("GET", "/api/session", nil); a["signed_in"] != false {
		t.Errorf("still signed in after turning off their own account: %v", a)
	}
}

func TestAnyonesNewPasswordNeedsTheAdminsOwn(t *testing.T) {
	b := newBox(t)
	b.signIn()
	change := map[string]any{"fields": map[string]any{"password": "a new one", "temporary": false}}
	for _, person := range []string{"1", "3"} {
		if _, a := b.do("PATCH", "/api/people/"+person, change); a["code"] != "password_needed" {
			t.Errorf("person %s: %v", person, a)
		}
	}
	change["password"] = "right"
	if w, _ := b.do("PATCH", "/api/people/3", change); w.Code != 200 {
		t.Errorf("%d", w.Code)
	}
}

func TestAWrongPasswordIsAskedOnce(t *testing.T) {
	asked := 0
	answer := func(w http.ResponseWriter, status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(v)
	}
	id := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/confirm-password") {
			if asked++; asked > 1 {
				w.Header().Set("Retry-After", "900")
				answer(w, 429, map[string]any{})
				return
			}
			answer(w, 401, map[string]any{"code": "wrong_password"})
			return
		}
		answer(w, 200, map[string]any{"access_token": "again"})
	}))
	defer id.Close()
	z := NewZoomriyaID(id.URL + "/id/api/v1")
	login := &Login{Token: "t", Session: "s"}
	if ok, p := z.PasswordIs(login, "wrong"); ok || p != nil || asked != 1 {
		t.Errorf("%v %v, asked %d times", ok, p, asked)
	}
	if _, p := z.PasswordIs(login, "wrong"); p == nil || p.Code != "locked" {
		t.Errorf("locked: %v", p)
	}
}

func TestAKeyboardIsOnlyALayout(t *testing.T) {
	for in, want := range map[string]string{"us": "us", "ch:fr": "ch:fr", "": "", "us; exec true": "", "us:intl\nx": "", "[a]": ""} {
		if got := checkPrefs(map[string]any{"keyboard": in})["keyboard"]; got != want {
			t.Errorf("%q kept as %q", in, got)
		}
	}
}

func TestTheSetupsProgressSaysWhenItIsNotKept(t *testing.T) {
	p := &setupProgress{path: filepath.Join(t.TempDir(), "state", "setup.json")}
	if _, err := p.save(map[string]any{"language": "fr", "other": 1}); err != nil {
		t.Fatal(err)
	}
	if found := p.load(); found["language"] != "fr" || len(found) != 1 {
		t.Errorf("%v", found)
	}
	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := (&setupProgress{path: filepath.Join(blocked, "setup.json")}).save(map[string]any{"zone": "x"}); err == nil {
		t.Error("not kept, and nothing said")
	}
}

func TestSessionsRunOut(t *testing.T) {
	b := newBox(t)
	now := time.Now()
	b.srv.Sessions.Now = func() time.Time { return now }
	b.signIn()
	now = now.Add(31 * time.Minute)
	if _, a := b.do("GET", "/api/session", nil); a["signed_in"] != false {
		t.Errorf("idle 31 minutes, still signed in")
	}
}

func TestScreenOnlyHere(t *testing.T) {
	b := newBox(t)
	b.signIn()
	if _, a := b.do("POST", "/api/screen/power", map[string]bool{"on": false}); a["code"] != "at_the_box" {
		t.Errorf("screen power from the home network: %v", a)
	}
	b.cookie, b.token = "", ""
	b.atScreen()
	b.signIn()
	if w, _ := b.do("POST", "/api/screen/power", map[string]bool{"on": false}); w.Code != 200 {
		t.Errorf("screen power at the box: %d", w.Code)
	}
	if !b.srv.Sessions.AtScreen(1) {
		t.Error("Ada isn't seen at the screen")
	}
}

func TestDisplayOnlyKnownModes(t *testing.T) {
	b := newBox(t)
	b.signIn()
	bad := map[string]any{"name": "HDMI-A-1", "mode": map[string]int{"width": 7, "height": 7, "refresh": 1},
		"scale": 1, "transform": "normal"}
	if _, a := b.do("POST", "/api/display", bad); a["code"] != "bad_request" {
		t.Errorf("an unknown mode: %v", a)
	}
	good := map[string]any{"name": "HDMI-A-1", "mode": map[string]int{"width": 1920, "height": 1080, "refresh": 60000},
		"scale": 1.25, "transform": "90"}
	if w, _ := b.do("POST", "/api/display", good); w.Code != 200 {
		t.Errorf("a listed mode: %d", w.Code)
	}
}

func TestLockHoldsUntilThePassword(t *testing.T) {
	b := newBox(t)
	b.signIn()
	b.do("POST", "/api/lock", map[string]any{})
	if _, a := b.do("POST", "/api/agent", map[string]any{"request": map[string]any{"op": "status"}}); a["code"] != "screen_locked" {
		t.Errorf("locked, the agent: %v", a)
	}
	if _, a := b.do("GET", "/api/session", nil); a["locked"] != true {
		t.Errorf("opened again, not locked: %v", a)
	}
	if _, a := b.do("POST", "/api/unlock", map[string]string{"password": "nope"}); a["code"] != "wrong_unlock" {
		t.Errorf("wrong password: %v", a)
	}
	if w, _ := b.do("POST", "/api/unlock", map[string]string{"password": "right"}); w.Code != 200 {
		t.Errorf("unlock: %d", w.Code)
	}
	if w, _ := b.do("POST", "/api/agent", map[string]any{"request": map[string]any{"op": "status"}}); w.Code != 200 {
		t.Errorf("unlocked, the agent: %d", w.Code)
	}
}

func TestFirstSetupAtTheBoxOnlyAndOnce(t *testing.T) {
	b := newBox(t)
	ask := map[string]any{"request": map[string]any{"op": "keyboard-set", "layout": "fr", "by": "mallory"}}
	if _, a := b.do("POST", "/api/setup/agent", ask); a["code"] != "at_the_box" {
		t.Errorf("from the home network: %v", a)
	}
	b.atScreen()
	if _, a := b.do("GET", "/api/session", nil); a["setup"] != true {
		t.Errorf("not set up, the session doesn't say so: %v", a)
	}
	if w, _ := b.do("POST", "/api/setup/agent", ask); w.Code != 200 || b.agent.last()["by"] != "first-setup" {
		t.Errorf("at the box: %d %v", w.Code, b.agent.last())
	}
	if _, a := b.do("POST", "/api/setup/agent", map[string]any{"request": map[string]any{"op": "factory-reset"}}); a["code"] != "not_allowed" {
		t.Errorf("a request the setup never makes: %v", a)
	}
	if _, a := b.do("POST", "/api/setup/progress", map[string]any{"language": "fr", "evil": 1}); a["language"] != "fr" || a["evil"] != nil {
		t.Errorf("progress: %v", a)
	}
	// Set up: the setup's door closes for good.
	os.WriteFile(b.srv.Cfg.SetupDone, nil, 0o644)
	if _, a := b.do("POST", "/api/setup/agent", ask); a["code"] != "set_up" {
		t.Errorf("after setup: %v", a)
	}
}

func TestPrefsChecked(t *testing.T) {
	dir := t.TempDir()
	s := &Store{Folder: dir}
	prefs, err := s.Save(7, map[string]any{
		"theme": "neon", "accent": "teal", "dock": []any{"photos", "photos", "BAD", "vault"}, "dock_off": []any{"settings", "settings", "B AD"},
		"shortcuts": []any{"storage", "app:photos", "rm -rf"}, "mouse": map[string]any{"speed": 5.0},
		"evil": true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if prefs["theme"] != "midnight" || prefs["accent"] != "teal" || len(prefs["dock"].([]any)) != 2 || len(prefs["dock_off"].([]any)) != 1 ||
		len(prefs["shortcuts"].([]any)) != 2 || prefs["mouse"].(map[string]any)["speed"] != 1.0 || prefs["evil"] != nil {
		t.Errorf("%v", prefs)
	}
	// The same file name as the native desktop's: sha256 of the member id.
	if _, err := os.Stat(filepath.Join(dir, "7902699be42c8a8e46fbbb4501726517e86b22c56a189f7625a6da49081b2451.json")); err != nil {
		t.Error(err)
	}
	fi, _ := os.Stat(s.path(7))
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", fi.Mode())
	}
	if _, err := s.SaveBox(map[string]any{"lock_after": 3.0}); err == nil {
		t.Error("lock_after 3 accepted")
	}
	if box, _ := s.SaveBox(map[string]any{"background": "ocean", "lock_after": 15.0}); box.Background != "ocean" || box.LockAfter != 15 {
		t.Errorf("%v", box)
	}
}

// English and French only for now (box-desktop.md §5): no list, address or
// setting offers another language.
func TestOnlyEnglishAndFrenchAreOffered(t *testing.T) {
	b := newBox(t)
	_, places := b.do("GET", "/api/places", nil)
	var codes []string
	for _, l := range places["languages"].([]any) {
		codes = append(codes, l.(map[string]any)["code"].(string))
	}
	if strings.Join(codes, " ") != "en fr" {
		t.Errorf("languages offered: %v", codes)
	}
	for _, hidden := range []string{"ta", "de", "es", "ja", "zh", "zh_CN"} {
		if _, got := b.do("GET", "/api/places/locale?language="+hidden+"&region=CA", nil); got["locale"] != "" {
			t.Errorf("%s became a locale: %v", hidden, got["locale"])
		}
	}
	if !Released("fr") || Released("ta") {
		t.Error("released languages")
	}
}

func TestLaptopsThroughConnectd(t *testing.T) {
	b := newBox(t)
	b.atLaptop()
	// Signing in: a plain cookie (http://*.localhost on the laptop itself).
	// ZOOMRIYA ID's stay on Box Desktop's own name: the apps' address is
	// another site, which it can't set cookies for.
	w, a := b.do("POST", "/api/sign-in", map[string]string{"username": "ada", "password": "right"})
	if w.Code != 200 || a["signed_in"] != true {
		t.Fatalf("sign-in: %d %v", w.Code, a)
	}
	var own, id *http.Cookie
	for _, c := range w.Result().Cookies() {
		switch c.Name {
		case cookieScreen:
			own = c
		case SessionCookie:
			id = c
		case cookieHome:
			t.Errorf("the home cookie on the laptop: %v", c)
		}
	}
	if own == nil || own.Secure || !own.HttpOnly || own.SameSite != http.SameSiteStrictMode {
		t.Errorf("Box Desktop's cookie: %v", own)
	}
	if id == nil || id.Domain != "" || id.Secure {
		t.Errorf("ZOOMRIYA ID's cookie: %v", id)
	}
	b.cookie = cookieScreen + "=" + own.Value
	b.token = a["token"].(string)
	w, _ = b.do("GET", "/api/session", nil)
	if w.Code != 200 {
		t.Fatalf("session: %d", w.Code)
	}
	if h := w.Header().Get("Strict-Transport-Security"); h != "" {
		t.Errorf("HSTS on the laptop: %q", h)
	}
	if csp := w.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "frame-src 'self' http://zoomriya.localhost:7480") {
		t.Errorf("the apps can't be framed: %q", csp)
	}
	// The apps open at the laptop app's address.
	_, info := b.do("GET", "/api/info", nil)
	if info["app_base"] != LaptopApps {
		t.Errorf("app_base: %v", info["app_base"])
	}

	// Only the laptop app's name, and only its origin for changes.
	b.host = "maplehouse.zoomriya.app:7443"
	if w, _ := b.do("GET", "/api/session", nil); w.Code != http.StatusMisdirectedRequest {
		t.Errorf("another name on the laptop side: %d", w.Code)
	}
	b.host = LaptopHost
	b.origin = "https://" + LaptopHost
	if w, _ := b.do("POST", "/api/lock", map[string]any{}); w.Code != http.StatusForbidden {
		t.Errorf("another origin: %d", w.Code)
	}

	// The laptop's name is not accepted from the home network.
	b.atHome()
	b.host = LaptopHost
	if w, _ := b.do("GET", "/api/session", nil); w.Code != http.StatusMisdirectedRequest {
		t.Errorf("the laptop's name at home: %d", w.Code)
	}
}

// The terminal on the box's screen (the console): only there, only while the
// console is on, and closed when the admin locks or signs out.
func TestScreenTerminal(t *testing.T) {
	b := newBox(t)
	hw := b.srv.Hardware.(*FakeHardware)
	b.signIn()
	if _, a := b.do("POST", "/api/screen/terminal", nil); a["code"] != "at_the_box" || hw.terminal {
		t.Errorf("terminal from the home network: %v", a)
	}
	b.cookie, b.token = "", ""
	b.atScreen()
	b.signIn()
	b.agent.mu.Lock()
	b.agent.answers = map[string]string{"advanced-access": `{"ok":true,"on":false,"console":{"on":false}}`}
	b.agent.mu.Unlock()
	if _, a := b.do("POST", "/api/screen/terminal", nil); a["code"] != "console_off" || hw.terminal {
		t.Errorf("terminal with the console off: %v", a)
	}
	b.agent.mu.Lock()
	b.agent.answers = map[string]string{"advanced-access": `{"ok":true,"on":false,"console":{"on":true}}`}
	b.agent.mu.Unlock()
	if w, _ := b.do("POST", "/api/screen/terminal", nil); w.Code != 200 || !hw.terminal {
		t.Errorf("terminal with the console on: %d", w.Code)
	}
	b.do("POST", "/api/lock", map[string]any{})
	if hw.terminal {
		t.Error("the terminal stayed open over the lock screen")
	}
	hw.Terminal(true)
	b.do("POST", "/api/sign-out", map[string]any{})
	if hw.terminal {
		t.Error("the terminal stayed open after signing out")
	}
	hw.Terminal(true)
	b.signIn()
	if w, _ := b.do("POST", "/api/agent", map[string]any{"request": map[string]any{"op": "advanced-access", "action": "console-off"}}); w.Code != 200 || hw.terminal {
		t.Errorf("turning the terminal off left its window open (%d)", w.Code)
	}
	hw.Terminal(true)
	b.cookie, b.token = "", ""
	if w, _ := b.do("POST", "/api/screen/terminal/close", nil); w.Code != 200 || hw.terminal {
		t.Errorf("close with no one signed in: %d", w.Code)
	}
	b.atHome()
	if _, a := b.do("POST", "/api/screen/terminal/close", nil); a["code"] != "at_the_box" {
		t.Errorf("close from the home network: %v", a)
	}
}
