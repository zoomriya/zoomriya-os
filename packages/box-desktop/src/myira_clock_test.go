package main

import (
	"testing"
	"time"
)

func TestTheClockIsSaidByCode(t *testing.T) {
	now := time.Date(2026, 12, 19, 17, 8, 0, 0, time.UTC)
	for _, c := range []struct{ lang, question, want string }{
		{"en", "What time is it?", "It's 12:08 PM."}, {"en", "whats the time", "It's 12:08 PM."}, {"en", "Myira, do you have the time?", "It's 12:08 PM."},
		{"en", "what time is it right now please?", "It's 12:08 PM."}, {"fr", "Quelle heure est-il ?", "Il est 12 h 08."},
		{"en", "What's today's date?", "Today is Saturday, December 19, 2026."}, {"en", "what year is it?", "Today is Saturday, December 19, 2026."},
		{"fr", "Quel jour sommes-nous ?", "Nous sommes le samedi 19 décembre 2026."},
		{"en", "What time is it in Paris?", ""}, {"en", "The time is wrong", ""}, {"en", "Change the time zone", ""}, {"en", "What time does the store open?", ""},
	} {
		if got := clockAnswer(c.question, c.lang, "America/Toronto", now); got != c.want {
			t.Errorf("%q: %q, not %q", c.question, got, c.want)
		}
	}
}
