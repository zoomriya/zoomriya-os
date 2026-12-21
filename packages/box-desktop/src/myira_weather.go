package main

// "Weather now?", "will it rain tomorrow?": what zoomriya-weather keeps for
// the family's town, said by code. The Myira app has its own, fuller answer
// (app/answers/weather.py); this is for the OS's own, and the tool is for both.

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"regexp"
	"strings"
)

var (
	weatherWords = regexp.MustCompile(`\b(?:weather|forecast|météo|prévisions|quel temps (?:fait|fera)|température (?:dehors|aujourd'hui|demain)|temperature (?:outside|today|tomorrow|tonight)|how (?:cold|hot|warm|windy) is it|(?:will|is) it (?:going to )?(?:be )?(?:rain|raining|snow|snowing|cold|hot|warm|sunny|windy)|(?:need|take|bring|wear) (?:an? |my )?(?:umbrella|coat|jacket|boots)|(?:il va|va-t-il) (?:pleuvoir|neiger|faire)|(?:il fait|fait-il) (?:froid|chaud|beau))\b`)
	// Words about something else than how the weather is: a setting, a wish for
	// words about it, or a thing to keep in mind.
	notWeather = regexp.MustCompile(`\b(?:change|set|switch|turn|wrong|town|city|put|off|hide|show on|widget|poem|story|song|joke|write|draw|why|explain|how do|how does|remind|add|calendar|changer?|règle|mets|ville|écris|poème|histoire|chanson|blague|pourquoi|explique|rappelle|ajoute|calendrier|cache)\b`)
	// Another place's weather isn't on the box.
	elsewhere = regexp.MustCompile(`(?:^|\s)(?:in|at|for|à|au|en|pour)\s+(\p{Lu}[\p{L}'’.-]*)`)
	tomorrow  = regexp.MustCompile(`\b(?:tomorrow|demain)\b`)
	theWeek   = regexp.MustCompile(`\b(?:week|weekend|next days|next few days|semaine|week-end|prochains jours|forecast|prévisions)\b`)
)

type twoWords struct{ En, Fr string }

func (w twoWords) in(lang string) string {
	if lang == "fr" && w.Fr != "" {
		return w.Fr
	}
	return w.En
}

// keptWeather: weather.json, as far as it is said here.
type keptWeather struct {
	State string
	Town  struct{ Name string }
	Units string
	Now   *struct {
		Temp      *float64
		Condition twoWords
	}
	Days []struct {
		Date                         string
		Name, Condition, Text, Night twoWords
		High, Low                    *float64
	}
	Alerts []struct{ Event, Headline twoWords }
}

// asksWeather: how the weather is, or will be, in the family's town.
func asksWeather(question string) bool {
	q := plainly(question)
	return len(strings.Fields(q)) <= 10 && weatherWords.MatchString(q) && !notWeather.MatchString(q)
}

func (s *Server) keptWeather() (*keptWeather, error) {
	raw, err := os.ReadFile(s.Places.path(weatherFile))
	var w keptWeather
	if err != nil || json.Unmarshal(raw, &w) != nil || w.Town.Name == "" {
		return nil, errors.New("No town is chosen yet, so there is no weather. Control Panel > Language & Region has the town.")
	}
	return &w, nil
}

// boxWeather: the weather tool.
func (s *Server) boxWeather(_ string, args map[string]any) (any, error) {
	w, err := s.keptWeather()
	if err != nil {
		return nil, err
	}
	if w.State == "off" {
		return nil, errors.New("Weather is switched off in Control Panel > Security > Internet Access.")
	}
	if len(w.Days) == 0 {
		return nil, errors.New("The box hasn't got the weather yet. Try again in a few minutes.")
	}
	lang := textArg(args, "lang")
	said := map[string]any{"town": w.Town.Name}
	if w.Now != nil && w.Now.Temp != nil {
		said["now"] = degrees(w.Now.Temp, w.Units) + ", " + strings.ToLower(w.Now.Condition.in(lang))
	}
	days := []map[string]any{}
	for _, d := range w.Days {
		day := map[string]any{"date": d.Date, "day": d.Name.in(lang), "sky": d.Condition.in(lang)}
		if d.High != nil {
			day["high"] = degrees(d.High, w.Units)
		}
		if d.Low != nil {
			day["low"] = degrees(d.Low, w.Units)
		}
		for _, words := range []twoWords{d.Text, d.Night} {
			if text := words.in(lang); text != "" {
				day["forecast"] = text
				break
			}
		}
		days = append(days, day)
	}
	said["days"] = days
	alerts := []string{}
	for _, a := range w.Alerts {
		alerts = append(alerts, strings.TrimSpace(a.Event.in(lang)+" "+a.Headline.in(lang)))
	}
	said["alerts"] = alerts
	return said, nil
}

func degrees(value *float64, units string) string {
	if units == "" {
		units = "C"
	}
	return fmt.Sprintf("%.0f °%s", math.Round(*value)+0, units)
}

// weatherSaid: the weather tool's answer in words.
func weatherSaid(result, question, lang string) string {
	var w struct {
		Town, Now string
		Days      []struct{ Day, Sky, High, Low, Forecast string }
		Alerts    []string
	}
	if json.Unmarshal([]byte(result), &w) != nil || len(w.Days) == 0 {
		return ""
	}
	q := plainly(question)
	line := func(i int) string {
		d := w.Days[i]
		said := d.Day + ": " + strings.ToLower(d.Sky)
		if lang == "fr" {
			said = d.Day + " : " + strings.ToLower(d.Sky)
		}
		if d.High != "" {
			said += ", " + fill(tr(lang, N_("high {temperature}")), "temperature", d.High)
		}
		if d.Low != "" {
			said += ", " + fill(tr(lang, N_("low {temperature}")), "temperature", d.Low)
		}
		return said + "."
	}
	said := []string{}
	for _, a := range w.Alerts {
		said = append(said, fill(tr(lang, N_("Weather alert: {alert}")), "alert", a))
	}
	switch {
	case theWeek.MatchString(q):
		said = append(said, fill(tr(lang, N_("{town}, the next days:")), "town", w.Town))
		for i := range w.Days {
			said = append(said, "- "+line(i))
		}
	case tomorrow.MatchString(q) && len(w.Days) > 1:
		said = append(said, w.Town+". "+line(1))
		if w.Days[1].Forecast != "" {
			said = append(said, w.Days[1].Forecast)
		}
	default:
		if w.Now != "" {
			said = append(said, fill(tr(lang, N_("{town} now: {weather}.")), "town", w.Town, "weather", w.Now))
		} else {
			said = append(said, w.Town)
		}
		said = append(said, line(0))
	}
	return strings.Join(said, "\n")
}

// saidName: a name a change needs (the town, the app) is one the admin said,
// now or just before: never the model's guess.
func saidName(name string, b askBody) bool {
	said := b.Question
	for _, turn := range b.Earlier {
		if turn.Role == "user" {
			said += " " + turn.Content
		}
	}
	said = " " + plainly(said)
	for _, word := range strings.FieldsFunc(plainly(name), func(r rune) bool { return strings.ContainsRune(" ,.-()", r) }) {
		if len([]rune(word)) >= 3 && strings.Contains(said, word) {
			return true
		}
	}
	return false
}

// saidNames: the arguments with a name nobody said.
var saidNames = map[string]string{"set_town": "town", "set_launcher": "app"}
