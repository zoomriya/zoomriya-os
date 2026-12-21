package main

// The router: is the message about the box, or is it chat? Before anything
// else is asked of the model, it says one word, and how sure it is. Chat is
// then only answered, never sent to the box's tools ("what time is it?" isn't
// Control Panel's clock page); a message surely about the box always gets a
// tool, never an offer to look. Both Myiras use it (the app gets it as
// "about"), so it is worded once.
//
// Measured with the box's model (19 December 2026): 140 of 145 messages it
// was never worded for, every one of the 56 about the box among them.
// The messages are zoomriya-apps' myapps/myira/backend/tests/family_talk
// (fresh.txt is the one never to word it from); change a word here and
// measure again (myapps/myira/scripts/measure_family_talk.py).

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

const (
	aboutBox    = "box"
	aboutChat   = "chat"
	aboutUnsure = "unsure" // the model may pick a tool, or none
)

const (
	// How sure it must be that a message is about the box: at or over the
	// first, it is; under the second, it is chat.
	boxFrom   = 0.7
	chatUnder = 0.1
	// Waiting longer than this for one word, she goes on without it.
	routeWait = 8 * time.Second
)

const routePrompt = `A family has a home server called the box, with its own screen, speakers, keyboard and mouse. Its admin writes to the assistant on that screen, in English or French. Say what the message is about, in one word.

box: this home server. How it is doing, its storage, drives, temperature, noise, backups, updates, restarts and network; its logs, warnings and notifications; its people: accounts, passwords, admins, who signed in; phones and laptops that connect to it, and reaching it from away; its apps (Family Photos, Family Chat and the others): installing, removing, opening, putting on the dock, blocking from the internet; its screen: colours, background, locking, sleeping; its sound, microphone, keyboard, mouse, language, region, time zone, and the town its weather is for; or opening one of its pages.

chat: anything else. Everyday life, family, food, school, health, feelings, work, the house, the car, pets, other people's devices, how things work or what a word means (also a computer word), sums, dates, the time, what the weather is like, writing, jokes, small talk, or talk about you.

Examples:
hello again = chat
what's 12 times 9 = chat
what month is it = chat
is it sunny outside = chat
put this in Spanish = chat
fix the spelling of this sentence = chat
list the days of the week = chat
how do I fix a leaking shower = chat
the fridge is noisy = chat
what is a megabyte = chat
je suis crevée = chat
combien font 30 % de 90 = chat
comment réparer une chaise = chat
is the server healthy = box
I deleted a document by mistake, can I get it back = box
the weather here is for another town = box
what is App Center = box
which admin removed that app = box
I want other colours on this desktop = box
speakers at 40 = box
the pointer moves too slowly = box
set another time zone = box
how do I let someone else sign in = box
change la disposition du clavier = box
combien de place reste-t-il sur le disque = box
ajoute un compte pour ma fille = box

Reply with box or chat only.`

// about: what the message is about. Unsure when the model can't be asked.
func (m osMyira) about(ctx context.Context, login *Login, b askBody) string {
	ctx, done := context.WithTimeout(ctx, routeWait)
	defer done()
	response, err := m.modelRequest(ctx, login, "/choose", map[string]any{
		"messages": []map[string]string{
			{"role": "system", "content": routePrompt},
			{"role": "user", "content": afterChat(b, "The message: ")},
		},
		"choices": []string{aboutBox, aboutChat},
	})
	if err != nil {
		return aboutUnsure
	}
	defer response.Body.Close()
	var answer struct {
		Sure map[string]float64 `json:"sure"`
	}
	if response.StatusCode != http.StatusOK || json.NewDecoder(response.Body).Decode(&answer) != nil || len(answer.Sure) == 0 {
		return aboutUnsure
	}
	switch box := answer.Sure[aboutBox]; {
	case box >= boxFrom:
		return aboutBox
	case box < chatUnder:
		return aboutChat
	}
	return aboutUnsure
}

// aboutFor the Myira app: nil when code answers the message by itself, or the
// tool is known, and no word of the model's is needed.
func (m osMyira) aboutFor(ctx context.Context, login *Login, b askBody) any {
	if smallTalk(b.Question) != "" || clockAnswer(b.Question, b.Lang, b.TZ, time.Now()) != "" ||
		emergencyWords.MatchString(b.Question) || otherLanguage(b.Question) || strings.HasPrefix(b.Question, "/") {
		return nil
	}
	if name, _ := codePick(b.Question, b.Lang); name != "" {
		return nil
	}
	return m.about(ctx, login, b)
}
