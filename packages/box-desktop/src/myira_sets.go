// What Myira may open and change (myira_tools.go). She opens any page of Box
// Desktop, or an installed app, and changes the settings an admin changes
// without typing the password again, each after Confirm on its card. What is
// risky she explains and opens, and never does: what asks for the password,
// removing an app, and what could cut the box off (its network address, the
// screen's resolution, remote access, going offline). The page does it, with
// its own safeguards. No tool reads or opens a folder or a file.
//
// A setting the page keeps (each admin's own look, launcher and bell) is
// checked here and applied by the page when the step comes back
// (web/src/lib/myira.ts); the box's own are changed here.
package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// boxPage: a page Myira can open: the window and its section, as desk.svelte.ts names them.
type boxPage struct{ Tool, Section, Where string }

func (p boxPage) key() string { return p.Tool + "/" + p.Section }

var boxPages = []boxPage{
	{"control", "network", "Control Panel > Network"}, {"control", "devices", "Control Panel > Devices"},
	{"control", "remote", "Control Panel > Remote access"}, {"control", "display", "Control Panel > Display"},
	{"control", "appearance", "Control Panel > Appearance"}, {"control", "sound", "Control Panel > Sound"},
	{"control", "keyboard", "Control Panel > Keyboard & Mouse"}, {"control", "language", "Control Panel > Language & Region"},
	{"control", "time", "Control Panel > Date and time"}, {"control", "people", "Control Panel > People"},
	{"control", "notifications", "Control Panel > Notifications"}, {"control", "security", "Control Panel > Security"},
	{"control", "codes", "Control Panel > Sign-in codes"}, {"control", "access", "Control Panel > Advanced access"},
	{"control", "update", "Control Panel > OS Update"}, {"control", "restarts", "Control Panel > Restarts"}, {"control", "restore", "Control Panel > Restore & Reset"},
	{"control", "about", "Control Panel > System Info"},
	{"storage", "overview", "Storage Manager > Overview"}, {"storage", "drives", "Storage Manager > Drives"},
	{"storage", "space", "Storage Manager > Space"}, {"storage", "backups", "Storage Manager > Backups"},
	{"apps", "installed", "App Center > Installed"}, {"apps", "file", "App Center > Add from file"},
	{"resources", "overview", "Resource Monitor > Overview"}, {"resources", "apps", "Resource Monitor > By app"},
	{"resources", "temperature", "Resource Monitor > Temperature"},
	{"logs", "events", "Log Center > Box events"}, {"logs", "notifications", "Log Center > Notifications"},
	{"logs", "audit", "Log Center > Admin actions"}, {"logs", "signins", "Log Center > Sign-ins"},
	{"logs", "activity", "Log Center > Family activity"}, {"logs", "system", "Log Center > System log"},
	{"support", "diagnostics", "Support Center > Diagnostics"}, {"support", "contact", "Support Center > Contact us"},
	{"support", "help", "Support Center > Help"},
}

func pageKeys() []string {
	keys := make([]string, len(boxPages))
	for i, p := range boxPages {
		keys[i] = p.key()
	}
	return keys
}

// pageFor: the page named by its key, its name on the screen, or its window's
// name alone; also the small model's mixes of them ("control/control panel",
// "control/advanced_access").
func pageFor(name string) *boxPage {
	name = strings.TrimSpace(strings.ReplaceAll(strings.ToLower(name), "_", " "))
	tool, last, mixed := strings.Cut(name, "/")
	for i, p := range boxPages {
		window, page, _ := strings.Cut(strings.ToLower(p.Where), " > ")
		if name != "" && (name == p.key() || name == strings.ToLower(p.Where) || name == page || name == window || name == p.Tool) {
			return &boxPages[i]
		}
		if mixed && tool == p.Tool && (last == page || last == window) {
			return &boxPages[i]
		}
	}
	return nil
}

