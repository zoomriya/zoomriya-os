// The guide Myira reads (the tool "guide", myira_tools.go): every page of
// Box Desktop, what it shows and how to do things there, in the pages' own
// words. Code finds the topics for a question; the model only words them, in
// the admin's language. Changed with the pages: a page's words here are the
// page's (web/src/tools). Never in it: what Control Panel's pages keep off
// the screen (box-desktop.md §5), or a step that isn't in Box Desktop.
package main

import (
	"regexp"
	"sort"
	"strings"
)

// guideTopic: where it is, what it's about, the words for it, and other
// words people use for the same thing.
type guideTopic struct {
	Where, Title, Text, Also string
}

var boxGuide = []guideTopic{
	{"Box Desktop", N_("What is where"), N_("Control Panel: settings. Storage Manager: space, drives and backups. App Center: the apps. Resource Monitor: what is busy now. Log Center: what happened. Support Center: help and diagnostics. All are on the dock along the bottom and in the main menu, top left."), N_("overview tools windows menu desktop find open")},
	{"Control Panel", N_("What Control Panel is for"), N_("The box's settings: network, devices, remote access, people, notifications, security, sound, display and appearance, restarts, and restore and reset."), ""},
	{"Storage Manager", N_("What Storage Manager is for"), N_("The space used and free, the health of the drives, what takes the space, and backups."), ""},
	{"App Center", N_("What App Center is for"), N_("The apps: install, update or remove them, and see whether each one is running."), ""},
	{"Resource Monitor", N_("What Resource Monitor is for"), N_("What the box is doing now: processor, memory, network, disks and temperatures, and which app is the busiest."), ""},
	{"Log Center", N_("What Log Center is for"), N_("What happened on the box: events, notifications, admin actions, sign-ins, family activity and the system log."), ""},
	{"Support Center", N_("What Support Center is for"), N_("Answers to common problems, a diagnostics bundle for support, and how to contact ZOOMRIYA."), ""},
	{"Box Desktop", N_("Dock and shortcuts"), N_("The pin beside an app in App Center puts it on the dock along the bottom, or takes it off. An app can also be dragged there from the main menu."), N_("launcher pin icon bar")},
	{"Control Panel > Network", N_("Network and the box's address"), N_("Shows the cable, the box's address, the router and the name servers. Address is Automatic (from the router) or Fixed: choose Fixed, fill in the address, subnet mask, router and name servers, then Use these settings. New settings are undone after a few minutes unless you press Keep settings. The box connects by cable only."), N_("ip dns ethernet static dhcp gateway wifi wi-fi lan mac")},
	{"Control Panel > Devices", N_("Pair a phone or a laptop"), N_("Pair a phone shows a code to scan with the ZOOMRIYA app; Add a laptop shows a code to type into the ZOOMRIYA app on the laptop. Each is paired once, at home. Remove stops a device at once."), N_("connect add mobile qr lost stolen unpair")},
	{"Control Panel > Remote access", N_("Using the box away from home"), N_("Turns remote access on or off for paired phones and laptops, and shows how the box is reached. Turning it on asks for your password. Your own name: with your own domain, the box answers at home.your-domain; it needs a key from your DNS provider."), N_("outside vpn internet domain travel router guest")},
	{"Control Panel > Display", N_("The box's screen"), N_("For a screen plugged into the box: resolution, refresh rate, orientation and text size, and when the screen locks and turns off. A new setting goes back by itself unless you keep it."), N_("monitor lock sleep rotate scale hdmi")},
	{"Control Panel > Appearance", N_("Style, accent colour and background"), N_("Style is Daylight or Midnight. Pick an accent colour and a background. Add picture takes a JPEG or PNG from a USB stick. The background is for everyone: sign-in, desktop and lock screen."), N_("theme dark light wallpaper color picture")},
	{"Control Panel > Sound", N_("Speakers and microphone"), N_("Choose the speakers and the microphone, set the volume and play a test sound."), N_("audio volume mic mute hear")},
	{"Control Panel > Keyboard & mouse", N_("Keyboard layout and mouse"), N_("The keyboard layout, the mouse's speed, its main button and the scroll direction."), N_("typing qwerty azerty pointer scroll")},
	{"Control Panel > Language & region", N_("Language, region and town"), N_("The language of the box's screens, the country and province (dates, times and numbers), and the town, which the weather is for. Weather is off until a town is chosen."), N_("french english country weather format")},
	{"Control Panel > Date & time", N_("Clock and time zone"), N_("The box sets its clock from the internet. Choose the time zone here. To set the date and time by hand, turn off Set automatically."), N_("wrong time hour clock sync")},
	{"Control Panel > People", N_("The family's accounts"), N_("Add a person, let someone choose a new password, make someone an admin or not, or turn an account off and back on. Someone who can't sign in: open them here and let them enter a new password. You can't turn off your own account or remove yourself as admin. Children need a parent or guardian."), N_("user member password forgot reset child kid admin account sign in login")},
	{"Control Panel > Notifications", N_("What the bell shows"), N_("Choose which notifications show: drive health, updates, restarts, library check, network, certificate, admin sign-in, advanced access, apps and backups. Past ones are in Log Center."), N_("alerts bell")},
	{"Control Panel > Security", N_("How the box is protected"), N_("Shows the firewall and what home devices can reach, the certificate, Secure Boot, app protection and whether the OS's files changed."), N_("firewall port secure safe protected certificate warning browser")},
	{"Control Panel > Security", N_("Internet access"), N_("What may leave the box, app by app, and what was blocked. Turn on Apps offline to block every app from the internet; security fixes still install. Turn on Everything offline to block those too; leave it on only for a short time."), N_("offline outbound blocked privacy data leaves")},
	{"Control Panel > Sign-in codes", N_("A code by email after the password"), N_("First set the family's email, the account the codes are sent from. Then each person may turn on a code by email for their own sign-in. Send a test checks the email works."), N_("second step two-step 2fa mfa smtp mail")},
	{"Control Panel > Advanced access", N_("SSH and the terminal"), N_("Off by default. For SSH, add a public key (paste it, or from a USB stick in the folder zoomriya/ssh), then turn advanced access on; it works from the home network only and with keys only, as the user admin. The terminal on the box's screen has its own switch and password. Changes made by hand may be undone by updates and restores."), N_("ssh key console command line shell root sudo putty")},
	{"Control Panel > OS update", N_("Update ZOOMRIYA OS, and security fixes"), N_("Security fixes install automatically every night; Check now installs them at once. For a new version of ZOOMRIYA OS, press Check for updates, then Update now. A restore point is made first, and your files stay. Updates a restore undid are under Updates on hold; Update now installs one anyway."), N_("update updates upgrade new version security fixes patch")},
	{"Control Panel > Restarts", N_("Restart, shut down and the maintenance hour"), N_("To restart, press Restart now. To shut down, press Shut down; to start the box again, press its power button. If an update needs a restart, the box restarts automatically at the maintenance hour, which is changed here."), N_("reboot power off turn off restarted by itself")},
	{"Control Panel > Restore & reset", N_("Restore the OS to before an update"), N_("When something stopped working after an update: choose a restore point and Restore. The OS goes back on the next restart; family files stay. Updates it undid stay on hold, on OS update, until a newer fix. Old restore points can be deleted here, except the latest and the factory one."), N_("undo broken update rollback previous restore point")},
	{"Control Panel > Restore & reset", N_("Reset the system, or erase everything"), N_("Reset the system makes the OS as new and keeps apps and data. Erase everything deletes every app, account, photo and message for good, and needs the setup code from the sticker. Both ask for your password."), N_("factory reset wipe sell give away delete all")},
	{"Control Panel > System info", N_("About the box"), N_("The box's name, model, serial number, OS version, how long it gets security fixes, processor, memory, disk and how long it has been running."), N_("version serial model about uptime")},
	{"Storage Manager > Overview", N_("How full the box is"), N_("The space used and free, for the family's library and the box's own disk."), N_("space full storage capacity")},
	{"Storage Manager > Drives", N_("Drives and their health"), N_("Each drive's health, temperature and age. If one needs attention, replace it with one as big or bigger. The library is also checked for damage once a month; Check now does it at once, and it can be paused."), N_("disk ssd failing replace smart damage scrub")},
	{"Storage Manager > Space", N_("What takes the space"), N_("The box's own disk by what is on it: photos, files and app data, databases, the apps, Myira's model and the maps, and restore points. Counted every few hours."), N_("big large using free up clean")},
	{"Storage Manager > Backups", N_("Set up and run backups"), N_("Plug a USB drive into the box, Choose a backup drive, then print or write down the backup key and keep it away from the drive. The box backs up every night at 4:00 while the drive is plugged in; Back up now does it at once. Photos are copied as they are, the rest is locked with the key. Older copies and deleted files stay 30 days."), N_("backup copy external drive save key nightly")},
	{"Storage Manager > Backups", N_("Restore a backup"), N_("On a new box, set it up and install the apps first. Then plug in the drive, press Restore backup, choose the drive and the backup, and enter the backup key. Everyone then signs in with their old password."), N_("bring back recover lost files new box backup")},
	{"App Center > Installed", N_("Installed apps"), N_("Each app, its version and whether it is running. To remove an app, press Remove beside it; Remove asks whether to keep the app's data. Restore goes back to an app's earlier version."), N_("uninstall delete app update version running stopped")},
	{"App Center > Add from file", N_("Install an app"), N_("On a phone or computer, open Box Desktop, App Center, Add from file, choose the app file (.zapp) and Install. It is checked first, then started; this can take a few minutes."), N_("zapp add new app download")},
	{"Resource Monitor > Overview", N_("What the box is doing now"), N_("The processor, memory, network and disks, live."), N_("cpu ram load speed usage")},
	{"Resource Monitor > By app", N_("Which app is busy"), N_("Every app and part of the box, the busiest first, with its processor and memory use. When the box is slow, look here. Photos works hard after many new photos."), N_("slow lag cpu memory process")},
	{"Resource Monitor > Temperature", N_("Temperatures"), N_("The processor, graphics and motherboard temperatures, and the fans if the box reports them."), N_("hot heat fan noise sensor")},
	{"Log Center > Box events", N_("What happened on the box"), N_("Installs, restarts, checks and other events, newest first, with a search."), N_("history log event")},
	{"Log Center > Notifications", N_("Past notifications"), N_("The last month's notifications."), N_("alerts bell missed")},
	{"Log Center > Admin actions", N_("Who changed a setting"), N_("Every change an admin made, with who and when."), N_("audit who changed setting")},
	{"Log Center > Sign-ins", N_("Who signed in to Box Desktop"), N_("Each sign-in to Box Desktop and each refused try, with the address it came from."), N_("login failed attempts wrong password")},
	{"Log Center > Family activity", N_("Sign-ins and changes in the apps"), N_("Sign-ins, new devices, share links and account changes in the apps, for 90 days."), N_("family member login share link")},
	{"Log Center > System log", N_("The technical log"), N_("Everything the box's programs write, for finding a fault. Choose Errors, Warnings and errors, or Everything, and search."), N_("error errors journal technical debug crash")},
	{"Support Center > Diagnostics", N_("Make a diagnostics bundle"), N_("Make a bundle gathers settings, versions and logs for support, with no photos, files or messages. Include the system log helps with most problems. Save it to a USB stick; the newest five are kept."), N_("support report log bundle")},
	{"Support Center > Help", N_("Help topics"), N_("Short answers to common problems, each with a button to the page where it is fixed."), N_("help how to problem question")},
	{"Support Center > Contact us", N_("Contact ZOOMRIYA support"), N_("Say what is wrong and since when. Support asks for the serial number shown there and a diagnostics bundle."), N_("help phone email problem")},
	{"Myira", N_("Myira and her model"), N_("Myira answers from a model on the box; nothing asked leaves it. If the model is missing, her panel offers Download model, or From a USB stick. She helps with the box and with everyday questions; web searches are in full Myira, on a phone or computer."), N_("assistant ai model web search chat")},
	{"Box Desktop", N_("Open Box Desktop from another device"), N_("On the home network, open the box's name at port 7443 in a browser, for example https://zoomriya-ab12.local:7443. The name is in Control Panel > System info. Admins only."), N_("browser address url remote desktop port")},
	{"Control Panel > Network", N_("General Settings doesn't open at home"), N_("Check the cable to the router, and that the box has an address. Open General Settings by the box's name from System info."), N_("general settings can't open reach page not loading")},
}

