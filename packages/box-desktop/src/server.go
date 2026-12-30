// The routes and their guards (box-desktop.md §8): the box's own names only,
// the home network only, an exact Origin and the page's token for every
// change, a strict cookie, and a Content Security Policy.
package main

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Listener is the side a request came in on.
type Listener int

const (
	// ListenerHome: browsers on the home network, over HTTPS on 7443.
	ListenerHome Listener = iota
	// ListenerScreen: the box's own screen, over HTTPS on 127.0.0.1:7444
	// (box-desktop-screen opens https://<name>.local:7444).
	ListenerScreen
	// ListenerLaptop: paired laptops, through connectd, over plain HTTP on a
	// socket only connectd can open (/run/zoomriya-link/desktop.sock). The
	// laptop app shows Box Desktop at http://zoomriyabox.localhost:7480;
	// iroh carries it, encrypted and pinned to the box key, and connectd has
	// already checked the laptop is paired (zoomriya-connect, direct-plus.md §10).
	ListenerLaptop
)

// The laptop app's addresses for Box Desktop and the apps.
const (
	LaptopHost = "zoomriyabox.localhost:7480"
	LaptopApps = "http://zoomriya.localhost:7480/"
)

func (l Listener) String() string {
	switch l {
	case ListenerScreen:
		return "screen"
	case ListenerLaptop:
		return "laptop"
	}
	return "home"
}

// secure: whether cookies are Secure. Not on the laptop's http://*.localhost,
// where the browser and the laptop app are on the same machine.
func (s *Server) secure(l Listener) bool {
	return !s.Cfg.Insecure && l != ListenerLaptop
}

type Server struct {
	Cfg      Config
	Certs    *Certificates
	Sessions *Sessions
	ID       *ZoomriyaID
	Agent    *Agent
	Store    *Store
	Journal  Journal
	Web      fs.FS
	Now      func() time.Time
	Hardware Hardware
	Places   *Places
	Progress *setupProgress
	connectd *http.Client
}

func NewServer(cfg Config) (*Server, error) {
	web, err := webFiles(cfg.Web)
	if err != nil {
		return nil, err
	}
	s := &Server{
		Cfg:      cfg,
		Certs:    NewCertificates(cfg.CertsDir),
		Sessions: NewSessions(),
		ID:       NewZoomriyaID(cfg.IDAPI),
		Agent:    &Agent{Socket: cfg.Agent},
		Store:    &Store{Folder: cfg.AdminDir},
		Web:      web,
		Now:      time.Now,
		Places:   &Places{Root: cfg.Root},
		Progress: &setupProgress{path: filepath.Join(strings.Split(cfg.StateDir, ":")[0], "setup.json")},
	}
	s.connectd = s.connectdClient()
	if cfg.Fake {
		s.Hardware = NewFakeHardware()
	} else {
		s.Hardware = NewBoxHardware()
	}
	s.Sessions.Over = func(l *Login) bool { return s.ID.Over(l) }
	// A sign-in that ends, or ran out, also ends its ZOOMRIYA ID session.
	s.Sessions.Ended = func(se *Session) {
		if l := se.Login(); l != nil {
			go s.ID.SignOut(l, !se.SignedOut())
		}
		// The next one at the box's screen starts with the box's keyboard and
		// a right-handed mouse.
		if se.Listener == ListenerScreen {
			go s.resetScreen()
		}
	}
	return s, nil
}

const (
	cookieHome   = "__Host-box-desktop"
	cookieScreen = "box-desktop"
	tokenHeader  = "X-Box-Desktop-Token"
	maxBody      = 1 << 20
)

func (s *Server) cookieName(l Listener) string {
	if s.Cfg.Insecure || l == ListenerLaptop {
		return cookieScreen
	}
	return cookieHome
}

type handlerFunc func(w http.ResponseWriter, r *http.Request, l Listener, se *Session)