// toolPages: where what a tool reads or changes is on the screen, shown as a
// button under Myira's answer.
var toolPages = map[string]string{
	"health": "storage/overview", "box_status": "control/about", "storage": "storage/overview", "drive_health": "storage/drives", "backups": "storage/backups",
	"security": "control/security", "restore_points": "control/restore", "network": "control/network", "resources": "resources/overview",
	"maintenance_hour": "control/restarts", "sound": "control/sound", "weather": "control/language", "apps": "apps/installed", "box_events": "logs/events",
	"admin_actions": "logs/audit", "sign_ins": "logs/signins", "system_log": "logs/system", "notifications": "logs/notifications",
	"remote_access": "control/remote", "internet_access": "control/security", "advanced_access": "control/access",
	"region_and_time": "control/language", "set_maintenance_hour": "control/restarts", "backup_now": "storage/backups",
	"check_updates_now": "control/update", "set_volume": "control/sound", "set_muted": "control/sound",
	"set_look": "control/appearance", "set_screen_times": "control/display", "set_notifications": "control/notifications",
	"set_language": "control/language", "set_region": "control/language", "set_town": "control/language",
	"set_time_zone": "control/time", "set_keyboard_layout": "control/keyboard", "set_mouse": "control/keyboard",
	"library_check": "storage/drives",
}

func (s *Server) installedApp(by, name string) (id, title string) {
	answer, err := s.askAgent(by, "apps", nil)
	if err != nil {
		return "", ""
	}
	got, _ := answer.(map[string]any)
	apps, _ := got["apps"].([]any)
	asked := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(name)), "family ")
	for _, a := range apps {
		app, _ := a.(map[string]any)
		id, _ := app["id"].(string)
		title, _ := app["name"].(string)
		if asked != "" && (asked == id || asked == strings.TrimPrefix(strings.ToLower(title), "family ")) {
			return id, title
		}
	}
	return "", ""
}

// folderWords: a folder is never opened through Myira (box-desktop.md §4).
var folderWords = regexp.MustCompile(`(?i)\b(folders?|director(y|ies)|dossiers?|répertoires?)\b|(^|\s)/(data|etc|home|var|usr|root)\b`)

// openWords: the question asks only to open something, and what.
var openWords = regexp.MustCompile(`(?i)^(?:please\s+)?(?:can you\s+|could you\s+)?(?:open|launch|start|show(?: me)?|go to|ouvre[zs]?|lance[zs]?|affiche[zs]?|montre[zs]?(?:-moi)?|va (?:à|dans))\s+(?:up\s+)?(?:the\s+|my\s+|les?\s+|la\s+|l['’])?(.+?)(?:\s+app)?[\s.!?]*$`)

var removeWords = regexp.MustCompile(`(?i)\b(remove|uninstall|delete|désinstalle\w*|supprime\w*|retire\w*|enlève\w*)\b`)

// openPage: args["page"] becomes what the page opens ("control/network",
// "app:photos"). With it, the page's own how-to: Myira guides the admin
// through what only the page does.
func openPage(s *Server, by string, args map[string]any) (any, error) {
	name, question := textArg(args, "page"), textArg(args, "question")
	delete(args, "question")
	if folderWords.MatchString(question) {
		return nil, fmt.Errorf("Myira doesn't open folders or files on the box. Files are in the apps")
	}
	// "Open Photos": the app, or the page, by the admin's own word for it.
	asked := ""
	if m := openWords.FindStringSubmatch(question); m != nil {
		asked = m[1]
	}
	page := pageFor(asked)
	if page == nil && removeWords.MatchString(question) && pageFor(name) == nil {
		// "Remove Photos": where it is done, not the app itself.
		page = pageFor("apps/installed")
	}
	if page == nil {
		app := asked
		if app == "" && pageFor(name) == nil {
			app = strings.TrimPrefix(name, "app:")
		}
		if id, title := s.installedApp(by, app); id != "" {
			args["page"] = "app:" + id
			return map[string]any{"opened": title}, nil
		}
		page = pageFor(name)
	}
	if page == nil {
		return nil, fmt.Errorf("there is no page or app called %q on the box", name)
	}
	args["page"] = page.key()
	out := map[string]any{"opened": page.Where + ", on the screen now"}
	if asked == "" {
		help, about := []string{}, []string{}
		near, _ := guideFor(question, textArg(args, "lang"))["topics"].([]map[string]any)
		for _, t := range boxGuide {
			if t.Where != page.Where {
				continue
			}
			help = append(help, t.Title+": "+t.Text)
			// Of a page's topics, those the question is about.
			if slices.ContainsFunc(near, func(n map[string]any) bool { return n["topic"] == tr(textArg(args, "lang"), t.Title) }) {
				about = append(about, tr(textArg(args, "lang"), t.Title)+": "+tr(textArg(args, "lang"), t.Text))
			}
		}
		if len(about) > 0 {
			help = about
		}
		out["nothing_was_changed"] = "The page is only open. The admin does it there; tell them how."
		out["how"] = help
	}
	return out, nil
}

