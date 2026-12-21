package main

import "testing"

func TestAQuestionIsNeverAChange(t *testing.T) {
	for question, only := range map[string]bool{
		"When does the box restart by itself?":          true,
		"à quelle heure la box redémarre toute seule ?": true,
		"what's the volume at":                          true,
		"Is the desktop dark?":                          true,
		"quelle langue est choisie ?":                   true,
		"restart at 3 in the morning":                   false,
		"turn the volume down":                          false,
		"can you make it dark":                          false,
		"How about a blue background?":                  false,
		"est-ce que tu peux baisser le son ?":           false,
		"peux-tu tout mettre en sombre":                 false,
		"I want the desktop dark":                       false,
		"do a backup now":                               false,
	} {
		if got := asksOnly(question); got != only {
			t.Errorf("%q: only asks = %v", question, got)
		}
	}
	for _, tool := range toolsFor("when does the box restart?") {
		if tool.Writes {
			t.Errorf("%s changes something, offered for a question", tool.Name)
		}
	}
	if len(toolsFor("restart at 4")) != len(boxTools) {
		t.Error("a change isn't offered every tool")
	}
}
