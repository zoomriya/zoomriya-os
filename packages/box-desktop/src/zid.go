// Signing in with the box's ZOOMRIYA ID, as every app does (box-desktop.md
// §7), and People's requests (ZOOMRIYA ID's own /users). The same requests as
// the native desktop's signin.py; its words are the page's, so a refusal is a
// code here, which the page turns into the same sentence in the admin's
// language.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"zoomriya.com/os/localhttp"
)

// SessionCookie and TokenCookie are ZOOMRIYA ID's cookies
// (zoomriya_identity.identity's SESSION_COOKIE_NAME and AUTH_COOKIE_NAME).
const (
	SessionCookie = "zoomriya.auth.session"
	TokenCookie   = "zoomriya.auth.token"
	// SessionCookiePath is where a browser sends the session cookie: ZOOMRIYA
	// ID's sign-in routes only, never an app (its SESSION_COOKIE_PATH).
	SessionCookiePath = "/id/api/v1/auth"
)

// Problem is a refusal for the page to word: Code says which, Ticket and
// SentTo go with the emailed code, Detail is ZOOMRIYA ID's own words
// (English) where it gives them.
type Problem struct {
	Status int    `json:"-"`
	Code   string `json:"code"`
	Ticket string `json:"ticket,omitempty"`
	// SentTo: where the sign-in code went, partly hidden (e•••@gmail.com).
	SentTo string `json:"sent_to,omitempty"`
	Detail string `json:"detail,omitempty"`
	// Error is the agent's own sentence, already meant for an admin.
	Error string `json:"error,omitempty"`
}

func problem(status int, code string) *Problem { return &Problem{Status: status, Code: code} }

// Member is a signed-in admin, as ZOOMRIYA ID knows them.
type Member struct {
	ID       int    `json:"id"`
	Username string `json:"username"`
	Name     string `json:"name"`
}

// Login is what a sign-in gives: the member, their access token, and the
// login's session cookie that renews it.
type Login struct {
	Member  Member
	Token   string
	Session string
	// Cookies: ZOOMRIYA ID's own, as it set them at this sign-in. The
	// browser gets them too, so the apps in Box Desktop's windows open
	// signed in, as the native desktop's app windows did.
	Cookies []*http.Cookie
	// From: who signed in, sent along when the token is renewed.
	From Visitor
}

// Visitor is the browser behind a sign-in, for the list of signed-in devices
// and the family's activity in ZOOMRIYA ID: without it, every sign-in here
// would look like box-desktopd's own.
type Visitor struct {
	Agent   string
	Address string
}

// visitor reads it from the request. ZOOMRIYA ID tells the two names apart
// (its app.sessions: BOX_SCREEN, BOX_DESKTOP).
func visitor(r *http.Request, l Listener) Visitor {
	if l == ListenerScreen {
		return Visitor{Agent: "ZOOMRIYA-Box-Screen"}
	}
	v := Visitor{Agent: "ZOOMRIYA-Box-Desktop " + r.UserAgent()}
	// Through ZOOMRIYA Connect it's the box's own address, which says nothing.
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		if ip := net.ParseIP(host); ip != nil && !ip.IsLoopback() {
			v.Address = host
		}
	}
	return v
}

type ZoomriyaID struct {
	API    string
	Client *http.Client
}

// NewZoomriyaID: ZOOMRIYA ID at its address (unix:id.sock:/id/api/v1 on the
// box, over its socket). A broken address is a ZOOMRIYA ID that never answers.
func NewZoomriyaID(api string) *ZoomriyaID {
	base, client, err := localhttp.Client(api, 15*time.Second)
	if err != nil {
		log.Printf("ZOOMRIYA ID's address: %v", err)
		base, client = "http://invalid", &http.Client{Timeout: 15 * time.Second}
	}
	return &ZoomriyaID{API: base, Client: client}
}

type idAnswer struct {
	Status  int
	Body    map[string]any
	List    []any
	Header  http.Header
	Cookies []*http.Cookie
}

// errUnreachable: ZOOMRIYA ID didn't answer at all.
var errUnreachable = errors.New("ZOOMRIYA ID isn't responding")

func (z *ZoomriyaID) open(method, path string, body any, token, cookie string) (*idAnswer, error) {
	return z.openFrom(Visitor{}, method, path, body, token, cookie)
}

func (z *ZoomriyaID) openFrom(from Visitor, method, path string, body any, token, cookie string) (*idAnswer, error) {
	var data io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		data = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, z.API+path, data)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: SessionCookie, Value: cookie})
	}
	if from.Agent != "" {
		req.Header.Set("User-Agent", from.Agent)
	}
	if from.Address != "" {
		req.Header.Set("X-Forwarded-For", from.Address)
	}
	resp, err := z.Client.Do(req)
	if err != nil {
		return nil, errUnreachable
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	a := &idAnswer{Status: resp.StatusCode, Header: resp.Header, Cookies: resp.Cookies()}
	if len(bytes.TrimSpace(raw)) > 0 {
		if raw[0] == '[' {
			json.Unmarshal(raw, &a.List)
		} else {
			json.Unmarshal(raw, &a.Body)
		}
	}
	return a, nil
}

