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
	{"Box Desktop", "What is where", "Control Panel: settings. Storage Manager: space, drives and backups. App Center: the apps. Resource Monitor: what is busy now. Log Center: what happened. Support Center: help and diagnostics. All are on the dock along the bottom and in the main menu, top left.", "overview tools windows menu desktop find open"},
	{"Box Desktop", "Dock and shortcuts", "The pin beside an app in App Center puts it on the dock along the bottom, or takes it off. An app can also be dragged there from the main menu.", "launcher pin icon bar"},
	{"Control Panel > Network", "Network and the box's address", "Shows the cable, the box's address, the router and the name servers. Address is Automatic (from the router) or Fixed: choose Fixed, fill in the address, subnet mask, router and name servers, then Use these settings. New settings are undone after a few minutes unless you press Keep settings. The box connects by cable only.", "ip dns ethernet static dhcp gateway wifi wi-fi lan mac"},
	{"Control Panel > Devices", "Pair a phone or a laptop", "Pair a phone shows a code to scan with the ZOOMRIYA app; Add a laptop shows a code to type into the ZOOMRIYA app on the laptop. Each is paired once, at home. Remove stops a device at once.", "connect add mobile qr lost stolen unpair"},
	{"Control Panel > Remote access", "Using the box away from home", "Turns remote access on or off for paired phones and laptops, shows how the box is reached and what would make it faster: IPv6, opening a port on the router, or asking the internet provider. Your own name: with your own domain, the box answers at home.your-domain; it needs a key from your DNS provider.", "outside vpn internet domain travel port forward router upnp guest"},
	{"Control Panel > Display", "The box's screen", "For a screen plugged into the box: resolution, refresh rate, orientation and text size, and when the screen locks and turns off. A new setting goes back by itself unless you keep it.", "monitor lock sleep rotate scale hdmi"},
	{"Control Panel > Appearance", "Style, accent colour and background", "Style is Daylight or Midnight. Pick an accent colour and a background. Add picture takes a JPEG or PNG from a USB stick. The background is for everyone: sign-in, desktop and lock screen.", "theme dark light wallpaper color picture"},
	{"Control Panel > Sound", "Speakers and microphone", "Choose the speakers and the microphone, set the volume and play a test sound.", "audio volume mic mute hear"},
	{"Control Panel > Keyboard & Mouse", "Keyboard layout and mouse", "The keyboard layout, the mouse's speed, its main button and the scroll direction.", "typing qwerty azerty pointer scroll"},
	{"Control Panel > Language & Region", "Language, region and town", "The language of the box's screens, the country and province (dates, times and numbers), and the town, which the weather is for. Weather is off until a town is chosen.", "french english country weather format"},
	{"Control Panel > Date and time", "Clock and time zone", "The box sets its clock from the internet. Choose the time zone here.", "wrong time hour clock sync"},
	{"Control Panel > People", "The family's accounts", "Add a person, let someone choose a new password, make someone an admin or not, or turn an account off and back on. Someone who can't sign in: open them here and let them enter a new password. You can't turn off your own account or remove yourself as admin. Children need a parent or guardian.", "user member password forgot reset child kid admin account sign in login"},
	{"Control Panel > Notifications", "What the bell shows", "Choose which notifications show: drive health, updates, restarts, library check, network, certificate, admin sign-in, advanced access, apps and backups. Past ones are in Log Center.", "alerts bell"},
	{"Control Panel > Security", "Protection and security fixes", "Security fixes install automatically every night; Check now looks for them at once. Also shows the firewall and what home devices can reach, the certificate, Secure Boot, app protection and whether the OS's files changed.", "update updates firewall port secure safe protected certificate warning browser"},
	{"Control Panel > Security", "Internet access", "What may leave the box, app by app, and what was blocked. Turn on Apps offline to block every app from the internet; security fixes still install. Turn on Everything offline to block those too; leave it on only for a short time.", "offline outbound blocked privacy data leaves"},
	{"Control Panel > Sign-in codes", "A code by email after the password", "First set the family's email, the account the codes are sent from. Then each person may turn on a code by email for their own sign-in. Send a test checks the email works.", "second step two-step 2fa mfa smtp mail"},
	{"Control Panel > Advanced access", "SSH and the terminal", "Off by default. For SSH, add a public key (paste it, or from a USB stick in the folder zoomriya/ssh), then turn advanced access on; it works from the home network only and with keys only, as the user admin. The terminal on the box's screen has its own switch and password. Changes made by hand may be undone by updates and restores.", "ssh key console command line shell root sudo putty"},
	{"Control Panel > Restarts", "Restart, shut down and the maintenance hour", "To restart, press Restart now. To shut down, press Shut down; to start the box again, press its power button. If an update needs a restart, the box restarts automatically at the maintenance hour, which is changed here.", "reboot power off turn off restarted by itself"},
	{"Control Panel > Restore & Reset", "Restore the OS to before an update", "When something stopped working after an update: choose a restore point and Restore. The OS goes back on the next restart; family files stay. Updates it undid stay on hold until a newer fix, or Update now.", "undo broken update rollback previous restore point"},
	{"Control Panel > Restore & Reset", "Reset the system, or erase everything", "Reset the system makes the OS as new and keeps apps and data. Erase everything deletes every app, account, photo and message for good, and needs the setup code from the sticker. Both ask for your password.", "factory reset wipe sell give away delete all"},
	{"Control Panel > System Info", "About the box", "The box's name, model, serial number, OS version, how long it gets security fixes, processor, memory, disk and how long it has been running.", "version serial model about uptime"},
	{"Storage Manager > Overview", "How full the box is", "The space used and free, for the family's library and the box's own disk.", "space full storage capacity"},
	{"Storage Manager > Drives", "Drives and their health", "Each drive's health, temperature and age. If one needs attention, replace it with one as big or bigger. The library is also checked for damage once a month; Check now does it at once, and it can be paused.", "disk ssd failing replace smart damage scrub"},
	{"Storage Manager > Space", "What takes the space", "The box's own disk by what is on it: photos, files and app data, databases, the apps, Myira's model and the maps, and restore points. Counted every few hours.", "big large using free up clean"},
	{"Storage Manager > Backups", "Set up and run backups", "Plug a USB drive into the box, Choose a backup drive, then print or write down the backup key and keep it away from the drive. The box backs up every night at 4:00 while the drive is plugged in; Back up now does it at once. Photos are copied as they are, the rest is locked with the key. Older copies and deleted files stay 30 days.", "backup copy external drive save key nightly"},
	{"Storage Manager > Backups", "Restore a backup", "On a new box, set it up and install the apps first. Then plug in the drive, press Restore backup, choose the drive and the backup, and enter the backup key. Everyone then signs in with their old password.", "bring back recover lost files new box backup"},
	{"App Center > Installed", "Installed apps", "Each app, its version and whether it is running. To remove an app, press Remove beside it; Remove asks whether to keep the app's data. Restore goes back to an app's earlier version.", "uninstall delete app update version running stopped"},
	{"App Center > Add from file", "Install an app", "On a phone or computer, open Box Desktop, App Center, Add from file, choose the app file (.zapp) and Install. It is checked first, then started; this can take a few minutes.", "zapp add new app download"},
	{"Resource Monitor > Overview", "What the box is doing now", "The processor, memory, network and disks, live.", "cpu ram load speed usage"},
	{"Resource Monitor > By app", "Which app is busy", "Every app and part of the box, the busiest first, with its processor and memory use. When the box is slow, look here. Photos works hard after many new photos.", "slow lag cpu memory process"},
	{"Resource Monitor > Temperature", "Temperatures", "The processor, graphics and motherboard temperatures, and the fans if the box reports them.", "hot heat fan noise sensor"},
	{"Log Center > Box events", "What happened on the box", "Installs, restarts, checks and other events, newest first, with a search.", "history log event"},
	{"Log Center > Notifications", "Past notifications", "The last month's notifications.", "alerts bell missed"},
	{"Log Center > Admin actions", "Who changed a setting", "Every change an admin made, with who and when.", "audit who changed setting"},
	{"Log Center > Sign-ins", "Who signed in to Box Desktop", "Each sign-in to Box Desktop and each refused try, with the address it came from.", "login failed attempts wrong password"},
	{"Log Center > Family activity", "Sign-ins and changes in the apps", "Sign-ins, new devices, share links and account changes in the apps, for 90 days.", "family member login share link"},
	{"Log Center > System log", "The technical log", "Everything the box's programs write, for finding a fault. Choose Errors, Warnings and errors, or Everything, and search.", "error errors journal technical debug crash"},
	{"Support Center > Diagnostics", "Make a diagnostics bundle", "Make a bundle gathers settings, versions and logs for support, with no photos, files or messages. Include the system log helps with most problems. Save it to a USB stick; the newest five are kept.", "support report log bundle"},
	{"Support Center > Help", "Help topics", "Short answers to common problems, each with a button to the page where it is fixed.", "help how to problem question"},
	{"Support Center > Contact us", "Contact ZOOMRIYA support", "Say what is wrong and since when. Support asks for the serial number shown there and a diagnostics bundle.", "help phone email problem"},
	{"Myira", "Myira and her model", "Myira answers from a model on the box; nothing asked leaves it. If the model is missing, her panel offers Download, or From a USB stick. At the box she helps with the box; web searches are in full Myira, on a phone or computer.", "assistant ai model web search chat"},
	{"Box Desktop", "Open Box Desktop from another device", "On the home network, open the box's name at port 7443 in a browser, for example https://zoomriya-ab12.local:7443. The name is in Control Panel > System Info. Admins only.", "browser address url remote desktop port"},
	{"Control Panel > Network", "Family Hub doesn't open at home", "Check the cable to the router, and that the box has an address. Open Family Hub by the box's name from System Info.", "hub can't open reach page not loading"},
}