// Handler serves one side.
func (s *Server) Handler(l Listener) http.Handler {
	mux := http.NewServeMux()
	open := func(pattern string, h handlerFunc) { mux.HandleFunc(pattern, s.wrap(l, false, h)) }
	signed := func(pattern string, h handlerFunc) { mux.HandleFunc(pattern, s.wrap(l, true, h)) }

	// The box's certificate authority, for a device to trust: what the
	// ZOOMRIYA Connect laptop app adds after pairing (zoomriya-connect
	// laptop/src/trust.rs), and what the gateway serves on port 80.
	open("GET /zoomriya-box.crt", s.trustBox)
	open("GET /api/session", s.session)
	open("POST /api/sign-in", s.signIn)
	open("POST /api/sign-in/new-password", s.signInNewPassword)
	open("POST /api/sign-in/code", s.signInCode)
	open("POST /api/sign-in/code/resend", s.resendCode)
	open("POST /api/recover", s.recover)
	open("GET /api/box/picture", s.boxPicture)
	signed("POST /api/sign-out", s.signOut)
	signed("POST /api/lock", s.lock)
	signed("POST /api/unlock", s.unlock)
	signed("POST /api/agent", s.agent)
	// App Center's Add from file: the package, then an install naming it.
	signed("PUT /api/apps/upload", s.appsUpload)
	signed("GET /api/prefs", s.prefsGet)
	signed("PUT /api/prefs", s.prefsPut)
	signed("PATCH /api/box", s.boxPatch)
	signed("GET /api/people", s.people)
	// Myira's panel (myira.go): admins only, as Box Desktop is.
	signed("GET /api/myira", s.myiraState)
	signed("POST /api/myira/ask", s.myiraAsk)
	signed("POST /api/myira/tool", s.myiraTool)
	signed("GET /api/myira/chats", s.myiraChats)
	signed("GET /api/myira/chats/{id}", s.myiraChat)
	signed("DELETE /api/myira/chats/{id}", s.myiraChat)
	signed("GET /api/people/activity", s.activity)
	// Sign-in codes by email (mail.go): the family's email account, and the
	// admin's own codes.
	signed("GET /api/mail", s.mailAsk)
	signed("PUT /api/mail", s.mailAsk)
	signed("DELETE /api/mail", s.mailAsk)
	signed("POST /api/mail/test", s.mailAsk)
	signed("GET /api/me/second-step", s.mySecondStep)
	signed("POST /api/me/second-step/{step}", s.mySecondStepChange)
	signed("POST /api/people", s.personAdd)
	signed("PATCH /api/people/{id}", s.personChange)
	signed("DELETE /api/people/{id}", s.personDelete)
	// Where this admin is signed in (ZOOMRIYA ID's app.sessions).
	signed("GET /api/me/sessions", s.mySessions)
	signed("DELETE /api/me/sessions/{id}", s.mySessions)
	signed("GET /api/events", s.events)
	open("GET /api/places", s.places)
	open("GET /api/places/subdivisions", s.subdivisions)
	open("GET /api/places/locale", s.locale)
	open("GET /api/places/zones", s.zonesIn)
	// The towns to choose from (the first setup, Control Panel), and the
	// weather kept for the widget (towns.go).
	open("GET /api/places/towns", s.townsIn)
	signed("GET /api/weather", s.weather)
	// ZOOMRIYA Connect's tool: on to connectd (connect.go).
	signed("GET /api/connect/{path...}", s.connect)
	signed("POST /api/connect/{path...}", s.connect)
	signed("PUT /api/connect/{path...}", s.connect)
	signed("DELETE /api/connect/{path...}", s.connect)
	signed("GET /api/info", s.info)
	signed("GET /api/sound", s.soundGet)
	signed("POST /api/sound", s.soundPost)
	signed("GET /api/sound/level", s.soundLevel)
	signed("GET /api/display", s.displayGet)
	signed("POST /api/display", s.displayPost)
	signed("POST /api/screen/power", s.screenPower)
	signed("POST /api/screen/terminal", s.screenTerminal)
	open("POST /api/screen/terminal/close", s.screenTerminalClose)
	signed("POST /api/box/picture", s.boxPictureSave)
	open("GET /api/setup", s.setupState)
	open("POST /api/setup/progress", s.setupProgressPost)
	open("POST /api/setup/agent", s.setupAgent)
	open("GET /api/setup/internet", s.setupInternet)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		s.headers(w, r, l)
		writeProblem(w, problem(http.StatusNotFound, "not_found"))
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if !s.allowed(w, r, l) {
			return
		}
		s.headers(w, r, l)
		s.static(w, r)
	})
	return mux
}

