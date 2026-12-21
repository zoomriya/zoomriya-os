// The OS's own Myira (box-desktop.md §4, Myira): Box Desktop's help when
// the Myira app isn't on for this admin. She helps with the box and holds an
// ordinary conversation: a how-to is one of Support Center's Help topics, word
// for word, with a button to its tool and section; the box's state comes from
// the OS's tools, and only then does the model put it in a few plain words;
// anything else the model answers itself, with the panel's chat before it.
// She keeps no chats: the panel's chat is gone when it's closed.
//
// Written for this repository: it holds no other Myira's code or words. It
// answers in the assistant contract's shape (docs/assistant-contract.md), so
// the panel shows either Myira the same way. Its fixed replies are sent as a
// "say" code and worded by the page, in the admin's language.
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type osMyira struct{ s *Server }

func (s *Server) osMyira() osMyira { return osMyira{s} }

// The page's words for each "say" code (Box Desktop's po/).
const (
	sayNoModel     = "no_model"    // "Myira needs her model to answer (3.2 GB)."
	sayUnavailable = "unavailable" // "Myira can't answer right now. Try again in a moment."
	sayDeclined    = "declined"    // "Nothing was changed."
	// "That asks for your password again, so it's done in {tool} itself." (with open)
	// "If someone is hurt or in danger, call {number} now." (with number), or
	// without one: "…call your local emergency number now."
	sayEmergency = "emergency"
	// "I currently support only English and French…"
	sayLanguage = "language"
)

// ---- someone hurt or in danger (BD-18, decided 14 November 2026: a fixed line
// with the emergency number of where the family lives, before anything else) ----

var emergencyWords = regexp.MustCompile(`(?i)\b(?:emergency|hurt|injured|bleeding|can'?t breathe|not breathing|chest pain|` +
	`heart attack|stroke|overdos\w*|poison\w*|suicid\w*|kill (?:my|him|her)self|want to die|unconscious|` +
	`(?:house|kitchen) (?:is )?on fire|there'?s a fire|break-?in|broke in|intruder|in danger|` +
	`urgence|bless(?:é|e)e?s?|saigne\w*|respire (?:pas|plus)|douleur (?:à|a) la poitrine|crise cardiaque|` +
	`surdose|empoisonn\w*|suicid\w*|me tuer|envie de mourir|inconscient\w*|au feu|cambriol\w*|en danger)`)

// emergencyNumbers: the number for an ambulance, the police and the fire
// service, by country, where one number answers for all; any other country
// gets "your local emergency number", never a guess.
var emergencyNumbers = map[string]string{
	"CA": "911", "US": "911", "MX": "911",
	"GB": "999", "AU": "000", "NZ": "111", "IN": "112",
	"AT": "112", "BE": "112", "BG": "112", "HR": "112", "CY": "112", "CZ": "112", "DK": "112", "EE": "112",
	"FI": "112", "FR": "112", "DE": "112", "GR": "112", "HU": "112", "IE": "112", "IT": "112", "LV": "112",
	"LT": "112", "LU": "112", "MT": "112", "NL": "112", "PL": "112", "PT": "112", "RO": "112", "SK": "112",
	"SI": "112", "ES": "112", "SE": "112", "NO": "112", "CH": "112", "IS": "112",
}

// emergency: the fixed reply when the question says someone is hurt or in
// danger, or nil.
func (m osMyira) emergency(question, by string) map[string]any {
	if !emergencyWords.MatchString(question) {
		return nil
	}
	done := map[string]any{"type": "done", "answer": "", "choices": []any{}, "conversation_id": nil, "question_id": nil,
		"mode": "box", "fixed": true, "say": sayEmergency}
	if answer, p := m.s.Agent.Ask(by, "setup-status", nil); p == nil {
		region, _ := answer["region"].(string)
		country, _, _ := strings.Cut(strings.ToUpper(region), "-")
		if number := emergencyNumbers[country]; number != "" {
			done["number"] = number
		}
	}
	return done
}

var languageNames = map[string]string{"en": "English", "fr": "French"}

// modelRequest asks the box's model service as the admin, renewing their
// token once if it ran out.
func (m osMyira) modelRequest(ctx context.Context, login *Login, path string, body any) (*http.Response, error) {
	raw, _ := json.Marshal(body)
	for attempt := 0; ; attempt++ {
		request, client, err := localRequest(ctx, http.MethodPost, m.s.Cfg.ModelAPI, path, bytes.NewReader(raw))
		if err != nil {
			return nil, err
		}
		request.Header.Set("Authorization", "Bearer "+login.Token)
		request.Header.Set("Content-Type", "application/json")
		response, err := client.Do(request)
		if err != nil {
			return nil, err
		}
		if response.StatusCode == http.StatusUnauthorized && attempt == 0 && m.s.ID.Renew(login) {
			response.Body.Close()
			continue
		}
		return response, nil
	}
}

