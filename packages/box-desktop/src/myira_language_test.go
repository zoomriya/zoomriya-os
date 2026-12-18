package main

import "testing"

func TestAnotherLanguageGetsTheFixedReply(t *testing.T) {
	b := myiraBox(t, &fakeModel{loaded: false}, &fakeApp{}) // even with no model
	for _, q := range []string{"¿Dónde está mi copia de seguridad?", "Wie viel Speicher ist noch frei auf der Box? Ich weiß nicht",
		"hola", "பெட்டியில் எவ்வளவு இடம் உள்ளது?", "ディスクの空き容量は？", "Do you speak Spanish?", "Parlez-vous allemand ?"} {
		w, _ := b.do("POST", "/api/myira/ask", map[string]any{"question": q, "help": help})
		if done := last(events(t, w)); done["say"] != "language" {
			t.Errorf("%q: %v", q, done)
		}
	}
	for _, q := range []string{"How much space is left?", "Quel espace reste-t-il sur la box ?", "show me the logs", "Change the language to Spanish",
		"Ouvre les paramètres du réseau", "turn off Los Altos Chess", "wifi", ""} {
		if otherLanguage(q) {
			t.Errorf("%q is English or French", q)
		}
	}
}
