package main

import (
	"strings"
	"testing"
)

func TestWeatherIsReadNotChanged(t *testing.T) {
	for question, want := range map[string]string{
		"weather": "weather", "weather now": "weather", "Weather today?": "weather", "what's the weather like": "weather",
		"will it rain tomorrow": "weather", "do I need an umbrella": "weather", "how cold is it outside": "weather",
		"météo": "weather", "quel temps fait-il ?": "weather", "il va neiger demain ?": "weather", "forecast": "weather",
		"write a poem about the weather": "", "the weather is for the wrong city": "", "change the weather town to Halifax": "",
		"why does the weather change": "", "what's the weather in Paris": "", "remind me to take my coat": "",
	} {
		if got, _ := codePick(question, askedIn(question, "en")); got != want {
			t.Errorf("%q picks %q, not %q", question, got, want)
		}
	}
}

func TestWeatherInWords(t *testing.T) {
	const result = `{"town":"Ottawa","now":"-5 °C, cloudy","days":[{"day":"Tonight","sky":"Chance of flurries","low":"-7 °C"},{"day":"Sunday","sky":"Flurries","high":"0 °C","low":"-2 °C","forecast":"Local amount 2 to 4 cm."}],"alerts":[]}`
	for question, want := range map[string]string{
		"weather now":           "Ottawa now: -5 °C, cloudy.\nTonight: chance of flurries, low -7 °C.",
		"will it snow tomorrow": "Ottawa. Sunday: flurries, high 0 °C, low -2 °C.\nLocal amount 2 to 4 cm.",
	} {
		if got := weatherSaid(result, question, "en"); got != want {
			t.Errorf("%q: %q", question, got)
		}
	}
	if got := weatherSaid(result, "météo", "fr"); !strings.Contains(got, "Ottawa") {
		t.Errorf("in French: %q", got)
	}
}

func TestANameIsNeverGuessed(t *testing.T) {
	b := askBody{Question: "we moved to Québec", Earlier: []Turn{{Role: "user", Content: "what about Halifax"}}}
	if !saidName("Québec", b) || !saidName("Halifax", b) || saidName("New York", b) || saidName("", b) {
		t.Error("a name nobody said is taken, or one said isn't")
	}
}