// ---- picking: a Help topic, a tool, or neither --------------------------------------

// toolsFor: the tools to pick from; none that changes something for a
// question that only wants to know (“asksOnly“).
func toolsFor(question string) []boxTool {
	if !asksOnly(question) {
		return boxTools
	}
	reads := []boxTool{}
	for _, tool := range boxTools {
		if !tool.Writes {
			reads = append(reads, tool)
		}
	}
	return reads
}

func pickPrompt(help []HelpTopic, tools []boxTool) string {
	var b strings.Builder
	b.WriteString("You are Myira, helping an admin at their ZOOMRIYA Box, the family's home server, in Box Desktop. " +
		"You pick what answers the question or does what is asked. Reply with JSON only: {\"pick\": ..., \"arguments\": {...}}.\n\nTools:\n")
	for _, tool := range tools {
		kind := "reads"
		if tool.Writes {
			kind = "changes something"
		}
		fmt.Fprintf(&b, "- box.%s (%s): %s", tool.Name, kind, tool.Description)
		if props, _ := tool.InputSchema["properties"].(map[string]any); len(props) > 0 {
			raw, _ := json.Marshal(props)
			fmt.Fprintf(&b, " Arguments: %s", raw)
		}
		b.WriteString("\n")
	}
	if len(help) > 0 {
		b.WriteString("\nProblems with a ready answer:\n")
		for i, topic := range help {
			fmt.Fprintf(&b, "- help:%d: %s\n", i, topic.Title)
		}
	}
	b.WriteString("\nTo open, show or go to a page or an app, or to do what only a page does: box.open_page. To change a setting: " +
		"the tool that changes it. To know how the box is now, or what happened on it: the tool that reads it " +
		"(box.resources for what is busy, box.system_log for errors). How to do something, where something is, " +
		"or anything else about the box and its pages: box.guide. Pick \"help:N\" only when the question is that very problem. " +
		"Pick \"other\" for ordinary conversation and for every question that isn't about this box (general knowledge, recipes, " +
		"homework, writing, a joke, how someone feels), also when it starts with how, where or what: you answer those yourself afterwards. " +
		"Fill the arguments from the question only; leave out what it doesn't say.")
	return b.String()
}

func pickSchema(help []HelpTopic, tools []boxTool, sure bool) map[string]any {
	choices := []string{}
	for i := range help {
		choices = append(choices, "help:"+strconv.Itoa(i))
	}
	for _, tool := range tools {
		choices = append(choices, toolApp+"."+tool.Name)
	}
	if !sure {
		choices = append(choices, "other")
	}
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"pick":      map[string]any{"type": "string", "enum": choices},
			"arguments": map[string]any{"type": "object"},
		},
		"required": []string{"pick"},
	}
}

var jsonObject = regexp.MustCompile(`(?s)\{.*\}`)

// afterChat: the question with what was said just before it, so "and for a
// soft one?" is read with the eggs it is about.
func afterChat(b askBody, before string) string {
	if len(b.Earlier) < 2 {
		return b.Question
	}
	var said strings.Builder
	said.WriteString("Said just before (only to understand the question):\n")
	for _, turn := range b.Earlier[len(b.Earlier)-2:] {
		who, text := "Admin", []rune(turn.Content)
		if turn.Role == "assistant" {
			who = "Myira"
		}
		if len(text) > 300 {
			text = text[:300]
		}
		fmt.Fprintf(&said, "%s: %s\n", who, string(text))
	}
	return said.String() + "\n" + before + b.Question
}

// pick asks the model once. found: false when it couldn't be asked.
// sure: the message is about the box, so one of its tools it is.
func (m osMyira) pick(ctx context.Context, login *Login, b askBody, sure bool) (pick string, args map[string]any, err error) {
	tools := toolsFor(b.Question)
	response, err := m.modelRequest(ctx, login, "/complete", map[string]any{
		"messages": []map[string]string{
			{"role": "system", "content": pickPrompt(b.Help, tools)},
			{"role": "user", "content": afterChat(b, "The question: ")},
		},
		"max_tokens": 200, "temperature": 0, "json_schema": pickSchema(b.Help, tools, sure),
	})
	if err != nil {
		return "", nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", nil, fmt.Errorf("the model service: %s", response.Status)
	}
	var answer struct {
		Reply string `json:"reply"`
	}
	if err := json.NewDecoder(response.Body).Decode(&answer); err != nil {
		return "", nil, err
	}
	var chosen struct {
		Pick      string         `json:"pick"`
		Arguments map[string]any `json:"arguments"`
	}
	if found := jsonObject.FindString(answer.Reply); found == "" || json.Unmarshal([]byte(found), &chosen) != nil {
		return "other", nil, nil
	}
	return chosen.Pick, chosen.Arguments, nil
}