// doneWords: what she says once a page is open or a change is made, by code:
// nothing for the model to word. Empty when there is something to explain.
func doneWords(step Step, lang string) string {
	tool := findTool(step.App, step.Name)
	if tool == nil || step.IsError || step.Declined {
		return ""
	}
	words := ""
	switch {
	case step.Name == "guide":
		var found struct {
			Clear   bool `json:"clear"`
			Covered bool `json:"covered"`
			Topics  []struct{ Where, Text string }
		}
		if json.Unmarshal([]byte(step.Result), &found) != nil || !found.Clear || !found.Covered {
			return ""
		}
		return found.Topics[0].Where + "\n\n" + found.Topics[0].Text
	case step.Name == "health":
		return healthWords(step.Result, lang)
	case step.Name == "open_page" && !strings.Contains(step.Result, `"how"`):
		words = "open"
	case step.Name == "backup_now", step.Name == "check_updates_now",
		step.Name == "library_check" && step.Arguments["action"] != "pause":
		words = "started"
	case tool.Writes:
		words = "done"
	}
	return map[string]map[string]string{
		"en": {"open": "It's open now.", "started": "Started.", "done": "Done."},
		"fr": {"open": "C'est ouvert.", "started": "C'est lancé.", "done": "C'est fait."},
	}[lang][words]
}

// moreAsked: the question may ask for a second thing, so the Myira app is
// left to pick the next tool.
var moreAsked = regexp.MustCompile(`(?i)\b(and|then|also|et|puis|aussi)\b`)

// onArg: a yes or no, as the model may write it.
func onArg(args map[string]any, name string) (bool, error) {
	switch v := args[name].(type) {
	case bool:
		return v, nil
	case string:
		switch strings.ToLower(v) {
		case "true", "on", "yes":
			args[name] = true
			return true, nil
		case "false", "off", "no":
			args[name] = false
			return false, nil
		}
	}
	return false, fmt.Errorf("say on or off")
}

// choose: one of the choices, or an error naming them.
func choose(args map[string]any, name string, choices []string) (string, error) {
	v := strings.ToLower(textArg(args, name))
	if v == "" {
		delete(args, name)
		return "", nil
	}
	if !slices.Contains(choices, v) {
		return "", fmt.Errorf("%q isn't one of the choices: %s", v, strings.Join(choices, ", "))
	}
	args[name] = v
	return v, nil
}

func nothingToChange(args map[string]any) error {
	if len(args) == 0 {
		return fmt.Errorf("it isn't clear what to change")
	}
	return nil
}

// myiraBackgrounds: every background but the family's own picture, which
// needs one added first.
var myiraBackgrounds = backgrounds[:len(backgrounds)-1]

func setLook(s *Server, _ string, args map[string]any) (any, error) {
	only(args, "style", "accent", "background")
	if _, err := choose(args, "style", []string{"daylight", "midnight"}); err != nil {
		return nil, err
	}
	if _, err := choose(args, "accent", accents); err != nil {
		return nil, err
	}
	background, err := choose(args, "background", myiraBackgrounds)
	if err != nil {
		return nil, err
	}
	if err := nothingToChange(args); err != nil {
		return nil, err
	}
	if background != "" {
		if _, err := s.Store.SaveBox(map[string]any{"background": background}); err != nil {
			return nil, err
		}
	}
	return map[string]any{"changed": args}, nil
}

// only keeps the arguments a tool has: the model may add others.
func only(args map[string]any, names ...string) {
	for k := range args {
		if !slices.Contains(names, k) {
			delete(args, k)
		}
	}
}

func setScreenTimes(s *Server, _ string, args map[string]any) (any, error) {
	only(args, "lock_after", "screen_off_after")
	if err := nothingToChange(args); err != nil {
		return nil, err
	}
	if _, err := s.Store.SaveBox(args); err != nil {
		return nil, fmt.Errorf("the screen can lock after 1, 2, 5, 10, 15 or 30 minutes and turn off after 5, 10, 15, 30 or 60, or 0 for never")
	}
	return map[string]any{"changed_minutes": args}, nil
}