// allowed: the box's own name, from the home network (or the box itself).
func (s *Server) allowed(w http.ResponseWriter, r *http.Request, l Listener) bool {
	if !s.hostAllowed(r.Host, l) {
		http.Error(w, "Not this box's name.", http.StatusMisdirectedRequest)
		return false
	}
	// The laptop's requests come through connectd, which let in only a
	// paired laptop.
	if !s.Cfg.Insecure && l != ListenerLaptop && !fromHome(r.RemoteAddr) {
		http.Error(w, "Box Desktop opens from the home network only.", http.StatusForbidden)
		return false
	}
	return true
}

func (s *Server) hostAllowed(host string, l Listener) bool {
	if l == ListenerLaptop {
		return strings.EqualFold(host, LaptopHost)
	}
	if s.Cfg.Insecure {
		return true
	}
	name, port, err := net.SplitHostPort(host)
	if err != nil {
		name, port = host, "443"
	}
	addr := s.Cfg.TLSAddr
	if l == ListenerScreen {
		addr = s.Cfg.ScreenAddr
	}
	_, want, _ := net.SplitHostPort(addr)
	return port == want && s.Certs.Names(strings.Trim(name, "[]"))
}

// fromHome: an address on the home network: private, link-local or the box's own.
func fromHome(remote string) bool {
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		return false
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	ip = ip.Unmap()
	return ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast()
}

func (s *Server) headers(w http.ResponseWriter, r *http.Request, l Listener) {
	h := w.Header()
	h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; "+
		"style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; connect-src 'self'; "+
		"font-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'; "+
		"frame-src 'self' "+s.appsOrigin(r, l)+" "+s.Cfg.AppBase)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	if s.secure(l) {
		h.Set("Strict-Transport-Security", "max-age=31536000")
	}
}

// origin: what the page's own Origin is on this request.
func (s *Server) origin(r *http.Request, l Listener) string {
	scheme := "https"
	if s.Cfg.Insecure || l == ListenerLaptop {
		scheme = "http"
	}
	return scheme + "://" + r.Host
}

func (s *Server) wrap(l Listener, needSignIn bool, h handlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.allowed(w, r, l) {
			return
		}
		s.headers(w, r, l)
		w.Header().Set("Cache-Control", "no-store")
		change := r.Method != http.MethodGet && r.Method != http.MethodHead
		if change {
			// zoomriya.app isn't on the Public Suffix List: the cookie alone
			// isn't trusted, the Origin must be the page's own.
			if r.Header.Get("Origin") != s.origin(r, l) {
				writeProblem(w, problem(http.StatusForbidden, "wrong_origin"))
				return
			}
			if limit, raw := rawBodies[r.URL.Path]; raw {
				// A file as it is (Add from file), not JSON.
				if r.Header.Get("Content-Type") != "application/octet-stream" {
					writeProblem(w, problem(http.StatusUnsupportedMediaType, "file_only"))
					return
				}
				r.Body = http.MaxBytesReader(w, r.Body, limit)
			} else {
				if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
					writeProblem(w, problem(http.StatusUnsupportedMediaType, "json_only"))
					return
				}
				r.Body = http.MaxBytesReader(w, r.Body, maxBody)
			}
		}
		var se *Session
		if c, err := r.Cookie(s.cookieName(l)); err == nil {
			se = s.Sessions.Find(c.Value, l)
		}
		if needSignIn {
			if se == nil || se.Login() == nil {
				writeProblem(w, problem(http.StatusUnauthorized, "signed_out"))
				return
			}
			if change && !se.TokenMatches(r.Header.Get(tokenHeader)) {
				writeProblem(w, problem(http.StatusForbidden, "wrong_token"))
				return
			}
			// A locked desktop: its password or Switch account, and nothing else.
			if se.Locked() && !lockOpen[r.URL.Path] {
				writeProblem(w, problem(http.StatusForbidden, "screen_locked"))
				return
			}
		}
		h(w, r, l, se)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeProblem(w http.ResponseWriter, p *Problem) {
	writeJSON(w, p.Status, p)
}

func readJSON(r *http.Request, v any) *Problem {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		return problem(http.StatusBadRequest, "bad_request")
	}
	return nil
}