// Ask answers a question: a Help topic word for word, a tool for the panel
// to run, or the fixed reply.
func (m osMyira) Ask(w http.ResponseWriter, r *http.Request, login *Login, b askBody) {
	// Someone hurt or in danger: before anything else, with or without a model.
	if done := m.emergency(b.Question, login.Member.Username); done != nil {
		out := stream(w)
		out.send(route())
		out.send(done)
		return
	}
	if otherLanguage(b.Question) {
		out := stream(w)
		out.send(route())
		out.send(map[string]any{"type": "done", "answer": "", "choices": []any{}, "conversation_id": nil, "question_id": nil,
			"mode": "box", "fixed": true, "say": sayLanguage})
		return
	}
	if say := smallTalk(b.Question); say != "" {
		out := stream(w)
		out.send(route())
		out.send(map[string]any{"type": "done", "answer": "", "choices": []any{}, "conversation_id": nil, "question_id": nil,
			"mode": "box", "fixed": true, "say": say})
		return
	}
	if said := clockAnswer(b.Question, b.Lang, b.TZ, time.Now()); said != "" {
		out := stream(w)
		out.send(route())
		out.send(map[string]any{"type": "done", "answer": said, "choices": []any{}, "conversation_id": nil, "question_id": nil,
			"mode": "box", "fixed": true})
		return
	}
	// What the words alone ask for needs no model.
	var picked string
	name, args := codePick(b.Question, b.Lang)
	var err error
	if name != "" {
		picked = toolApp + "." + name
	} else {
		if !m.s.modelLoaded(r.Context()) {
			out := stream(w)
			out.send(route())
			out.send(map[string]any{"type": "error", "say": sayNoModel})
			return
		}
		where := m.about(r.Context(), login, b)
		if where != aboutChat {
			picked, args, err = m.pick(r.Context(), login, b, where == aboutBox)
		}
		// "Where do I change…?" asks where: never a change.
		if tool := findTool(toolApp, strings.TrimPrefix(picked, toolApp+".")); tool != nil && tool.Writes && asksHow.MatchString(plainly(b.Question)) {
			picked, args = toolApp+".guide", map[string]any{"about": b.Question}
		}
	}
	// A town or an app nobody named: its page, never a guess.
	if key := saidNames[strings.TrimPrefix(picked, toolApp+".")]; key != "" {
		if name, _ := args[key].(string); !saidName(name, b) {
			picked, args = toolApp+".open_page", map[string]any{"page": toolPages["set_town"]}
			if key == "app" {
				picked, args = toolApp+".guide", map[string]any{"about": b.Question}
			}
		}
	}
	out := stream(w)
	out.send(route())
	if err != nil {
		out.send(map[string]any{"type": "error", "say": sayUnavailable})
		return
	}
	done := map[string]any{"type": "done", "answer": "", "choices": []any{}, "conversation_id": nil, "question_id": nil, "mode": "box"}
	switch {
	case strings.HasPrefix(picked, "help:"):
		i, err := strconv.Atoi(strings.TrimPrefix(picked, "help:"))
		if err != nil || i < 0 || i >= len(b.Help) {
			m.write(r.Context(), out, done, login, chatMessages(b), 700)
			return
		}
		topic := b.Help[i]
		// Help's own words, as Support Center shows them, and its button.
		out.send(map[string]any{"type": "text", "text": topic.Text})
		done["answer"], done["fixed"] = topic.Text, true
		done["source"] = map[string]any{"name": topic.Title}
		done["open"] = map[string]any{"tool": topic.Tool, "section": topic.Section}
	case strings.HasPrefix(picked, toolApp+"."):
		tool := findTool(toolApp, strings.TrimPrefix(picked, toolApp+"."))
		if tool == nil {
			m.write(r.Context(), out, done, login, chatMessages(b), 700)
			return
		}
		known := map[string]any{}
		if props, _ := tool.InputSchema["properties"].(map[string]any); props != nil {
			for k, v := range args {
				if _, ok := props[k]; ok {
					known[k] = v
				}
			}
		}
		event := map[string]any{"app": toolApp, "name": tool.Name, "title": tool.Title, "arguments": known, "writes": tool.Writes}
		flat := map[string]any{"type": "tool"}
		for k, v := range event {
			flat[k] = v
		}
		out.send(flat)
		done["tool"] = event
	default:
		m.write(r.Context(), out, done, login, chatMessages(b), 700)
		return
	}
	out.send(done)
}

func route() map[string]any {
	return map[string]any{"type": "route", "conversation_id": nil, "mode": "box", "fixed": false}
}