var guideWord = regexp.MustCompile(`[\p{L}\p{N}]+`)

// Words that say nothing about the topic.
var guideFiller = map[string]bool{}

func init() {
	for _, w := range strings.Fields("a an and are at be box can change could desktop did do does find for from get go has have help how i in is it me my of on open or our please see set settings should show tell that the there this to turn use want was we what when where which who why will with work works would you your zoomriya control panel center") {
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

// mostTopics: topics in one answer.
const mostTopics = 4

// guideFor: the topics that answer the words best, the best first; with none,
// every page's name and what it's about, so Myira can say where to look.
func guideFor(words string) map[string]any {
	asked := guideStems(words)
	lower := strings.ToLower(words)
	type hit struct {
		topic guideTopic
		score int
	}
	var hits []hit
	for _, t := range boxGuide {
		title, also, text := guideStems(t.Title+" "+t.Where), guideStems(t.Also), guideStems(t.Text)
		score := 0
		for w := range asked {
			switch {
			case title[w]:
				score += 4
			case also[w]:
				score += 3
			case text[w]:
				score++
			}
		}
		// The page named as it is on the screen ("control panel network").
		tool, page, _ := strings.Cut(t.Where, " > ")
		if page != "" && strings.Contains(lower, strings.ToLower(page)) {
			score += 4
		}
		if score > 0 && strings.Contains(lower, strings.ToLower(tool)) {
			score++
		}
		if score > 0 {
			hits = append(hits, hit{t, score})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	topics := []map[string]any{}
	for _, h := range hits {
		// Only those near the best: a passing word isn't an answer.
		if len(topics) == mostTopics || h.score*2 < hits[0].score {
			break
		}
		topics = append(topics, map[string]any{"where": h.topic.Where, "topic": h.topic.Title, "text": h.topic.Text})
	}
	if len(topics) > 0 {
		return map[string]any{"topics": topics}
	}
	pages := []string{}
	for _, t := range boxGuide {
		pages = append(pages, t.Where+": "+t.Title)
	}
	return map[string]any{"pages": pages}
}
