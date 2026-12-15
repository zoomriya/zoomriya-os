package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"zoomriya.com/os/localhttp"
)

// Member: a test member's sign-in (members file: one "username password" a line).
type Member struct{ Username, Password string }

// ReadMembers reads the test members, at most the ones needed.
func ReadMembers(path string) ([]Member, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("the test members (%s): %w", path, err)
	}
	var members []Member
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, password, ok := strings.Cut(line, " ")
		if !ok || strings.TrimSpace(password) == "" {
			return nil, fmt.Errorf("%s: each line is a username, a space and a password", path)
		}
		members = append(members, Member{name, strings.TrimSpace(password)})
	}
	if len(members) == 0 {
		return nil, fmt.Errorf("%s: no test members", path)
	}
	return members, nil
}

// Services: where the bench asks, as the apps do (unix:<name>.sock:<path>).
type Services struct {
	ID    string // ZOOMRIYA ID's API
	Model string // the model service's API
}

// Each member signs in once and keeps the token for tokenReuse: ZOOMRIYA ID
// lets one address sign in 10 times a minute, and everything on the box is
// one address. Its tokens last 15 minutes.
const tokenReuse = 10 * time.Minute

type signedIn struct {
	token string
	at    time.Time
}

var (
	signedInMu sync.Mutex
	signedInAs = map[string]signedIn{}
)

func (s Services) signIn(ctx context.Context, m Member) (string, error) {
	key := s.ID + "\x00" + m.Username + "\x00" + m.Password
	signedInMu.Lock()
	kept, ok := signedInAs[key]
	signedInMu.Unlock()
	if ok && time.Since(kept.at) < tokenReuse {
		return kept.token, nil
	}
	for tries := 0; ; tries++ {
		token, wait, err := s.login(ctx, m)
		if err == nil {
			signedInMu.Lock()
			signedInAs[key] = signedIn{token, time.Now()}
			signedInMu.Unlock()
			return token, nil
		}
		// Too many sign-ins this minute: wait as ZOOMRIYA ID says, a few times.
		if wait <= 0 || tries >= 5 {
			return "", err
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(wait):
		}
	}
}

