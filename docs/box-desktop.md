# Box Desktop: design

Design and implementation status · November 13, 2026

Box Desktop is the administrator's desktop environment on the ZOOMRIYA Box.
It brings together tools for storage, updates, restore points, system
resources, logs and settings, including reset options. Tools open in windows
from a main menu, with widgets and a top bar for common actions. Box Desktop
also plays and records sound through the box's speakers and microphone.

Box Desktop is a web desktop. An admin opens it in a browser on the home
network, at `https://<name>.local:7443` (or `https://home.<domain>:7443` with
the family's own name), and from away from home on a paired laptop, at
`http://zoomriyabox.localhost:7480` through the ZOOMRIYA laptop app. The box's own screen shows the same desktop, full screen. The `box-desktop`
package is part of ZOOMRIYA OS and lives in this public repository. General Settings,
the family's main entry point, is developed in the private `zoomriya-apps`
repository. Box Desktop communicates with
`zoomriya-agent` ([Design §7](design.md#7-zoomriya-agent)) and uses ZOOMRIYA
ID for sign-in ([§7](#7-signing-in)). It contains no code from
`zoomriya-apps`.

**Contents**

1. [Decisions](#1-decisions)
2. [Who sees it and where](#2-who-sees-it-and-where)
3. [The desktop](#3-the-desktop)
4. [The tools](#4-the-tools)
5. [Words](#5-words)
6. [How it works](#6-how-it-works)
7. [Signing in](#7-signing-in)
8. [Security](#8-security)
9. [What it doesn't do](#9-what-it-doesnt-do)
10. [Open decisions](#10-open-decisions)
11. [Development plan](#11-development-plan)

## 1. Decisions

| Decision | State |
| --- | --- |
| The box's system controls are Box Desktop's, in this public repository, not General Settings' | Decided |
| A web desktop: Svelte in the browser, a Go server on the box (`box-desktopd`), on its own port, 7443 (12 November 2026; it replaced the native GTK desktop, `box-desktop-app`, now removed) | Decided |
| The web desktop does everything the native one did, with the same tools, tabs, words, translations, look and behaviour ([§6.3](#63-the-same-as-the-native-desktop)) | Decided |
| The box's own screen shows the same web desktop in a full-screen WebKit window with no browser around it | Decided |
| The box's screen never shows a page from outside the box: a link off the box shows a QR code to open on a phone or computer (16 November 2026; the web window is dropped, BD-14, BD-15) | Decided |
| Myira at the box helps with the box: no web search (`/wiki`, `/web`) in the panel (16 November 2026) | Decided |
| HTTPS at home: `<name>.local` with the box's own certificate, trusted once; with the family's own name, `home.<domain>` with a real certificate (zoomriya-connect docs/sharing-and-names.md) | Decided |
| From the home network, and from away on a paired laptop through the ZOOMRIYA laptop app; phones later (zoomriya-connect docs/direct-plus.md, 23 November 2026) | Built (laptops) |
| Can't sign in? (the setup code from the sticker lets an admin back in) on the box's own screen only: over the network, anyone who has seen the code could use it | Decided |
| A desktop with windows, top bar, main menu and widgets, with our own look, icons and names | Decided |
| Admins only; other members never see it | Decided |
| `zoomriya-agent` stays the only part that runs as root; Box Desktop runs as its own user and asks the agent ([§6](#6-how-it-works)) | Decided |
| Plain words first, the technical details one click away ([§5](#5-words)) | Decided |
| Myira in a panel, admins only: the OS's own Myira for the box, or the Myira app's answering in the same panel when it is installed; never a link from one to the other ([§4](#myira)) | Built (14 November 2026): the panel, the OS's own Myira and its tools, the assistant contract ([assistant-contract.md](assistant-contract.md)) |
| The box's one model service is part of ZOOMRIYA OS (`zoomriya-model`), with the API the apps already use ([§4](#myira)) | Built (14 November 2026); the apps still install their own until it is retired |
| English and French only for now (13 November 2026): German, Spanish, Tamil, Japanese and Simplified Chinese stay translated but hidden until a native speaker has checked each ([§5](#5-words)) | Done (14 November 2026) |
| Admins manage the family's accounts on the box as well (Control Panel › People), so a box with no General Settings can still add someone. ZOOMRIYA ID keeps the accounts and checks every change, whichever screen asks ([§4](#control-panel)) | Decided |

## 2. Who sees it and where

| Where | Address | Certificate | When |
| --- | --- | --- | --- |
| A browser on the home network | `https://home.<domain>:7443` | Let's Encrypt's, a real one | With the family's own name |
| A browser on the home network | `https://<name>.local:7443` | The box's own, trusted once | Always |
| The box's own screen | `https://<name>.local:7444`, on 127.0.0.1 only, in a full-screen WebKit window | The box's own, trusted for its own name only | Once setup is done |
| A paired laptop, anywhere | `http://zoomriyabox.localhost:7480`, through the ZOOMRIYA laptop app; the app carries each request to the box over iroh, encrypted and pinned to the box key | None needed: browsers treat `*.localhost` as secure | Built |

- **For admins only.** An admin signs in with their ZOOMRIYA ID. Anyone else is
  told Box Desktop is for the box's admins ([§7](#7-signing-in)). Other members
  use General Settings and the apps.
- **Several at once.** Each browser has its own sign-in. Two admins can be
  signed in at once, and so can one admin on two computers.
- **First boot is apart from it.** The first setup runs on the same screen
  ([Design §5](design.md#5-first-boot)) and makes the admin in ZOOMRIYA ID;
  Box Desktop starts once that's done.

## 3. The desktop

![Box Desktop with Storage Manager in front of Control Panel, the shortcuts on the left and the widgets on the right](images/box-desktop.png)

*From the mockup; the names, sizes and times are examples.*

The taskbar runs along the top of the screen:

| Left | Middle | Right |
| --- | --- | --- |
| The main menu button, the ZOOMRIYA mark | One button per open window; click to bring it forward or minimise it | A restart that's needed; notifications; the sound's volume; the network cable, connected or not (it opens Network); the widgets; the weather, its icon and temperature, with the details in a dropdown; the clock |

The main menu shows each tool as a large icon, then under **Apps** each app
on the box (those on the launcher by default first), with a search box that finds both. An app opens in a window of its
own, as below, on the box's screen too. Any tool or app can be
dragged to the desktop as a shortcut. Its foot shows who is signed
in (their initials and name) and the box, with Open General Settings on a phone,
Lock screen, Restart the box and Sign out on the right. **Open General Settings on
a phone** shows the box's address (`https://<box>/`, where General Settings is) and
a QR code a phone's camera opens it from, the quickest way to get a family
member's phone onto it; System info has it too.

**The launcher** along the bottom holds each tool's tile, its name when the
pointer is on it, and a dot under each one that's open. The six tools are
always there, in the same order. After a thin divider come the apps whose record
puts them there by default (General Settings', `"dock": true`; the OS names no
app; each admin can take them off, `dock_off` in their settings), then the apps the admin
pinned (up to eight, each admin their own, kept with their settings): the pin
(Add to dock) beside an installed app in App Center, or **Remove from dock** from
the app's menu (right-click or press and hold its tile). An app removed from
the box leaves the launcher too. Until apps carry their own icons, an app's
tile is its first letters ("Ph", "FH") on a colour of its own.

**Frosted glass** is the launcher's, the top bar's, and the sign-in's and the
lock screen's cards: the background behind them shows through, blurred and a
little richer in colour, under a light tint of the theme's (white in
Daylight, dark in Midnight; the cards a little more solid, for their words
and password). The browser blurs what's behind each (CSS `backdrop-filter`):
the background, and a window under the launcher.

**An app opens in a window of its own**, like the tools': the app's pages,
from the box's own address (`https://<box>/<id>/`, as a phone opens it),
inside the desktop, with no address bar around them, so it reads as an app:

- **Signed in as the admin.** Signing in to Box Desktop also signs the
  browser in to ZOOMRIYA ID for the box's name (its own cookies, `HttpOnly`,
  passed on by `box-desktopd`; browsers don't keep cookies apart by port), so
  the apps open signed in. Signing out ends both.
- **The box's pages only.** The gateway lets only the box's own pages, and
  Box Desktop on the box's name at 7443 and 7444, show an app
  (`frame-ancestors`, in `zoomriya-apps`); other sites can't. Vault lets no
  page show it, by its own design: its window offers to open it in a tab of
  its own. On the box's screen, which has no tabs, it offers Open on a phone
  or computer instead.
- **No way past a problem.** An app that isn't running shows a plain message
  with Open App Center.

The app's menu also has **Open on a phone or computer**: the app's address,
and a QR code a phone's camera opens it from; and **Manage in App Center**.

**A link off the box never opens on the box's screen** (decided 16 November
2026; the web window planned on 12 November is dropped). The app windows
follow the box's pages only. A link to anywhere else (a site an app links to)
shows its address and a QR code, **Open on a phone or computer**, as for an
app. In a browser on a computer or phone, it opens in a new tab. The box's
screen shows only the box's own pages: no outside site runs on the box that
holds the family's data, and there is no browser program, account, blocklist
or internet connection of its own to keep.

**Lock screen** keeps the admin signed in and their windows as they were, and
shows the box's background with the time, their initials and name, and a
password field. Their password (checked with ZOOMRIYA ID, as for "your password
again") brings the desktop back with Unlock, on the right; Switch account,
on the left of the same row, signs them out instead. Locking, signing out and the sign-in screen are only Box Desktop's:
the agent, ZOOMRIYA ID, the apps and the library are services of their own
and go on running whoever is signed in, or no one. The box never sleeps.

**When no one's using it,** the screen locks, then turns off, as Control
Panel › Display says: **Lock the screen after** (never, or 1 to 30 minutes;
5 at first) and **Turn the screen off after** (never, or 5 to 60 minutes; 10
at first). They're the box's own, for everyone at its screen, kept beside its
background (`box.json`). Any key, click, touch, scroll or move counts as use;
the first one after the screen went off turns it back on (the monitor's
power, through sway: `output * power off`). The sign-in screen turns off
too. Only the monitor sleeps; the box runs on.

**Search finds everything in Box Desktop** (the main menu's search box,
ready to type in as the menu opens): the tools; every section, also by the other words
people use for it ("ssh" finds Control Panel › Advanced access, "reboot"
Restarts, "wifi" Network); every setting in them ("Time Zone", "Serial
Number"); Support Center's questions; the desktop's actions (Restart the box,
Shut down, Lock screen, Sign out, Midnight, Daylight, the widgets); and last, always, the
system log searched for the same words. Words match in the box's language and
in English, with or without accents; Enter opens the first. The pages are
drawn only when opened, so the search has its own list (`search.py`), and a
test checks that each entry points at a real section. The desktop starts with
Control Panel, Storage Manager, App Center, Resource Monitor and Log Center.

![The main menu open over the desktop: a search box and every tool as an icon, with General Settings last](images/box-desktop-menu.png)

Windows can be moved by their title bar, resized by any edge or corner,
minimised, maximised and closed. Several can
stay open at once, but each tool opens only once; selecting it again brings
its window forward. Sections appear down the left side of each window. Box
Desktop remembers each admin's open windows, their positions and sizes, desktop
shortcuts and widgets, so their layout is ready at their next sign-in.

Widgets appear in a panel on the right, which can be hidden. They show box
health, CPU and memory, storage space, network, backups and updates. Admins
choose which widgets to show and in what order.

| Card | Shows |
| --- | --- |
| Box health | On its own, first: everything's fine or what needs a look, drives, security fixes, a restart needed, advanced access |
| Space, CPU and memory, Network | One card, a tab each; Box Desktop remembers each admin's last tab |

Each widget opens its related tool when clicked. Box events appear in Notifications and in full in Log
Center.

The agent's watcher (`zoomriya-agent watch`) supplies notifications. It runs
every 15 minutes, after security updates and after each library check, then
records events in the journal. These include changes in drive health,
installed security fixes, planned restarts, library check results and network
settings that were not kept and were undone, and advanced access turned on or
off, an app that stays down for more than a minute and when it is back, no
backup drive chosen (a day after setup, then monthly), and backups that fail or
miss something, and restored backups. The bell in the top bar lists the latest notifications, newest
first, with a count of the ones since the admin last read them, and links to
Log Center › Notifications, which keeps the last month's. **Clear all** empties
that admin's bell only; no log has a clear button, so nobody can hide a change
or a sign-in. Each
admin turns kinds on or off in Control Panel › Notifications; their choices
are kept with their own settings ([§6](#6-how-it-works)). General Settings' box
card shows the same few that matter to a family.

**Keyboard and screen readers.** Every window, menu and widget can be reached
and used with the keyboard: Tab between a window's parts, and these keys on
the desktop (sway binds none of its own, so they reach Box Desktop first):

| Keys | What they do |
| --- | --- |
| Super, pressed and let go on its own | Opens or closes the main menu, ready to search |
| Super+L | Locks the screen |
| Escape | Closes the sheet on top (a question, Add a picture); in a menu, closes it |
| Ctrl+W | Closes the window in front |
| Alt+Tab | Goes to the next window, bringing it back if it was minimised |

They work only on the desktop of a signed-in admin; the sign-in and lock
screens keep their own keys. Windows are labelled regions, and background
jobs and notifications are announced.

**Control Panel › Appearance** is where an admin chooses how Box Desktop
looks:

- **Style:** Daylight or Midnight, the apps' two themes, each shown as a
  small desktop. Midnight unless the admin switches.
- **Accent Colour:** blue (the apps' own), teal, green, yellow, orange, red,
  pink, purple or slate, for buttons, switches and what's selected. Each has
  a Daylight and a Midnight shade that read at 4.5:1 or more, as text on the
  page and under a button's words (`appearance.py`; a test checks every one).
- **Background:** the box's, one for everyone, shown on the sign-in screen,
  the desktop and the lock screen, so a change shows on all three at once.

Style and accent are each admin's own, kept with their settings
([§6](#6-how-it-works)) like their mouse and keyboard.

**The backgrounds** are our pictures, five plain colours, or a picture of the
family's own. The default is Jellyfish: one glowing blue and violet jellyfish
drifting in deep night-blue water, lit from above
([`backgrounds/jellyfish.jpg`](../packages/box-desktop/web/public/backgrounds/jellyfish.jpg)).
The other is Lakeside (a cabin by a lake at sunrise); the plain colours are
Night, Ocean, Forest, Plum and Graphite.

**Add Picture** lists the JPEG and PNG pictures on the USB sticks plugged
in, in each stick's top folder and the folders in it, with a preview of each.
Only pictures can be added, and the file on the stick never reaches Box
Desktop or the box's disk:

- The agent mounts the stick read-only, `noexec`, `nosuid`, `nodev`, and
  reads only regular files named `.jpg`, `.jpeg` or `.png`, of 40 MB or less;
  links, hidden files and anything else on the stick are left alone.
- It decodes each one with Go's own JPEG and PNG decoders, refusing a picture
  of more than 100 million pixels from its header, before decoding it. A
  script, a web page or anything else named `.jpg` doesn't decode, so it isn't
  listed and can't be added. SVG, which can carry scripts, isn't read at all.
- It then draws the picture into a new JPEG of its own, at most 3840 pixels
  across and turned the right way up (a phone's EXIF orientation). Anything
  else in the file, such as its metadata or data after the picture, is left
  behind.
- Box Desktop keeps only that new JPEG, and only if it is a JPEG, as
  `box.jpg` beside the admins' settings. Adding another replaces it.

![The empty desktop: shortcuts on the left, widgets on the right, and the wallpaper between](images/box-desktop-empty.png)

## 4. The tools

What each page and setting does, in an admin's words:
[box-desktop-guide.md](box-desktop-guide.md). The pages stay short and the
explanations go there; a new page or setting gets its lines in it too.

Each tool opens in a window, with its sections listed down the left side. The
last column shows where its data comes from. Requests marked *new* still need
to be added to the agent
([Design §7](design.md#7-zoomriya-agent)).

### Control Panel

Control Panel contains the box's settings, in sections listed down the left
side of the window. A gap in the list separates the groups below; the groups
have no names on the screen. A page doesn't repeat its section's name. Keys, fingerprints and long lists
(what the firewall lets in, connections, hardware) open with a Show button and
say how many there are, so pages stay short. Within each section, related settings appear in
groups of rows. Each row has a title, a short explanation and a control on
the right, such as a switch, list or slider. Status appears at the top where
it is useful, such as the Protected and Secure Boot indicators in Security.
Each row explains its purpose in plain language.

| Group | Section | What's in it | From |
| --- | --- | --- | --- |
| Connections | This box on the network | The box's name, each port's address, the router, the cable's speed; each Ethernet port by DHCP or a fixed address, with Keep these settings ([Design §5.2](design.md#52-a-fixed-address)) | `network`, `network-set`, `network-keep` |
|  | Wi-Fi | Only on a box with a Wi-Fi chip: Wi-Fi turned off and greyed out, "The box connects to the router by a cable" ([Design §5.1](design.md#51-wi-fi), OS-14) | `network` |
|  | Devices | The paired phones and laptops, each with when it last connected and Remove (the password again); **Pair a phone**: whose phone and the admin's password, then the QR code the ZOOMRIYA app scans, here at home, working once for ten minutes and closing by itself once paired; **Add a laptop**: the password, then a short code to type into the ZOOMRIYA laptop app. No ZOOMRIYA server and no account (zoomriya-connect, docs/direct-plus.md §6). Each change in the admin actions | none: box-desktopd passes it on to connectd's own socket (`/api/connect/...`, `connect.go`), only the tool's routes |
|  | Remote access | **Use the box away from home**, on (the password again) or off (off: paired devices reach the box at home only, at once). How the box is reached, in one line: over IPv6, or not. **Your own name** (optional): the family's domain, the DNS server that takes updates and its TSIG key, or acme-dns for the certificate's check (the password again); then the name's addresses, the certificate's days left, the CAA record to add (with Copy), certificates the box did not ask for, and **Guest links from outside**: whether guests can open it, by the box's check from outside. What makes it faster is in [the guide](box-desktop-guide.md#remote-access), not on the page. The way through when nothing direct works is never named (zoomriya-connect docs/direct-plus.md §4, §8 A, §11, §12). Each change in the admin actions | the same, `connect.go` |
| Hardware | Display | When no one's using it: lock the screen after, turn the screen off after (the box's own, [§3](#3-the-desktop)). The box's own screen, since every family's monitor is different: orientation, resolution (with its shape, 16:9), refresh rate, scale. A change shows at once and goes back by itself after 15 seconds unless Keep is pressed; kept, it's the box's, for whoever signs in, and the screen starts that way from then on (`/etc/zoomriya/display.conf`, which screen-session adds to sway's settings). Only on the box's screen | `display-set` |
|  | Sound | Which speakers and microphone (when there's more than one), their volume and mute, a test sound, and what the microphone hears. Only when the box has a sound card | PipeWire, Box Desktop's own |
|  | Keyboard & mouse | Each admin's own, like the theme. Keyboard: the layout (English, French, German…) of a keyboard plugged into the box; the box uses the last one an admin saved, and each admin's own when they sign in on the box. Mouse, for one plugged into the box: the primary button (Left or Right), pointer speed, acceleration, scroll direction (traditional or natural); inside Box Desktop on another computer, the mouse follows that computer | `keyboard`, `keyboard-set`; preferences |
| People & security | People | Everyone with a ZOOMRIYA ID on the box: admins first, then by name, with Admin, Child, Teen or Off beside the name, a child's parents or guardians, and "Needs a parent or guardian" when none is left. **Add a person**: their name, a username, adult or under 18 (a child also needs a birth year and one or two parents or guardians from the adults), then the person types their own password at the box, twice. **Edit**: their name (and a child's birth year and parents); **New password** (the person types it; they're signed out everywhere; your own needs your current one first); **Make admin** or **Remove admin** for another adult; **Turn off** (signed out everywhere, nothing deleted) or **Turn on**; **Delete account**, for good, once it is off (with your password). On your own: **Signed-in devices**, to sign out of one. Passwords that are easy to guess are refused (ZOOMRIYA ID's `app.password_rules`). See below | ZOOMRIYA ID's `/users`, Box Desktop's own |
|  | Sign-in codes | A code by email after the password, a choice for each person, admins too; the admin turns their own on (password and address, then the emailed code), changes the address or turns it off. **The family's email**: the email account the family owns that sends the codes (address and password; the server, port and SSL/TLS or STARTTLS are guessed from the address, More settings shows them), Send a test, Change, Remove (turns everyone's codes off). Nothing goes through ZOOMRIYA, no text messages. A device that passed the code is remembered for 30 days | ZOOMRIYA ID `GET/PUT/DELETE /mail`, `POST /mail/test`, `/auth/second-step/setup`, `/auth/me/second-step/off`, as the signed-in admin |
|  | Security | The firewall, what it lets in and why in plain words, read only (no opening ports by hand, [Design §8](design.md#8-hardening)); the last file integrity check and what changed, AppArmor, Secure Boot; Privacy: that the box reports nothing about the family, every host on the internet it connects to and why, and under it **Sent in the Last 7 Days**: what actually went out, by app and where, with how often and when last, kept current every 15 seconds while the page is open | `security`, `outbound` |
|  | Outbound connections | What the box connects to and why, with the switches ([Design §6.1](design.md#61-debian-security-fixes)) | `network` *new* |
|  | Advanced access | SSH for admins: on (the password again) or off; the keys, each with its fingerprint, when it was added and last used, and Remove; Add from a USB stick or Paste a key (the password again); the command and the box's host key fingerprint; what hand changes mean; the console on the box's screen: on (a console password, then the password again), Change password, or off ([Design §7.1](design.md#71-advanced-access)) | `advanced-access` |
| Preferences | Appearance | Style (Daylight or Midnight) and the accent colour, each admin's own; the box's background, for everyone and every screen (sign-in, desktop, lock): one of ours, a plain colour, or Add Picture from a USB stick. See [§3](#3-the-desktop) | Box Desktop's own, `pictures` |
|  | Notifications | Each kind of notification on or off, for this admin, and See past notifications (Log Center) | none (Box Desktop's own) |
|  | Language & region | The box's language and its country or region (the first setup's), with a note that ZOOMRIYA's own screens are in English for now | `setup-status`, `language-set`, `region-set` |
|  | Date & time | The box's date and time now, the time zone, and Set automatically (from the internet), or the date and time set by hand | `setup-status`, `time-zone-set`, `clock-set` |
| System | OS update | ZOOMRIYA OS's own updates: the version, Check for updates, what's new, and Update now with the admin's password ([Design §6.8](design.md#68-our-apt-repository)); the updates a restore held back, with Update now; and the security fixes, installed by themselves, with the last one's date and Check now ([Design §6.1](design.md#61-debian-security-fixes)). Later, ZOOMRIYA OS 2 when it's offered ([Design §6.6](design.md#66-moving-to-debian-14)) | `os-update`, `security`, `security-check-now`, `held`, `held-release` |
|  | Restarts | The maintenance hour, a planned restart, Restart now, Shut down | `maintenance-hour`, `restart`, `shutdown` *new* |
|  | Restore & reset | From the mildest fix to the most drastic: the restore points (the OS's snapshots by date, and Restore to this point, or Delete, for any but the latest and the factory one); Reset the system; and apart at the bottom, Erase everything ([Design §4](design.md#4-boot-recovery-and-factory-reset)). Each asks for the admin's password again, but Delete only to confirm; Erase everything also for the setup code | `restore-point-list`, `restore-point-restore`, `restore-point-delete`, `factory-reset` |
|  | System info | The ZOOMRIYA mark and the box's name; General Settings' address with Open on a phone (its QR code); its name, model and serial, System OS (os-release's `PRETTY_NAME`, "ZOOMRIYA OS 1 Alpha", and the factory image), security updates until when (os-release's `SUPPORT_END`), the processor, memory, disk capacity, temperature, how long it's run, the time zone, who's signed in; and under Details: Base (Debian and its point release, the one place on screen that names it), the factory image, the kernel. Last in the list | `status`, `resources`, `storage`, `setup-status` |

**People** is ZOOMRIYA ID's: Box Desktop asks ZOOMRIYA ID on the box
directly (`GET`/`POST /users`, `PATCH /users/{id}`) with the signed-in
admin's token, not the agent, since the accounts aren't the OS's. General Settings'
Family page manages the same people from elsewhere, so the two always agree.
The rules are ZOOMRIYA ID's, so they hold on either screen:

- **Everyone chooses their own password.** On the box, the person types it
  when they're added and when it's reset, so the admin never needs to know
  it, and it's theirs from the start (`"temporary": false`). One an admin
  sets in General Settings is temporary. ZOOMRIYA ID won't sign anyone in with it
  until they choose their own.
- **The box always has an admin.** No one can remove their own admin role or
  turn off their own account, and ZOOMRIYA ID refuses any change that would
  leave no active admin.
- **A child is never an admin**, and every child has one or two parents or
  guardians who are adults with accounts that are on.
- **Changing someone's role or password, or turning them off, signs them out
  everywhere**, since their tokens carry the old role.
- **Making or removing an admin and turning an account off ask for the
  password again** ([§7](#7-signing-in)).
- **Each change goes in Log Center's Admin actions**, with the admin who made
  it and never a password ([§8](#8-security)).

A child's own settings (which apps, quiet hours, moving between child and
teen) stay with their parents in General Settings. Admins don't manage them unless
they're that child's parent or guardian. Accounts are turned off, never
deleted, so a person's photos and files stay theirs.

### Storage Manager

| Section | What's in it | From |
| --- | --- | --- |
| Overview | The library's space used and free, the mirror's state when there are two drives, each drive's health in one line; the box's own disk, used and free | `storage` *new*, `disk-health` |
| Drives | Each drive: its place, model, size, hours on, temperature, health ("Healthy", "Check soon", "Replace now" with the reason), and its SMART details under Details | `disk-health` |
| Space | What takes the space: photos and videos, each app's data, the databases, models and maps, restore points | `storage` *new* |
| Backups | The box's own backup ([design §6.10](design.md#610-backups)) to a USB drive the admin plugs in. Not set up: Choose a drive, then the backup key to print or write down. Set up: the last backup and how it went ("Backed up", "The last backup failed", each app that failed and why), Back up now, Nightly backup on or off (with the next one's time), the drive and whether it's plugged in (Change), Show key (password again), and What's backed up: each app's switch, ZOOMRIYA ID always on. Restore backup: the drive, the backup, the key; each app ready, not installed (Open App Center) or to update first; "I forgot my old password" with the account and a new one; the password again; its progress, then Sign in again when the accounts came back | `backups` |
| Checks | The library's last and next check (a Btrfs scrub, OS-4), Check now, what it found, and what it repaired when there are two drives | `storage` *new*, `storage-check` *new* |
| Replace a drive | With two drives (later): step by step, with pictures of the box: which drive, when it's safe to pull it, and the rebuild's progress | `storage` *new* |

Box Desktop never formats, mounts or unmounts a drive itself; that stays with
Photos' `storaged`, and the Replace a drive steps call it through the agent.

### App Center

| Section | What's in it | From |
| --- | --- | --- |
| Installed | What's being installed and its step, or how the last install went; each app with Running, Starting, Stopped or Not working beside its name, then its version and when it was installed; Open, in a window of its own; Restore <previous version>; a pin, pressed while the app is on this admin's launcher ([§3](#3-the-desktop)), named Add to dock or In dock; Remove (keep its data, or delete it too) | `apps` |
| Add from file | Choose a `.zapp` on the computer or phone Box Desktop is open on; it is sent to the box as it is (free space checked first, a dropped upload kept nowhere), then Install with the password: checked, then started, each step shown in Installed. Only ZOOMRIYA apps install. On the box's own screen, which has no files: Open on a phone or computer | `PUT /api/apps/upload` (box-desktopd), then `apps` |

Built today: apps from a USB stick, and only ZOOMRIYA's. Planned
([Design §6.9](design.md#69-app-center-apps-from-our-server), OS-22): the
apps listed from our server with Install and Update; Add from file, for a box
in strict offline mode; no USB. Only apps signed by ZOOMRIYA install. Each package is checked
against ZOOMRIYA's key before anything changes. Installing, restoring and
removing ask for the password again. An app's own settings
stay in the app. Later: Updates and History sections.

### Resource Monitor

| Section | What's in it | From |
| --- | --- | --- |
| Overview | CPU, memory, network and drive activity, live, with the last hour and the last week | `resources` *new* |
| By app | The same for each app and shared service, from its systemd units' cgroups, so "Photos is using most of the CPU" can be seen at once, with what it's doing ("Finding faces") where the app says | `resources` *new* |
| Temperature | The CPU's and drives' temperatures and the fan | `resources` *new* |

### Log Center

| Section | What's in it | From |
| --- | --- | --- |
| Box events | Updates, restarts, drive health, backups, advanced access, in plain words | `logs` *new* |
| Notifications | The last month's notifications, newest first, with their kind, including the kinds an admin turned off on their bell; Control Panel › Notifications and the bell link here | `notifications` |
| Admin actions | The audit log: who asked the agent for what, and when ([Design §7](design.md#7-zoomriya-agent)) | `logs` *new* |
| Sign-ins | Admins' sign-ins to Box Desktop, with the device | `logs` *new* |
| Family activity | ZOOMRIYA ID's activity list (90 days): sign-ins and wrong tries in General Settings and the apps, sign-in codes by email, passwords, accounts, AI keys, and what apps report (new devices, share links, setting changes); the same as General Settings' Activity | ZOOMRIYA ID `GET /users/activity`, as the signed-in admin |
| System log | The whole journal, for support: errors, warnings or everything, and a search | `logs` |
| Diagnostics | The diagnostics bundle. The same page as Support Center's | `diagnostics` |

Logs are shown filtered and in plain words first; the journal's own lines are
under Details, for support. No family content is ever in them.

### Support Center

| Section | What's in it | From |
| --- | --- | --- |
| Diagnostics | Make a bundle: what's wrong, in the admin's words; the system log and the network details in or left out. The bundles on the box, newest first, each with what its checks found, **Review** (the note, the checks, each file, readable), **Save to USB** and Delete. How to send one: save it to a stick, upload it at zoomriya.com/support from a computer, give support the code ([Design §7.2](design.md#72-getting-help-the-diagnostics-bundle)) | `diagnostics` |
| Contact us | zoomriya.com/support, to open on a phone or computer; what to tell support and how to send a bundle; the box's model, serial number, ZOOMRIYA OS version, address, and security updates until when ([Design §6.6](design.md#66-moving-to-debian-14)) | `status` |
| Help | Common questions, each with a button to the tool and section that answers it | none |

Every other tool's window has a **?** on its bar that opens Help. Help is
built into the box, in its language, because the box works without the
internet; zoomriya.com/support has the same answers and more.

ZOOMRIYA support never signs in to the box; the bundle is how it finds what's
wrong. While advanced access is on, the top bar's pill says so when nothing
more urgent is shown, and Box health shows it.

### Myira

Planned 13 November 2026, built 14 November 2026 (`src/myira.go`, `myira_os.go`,
`myira_tools.go`, `web/src/pages/MyiraPanel.svelte`). Myira, the box's assistant, in a panel of
Box Desktop, for admins only. **One panel, whichever Myira is on the box:** the
OS has its own Myira for the box, and when the Myira app (one of the ZOOMRIYA
apps) is installed, that Myira answers in the same panel instead. The admin
never sees two assistants, and the panel never sends them somewhere else.

```
Box Desktop: the Myira panel (this repository)
      │  the assistant contract: ask, stream, chats, cards
      ├─▶ the Myira app installed and on for this admin ──▶ the Myira app answers
      │                                                       everything it answers on /myira,
      │                                                       plus the box, through the OS's tools
      └─▶ otherwise ──────────────────────────────────────▶ the OS's own Myira: the box,
                                                              and ordinary conversation
```

| Piece | Plan |
| --- | --- |
| Where | A **Myira** button on the top bar (Myira's mark), left of notifications; a panel slides in from the right, in frosted glass, above the windows, titled "Myira for ZOOMRIYA OS": before the first question, Myira's mark on a tile, "Myira for ZOOMRIYA OS", a greeting and four things to ask (Health, Storage, Backup, Updates), as the apps' drawers have; a tile asks its question at once. Her answers have no bubble, only the admin's words do (26 December 2026). Help's **?** in each tool opens it too, with that tool named |
| Who answers | The Myira app, when it is installed and on for this admin (the app's own switch: Myira's skills follow the apps). Otherwise the OS's own Myira. `box-desktopd` decides for each question, so installing or removing the app changes the panel straight away |
| The OS's own Myira | Answers questions about the box: storage, drives, backups, restore points, updates, people, network, remote access, sound and the screen. How-tos come from her guide to every page (`myira_guide.go`, translated in `po/`), said as written when one topic is clearly the answer, common problems word for word from Support Center's Help; the box's state from the OS's tools (below). Written for this repository; it holds no other Myira's code or words |
| Ordinary conversation | Either Myira answers it, like any other question, with the chat before it (19 December 2026; a fixed "I can help with the box" before). A greeting, thanks, "how are you?" or "who are you?" is answered by code, at once, with no model and no tool (`myira_smalltalk.go`; the app: `zoomriya_common.small_talk`) |
| The box, or ordinary conversation | Asked first, of the model, as one word and how sure it is (`myira_route.go`, the model service's `POST /choose`, 19 December 2026). **Chat** (under 10% sure of the box): answered, never sent to a tool. **The box** (70% or more): always one of the tools, never an offer to look. **Between, or the model can't say**: the model may pick a tool or none. Not asked when code has the answer (a greeting, the time, "how much space is left?"). The Myira app gets it as `about`. Measured with `zoomriya-apps`' `myapps/myira/backend/tests/family_talk` |
| The OS's tools (its skill) | Served by `box-desktopd` in the apps' tool shape (name, description, input schema, whether it changes something): reading the box's health, storage, backups, updates, network and remote access; changing what the tools change without the password again (an update's time, a backup now, the volume), each on a card the admin confirms. Always on for an admin |
| What Myira can do | She knows every page, the logs and the box's state, opens any page or installed app, and changes ordinary settings once the admin agrees on the card ([the tools](assistant-contract.md#the-oss-tools), 18 December 2026) |
| Never through Myira | Anything risky: what asks for the password again (§7), removing an app, remote access, going offline, the network address, the screen's resolution. She says how and opens the page. She never opens or reads a folder or a file |
| Tools are called by the panel | Whichever Myira answers, it can only pick one of the OS's tools; the panel calls it through `box-desktopd` as the admin and sends back what came of it. The Myira app never reaches into the OS, and the OS's tools are offered only in this panel (not to AI apps through `/mcp`). Changed 14 November 2026: an admin's full Myira on `/myira` may also **read** the box (the Myira app's Roadmap §16), never change it; changes stay in this panel, after Confirm |
| Chats | The OS's own Myira keeps none: the panel's chat is gone when it is closed. With the Myira app, the panel shows the admin's own Myira chats, the same as on `/myira`, kept by the app |
| The model | The box's one model service, part of ZOOMRIYA OS (`zoomriya-model`, `packages/zoomriya-model`): llama.cpp's `llama-server` (MIT, release v1.0.0, every CPU variant, the right one chosen when it starts) and a small Go front, `zoomriya-modeld`, on its socket `/run/zoomriya/model.sock` (no TCP port, [design §8.3](design.md#83-sockets-not-ports)), with the API the apps already use (`/myira/api/v1/complete`, `/complete/stream`, `/choose` (one of a few words, and how sure), `/describe`, `/model`, `/model/current`). The front checks each asker's ZOOMRIYA ID token, answers up to 3 members at once (a member waiting first, then one of the apps' own jobs, then overnight jobs once the box is quiet; [model-faster.md](model-faster.md) §3), lets an admin choose the model and starts `llama-server` again if it stops. `llama-server` listens on a socket only the service can open (`/run/zoomriya-model/llama.sock`), behind a key made at each start; no web page, no slots page, no prompt cache kept. Nothing asked is stored or logged, and the service can't reach the internet. It replaces the apps' own model service, so the box still loads one model, shared. The model files (Gemma 4, Apache-2.0, [Licences](licences.md)) are in `/data/models/llms` |
| No model yet | A box we ship has the model from the factory (18 December 2026, [Design §6.9](design.md#69-app-center-apps-from-our-server)). Without it, after Erase everything or on an image without the factory's files (built 14 November 2026, BD-17), the panel says "Myira needs her model to answer (4.4 GB)." with **Download** and **From a USB stick**, and how far it has got. The agent's `model` request starts either as its own unit: the download runs as `zoomriya-model-fetch`, the account of the model's declared connection (`/etc/zoomriya/outbound.d/model.json`, optional, [Design §8.2](design.md#82-internet-access)), so it's blocked while that connection is off; a copy from a stick needs no internet. Each file is checked against its size and SHA-256 before it's put in `/data/models/llms`, and the model service loads it as soon as it's there |
| Someone hurt or in danger | Built (14 November 2026, BD-18 (b)): before anything else, even with no model, the OS's own Myira answers "If someone is hurt or in danger, call 911 now.", with the number of where the family lives (the box's region; one number for each country written in `myira_os.go`), or "…your local emergency number" for a country it has none for. Never a guess. The Myira app has its own safety floor |
| Words | Every reply and button in `po/<lang>.po`, in every language the box has, changed on the fly like the rest of Box Desktop |

**The assistant contract** ([assistant-contract.md](assistant-contract.md)). Published
in this repository so the Myira app can answer in the panel without sharing any of its
code with the OS. It is the Myira app's own API (`/ask`, `/ask/tool`, `/conversations`),
so the app answers the panel as it answers `/myira`; the table below is the plan it came
from:

| Request | What it does |
| --- | --- |
| `POST /assistant/ask` | A question (and the open chat's id) with the OS's tools offered; answers as a stream, one JSON object per line: `text`, `choices` (buttons), `source` (a page's name and date), `tool` (a tool picked, with its input), `card` (a change to confirm), `done` or `error` |
| `POST /assistant/ask/tool` | What came of a tool, so the answer goes on |
| `GET /assistant/chats`, `GET /assistant/chats/{id}`, `DELETE /assistant/chats/{id}` | The admin's chats, for a provider that keeps them |

`box-desktopd` asks it on its socket (`/run/zoomriya/myira.sock`) as the signed-in admin, with their ZOOMRIYA
ID token; the OS's own Myira answers the same contract inside `box-desktopd`.

## 5. Words

Storage tools often assume that people know terms such as "volume" and "RAID
group." Box Desktop is intended for whoever manages the family's box, so it
uses these principles:

- **Plain words first.** "Library drives", "Healthy", "Check soon", "Restore
  to this point", "The box will restart at 3:30 tonight". The technical names
  (Btrfs, SMART, snapper, nftables, unit names) are under each section's
  Details, for support and for those who want them.
- **Every warning says what to do:** "Drive 2 should be replaced soon. Your
  photos are safe on drive 1. Order a 4 TB or larger drive", with a link.
- **Every risky button says what it changes and what it keeps**, as the
  factory reset table in [Design §4](design.md#4-boot-recovery-and-factory-reset) does.

**Languages: English and French for now** (decided 13 November 2026). The
installer, the wizard and Box Desktop offer only English and French. **There
is no way to choose the other five:** they aren't listed in any language
picker, not greyed out, not "coming soon", and no setting, address
(`?lang=`) or box locale reaches them. The other five
(German, Spanish, Tamil, Japanese, Simplified Chinese) are translated, but no
native speaker has checked them, and a clumsy word on a screen that erases
drives can mislead. They stay in `po/`, hidden and not kept up to date, and are
switched on one at a time after a native speaker's check, together with the
apps and Myira. French gets a native speaker's check before launch too
(Canadian French). A box already set to a hidden language shows English. The agent refuses to set the box to one, and ZOOMRIYA ID refuses one as a member's own language.

| Code changed (14 November 2026) | Change |
| --- | --- |
| `packages/box-desktop/src/places.go`, `api_box.go` | `released` (English, French) beside `translations`; `Languages` lists the released ones, `Ours` gives English for a hidden one, and `/api/places/locale` gives no locale for one, so the first setup and Control Panel › Language can't set it. Switching one on is one line. Tests: `places_test.go`, `server_test.go` |
| `packages/box-desktop/web/src/lib/i18n.svelte.ts`, `pages/Setup.svelte` | `RELEASED` (English, French); `use()` accepts those only, `OURS` stays the translated ones. A first setup cut short after choosing a hidden language asks for the language again. Test: `desktop.test.ts` |
| `packages/box-desktop/web/src/installer/Installer.svelte` | The installer's `LANGUAGES`: English and French |
| `packages/zoomriya-installer/.../zoomriya_installer/i18n.py` | `LANGUAGES`: English and French, `TRANSLATED` the seven; `use()` gives English for any other (`server.py` refuses them) |
| `packages/zoomriya-agent/src/language.go` | `language-set` refuses any locale that isn't English or French (`releasedLanguages`), whoever asks: "The box comes in English and French for now." Test: `language_test.go` |
| `zoomriya-id`, `backend/app/routes/auth.py` | A member's own language: English or French (`LANGUAGES`), the others refused; Myira already answers in French for `fr`. Test: `test_account.py` |
| `scripts/i18n.py` | Unchanged: all six translations still built |

Since 18 December 2026 the languages are in one list, `languages.json` (name,
plural forms, offered or not), read by the page, `box-desktopd`, the agent and
the installer. No language's rule is in the code:

| Adding a language | Step |
| --- | --- |
| 1. List it | One line in `packages/box-desktop/src/languages.json`, `"offered": false` (German, Spanish, Tamil, Japanese and Simplified Chinese are there) |
| 2. Make its files | `scripts/i18n.py start de` |
| 3. Translate | The empty `msgstr` in `packages/*/po/de.po` |
| 4. Offer it | `scripts/i18n.py offer de`; refused while any text lacks a translation |

`scripts/i18n.py hide de` takes it off the menus. ZOOMRIYA ID has its own list
of the languages a member may choose (`LANGUAGES` in `auth.py`), and the tests
that name English and French change with it.

## 6. How it works

```
a browser on the home network              the box's own screen (tty1)
  https://home.<domain>:7443                 sway, one window full screen
  https://<name>.local:7443                    └ box-desktop-screen: WebKit, no browser around it
        │                                              │ https://<name>.local:7444 (127.0.0.1)
        └──────────────┐            ┌──────────────────┘
                       ▼            ▼
             box-desktopd (Go)     account box-desktop: groups zoomriya-agent,
                │                  zoomriya-tls and audio; never root
                ├ the desktop itself   Svelte, built into the program
                ├ ZOOMRIYA ID          its socket (id.sock), sign-in and People
                ├ zoomriya-agent       Unix socket, its fixed requests only
                ├ PipeWire             the box's speakers and microphone
                └ sway                 the box's screen, keyboard and mouse
```

### 6.1 The pieces

| Piece | What it is |
| --- | --- |
| `box-desktopd` | A Go program, `box-desktop.service`. It serves the desktop and its API over HTTPS on TCP 7443 (the home network) and on 127.0.0.1:7444 (the box's screen only), with the same certificates. It asks the agent and ZOOMRIYA ID on the admin's behalf |
| The desktop | Svelte 5 and TypeScript, built with Vite and put into `box-desktopd` when it's built. No code from `zoomriya-apps`: only its colours, through `export-tokens.mjs` |
| `box-desktop-screen` | The box's screen (`box-desktop-screen.service` on tty1): a WebKitGTK window full screen under sway, with no address bar, tabs or menus. It opens `https://<name>.local:7444` (the box names itself 127.0.0.1 in `/etc/hosts`), trusts exactly the box's own certificate for that name, and goes nowhere else. Same account as `box-desktopd`, so the sound and the screen's settings are its own |
| The certificate | `box-desktopd` loads every bundle in `certs/`, as the gateway does, and picks one by the name the browser asks for: the family's own `home.<domain>`, else the box's own `<name>.local`. It loads them again when they change |
| Live updates | One server-sent event stream per signed-in page: the agent's `watch` (notifications, a restart that's needed, the drives), the widgets' numbers and the sound's level |
| Its words | The same `po/<lang>.po` files as the native desktop's, the same English. `scripts/i18n.py` turns them into JSON for the browser; the language changes on the fly |
| Each admin's settings | As before, in `/data/zoomriya/admin` (BD-4), the same files and format, so an admin's settings carry over from the native desktop |

### 6.2 What happens where

The box's hardware stays the box's, whichever browser asks. A change made from
a laptop changes the box, just as it did at the box's screen.

| Setting | Changes | Done by |
| --- | --- | --- |
| Volume, speakers, microphone, Test sound, the mic's level | The box's speakers and microphone | `box-desktopd`, through PipeWire |
| Display (resolution, scale, rotation, Keep these settings) | The box's screen | `box-desktopd` through sway; the agent's `display-set` saves it |
| Keyboard & mouse | The box's screen, while that admin is signed in there | `box-desktop-screen`, when that admin signs in |
| Lock screen, and locking when no one's using it | The browser it's pressed in; the box's screen also locks itself and turns off | The page itself; `box-desktop-screen` turns the screen off |
| Restart the box, Shut down, everything in the tools | The box | The agent |

### 6.3 The same as the native desktop

The web desktop does everything the native one did, with the same words and
translations (its `po/` began as the native desktop's), and was checked
section by section before the native code was removed on 12 November 2026.
Its look goes a little further than the native one's: real blur behind the
glass, Inter's optical sizes, and smoother motion.

| Native | Web |
| --- | --- |
| Sign-in, the temporary password, the emailed code (Send a new code, Don't ask again on this device for 30 days), Can't sign in? | The same cards and words |
| Top bar, main menu and search, widgets, launcher, windows that move, minimise and maximise, shortcuts dragged to the desktop | The same, drawn in the browser |
| Frosted glass (`glass.py`) | CSS `backdrop-filter`, the same tints, over everything behind it |
| The keys (Super for the menu, Super+L to lock) | The same keys on the box's screen. In a browser, the browser keeps Super, so the menu has Ctrl+Space |
| Control Panel, Storage Manager, App Center, Resource Monitor, Log Center, Support Center, each tab | The same tabs, the same agent requests |
| Graphs (`graphs.py`) | SVG, the same look |
| Icons and colour tiles (`icons.py`, `tiles.py`) | The same drawings as SVG |
| QR codes (Open General Settings on a phone) | Drawn in the page as SVG (`qrcode-generator`) |
| From a USB stick (apps, SSH keys, a picture, diagnostics) | The same, from a stick in the box (choosing a file on the computer instead: BD-16) |
| An app's window (`appview.py`) | A window inside the desktop showing the app's page from the box's own address, signed in (§3). Vault opens in a tab of its own; on the box's screen, which has no tabs, on a phone or computer |
| A link off the box | In a browser, a new tab. On the box's screen, its address and QR code (Open on a phone or computer) |

### 6.4 Settings and packaging

- **Each admin has their own settings**, stored in a record under
  `/data/zoomriya/admin`, named by a hash of their member
  id and readable only by Box Desktop's account. It stores their theme and
  accent colour, keyboard and mouse settings, notification preferences and
  desktop layout. The box's background is beside them, the same for
  everyone: `box.json` says which, and `box.jpg` is the family's own picture.
  Settings are written to a new file and renamed into place, then checked
  when read; if a file is damaged, Box Desktop uses the defaults. The data
  lives on `@data`, so an OS restore or Reset the system does not roll it
  back. Erase everything does (BD-4).
- **Box Desktop is packaged with the OS** as a `.deb` from our apt repository,
  alongside `zoomriya-base` and `zoomriya-agent`. It updates with ZOOMRIYA OS's own
  releases, not with the apps.
- **The visual design is ours:** the icons, colours, artwork and names, and the
  ZOOMRIYA logo. Its two themes are the apps' own: Midnight, the default, and
  Daylight, chosen by each admin in Control Panel › Appearance and kept with
  their settings, with their accent colour.
  Every library, font and icon goes through [Licences](licences.md) first.
- **Seen without a box:** `scripts/preview-desktop.sh` runs `box-desktopd`
  with sample data and opens it in a browser.

## 7. Signing in

Box Desktop does not keep its own accounts. Like the other apps,
[ZOOMRIYA ID](https://github.com/zoomriya/zoomriya-id) handles sign-in. Box
Desktop sends the username and password to the local ZOOMRIYA ID service
(`/id/api/v1/auth/login`), checks the account (`/auth/me`) and allows access
only to an administrator. The access token lasts 15 minutes. `box-desktopd`
keeps the token and the login's session cookie in memory, never in the
browser, and renews the token with it (`/auth/refresh`) when People needs it,
so People works for as long as the admin stays signed in. The browser holds
only Box Desktop's own session cookie ([§8](#8-security)). Signing out also
ends the ZOOMRIYA ID session, and only that one: the admin's other devices stay
signed in. A session ended from another device closes Box Desktop within a
minute. A restart of `box-desktopd` signs everyone out.

**A temporary password** (an admin set it for them in General Settings) gets no
token: ZOOMRIYA ID answers with `new_password_needed`. The sign-in card then
asks for the admin's own password, twice, with Not now to go back, and signs
in with both (`/auth/login/new-password`), which replaces the temporary one.
Successful sign-ins and refusals are recorded in the journal and shown in Log
Center's Sign-ins.

**Risky actions ask for the password again**: Erase everything, Reset the
system, Restore to this point, Shut down, turning on advanced access or the
console, adding an SSH key, making or removing an admin, turning an account
off, setting anyone's new password, pairing or removing a device, and turning
remote access on. Box Desktop asks ZOOMRIYA ID whether the password is right;
nothing is signed in or out, and five wrong ones lock it for 15 minutes. Erase everything also
needs the setup code from the sticker.

## 8. Security

| Guard | How |
| --- | --- |
| Admins only | Checked with ZOOMRIYA ID at every sign-in |
| The home network only | TCP 7443 answers addresses on the home network only, like advanced access. Away from home, paired laptops reach Box Desktop through connectd, on its own Unix socket (`/run/zoomriya-link/desktop.sock`, group `zoomriya-link`), which only connectd can open, and connectd lets in only paired devices (zoomriya-connect docs/direct-plus.md §10); phones later |
| HTTPS | TLS 1.3 on 7443, with HSTS. Port 7444 listens on 127.0.0.1 only, for the box's screen |
| Its session cookie | `__Host-box-desktop`: `Secure`, `HttpOnly`, `SameSite=Strict`, random, kept in memory. Signed out after 12 hours, or 30 minutes with the page closed |
| Requests from elsewhere | Every change needs an exact `Origin` (the box's own names on 7443, or on 7444 at the box) and a token sent with the page. A cookie alone is not trusted. On the laptop socket the exact `Origin` is `http://zoomriyabox.localhost:7480` |
| Content Security Policy | Scripts and styles from the box only, no inline scripts. Box Desktop can't be shown inside another site's page (`frame-ancestors 'none'`) |
| Wrong passwords | ZOOMRIYA ID's limits, wherever the password was typed (BD-10) |
| Risky actions | The password again ([§7](#7-signing-in)), checked by `box-desktopd`, not the page |
| Its own account | `box-desktop` (each admin's settings moved to it from the native desktop's `box-desktop-app` on upgrade). In groups `zoomriya-agent` (the agent's socket), `zoomriya-tls` (the certificates) and `audio`, never root. The unit locks it down further (`ProtectSystem=strict`, no capabilities, a system call filter) |
| The agent's requests | Each one on `box-desktopd`'s list ([`agent.go`](../packages/box-desktop/src/agent.go)); the page can't name who asked, nor ask for the first setup's |
| The agent's fixed requests | `box-desktopd` passes on only the requests on its own list, with the admin's username as `by`. It adds no way to run a command; a bug in it can do no more than an admin pressing its buttons |
| The audit log | The agent's own lines, and People's changes, which `box-desktopd` writes to the journal itself (`SYSLOG_IDENTIFIER=box-desktop`, `ZOOMRIYA_AUDIT=1`), with the browser's address. Log Center's Admin actions shows both |

## 9. What it doesn't do

- **No terminal in the page.** A command line is only through advanced
  access's SSH, from the home network, or the terminal window on the box's own
  screen (Advanced access › Open Terminal), both off until an admin turns them
  on ([Design §7.1](design.md#71-advanced-access)).
- **No files.** Photos and Vault keep the family's files; Box Desktop never
  shows their content, only how much space they take.
- **No app settings, and no children's settings.** An app's settings stay
  in the app. A child's apps and quiet hours stay with their parents in
  General Settings. People manages the accounts themselves.
- **No deleting people.** An account is turned off, so their photos and
  files stay theirs.
- **No apps from others,** and no way to run anything that isn't one of our
  signed app images.
- **No content from the family in logs, notifications or the diagnostics
  bundle.**

## 10. Open decisions

| # | Decision | Options | State |
| --- | --- | --- | --- |
| BD-1 | Its name | Box Desktop: the package `box-desktop` | Decided |
| BD-2 | General Settings' own Update button | (a) keep a short Update / Restore on General Settings' box card, (b) only the box's health there, with updates on the box's screen | Decided and built (16 December 2026): (b). General Settings has no Update or Restore for the box or the apps; its System Status has "Updates and apps: In Box Desktop", a link to Box Desktop (the box's name at 7443, or the laptop app's address) |
| BD-3 | Notifications reaching an admin's phone | (a) General Settings' notifications show the important ones, (b) Box Desktop only | Decided and built (16 December 2026): (a). After each watch the agent writes the box's problems now to `/run/zoomriya/box-notices.json` (0644): the last month's warnings and errors that a later message of the same kind hasn't answered, at most 10, its own words, never family content. The apps' box service reads the file (the apps never ask the agent) and adds them to its admin-only status; General Settings shows them first in an admin's notifications, linking to Box Desktop, and among System Status's problems |
| BD-4 | Where each admin's settings live | (a) Box Desktop's state folder on `@`, which an OS restore takes back to the restore point's, (b) under `/data`, which a restore doesn't touch ([Design §3](design.md#3-the-disk), OS-10) | Decided (b): `/data/zoomriya/admin` |
| BD-5 | Restoring a backup | Storage Manager › Backups › Restore backup, after the apps are installed, through the agent ([design §6.10](design.md#610-backups)): everything or chosen apps, the backup key and the password again; the accounts come back as they were | Built 2026-11-22 |
| BD-6 | A UPS | Plug a USB UPS into the box; its battery and time left in Box health; shut down cleanly when it runs low (Debian's NUT); a notification on mains power lost and back | Open |
| BD-7 | Problems reaching an admin away from the screen | A failing drive or a failed backup today shows on the box's screen and in General Settings' box card: (a) a push to each admin's phone through General Settings (with BD-3), (b) email as well | Open |
| BD-8 | Shared folders for the family's computers (SMB) | Laptops' own backups (Time Machine, File History) and a shared folder; against "Photos and Vault keep the files" (§9), so a product decision first | Open |
| BD-9 | More for the drives | Drives sleeping when idle, scheduled SMART tests, and adding a second drive to make a mirror (beside Replace a drive) | Open |
| BD-10 | Repeated wrong passwords | Sign-ins shows them; ZOOMRIYA ID limits tries. Block a device that keeps guessing, and say so in Box Desktop | Open |
| BD-11 | Apps' updates | From a USB stick only today; the catalogue (§11) brings them online, with security fixes first | Open |
| BD-12 | A touch screen with no keyboard | Nothing pops up by itself: GTK asks for an on-screen keyboard, but the box's screen (sway and Box Desktop) has none. An on-screen keyboard program that sway's input-method support can show, or Box Desktop's own for the sign-in and lock screens | Open |
| BD-13 | Screenshots for support | Save the screen to a USB stick, or add it to a diagnostics bundle | Open |
| BD-14 | The web window's address bar (§3) | (a) links only, (b) also an address to type | Dropped (16 November 2026): no web window; a link off the box shows a QR code |
| BD-16 | Files from the computer | In a browser on a computer, choose a picture, an app (`.zapp`) or an SSH key from that computer, as well as from a USB stick in the box | Open |
| BD-17 | Myira's model on a new box ([§4](#myira)) | (a) the first setup offers it, (b) the first time the panel is opened, (c) in the OS image (4.4 GB more to download and flash) | Decided and built (14 November 2026): (b), with a USB stick as well. Changed 18 December 2026: (c) for the factory image, (b) for any other |
| BD-18 | An emergency in the OS's own Myira ([§4](#myira)) | Someone types they're hurt or in danger into the box-only Myira: (a) the fixed reply as for any other question, (b) a fixed line of its own with the emergency number of where the family lives | Decided and built (14 November 2026): (b) |
| BD-15 | The web window's blocklist (§3) | A tracker and ad list turned into WebKit's content-blocker rules | Dropped (16 November 2026) with the web window |

## 11. Development plan

The web desktop is built in this order. Each step is done when it matches
the native desktop ([§6.3](#63-the-same-as-the-native-desktop)).

1. **The server and sign-in.** Done (12 November 2026): `box-desktopd` in
   `packages/box-desktop/src`, with the certificates by name, the two ports,
   sessions, ZOOMRIYA ID's sign-in (the temporary password, the emailed code
   since 24 November 2026), Can't sign in? at the box, the password again, the
   agent's requests, People, the event stream, each admin's settings (the
   same files), the firewall's 7443, and `scripts/i18n.py json` for the page's
   words. Its own tests, and the VM test's. Next: the sound and the screen's
   settings move into it with steps 3 and 4.
2. **The desktop.** Done: the top bar, the main menu and search, widgets,
   the launcher, windows, shortcuts, frosted glass, the lock screen (held by
   `box-desktopd` until the password, even if the page is opened again), both
   themes and the accents.
3. **The box's screen.** Done: `box-desktop-screen` under sway on tty1, the
   keys, turning the screen off, and each admin's keyboard and mouse there.
4. **Control Panel.** Done, every page.
5. **Storage Manager, Resource Monitor and Log Center.** Done.
6. **App Center and Support Center**, and apps in windows. Done (the gateway's
   `frame-ancestors`, in `zoomriya-apps`).
7. **Parity check, then the native desktop is removed.** Done
   (12 November 2026): `box-desktop` replaces `box-desktop-app` on upgrade;
   the VM test checks both ports and the box's screen. `scripts/preview-desktop.sh`
   shows it with the sample box; the page's own tests (`npm test`) and
   `box-desktopd`'s run with every build.
8. **Away from home**: built for laptops (23 November 2026), through the
   ZOOMRIYA laptop app; phones later. Control Panel › Devices and Remote
   access (zoomriya-connect docs/direct-plus.md).
9. **Myira** ([§4](#myira)): done (14 November 2026). The model service
   (`zoomriya-model`) in the OS with the apps' API, the same answers as the
   apps' own service, word for word; the apps' own service retired
   (`zoomriya-apps`); the panel, the OS's own Myira with Help's words and the
   OS's tools, and the assistant contract, which the Myira app answers. Then
   the **Download** button for a box with no model (BD-17), the emergency line
   (BD-18), the places that ask for the password, and requests that take two
   tools.