// --- Signing in -------------------------------------------------------------

type sessionAnswer struct {
	SignedIn bool    `json:"signed_in"`
	Side     string  `json:"side"`
	Member   *Member `json:"member,omitempty"`
	Token    string  `json:"token,omitempty"`
	Prefs    Prefs   `json:"prefs,omitempty"`
	Box      Box     `json:"box"`
	// The box's language (our screens' code) and its OS's name, for the
	// sign-in screen as well.
	Language string `json:"language"`
	Locked   bool   `json:"locked,omitempty"`
	OS       string `json:"os"`
	// HasPicture: the family's own background is on the box.
	HasPicture bool `json:"has_picture"`
	// TestBuild: a prototype's test image (scripts/build-image.sh --test):
	// every screen says so, so it never reaches a family unnoticed.
	TestBuild bool `json:"test_build,omitempty"`
	// Setup: the box isn't set up yet; its own screen shows the first setup.
	Setup bool `json:"setup,omitempty"`
}

func (s *Server) answer(se *Session, l Listener) sessionAnswer {
	_, err := os.Stat(s.Store.Picture())
	a := sessionAnswer{Side: l.String(), Box: s.Store.Box(), Language: s.Places.BoxLanguage(),
		OS: s.Places.OSName(), HasPicture: err == nil, Setup: !s.SetUp(), TestBuild: s.Places.TestBuild()}
	if se != nil {
		if login := se.Login(); login != nil {
			m := login.Member
			a.SignedIn, a.Member, a.Token, a.Prefs = true, &m, se.Token, s.Store.Load(m.ID)
			a.Locked = se.Locked()
		}
	}
	return a
}

func (s *Server) session(w http.ResponseWriter, r *http.Request, l Listener, se *Session) {
	writeJSON(w, http.StatusOK, s.answer(se, l))
}

// signedIn keeps the new sign-in, sets its cookie and answers as /api/session.
func (s *Server) signedIn(w http.ResponseWriter, r *http.Request, l Listener, login *Login, extra map[string]any) {
	s.Journal.SignIn(login.Member.Username, l, r.RemoteAddr, true, "")
	se := s.Sessions.Start(login, l, r.RemoteAddr)
	http.SetCookie(w, &http.Cookie{
		Name: s.cookieName(l), Value: se.ID, Path: "/",
		Secure: s.secure(l), HttpOnly: true, SameSite: http.SameSiteStrictMode,
	})
	// ZOOMRIYA ID's own, for the box's name: the apps in Box Desktop's
	// windows open signed in as this admin (cookies aren't kept apart by port).
	// Each keeps the path ZOOMRIYA ID gave it: the session cookie goes to its
	// sign-in routes only, never to an app's server or back here.
	for _, c := range login.Cookies {
		path := c.Path
		if path == "" {
			path = "/"
		}
		http.SetCookie(w, &http.Cookie{Name: c.Name, Value: c.Value, Path: path, MaxAge: c.MaxAge,
			Secure: s.secure(l), HttpOnly: true, SameSite: http.SameSiteLaxMode})
	}
	if l == ListenerScreen {
		go s.applyScreen(s.Store.Load(login.Member.ID))
	}
	answer := map[string]any{}
	raw, _ := json.Marshal(s.answer(se, l))
	json.Unmarshal(raw, &answer)
	for k, v := range extra {
		answer[k] = v
	}
	writeJSON(w, http.StatusOK, answer)
}

// refused: the journal hears why, the page the code.
func (s *Server) refused(w http.ResponseWriter, r *http.Request, l Listener, username string, p *Problem) {
	switch p.Code {
	case "new_password_needed", "second_step_needed":
		// Not refused: the next step.
	default:
		s.Journal.SignIn(username, l, r.RemoteAddr, false, p.Code)
	}
	writeProblem(w, p)
}

func (s *Server) signIn(w http.ResponseWriter, r *http.Request, l Listener, _ *Session) {
	var b struct{ Username, Password string }
	if p := readJSON(r, &b); p != nil {
		writeProblem(w, p)
		return
	}
	login, p := s.ID.SignIn(visitor(r, l), b.Username, b.Password, trustedOn(r))
	if p != nil {
		s.Sessions.Pending(p.Ticket, b.Username)
		s.refused(w, r, l, b.Username, p)
		return
	}
	s.signedIn(w, r, l, login, nil)
}