func str(m map[string]any, key string) string {
	if v, ok := m[key].(string); ok {
		return v
	}
	return ""
}

// signingIn: one step of a sign-in, its refusals as signin.py words them.
func (z *ZoomriyaID) signingIn(from Visitor, method, path string, body any, token string) (*idAnswer, *Problem) {
	a, err := z.openFrom(from, method, path, body, token, "")
	if err != nil {
		return nil, problem(http.StatusBadGateway, "id_down")
	}
	if a.Status < 300 {
		return a, nil
	}
	secondStep := strings.Contains(path, "second-step")
	switch {
	case a.Status == 403 && str(a.Body, "code") == "new_password_needed":
		return nil, problem(403, "new_password_needed")
	case a.Status == 403 && str(a.Body, "code") == "second_step_needed":
		return nil, &Problem{Status: 403, Code: "second_step_needed", Ticket: str(a.Body, "ticket"),
			SentTo: str(a.Body, "sent_to")}
	case a.Status == 503:
		// The family's email account didn't send the code.
		return nil, problem(503, "code_not_sent")
	case a.Status == 429 && strings.HasSuffix(path, "/resend"):
		return nil, problem(429, "resend_soon")
	case a.Status == 400 && secondStep:
		return nil, problem(400, "wrong_code")
	case a.Status == 401 && secondStep:
		return nil, problem(401, "too_slow")
	case a.Status == 401:
		return nil, problem(401, "wrong_password")
	case a.Status == 400 && weakPassword(a) != "":
		return nil, problem(400, weakPassword(a))
	case a.Status == 400 && strings.HasSuffix(path, "/new-password"):
		return nil, problem(400, "password_in_use")
	case a.Status == 429:
		return nil, tooMany(a)
	}
	return nil, problem(http.StatusBadGateway, "id_failed")
}

// tooMany: ZOOMRIYA ID locks one person's password for 15 minutes after five
// wrong ones, wherever they were typed; a shorter wait is for too many tries.
func tooMany(a *idAnswer) *Problem {
	if wait, _ := strconv.Atoi(a.Header.Get("Retry-After")); wait > 60 {
		return problem(429, "locked")
	}
	return problem(429, "too_many")
}

// SignIn: the password; trusted is the token a device got when it last
// passed the emailed code, so it isn't asked again (thirty days).
func (z *ZoomriyaID) SignIn(from Visitor, username, password, trusted string) (*Login, *Problem) {
	a, p := z.signingIn(from, "POST", "/auth/login", map[string]string{
		"username": strings.TrimSpace(username), "password": password, "trusted_device": trusted}, "")
	if p != nil {
		return nil, p
	}
	return z.admin(from, a)
}

// SignInWithNewPassword: the first sign-in with a temporary password; their
// own replaces it.
func (z *ZoomriyaID) SignInWithNewPassword(from Visitor, username, password, newPassword, trusted string) (*Login, *Problem) {
	a, p := z.signingIn(from, "POST", "/auth/login/new-password", map[string]string{
		"username": strings.TrimSpace(username), "password": password, "new_password": newPassword,
		"trusted_device": trusted}, "")
	if p != nil {
		return nil, p
	}
	return z.admin(from, a)
}

// SignInWithCode: the code ZOOMRIYA ID emailed. With remember, the token
// that trusts this device for thirty days comes back too.
func (z *ZoomriyaID) SignInWithCode(from Visitor, ticket, code string, remember bool) (*Login, string, *Problem) {
	a, p := z.signingIn(from, "POST", "/auth/login/second-step",
		map[string]any{"ticket": ticket, "code": strings.TrimSpace(code), "remember": remember}, "")
	if p != nil {
		return nil, "", p
	}
	login, p := z.admin(from, a)
	if p != nil {
		return nil, "", p
	}
	return login, str(a.Body, "trusted_device"), nil
}

// ResendCode: a new code to the same address.
func (z *ZoomriyaID) ResendCode(from Visitor, ticket string) *Problem {
	_, p := z.signingIn(from, "POST", "/auth/login/second-step/resend", map[string]string{"ticket": ticket}, "")
	return p
}