var guideWord = regexp.MustCompile(`[\p{L}\p{N}]+`)

// Words that say nothing about the topic.
var guideFiller = map[string]bool{}

func init() {
	for _, w := range strings.Fields("a an and are at be box can change could desktop did do does find for from get go has have help how i in is it me my of on open or our please see set settings should show tell that the there this to turn use want was we what when where which who why will with work works would you your zoomriya control panel center " +
		"changer modifier mettre " +
		"à au aux avec ce cette comment dans de des du elle en est et il je l la le les ma mes mon où ou par peut pour puis que quel quelle quels qui sa se ses sont sur un une vous votre vos y d j qu s n c ne pas") {
		guideFiller[w] = true
	}
}

// stem: a word without its usual endings, so "backups", "backing" and
// "backup" meet.
func stem(w string) string {
	for _, end := range []string{"ing", "ies", "es", "ed", "s"} {
		if len(w) > len(end)+3 && strings.HasSuffix(w, end) {
			return strings.TrimSuffix(w, end)
		}
	}
	return strings.TrimSuffix(w, "e")
}

func guideStems(text string) map[string]bool {
	out := map[string]bool{}
	for _, w := range guideWord.FindAllString(strings.ToLower(text), -1) {
		if !guideFiller[w] {
			out[stem(w)] = true
		}
	}
	return out
}