func (s *Server) signInNewPassword(w http.ResponseWriter, r *http.Request, l Listener, _ *Session) {
	var b struct {
		Username, Password string
		NewPassword        string `json:"new_password"`
	}
	if p := readJSON(r, &b); p != nil {
		writeProblem(w, p)
		return
	}
	login, p := s.ID.SignInWithNewPassword(visitor(r, l), b.Username, b.Password, b.NewPassword, trustedOn(r))
	if p != nil {
		s.Sessions.Pending(p.Ticket, b.Username)
		s.refused(w, r, l, b.Username, p)
		return
	}
	s.signedIn(w, r, l, login, nil)
}

// TrustedCookie keeps ZOOMRIYA ID's trusted-device token for this browser:
// sent back with the password, so the emailed code isn't asked again here for
// thirty days. Only the sign-in routes get it.
const (
	TrustedCookie     = "zoomriya.box.trusted"
	trustedCookiePath = "/api/sign-in"
	trustedDays       = 30
)

func trustedOn(r *http.Request) string {
	if c, err := r.Cookie(TrustedCookie); err == nil {
		return c.Value
	}
	return ""
}

func (s *Server) signInCode(w http.ResponseWriter, r *http.Request, l Listener, _ *Session) {
	b := struct {
		Ticket, Code string
		Remember     *bool
	}{}
	if p := readJSON(r, &b); p != nil {
		writeProblem(w, p)
		return
	}
	remember := b.Remember == nil || *b.Remember
	login, trusted, p := s.ID.SignInWithCode(visitor(r, l), b.Ticket, b.Code, remember)
	if p != nil {
		s.refused(w, r, l, s.Sessions.PendingUser(b.Ticket), p)
		return
	}
	if trusted != "" {
		http.SetCookie(w, &http.Cookie{Name: TrustedCookie, Value: trusted, Path: trustedCookiePath,
			MaxAge: trustedDays * 86400, Secure: s.secure(l), HttpOnly: true, SameSite: http.SameSiteStrictMode})
	}
	s.signedIn(w, r, l, login, nil)
}