// admin: who signed in, if they're an admin; Box Desktop is for the box's
// admins only.
func (z *ZoomriyaID) admin(from Visitor, a *idAnswer) (*Login, *Problem) {
	token := str(a.Body, "access_token")
	me, p := z.signingIn(from, "GET", "/auth/me", nil, token)
	if p != nil {
		return nil, p
	}
	if str(me.Body, "role") != "admin" {
		// This sign-in only: their own devices stay signed in.
		z.open("POST", "/auth/logout", nil, token, "")
		return nil, problem(403, "not_admin")
	}
	id, _ := me.Body["id"].(float64)
	name := str(me.Body, "display_name")
	if name == "" {
		name = str(me.Body, "username")
	}
	login := &Login{Member: Member{ID: int(id), Username: str(me.Body, "username"), Name: name}, Token: token, From: from}
	for _, c := range a.Cookies {
		// ZOOMRIYA ID also takes away a session cookie from before it had its
		// own path (an empty one, already ended): that isn't the session.
		if c.Name == SessionCookie && c.Value != "" && c.MaxAge >= 0 {
			login.Session = c.Value
		}
		if c.Name == SessionCookie || c.Name == TokenCookie {
			login.Cookies = append(login.Cookies, c)
		}
	}
	return login, nil
}

// PasswordIs: is this the signed-in admin's password? For "your password
// again": nothing is signed in or out, and no code is asked.
func (z *ZoomriyaID) PasswordIs(login *Login, password string) (bool, *Problem) {
	for attempt := 1; attempt <= 2; attempt++ {
		a, err := z.open("POST", "/auth/me/confirm-password", map[string]string{"password": password}, login.Token, "")
		if err != nil {
			return false, problem(http.StatusBadGateway, "id_down")
		}
		switch {
		case a.Status < 300:
			return true, nil
		case a.Status == 401 && str(a.Body, "code") == "wrong_password":
			return false, nil // asked once: each wrong try counts
		case a.Status == 401 && attempt == 1 && z.Renew(login):
			continue
		case a.Status == 401:
			return false, problem(401, "sign_in_again")
		case a.Status == 429:
			return false, tooMany(a)
		default:
			return false, problem(http.StatusBadGateway, "check_failed")
		}
	}
	return false, nil
}

// SignOut ends this sign-in's session in ZOOMRIYA ID; the admin's other
// devices stay signed in. ranOut: nobody pressed Sign out, so a session that
// an app in the same browser still uses is left alone.
func (z *ZoomriyaID) SignOut(login *Login, ranOut bool) {
	path := "/auth/logout"
	if ranOut {
		path += "?idle=true"
	}
	z.open("POST", path, nil, login.Token, login.Session)
}

// Over: this sign-in's session was ended in ZOOMRIYA ID (signed out from
// another device or everywhere, a new password). False while it's on, and
// when ZOOMRIYA ID doesn't answer: a restart of it signs nobody out.
func (z *ZoomriyaID) Over(login *Login) bool {
	if me, err := z.open("GET", "/auth/me", nil, login.Token, ""); err != nil || me.Status != http.StatusUnauthorized {
		return false
	}
	// Run out, or ended? The session says.
	a, err := z.openFrom(login.From, "POST", "/auth/refresh", nil, "", login.Session)
	return err == nil && a.Status == http.StatusUnauthorized
}

// weakPassword: ZOOMRIYA ID's code for a password that's easy to guess
// (its app.password_rules), which the page words; "" for any other refusal.
func weakPassword(a *idAnswer) string {
	switch code := str(a.Body, "code"); code {
	case "password_too_common", "password_like_name":
		return code
	}
	return ""
}

// Renew: a new access token with the login's session cookie.
func (z *ZoomriyaID) Renew(login *Login) bool {
	if login.Session == "" {
		return false
	}
	a, err := z.openFrom(login.From, "POST", "/auth/refresh", nil, "", login.Session)
	if err != nil || a.Status >= 300 {
		return false
	}
	if t := str(a.Body, "access_token"); t != "" {
		login.Token = t
		return true
	}
	return false
}

// Ask is a /users request as this admin, renewing the token once if it ran
// out. The answer is ZOOMRIYA ID's JSON, passed on as it is.
func (z *ZoomriyaID) Ask(login *Login, method, path string, body any) (any, *Problem) {
	for attempt := 1; attempt <= 2; attempt++ {
		a, err := z.open(method, path, body, login.Token, "")
		if err != nil {
			return nil, problem(http.StatusBadGateway, "id_down")
		}
		switch {
		case a.Status < 300:
			if a.List != nil {
				return a.List, nil
			}
			if a.Body == nil {
				return map[string]any{}, nil
			}
			return a.Body, nil
		case a.Status == 401 && attempt == 1 && z.Renew(login):
			continue
		case a.Status == 401:
			return nil, problem(401, "sign_in_again")
		case a.Status == 403:
			return nil, problem(403, "admins_only")
		case a.Status == 409:
			return nil, problem(409, "username_taken")
		case a.Status == 400 && weakPassword(a) != "":
			return nil, problem(400, weakPassword(a))
		case a.Status == 400:
			p := problem(400, "not_accepted")
			p.Detail = str(a.Body, "detail")
			return nil, p
		default:
			return nil, problem(http.StatusBadGateway, "change_failed")
		}
	}
	return nil, problem(401, "sign_in_again")
}