// notificationKinds: the agent's kinds (watch.go), as the bell's page lists them.
var notificationKinds = []string{"drive", "update", "restart", "check", "network", "secure", "signin", "access", "apps", "backup"}

func setNotifications(_ *Server, _ string, args map[string]any) (any, error) {
	only(args, "kind", "on")
	kind, err := choose(args, "kind", notificationKinds)
	if err != nil {
		return nil, err
	}
	if kind == "" {
		return nil, fmt.Errorf("which notifications: %s", strings.Join(notificationKinds, ", "))
	}
	on, err := onArg(args, "on")
	if err != nil {
		return nil, err
	}
	return map[string]any{"notifications_about": kind, "shown": on}, nil
}

func setLauncher(s *Server, by string, args map[string]any) (any, error) {
	only(args, "app", "on")
	id, title := s.installedApp(by, textArg(args, "app"))
	if id == "" {
		return nil, fmt.Errorf("no app called %q is installed", textArg(args, "app"))
	}
	on, err := onArg(args, "on")
	if err != nil {
		return nil, err
	}
	args["app"] = id
	return map[string]any{"app": title, "on_the_dock": on}, nil
}

func setMouse(_ *Server, _ string, args map[string]any) (any, error) {
	only(args, "speed", "main_button", "scrolling")
	if _, err := choose(args, "speed", []string{"slow", "normal", "fast"}); err != nil {
		return nil, err
	}
	if _, err := choose(args, "main_button", []string{"left", "right"}); err != nil {
		return nil, err
	}
	if _, err := choose(args, "scrolling", []string{"content", "view"}); err != nil {
		return nil, err
	}
	if err := nothingToChange(args); err != nil {
		return nil, err
	}
	return map[string]any{"changed": args}, nil
}

func setMuted(s *Server, _ string, args map[string]any) (any, error) {
	muted, err := onArg(args, "muted")
	if err != nil {
		return nil, err
	}
	if !s.Hardware.HasSound() {
		return nil, fmt.Errorf("the box has no speakers")
	}
	s.Hardware.SetMuted(true, muted)
	return map[string]any{"muted": muted}, nil
}

// named: the choice with this code or name, in English or French.
func (s *Server) named(asked string, list func(lang string) []Choice) (code, name string) {
	want := fold(strings.TrimSpace(asked))
	for _, lang := range []string{"en", "fr"} {
		for _, c := range list(lang) {
			_, short, _ := strings.Cut(c.Code, "-")
			if want != "" && (want == fold(c.Code) || want == fold(c.Name) || want == fold(short)) {
				return c.Code, c.Name
			}
		}
	}
	return "", ""
}

func (s *Server) saveLocale(by, language, region string) error {
	locale := s.Places.LocaleFor(language, region)
	if locale == "" {
		return fmt.Errorf("the box has no such language")
	}
	_, err := s.askAgent(by, "language-set", map[string]any{"locale": locale})
	return err
}

func (s *Server) region(by string) string {
	answer, err := s.askAgent(by, "setup-status", nil)
	if err != nil {
		return ""
	}
	got, _ := answer.(map[string]any)
	region, _ := got["region"].(string)
	return region
}

func setLanguage(s *Server, by string, args map[string]any) (any, error) {
	only(args, "language")
	language, err := choose(args, "language", []string{"en", "fr"})
	if err != nil || language == "" {
		return nil, fmt.Errorf("the box speaks English (en) and French (fr)")
	}
	if err := s.saveLocale(by, language, s.region(by)); err != nil {
		return nil, err
	}
	return map[string]any{"language": languageNames[language]}, nil
}

func setRegion(s *Server, by string, args map[string]any) (any, error) {
	only(args, "region", "province")
	code, name := s.named(textArg(args, "region"), s.Places.Regions)
	if textArg(args, "region") == "" {
		// Only the province was said: the country stays.
		code = s.region(by)
	}
	if code == "" {
		return nil, fmt.Errorf("there is no country or region called %q", textArg(args, "region"))
	}
	fields := map[string]any{"region": code, "subdivision": ""}
	out := map[string]any{"region": name}
	if asked := textArg(args, "province"); asked != "" {
		sub, subName := s.named(asked, func(lang string) []Choice { return s.Places.Subdivisions(code, lang) })
		if sub == "" {
			return nil, fmt.Errorf("there is no state or province called %q there", asked)
		}
		fields["subdivision"] = sub
		out["province"] = subName
	}
	if _, err := s.askAgent(by, "region-set", fields); err != nil {
		return nil, err
	}
	if err := s.saveLocale(by, s.Places.BoxLanguage(), code); err != nil {
		return nil, err
	}
	return out, nil
}