// aWindow: a window, not one of its pages.
var aWindow = map[string]bool{"Control Panel": true, "Storage Manager": true, "App Center": true, "Resource Monitor": true, "Log Center": true, "Support Center": true}

// mostTopics: topics in one answer.
const mostTopics = 4

// guideFor: the topics that answer the words best, the best first; with none,
// every page's name and what it's about, so Myira can say where to look.
// In lang, the guide's own translation is searched beside the English: Myira
// may pass English words for a question asked in French.
func guideFor(words, lang string) map[string]any {
	asked := guideStems(words)
	lower := strings.ToLower(words)
	said := map[string]bool{}
	for _, w := range guideWord.FindAllString(lower, -1) {
		said[w] = true
	}
	type hit struct {
		topic   guideTopic
		score   int
		covered bool // every word asked is the topic's
	}
	var hits []hit
	for _, t := range boxGuide {
		both := func(english string) map[string]bool {
			if words := tr(lang, english); words != english {
				return guideStems(english + " " + words)
			}
			return guideStems(english)
		}
		title, also, text := both(t.Title), both(t.Also), both(t.Text)
		for _, where := range []string{t.Where, trPage(lang, t.Where)} {
			for w := range guideStems(where) {
				title[w] = true
			}
		}
		score := 0
		covered := 0
		for w := range asked {
			if title[w] || also[w] || text[w] {
				covered++
			}
			switch {
			case title[w]:
				score += 4
			case also[w]:
				score += 3
			case text[w]:
				score++
			}
		}
		// "Install" is "Install an app" before "Installed apps".
		for _, w := range guideWord.FindAllString(strings.ToLower(t.Title+" "+tr(lang, t.Title)), -1) {
			if !guideFiller[w] && said[w] {
				score++
			}
		}
		// The page named as it is on the screen ("control panel network").
		tool, page, _ := strings.Cut(t.Where, " > ")
		if page != "" && strings.Contains(lower, strings.ToLower(page)) {
			score += 4
		}
		// The window itself ("what is Control Panel for?").
		if aWindow[t.Where] && (strings.Contains(lower, strings.ToLower(t.Where)) || strings.Contains(lower, strings.ToLower(tr(lang, t.Where)))) {
			score += 5
		}
		if score > 0 && strings.Contains(lower, strings.ToLower(tool)) {
			score++
		}
		if score > 0 {
			hits = append(hits, hit{t, score, covered == len(asked)})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	topics := []map[string]any{}
	for _, h := range hits {
		// Only those near the best: a passing word isn't an answer.
		if len(topics) == mostTopics || h.score*2 < hits[0].score {
			break
		}
		topics = append(topics, map[string]any{"where": trPage(lang, h.topic.Where), "topic": tr(lang, h.topic.Title), "text": tr(lang, h.topic.Text)})
	}
	if len(topics) > 0 {
		out := map[string]any{"topics": topics}
		// One topic clearly ahead: said as it is written, with no model.
		if best := hits[0].score; best >= 3 && (len(hits) == 1 || best >= hits[1].score+2 || hits[0].covered && !hits[1].covered && best > hits[1].score) {
			out["clear"], out["covered"], out["window"] = true, hits[0].covered, aWindow[hits[0].topic.Where]
		}
		return out
	}
	pages := []string{}
	for _, t := range boxGuide {
		pages = append(pages, trPage(lang, t.Where)+": "+tr(lang, t.Title))
	}
	return map[string]any{"pages": pages}
}