// login: one sign-in; on 429, how long ZOOMRIYA ID asks to wait.
func (s Services) login(ctx context.Context, m Member) (string, time.Duration, error) {
	base, client, err := localhttp.Client(s.ID, 15*time.Second)
	if err != nil {
		return "", 0, err
	}
	body, _ := json.Marshal(map[string]string{"username": m.Username, "password": m.Password})
	request, _ := http.NewRequestWithContext(ctx, http.MethodPost, base+"/auth/login", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response, err := client.Do(request)
	if err != nil {
		return "", 0, err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusTooManyRequests {
		wait := 60 * time.Second
		if n, err := strconv.Atoi(response.Header.Get("Retry-After")); err == nil && n >= 0 {
			wait = time.Duration(n+1) * time.Second
		}
		return "", wait, fmt.Errorf("%s could not sign in (%s): too many sign-ins", m.Username, response.Status)
	}
	var token struct {
		AccessToken string `json:"access_token"`
	}
	if response.StatusCode != http.StatusOK || json.NewDecoder(response.Body).Decode(&token) != nil || token.AccessToken == "" {
		return "", 0, fmt.Errorf("%s could not sign in (%s): use a member without a second step or a temporary password", m.Username, response.Status)
	}
	return token.AccessToken, 0, nil
}

// Asked: one member's answer, as timed.
type Asked struct {
	Member     string  `json:"member"`
	Question   string  `json:"question"`
	FirstWords float64 `json:"first_words_s"`
	Total      float64 `json:"total_s"`
	Pieces     int     `json:"pieces"`
	Words      int     `json:"words"`
	// Answer: the words themselves, to judge each model file's answers.
	Answer    string  `json:"answer"`
	PerSecond float64 `json:"pieces_per_s"`
	Error     string  `json:"error,omitempty"`
}

// Questions the test members ask, one each in turn: short family questions
// with a long fixed beginning, as Myira's prompts have (rules first).
var Questions = []string{
	"What could we cook tonight with rice, eggs and spinach?",
	"Explain in three sentences why the sky is blue.",
	"Write a short, friendly reminder that swim class moved to 5 pm.",
	"Give me three ideas for a rainy Saturday with two kids.",
	"How do I explain fractions to a nine-year-old?",
	"Summarise: the school trip is on Friday, bring lunch, back by 4.",
	"Suggest a name for a family photo album from our summer at the lake.",
	"What is a good bedtime routine for a five-year-old?",
	"Rewrite more politely: the dishes are yours tonight.",
	"List four things to pack for a weekend of camping.",
}

// Rules: a fixed beginning of a few hundred words, the same for everyone,
// as Myira's prompts begin (so prompt reuse is measured too).
var Rules = strings.Repeat("You are Myira, the family's assistant on their own box. Answer briefly and kindly, in plain words. ", 12)

// Load: n members ask at the same time through the model service.
func Load(ctx context.Context, s Services, members []Member, n int) ([]Asked, error) {
	if n > len(members) {
		return nil, fmt.Errorf("%d members asked for, %d in the members file", n, len(members))
	}
	tokens := make([]string, n)
	for i := range n {
		token, err := s.signIn(ctx, members[i])
		if err != nil {
			return nil, err
		}
		tokens[i] = token
	}
	results := make([]Asked, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			question := Questions[i%len(Questions)]
			results[i] = s.ask(ctx, tokens[i], question)
			results[i].Member = members[i].Username
		}(i)
	}
	wg.Wait()
	return results, nil
}

func (s Services) ask(ctx context.Context, token, question string) Asked {
	out := Asked{Question: question}
	base, client, err := localhttp.Client(s.Model, 0)
	if err != nil {
		out.Error = err.Error()
		return out
	}
	body, _ := json.Marshal(map[string]any{
		"messages": []map[string]string{
			{"role": "system", "content": Rules},
			{"role": "user", "content": question},
		},
		"max_tokens": 200, "priority": "interactive",
	})
	request, _ := http.NewRequestWithContext(ctx, http.MethodPost, base+"/complete/stream", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+token)
	start := time.Now()
	response, err := client.Do(request)
	if err != nil {
		out.Error = err.Error()
		return out
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		out.Error = response.Status
		return out
	}
	var text strings.Builder
	lines := bufio.NewScanner(response.Body)
	lines.Buffer(make([]byte, 64*1024), 1<<20)
	for lines.Scan() {
		var event struct {
			Text  string `json:"text"`
			Done  bool   `json:"done"`
			Error string `json:"error"`
		}
		if json.Unmarshal(lines.Bytes(), &event) != nil {
			continue
		}
		if event.Error != "" {
			out.Error = event.Error
			break
		}
		if event.Text != "" {
			if out.Pieces == 0 {
				out.FirstWords = seconds(time.Since(start))
			}
			out.Pieces++
			text.WriteString(event.Text)
		}
		if event.Done {
			break
		}
	}
	if err := lines.Err(); err != nil && !errors.Is(err, context.Canceled) {
		out.Error = err.Error()
	}
	out.Total = seconds(time.Since(start))
	out.Answer = text.String()
	out.Words = len(strings.Fields(out.Answer))
	if writing := out.Total - out.FirstWords; writing > 0 && out.Pieces > 1 {
		out.PerSecond = round(float64(out.Pieces-1) / writing)
	}
	return out
}

func seconds(d time.Duration) float64 { return round(d.Seconds()) }

func round(f float64) float64 { return float64(int(f*1000+0.5)) / 1000 }

// Summary: the slowest first words, the average speed, how many failed.
type Summary struct {
	Askers         int     `json:"askers"`
	SlowestFirst   float64 `json:"slowest_first_words_s"`
	AverageFirst   float64 `json:"average_first_words_s"`
	AveragePerSec  float64 `json:"average_pieces_per_s"`
	TotalPerSecond float64 `json:"total_pieces_per_s"`
	Failed         int     `json:"failed"`
}

func Summarise(all []Asked) Summary {
	s := Summary{Askers: len(all)}
	var first, speed, longest float64
	pieces, ok := 0, 0
	for _, a := range all {
		if a.Error != "" {
			s.Failed++
			continue
		}
		ok++
		first += a.FirstWords
		speed += a.PerSecond
		pieces += a.Pieces
		s.SlowestFirst = max(s.SlowestFirst, a.FirstWords)
		longest = max(longest, a.Total)
	}
	if ok > 0 {
		s.AverageFirst = round(first / float64(ok))
		s.AveragePerSec = round(speed / float64(ok))
	}
	if longest > 0 {
		s.TotalPerSecond = round(float64(pieces) / longest)
	}
	return s
}