func setTown(s *Server, by string, args map[string]any) (any, error) {
	asked := textArg(args, "town")
	region := s.region(by)
	if region == "" {
		return nil, fmt.Errorf("choose the country first, in Control Panel > Language & Region")
	}
	// "Springfield, Ontario": the town, then which one.
	name, place, _ := strings.Cut(asked, ",")
	var found *TownChoice
	same := 0
	towns := s.Places.Towns(region, strings.TrimSpace(name))
	for i, t := range towns {
		if fold(t.Name) != fold(strings.TrimSpace(name)) || (place != "" && !strings.Contains(fold(t.Admin1), fold(strings.TrimSpace(place)))) {
			continue
		}
		if found == nil {
			found = &towns[i]
		}
		same++
	}
	if found == nil {
		return nil, fmt.Errorf("the box doesn't know a town called %q in its country; the list is in Control Panel > Language & Region", asked)
	}
	if same > 1 {
		return nil, fmt.Errorf("there is more than one %s; choose it in Control Panel > Language & Region", found.Name)
	}
	if _, err := s.askAgent(by, "town-set", map[string]any{"town": found.ID}); err != nil {
		return nil, err
	}
	return map[string]any{"town": found.Name, "province": found.Admin1}, nil
}

func setTimeZone(s *Server, by string, args map[string]any) (any, error) {
	only(args, "zone")
	asked := fold(strings.ReplaceAll(textArg(args, "zone"), " ", "_"))
	for _, zone := range s.Places.TimeZones() {
		_, city, _ := strings.Cut(zone, "/")
		if asked != "" && (asked == fold(zone) || asked == fold(city)) {
			if _, err := s.askAgent(by, "time-zone-set", map[string]any{"zone": zone}); err != nil {
				return nil, err
			}
			args["zone"] = zone
			return map[string]any{"time_zone": zone}, nil
		}
	}
	return nil, fmt.Errorf("there is no time zone called %q; name a large city in it, like America/Toronto", textArg(args, "zone"))
}

func setKeyboardLayout(s *Server, by string, args map[string]any) (any, error) {
	only(args, "layout")
	answer, err := s.askAgent(by, "keyboard", nil)
	if err != nil {
		return nil, err
	}
	got, _ := answer.(map[string]any)
	layouts, _ := got["layouts"].([]any)
	asked := fold(textArg(args, "layout"))
	names := []string{}
	for _, l := range layouts {
		layout, _ := l.(map[string]any)
		id, _ := layout["id"].(string)
		name, _ := layout["name"].(string)
		names = append(names, name)
		if asked != "" && (asked == fold(id) || asked == fold(name)) {
			if _, err := s.askAgent(by, "keyboard-set", map[string]any{"layout": id}); err != nil {
				return nil, err
			}
			args["layout"] = id
			return map[string]any{"keyboard_layout": name}, nil
		}
	}
	return nil, fmt.Errorf("the box's keyboard layouts are: %s", strings.Join(names, ", "))
}

func libraryCheck(s *Server, by string, args map[string]any) (any, error) {
	only(args, "action")
	action, err := choose(args, "action", []string{"start", "pause", "resume"})
	if err != nil {
		return nil, err
	}
	if action == "" {
		action = "start"
	}
	if _, err := s.askAgent(by, "storage-check", map[string]any{"action": action}); err != nil {
		return nil, err
	}
	return map[string]any{"library_check": action}, nil
}

// ---- their schemas ----------------------------------------------------------------

func object(required []string, properties map[string]any) map[string]any {
	out := map[string]any{"type": "object", "properties": properties}
	if len(required) > 0 {
		out["required"] = required
	}
	return out
}

func oneOf(description string, choices ...string) map[string]any {
	return map[string]any{"type": "string", "enum": choices, "description": description}
}

func words(description string) map[string]any {
	return map[string]any{"type": "string", "description": description}
}

func yesNo(description string) map[string]any {
	return map[string]any{"type": "boolean", "description": description}
}