// answerPrompt: the model's few words from what a tool said, and nothing else.
func answerPrompt(step Step, lang string) string {
	result := strings.ReplaceAll(step.Result, `"""`, `'''`)
	var what string
	if step.IsError {
		what = fmt.Sprintf("Box Desktop's tool %q couldn't do it. What it said:\n\"\"\"\n%s\n\"\"\"\nSay so simply.", step.Title, result)
	} else {
		what = fmt.Sprintf("Box Desktop's tool %q answered:\n\"\"\"\n%s\n\"\"\"", step.Title, result)
	}
	return "You are Myira, the help in Box Desktop on a ZOOMRIYA Box, a family's home server, answering one of its admins. " +
		"Answer their question from the tool's answer below and nothing else, in at most three short sentences of plain words. " +
		"Use the figures exactly as they are written, never work out new ones. Never guess what the answer doesn't say, never give a link, never suggest going online. " +
		"Reply in " + languageNames[lang] + ".\n\n" + what
}

// chatMessages: ordinary conversation, with the panel's chat before it.
func chatMessages(b askBody) []map[string]string {
	messages := []map[string]string{{"role": "system", "content": "You are Myira, the family's assistant on their ZOOMRIYA Box, talking with one of its admins. " +
		"You are a woman, warm, natural and to the point. Hold an ordinary conversation and answer everyday questions: general knowledge, cooking, writing, homework, ideas. " +
		"Answer in a few short sentences, longer only when the question needs it (a recipe, a letter). " +
		"You work without the internet: for news, prices or anything recent, say you can't know it. If you aren't sure, say so; never make something up. " +
		"About health, medicines or the law, give general information only and say whom to ask. " +
		"You see nothing of the box's state or of the family's things in this reply: never state or guess them. You can't change, check or open anything in this reply: never say you did or that you will. " +
		"If the message asks for that, say you aren't sure which setting or page of the box is meant, and ask. " +
		"Never give a link. Now it is " + here(b.TZ).Format("Monday 2 January 2006, 15:04") + ". Reply in " + languageNames[b.Lang] + "."}}
	for _, turn := range b.Earlier {
		messages = append(messages, map[string]string{"role": turn.Role, "content": turn.Content})
	}
	return append(messages, map[string]string{"role": "user", "content": b.Question})
}

// FromTool answers from what the OS's tool said, as the model writes it.
func (m osMyira) FromTool(w http.ResponseWriter, r *http.Request, login *Login, b toolBody, step Step) {
	done := map[string]any{"type": "done", "answer": "", "choices": []any{}, "conversation_id": nil, "question_id": nil, "mode": "box"}
	if step.Declined {
		out := stream(w)
		out.send(stepEvent(step))
		out.send(route())
		done["say"], done["fixed"] = sayDeclined, true
		out.send(done)
		return
	}
	if words := codeWords(step, b.Question, b.Lang); words != "" {
		out := stream(w)
		out.send(stepEvent(step))
		out.send(route())
		out.send(map[string]any{"type": "text", "text": words})
		done["answer"], done["fixed"] = words, true
		out.send(done)
		return
	}
	out := stream(w)
	out.send(stepEvent(step))
	out.send(route())
	m.write(r.Context(), out, done, login, []map[string]string{
		{"role": "system", "content": answerPrompt(step, b.Lang)},
		{"role": "user", "content": strings.TrimSpace(b.Question)},
	}, 200)
}

// write sends what the model writes, as it writes it, then done.
func (m osMyira) write(ctx context.Context, out *ndjson, done map[string]any, login *Login, messages []map[string]string, most int) {
	response, err := m.modelRequest(ctx, login, "/complete/stream", map[string]any{
		"messages": messages, "max_tokens": most, "temperature": 0.2,
	})
	if err != nil {
		out.send(map[string]any{"type": "error", "say": sayUnavailable})
		return
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		say := sayUnavailable
		if response.StatusCode == http.StatusServiceUnavailable && !m.s.modelLoaded(ctx) {
			say = sayNoModel
		}
		out.send(map[string]any{"type": "error", "say": say})
		return
	}
	var answer strings.Builder
	reader := bufio.NewReaderSize(response.Body, 1<<16)
	for {
		line, err := reader.ReadBytes('\n')
		var piece struct {
			Text  string `json:"text"`
			Done  bool   `json:"done"`
			Error string `json:"error"`
		}
		if len(bytes.TrimSpace(line)) > 0 && json.Unmarshal(line, &piece) == nil {
			switch {
			case piece.Error != "":
				out.send(map[string]any{"type": "error", "say": sayUnavailable})
				return
			case piece.Text != "":
				answer.WriteString(piece.Text)
				out.send(map[string]any{"type": "text", "text": piece.Text})
			case piece.Done:
				done["answer"] = strings.TrimSpace(answer.String())
				out.send(done)
				return
			}
		}
		if err != nil {
			out.send(map[string]any{"type": "error", "say": sayUnavailable})
			return
		}
	}
}