func (s *Server) resendCode(w http.ResponseWriter, r *http.Request, l Listener, _ *Session) {
	var b struct{ Ticket string }
	if p := readJSON(r, &b); p != nil {
		writeProblem(w, p)
		return
	}
	if p := s.ID.ResendCode(visitor(r, l), b.Ticket); p != nil {
		writeProblem(w, p)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) signOut(w http.ResponseWriter, r *http.Request, l Listener, se *Session) {
	s.Sessions.SignOut(se)
	if l == ListenerScreen {
		s.Hardware.Terminal(false)
	}
	http.SetCookie(w, &http.Cookie{Name: s.cookieName(l), Value: "", Path: "/", MaxAge: -1,
		Secure: s.secure(l), HttpOnly: true, SameSite: http.SameSiteStrictMode})
	// ZOOMRIYA ID's, where each was set (and a session cookie from before it
	// had its own path).
	for _, c := range [][2]string{{TokenCookie, "/"}, {SessionCookie, SessionCookiePath}, {SessionCookie, "/"}} {
		http.SetCookie(w, &http.Cookie{Name: c[0], Value: "", Path: c[1], MaxAge: -1,
			Secure: s.secure(l), HttpOnly: true, SameSite: http.SameSiteLaxMode})
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// What a locked desktop may still ask.
var lockOpen = map[string]bool{"/api/unlock": true, "/api/sign-out": true, "/api/events": true}

// lock: the screen locked in this browser; it stays locked if the page is
// opened again, until the admin's password.
func (s *Server) lock(w http.ResponseWriter, r *http.Request, l Listener, se *Session) {
	se.SetLocked(true)
	if l == ListenerScreen {
		s.Hardware.Terminal(false)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) unlock(w http.ResponseWriter, r *http.Request, l Listener, se *Session) {
	var b struct{ Password string }
	if p := readJSON(r, &b); p != nil {
		writeProblem(w, p)
		return
	}
	if p := s.passwordAgain(se.Login(), &b.Password); p != nil {
		if p.Code == "not_your_password" || p.Code == "password_needed" {
			p.Code = "wrong_unlock"
		}
		writeProblem(w, p)
		return
	}
	se.SetLocked(false)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// recover: Can't sign in? The setup code from the sticker lets an admin back
// in, at the box's own screen only.
func (s *Server) recover(w http.ResponseWriter, r *http.Request, l Listener, _ *Session) {
	if l != ListenerScreen {
		writeProblem(w, problem(http.StatusForbidden, "at_the_box"))
		return
	}
	var b struct {
		SetupCode string `json:"setup_code"`
		Username  string `json:"username"`
		Password  string `json:"password"`
	}
	if p := readJSON(r, &b); p != nil {
		writeProblem(w, p)
		return
	}
	fields := map[string]json.RawMessage{}
	for k, v := range map[string]string{"setup_code": b.SetupCode, "username": b.Username, "password": b.Password} {
		fields[k], _ = json.Marshal(v)
	}
	answer, p := s.Agent.Ask("box-screen", "admin-recover", fields)
	if p != nil {
		writeProblem(w, p)
		return
	}
	writeJSON(w, http.StatusOK, answer)
}

// --- The agent --------------------------------------------------------------

func (s *Server) agent(w http.ResponseWriter, r *http.Request, l Listener, se *Session) {
	var b struct {
		Request  map[string]json.RawMessage `json:"request"`
		Password *string                    `json:"password"`
	}
	if p := readJSON(r, &b); p != nil {
		writeProblem(w, p)
		return
	}
	var op string
	json.Unmarshal(b.Request["op"], &op)
	rule, ok := agentRules[op]
	if !ok || rule.SignedOut || (rule.Screen && l != ListenerScreen) {
		writeProblem(w, problem(http.StatusForbidden, "not_allowed"))
		return
	}
	login := se.Login()
	now := s.Now()
	if rule.needsPassword(b.Request) && !(op == "restart" && se.RestartAllowed(now)) {
		if p := s.passwordAgain(login, b.Password); p != nil {
			writeProblem(w, p)
			return
		}
	}
	answer, p := s.Agent.Ask(login.Member.Username, op, b.Request)
	if p != nil {
		writeProblem(w, p)
		return
	}
	// The terminal turned off, from anywhere: its window on the box's screen
	// closes too (su's shell in it isn't a login session the agent ends).
	if op == "advanced-access" {
		var action string
		json.Unmarshal(b.Request["action"], &action)
		if action == "console-off" {
			s.Hardware.Terminal(false)
		}
	}
	// A restore or a reset is followed by a restart, not asked again.
	if op == "restore-point-restore" || op == "factory-reset" {
		se.AllowRestart(now)
	}
	writeJSON(w, http.StatusOK, answer)
}

// passwordAgain checks the admin's password with ZOOMRIYA ID, without
// signing in or out.
func (s *Server) passwordAgain(login *Login, password *string) *Problem {
	if password == nil || *password == "" {
		return problem(http.StatusForbidden, "password_needed")
	}
	ok, p := s.ID.PasswordIs(login, *password)
	if p != nil {
		return p
	}
	if !ok {
		return problem(http.StatusForbidden, "not_your_password")
	}
	return nil
}

// --- Each admin's settings, and the box's ---------------------------------

func (s *Server) prefsGet(w http.ResponseWriter, r *http.Request, l Listener, se *Session) {
	writeJSON(w, http.StatusOK, s.Store.Load(se.Login().Member.ID))
}

func (s *Server) prefsPut(w http.ResponseWriter, r *http.Request, l Listener, se *Session) {
	var b map[string]any
	if p := readJSON(r, &b); p != nil {
		writeProblem(w, p)
		return
	}
	member := se.Login().Member.ID
	before := s.Store.Load(member)
	prefs, err := s.Store.Save(member, b)
	if err != nil {
		writeProblem(w, problem(http.StatusInternalServerError, "not_saved"))
		return
	}
	// Their keyboard and mouse change on the box's screen while they're
	// signed in there.
	if s.Sessions.AtScreen(member) && inputChanged(before, prefs) {
		go s.applyScreen(prefs)
	}
	writeJSON(w, http.StatusOK, prefs)
}

func (s *Server) boxPatch(w http.ResponseWriter, r *http.Request, l Listener, se *Session) {
	var b map[string]any
	if p := readJSON(r, &b); p != nil {
		writeProblem(w, p)
		return
	}
	box, err := s.Store.SaveBox(b)
	if errors.Is(err, errNotAllowed) {
		writeProblem(w, problem(http.StatusBadRequest, "bad_request"))
		return
	} else if err != nil {
		writeProblem(w, problem(http.StatusInternalServerError, "not_saved"))
		return
	}
	writeJSON(w, http.StatusOK, box)
}

// boxPicture: the family's own background, shown before anyone signs in too.
func (s *Server) boxPicture(w http.ResponseWriter, r *http.Request, l Listener, _ *Session) {
	f, err := os.Open(s.Store.Picture())
	if err != nil {
		writeProblem(w, problem(http.StatusNotFound, "not_found"))
		return
	}
	defer f.Close()
	fi, _ := f.Stat()
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeContent(w, r, "box.jpg", fi.ModTime(), f)
}

// --- People (ZOOMRIYA ID's /users) ------------------------------------------

func (s *Server) people(w http.ResponseWriter, r *http.Request, l Listener, se *Session) {
	answer, p := s.ID.Ask(se.Login(), "GET", "/users", nil)
	if p != nil {
		writeProblem(w, p)
		return
	}
	writeJSON(w, http.StatusOK, answer)
}

func (s *Server) activity(w http.ResponseWriter, r *http.Request, l Listener, se *Session) {
	query := ""
	if before := r.URL.Query().Get("before"); before != "" {
		if _, err := strconv.Atoi(before); err != nil {
			writeProblem(w, problem(http.StatusBadRequest, "bad_request"))
			return
		}
		query = "?before=" + before
	}
	answer, p := s.ID.Ask(se.Login(), "GET", "/users/activity"+query, nil)
	if p != nil {
		writeProblem(w, p)
		return
	}
	writeJSON(w, http.StatusOK, answer)
}

func (s *Server) personAdd(w http.ResponseWriter, r *http.Request, l Listener, se *Session) {
	var fields map[string]any
	if p := readJSON(r, &fields); p != nil {
		writeProblem(w, p)
		return
	}
	login := se.Login()
	answer, p := s.ID.Ask(login, "POST", "/users", fields)
	if p != nil {
		writeProblem(w, p)
		return
	}
	child := ""
	if _, ok := fields["birth_year"]; ok {
		child = ", a child"
	}
	s.Journal.Change(login.Member.Username, "people-add",
		"Added "+asString(fields["display_name"])+" (@"+asString(fields["username"])+")"+child)
	writeJSON(w, http.StatusOK, answer)
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}

func shownName(person map[string]any) string {
	if n := asString(person["display_name"]); n != "" {
		return n
	}
	return asString(person["username"])
}

// personChange: a change to someone's account. Making or removing an admin
// and turning an account off ask for the password again, and so does a new
// password, anyone's: with it someone could sign in as them.
func (s *Server) personChange(w http.ResponseWriter, r *http.Request, l Listener, se *Session) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeProblem(w, problem(http.StatusBadRequest, "bad_request"))
		return
	}
	var b struct {
		Fields   map[string]any `json:"fields"`
		Password *string        `json:"password"`
	}
	if p := readJSON(r, &b); p != nil {
		writeProblem(w, p)
		return
	}
	login := se.Login()
	_, role := b.Fields["role"]
	off := b.Fields["is_active"] == false
	_, newPassword := b.Fields["password"]
	if role || off || newPassword {
		if p := s.passwordAgain(login, b.Password); p != nil {
			writeProblem(w, p)
			return
		}
	}
	if newPassword && id == login.Member.ID {
		b.Fields["current_password"] = *b.Password // ZOOMRIYA ID asks it too
	}
	answer, p := s.ID.Ask(login, "PATCH", "/users/"+strconv.Itoa(id), b.Fields)
	if p != nil {
		writeProblem(w, p)
		return
	}
	person, _ := answer.(map[string]any)
	who := shownName(person)
	op, message := "people-change", "Changed "+who+"'s details (@"+asString(person["username"])+")"
	switch {
	case b.Fields["role"] == "admin":
		op, message = "people-role", "Made "+who+" an admin"
	case role:
		op, message = "people-role", "Removed "+who+" as admin"
	case off:
		op, message = "people-off", "Turned off "+who+"'s account"
	case b.Fields["is_active"] == true:
		op, message = "people-on", "Turned on "+who+"'s account"
	case newPassword:
		op, message = "people-password", "Set a new password for "+who
	}
	s.Journal.Change(login.Member.Username, op, message)
	// No longer an admin, or turned off: signed out of Box Desktop at once.
	if (role && b.Fields["role"] != "admin") || off {
		s.Sessions.EndMember(id)
	}
	writeJSON(w, http.StatusOK, answer)
}

// personDelete deletes an account that is turned off, for good, with the
// admin's password. ZOOMRIYA ID refuses one that is on, and your own.
func (s *Server) personDelete(w http.ResponseWriter, r *http.Request, l Listener, se *Session) {
	id, err := strconv.Atoi(r.PathValue("id"))
	var b struct {
		Password *string `json:"password"`
	}
	if err != nil || id <= 0 {
		writeProblem(w, problem(http.StatusBadRequest, "bad_request"))
		return
	}
	if p := readJSON(r, &b); p != nil {
		writeProblem(w, p)
		return
	}
	login := se.Login()
	if p := s.passwordAgain(login, b.Password); p != nil {
		writeProblem(w, p)
		return
	}
	// Their name, for the journal, while there still is one.
	who := "#" + strconv.Itoa(id)
	if everyone, p := s.ID.Ask(login, "GET", "/users", nil); p == nil {
		people, _ := everyone.([]any)
		for _, each := range people {
			person, _ := each.(map[string]any)
			if n, _ := person["id"].(float64); int(n) == id {
				who = shownName(person) + " (@" + asString(person["username"]) + ")"
			}
		}
	}
	if _, p := s.ID.Ask(login, "DELETE", "/users/"+strconv.Itoa(id), nil); p != nil {
		writeProblem(w, p)
		return
	}
	s.Journal.Change(login.Member.Username, "people-delete", "Deleted the account of "+who)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

var sessionID = regexp.MustCompile(`^[0-9a-f]{32}$`)

// mySessions: where this admin is signed in, or (DELETE) signing out of one.
func (s *Server) mySessions(w http.ResponseWriter, r *http.Request, l Listener, se *Session) {
	path := "/auth/me/sessions"
	if r.Method == http.MethodDelete {
		id := r.PathValue("id")
		if !sessionID.MatchString(id) {
			writeProblem(w, problem(http.StatusBadRequest, "bad_request"))
			return
		}
		path += "/" + id
	}
	answer, p := s.ID.Ask(se.Login(), r.Method, path, nil)
	if p != nil {
		writeProblem(w, p)
		return
	}
	writeJSON(w, http.StatusOK, answer)
}

// --- The page's event stream -------------------------------------------------

// events keeps the page told while it's open: a heartbeat, and the moment
// its sign-in ends. While a page is open, its sign-in isn't idle.
func (s *Server) events(w http.ResponseWriter, r *http.Request, l Listener, se *Session) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeProblem(w, problem(http.StatusInternalServerError, "no_stream"))
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	se.Stream(s.Sessions.Now(), 1)
	defer func() { se.Stream(s.Sessions.Now(), -1) }()
	io.WriteString(w, "retry: 3000\n\n")
	flusher.Flush()
	beat := time.NewTicker(20 * time.Second)
	defer beat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-se.Done:
			io.WriteString(w, "event: signed-out\ndata: {}\n\n")
			flusher.Flush()
			return
		case <-beat.C:
			io.WriteString(w, ": beat\n\n")
			flusher.Flush()
		}
	}
}

// --- The desktop's files -----------------------------------------------------

func (s *Server) static(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "", http.StatusMethodNotAllowed)
		return
	}
	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if name == "" {
		name = "index.html"
	}
	if fi, err := fs.Stat(s.Web, name); err != nil || fi.IsDir() {
		// The desktop is one page: anything else is its own.
		if path.Ext(name) != "" {
			http.NotFound(w, r)
			return
		}
		name = "index.html"
	}
	if strings.HasPrefix(name, "assets/") {
		// Vite names each file by its content.
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	http.ServeFileFS(w, r, s.Web, name)
}