func minutes(description string, choices []int) map[string]any {
	return map[string]any{"type": "integer", "enum": choices, "description": description}
}

func init() {
	boxTools = append(boxTools,
		boxTool{ToolOffer{toolApp, "open_page", "Open a page", "Open or show a page of Box Desktop, or an installed app, on the screen. Also for what only its page does: restart or shut down (control/restarts), erase, reset or restore (control/restore), people (control/people), SSH keys (control/access), pair a phone (control/devices), the network address (control/network), the screen's resolution (control/display), set up backups (storage/backups), remove an app (apps/installed), turn remote access on or off (control/remote), take the apps or the box offline (control/security).",
			object([]string{"page"}, map[string]any{"page": words("One of " + strings.Join(pageKeys(), ", ") + ", or an app's name")}), false}, openPage},
		boxTool{ToolOffer{toolApp, "set_look", "Change the appearance", "Change the desktop's style (dark is midnight, light is daylight), accent colour or background.",
			object(nil, map[string]any{"style": oneOf("The style", "daylight", "midnight"), "accent": oneOf("The accent colour", accents...),
				"background": oneOf("The background", myiraBackgrounds...)}), true}, setLook},
		boxTool{ToolOffer{toolApp, "set_screen_times", "Change when the screen locks or turns off", "After how many minutes with no one using it the screen locks, or turns off; 0 is never.",
			object(nil, map[string]any{"lock_after": minutes("Minutes until it locks", lockAfter), "screen_off_after": minutes("Minutes until it turns off", screenOffAfter)}), true}, setScreenTimes},
		boxTool{ToolOffer{toolApp, "set_notifications", "Change notifications", "Show or hide one kind of notification on the bell.",
			object([]string{"kind", "on"}, map[string]any{"kind": oneOf("The kind", notificationKinds...), "on": yesNo("true to show them, false to hide them")}), true}, setNotifications},
		boxTool{ToolOffer{toolApp, "set_launcher", "Change the dock", "Put an app on the dock along the bottom, or take it off.",
			object([]string{"app", "on"}, map[string]any{"app": words("The app's name"), "on": yesNo("true to add it, false to take it off")}), true}, setLauncher},
		boxTool{ToolOffer{toolApp, "set_muted", "Mute or unmute", "Mute the box's speakers, or turn their sound back on.",
			object([]string{"muted"}, map[string]any{"muted": yesNo("true to mute")}), true}, setMuted},
		boxTool{ToolOffer{toolApp, "set_language", "Change the language", "Change the language of the box's screens.",
			object([]string{"language"}, map[string]any{"language": oneOf("en for English, fr for French", "en", "fr")}), true}, setLanguage},
		boxTool{ToolOffer{toolApp, "set_region", "Change the country or province", "Change the box's country or region, and its state or province.",
			object(nil, map[string]any{"region": words("The country, when it changes"), "province": words("The state or province")}), true}, setRegion},
		boxTool{ToolOffer{toolApp, "set_town", "Change the town", "Change the town the box's weather is for.",
			object([]string{"town"}, map[string]any{"town": words("The town's name")}), true}, setTown},
		boxTool{ToolOffer{toolApp, "set_time_zone", "Change the time zone", "Change the box's time zone.",
			object([]string{"zone"}, map[string]any{"zone": words("The zone's name, like America/Vancouver")}), true}, setTimeZone},
		boxTool{ToolOffer{toolApp, "set_keyboard_layout", "Change the keyboard layout", "Change the keyboard's layout.",
			object([]string{"layout"}, map[string]any{"layout": words("The layout's name, like French (Canada)")}), true}, setKeyboardLayout},
		boxTool{ToolOffer{toolApp, "set_mouse", "Change the mouse", "Change the mouse's speed, its main button, or the scroll direction.",
			object(nil, map[string]any{"speed": oneOf("The pointer's speed", "slow", "normal", "fast"), "main_button": oneOf("right for left-handed use", "left", "right"),
				"scrolling": oneOf("content follows the finger, view moves the page", "content", "view")}), true}, setMouse},
		boxTool{ToolOffer{toolApp, "library_check", "Check the library", "Start, pause or resume the check of the family's library for damage.",
			object(nil, map[string]any{"action": oneOf("What to do", "start", "pause", "resume")}), true}, libraryCheck},
	)
}
