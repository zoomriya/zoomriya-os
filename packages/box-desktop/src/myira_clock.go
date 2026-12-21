package main

// "What time is it?", "what's the date?": the box's clock, said by code. The
// Myira app has the same (app/answers/clock.py); this is for the OS's own.

import (
	"fmt"
	"regexp"
	"time"
)

var (
	clockLead = `(?i)^(?:(?:hey |hi |ok )?myira,? )?(?:(?:can|could) you tell me |tell me |do you know |dis-moi |tu sais )?`
	clockTail = `(?:,? (?:now|right now|today|here|maintenant|ici|aujourd'hui|svp|s'il te plaît|s'il vous plaît))*$`
	asksTime  = regexp.MustCompile(clockLead + `(?:what time is it|what time it is|what(?:'?s| is) the time|(?:do you have|have you got) the time|the time|what time|time|current time|quelle heure est-il|quelle heure il est|il est quelle heure|l'heure|quelle heure|as-tu l'heure)` + clockTail)
	asksDate  = regexp.MustCompile(clockLead + `(?:what(?:'?s| is) (?:the date|today's date|the day|today)|what (?:date|day|month|year) (?:is it|it is|is today)|what (?:date|day)|today's date|the date|date|quel jour (?:sommes-nous|on est|est-on)|on est quel jour|quelle (?:est la )?date(?: sommes-nous| on est)?|on est le combien|la date|(?:en )?quelle année (?:sommes-nous|est-on))` + clockTail)

	frenchDays   = []string{"dimanche", "lundi", "mardi", "mercredi", "jeudi", "vendredi", "samedi"}
	frenchMonths = []string{"janvier", "février", "mars", "avril", "mai", "juin", "juillet", "août", "septembre", "octobre", "novembre", "décembre"}
)

// clockAnswer: the time or the date where the screen is (its zone, tz), or
// the box's own; "" for any other question.
func clockAnswer(question, lang, tz string, now time.Time) string {
	now = inZone(now, tz)
	q := plainly(question)
	switch {
	case asksTime.MatchString(q):
		if lang == "fr" {
			return fill(tr(lang, N_("It's {time}.")), "time", now.Format("15 h 04"))
		}
		return fill(tr(lang, N_("It's {time}.")), "time", now.Format("3:04 PM"))
	case asksDate.MatchString(q):
		return fill(tr(lang, N_("Today is {date}.")), "date", dateWords(now, lang))
	}
	return ""
}

func dateWords(now time.Time, lang string) string {
	if lang == "fr" {
		return fmt.Sprintf("%s %d %s %d", frenchDays[now.Weekday()], now.Day(), frenchMonths[now.Month()-1], now.Year())
	}
	return now.Format("Monday, January 2, 2006")
}

func inZone(now time.Time, tz string) time.Time {
	if zone, err := time.LoadLocation(tz); err == nil && tz != "" {
		return now.In(zone)
	}
	return now
}

func here(tz string) time.Time { return inZone(time.Now(), tz) }
