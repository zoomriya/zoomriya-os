# Box Desktop, tab by tab

What each page of Box Desktop is for and what its settings do. The pages
themselves stay short: a name, its control, and one line only where someone
needs it to choose safely. The explanations are here. How Box Desktop is
built is in [box-desktop.md](box-desktop.md).

Box Desktop is for the box's admins. A change that could lock someone out or
lose something asks for your password again.

- [Control Panel](#control-panel)
- [Storage Manager](#storage-manager)
- [App Center](#app-center)
- [Resource Monitor](#resource-monitor)
- [Log Center](#log-center)
- [Support Center](#support-center)

## Control Panel

### Network

The box connects to the router by cable. Wi-Fi stays off.

| Setting | What it does |
|---|---|
| Address | Automatic takes the address from the router. Fixed keeps one you choose: the address, subnet mask, router and name servers |
| Keep settings | New settings are undone after a few minutes unless you keep them, so a wrong address can't cut the box off |

### Devices

The phones and laptops that use the ZOOMRIYA app with this box.

| Setting | What it does |
|---|---|
| Pair a phone | Shows a code to scan with the ZOOMRIYA app |
| Add a laptop | Shows a code to enter in the ZOOMRIYA app on the laptop |
| Remove | The device can't reach the box any more, at once. Use it for a lost phone |

Pair each device once, at home. A code works once and for a few minutes.

### Remote access

| Setting | What it does |
|---|---|
| Use the box away from home | On: paired phones and laptops reach the box from anywhere. Off: at home only |
| Your own name | Optional. With your own domain, the box opens at home.your-domain with no browser warning, and guests get a name to open. It needs a key from your DNS provider |

The line at the top says how devices reach the box:

| It says | What it means |
|---|---|
| Reached directly from anywhere | The router opened a port for the box. Full speed |
| Reached directly over IPv6 | Full speed on networks with IPv6; a few seconds slower elsewhere |
| Remote access works | There are two routers in a row, or your provider shares one internet address between homes. Connecting can take a few seconds |

**To make it faster.** Any one of these helps, and each is done once. They
aren't needed when the line says "directly".

| Step | Where |
|---|---|
| Turn on IPv6 in your router | The router's settings, often under Internet or WAN |
| Allow the box in your router's IPv6 firewall | Allow incoming UDP port 443 to the box |
| Turn on UPnP in your router | The box then opens its own port |
| Put your provider's modem in bridge mode | Only with two routers: yours can then open a port |
| Ask your internet provider | When your home shares its internet address with other homes. Send them the message below |

> Hello. My home internet connection shares its address with other customers.
> Please give my home its own IPv6 addresses, or a public IPv4 address, so
> devices can reach my home server directly. Thank you.

### Display

For a screen plugged into the box.

| Setting | What it does |
|---|---|
| Resolution | Higher is sharper, with smaller items |
| Refresh rate | How smoothly things move on the screen |
| Orientation | Landscape or portrait |
| Text size | The size of text and everything else on the screen |
| When no one is using it | When the screen locks and turns off, for everyone at this screen. The box keeps running |

A new setting goes back by itself unless you keep it.

### Appearance

| Setting | What it does |
|---|---|
| Style | Daylight or Midnight, for you |
| Accent colour | The colour of buttons, switches and what is selected, for you |
| Background | For everyone: the sign-in page, the desktop and the lock screen. Add picture takes a JPEG or PNG from a USB stick; nothing on the stick is changed |

### Sound

The speakers, the microphone and their volume. Level moves when you speak, so
you can see that the microphone works. The page shows only on a box with sound.

### Keyboard & Mouse

| Setting | What it does |
|---|---|
| Layout | The keyboard's layout on the box's screen |
| Main button | Left or right. The other button opens menus |
| Pointer acceleration | The pointer moves further when the mouse moves fast |
| Scrolling | Traditional moves the visible part of the page. Natural moves the content with your finger, like on a phone |

### Language & Region

| Setting | What it does |
|---|---|
| Language | For the box's screens and messages |
| Country or region | Sets the date, time and number formats |
| Town | What the weather is for. Without a town there is no weather |

### Date and time

| Setting | What it does |
|---|---|
| Current time | The box's clock, not your computer's |
| Time zone | The box's dates and times follow it |
| Set automatically | The clock is set from the internet |
| Set manually | Open for changes when Set automatically is off: choose the date and time, then Set |

Leave Set automatically on unless the box has no internet. With a wrong date,
browsers may refuse the box's certificate, sign-in codes may not work, and
updates and nightly backups run at the wrong time.

### People

Everyone who signs in to this box. General Settings' Family page shows the same
people.

| Setting | What it does |
|---|---|
| Add a person | They choose their own password, at the box |
| New password | For someone who can't sign in: open their name and let them enter a new one |
| Admin | Admins manage the box and everyone's accounts |
| Account | Off: they can't sign in. Their files stay |
| Delete account | Shown once the account is off. It can't be undone: what they shared stays, what only they could see can't be opened by anyone |
| Signed-in devices | On your own name: where you are signed in. Sign out of one; the others stay signed in |

Passwords that are easy to guess, such as "password1" or the person's own
name, are refused.

You can't turn off your own account or remove yourself as admin, so the box
always has an admin. A child needs a parent or guardian, who sets the child's
apps and quiet hours in General Settings.

### Notifications

What shows on your bell. Each admin chooses their own. **Clear all** on the bell
empties your own list only. Past notifications stay in Log Center for a month,
and logs cannot be cleared.

### Security

| Part | What it means |
|---|---|
| Firewall | Always on. Allowed in lists what home devices can reach on the box; everything else is blocked |
| App protection | Each app can use only its own files. A program that is only watched is logged, not stopped |
| Secure Boot | Only trusted software can start the box. It is turned on in the firmware settings, if the box has it |
| Certificate | Makes the connection to the box secure. Each phone or computer trusts it once. Compare the fingerprint it shows with this one |
| Last check | Every night the box checks that the OS's files changed only through updates |
| Sent out | Where the OS itself connects: for updates and the time. No identifying data is sent. The arrow shows the address and when |

**Internet access**

| Setting | What it does |
|---|---|
| Apps offline | No app reaches the internet. Security fixes and the clock still work |
| Everything offline | No internet at all: security fixes, remote access and emailed sign-in codes stop. It asks first. Turn it off again at home, and use it only for a short time |
| An app's own switch | Allows or blocks that connection. The arrow shows what is sent, why and when |

An app that does not say what it sends is blocked.

**Sent** and **Blocked in the last 7 days** list what really went out and what
was stopped, by app. They show the first five; Show all opens the rest.

### Sign-in codes

A code by email after the password. Each person chooses it for their own
sign-in, and a device that passed is remembered for 30 days.

The codes go out from the family's own email account. Set it up first; until
then no one can turn codes on. Nothing goes through ZOOMRIYA.

### Advanced access

For admins who want a command line. Everything here is off until you turn it on.

| Setting | What it does |
|---|---|
| Advanced access | Sign in over SSH, from the home network only, as the user admin and with a key |
| Keys | Public keys only (.pub), pasted or from the folder zoomriya/ssh on a USB stick. Use the key of the computer you will use. Never share a private key |
| Terminal on the box's screen | A command line in a window, at the box only, with a password of its own |

Updates and restores may undo changes made by hand.

### OS Update

| Part | What it does |
|---|---|
| Check for updates | Looks for a new version of ZOOMRIYA OS. The box contacts our update server only when you press it |
| Update now | Makes a restore point, then installs the update. Box Desktop restarts and you sign in again. The apps keep running and your files stay |
| Security fixes | Installed automatically every night. Check now installs them at once. They can't be turned off |

An update is checked against ZOOMRIYA's signature before it installs. If
something stops working after one, go to Restore & Reset. If an update needs a
restart, the box restarts at the maintenance hour.

### Restarts

| Setting | What it does |
|---|---|
| Maintenance hour | If an update needs a restart, the box restarts at this hour |
| Always on | The box stays on day and night, so it can back up and update |
| Shut down | Stops the box. Press its power button to start it again |

### Restore & Reset

From the mildest to the most drastic. Try them in this order.

| Part | What it does | What stays |
|---|---|---|
| Restore points | Takes the OS back to an earlier point, at the next restart | Every file and account |
| Updates on hold | Updates that a restore undid. They install again when a newer fix comes out, or with Update now | |
| System reset | Makes the OS like new, then updates it | Every file and account |
| Factory reset | Deletes everything. Needs the setup code from the sticker | Nothing |

Delete removes a restore point you no longer need. Two always stay: the latest,
so there is one to go back to, and the factory one, which both resets start
from.

### System Info

What the box is and runs: its name, model, serial number, version, how long it
gets security fixes, processor, memory and disk. Data sources says where the
weather and the town names come from.

## Storage Manager

### Overview

How full the box is: the family's library and the box's own disk.

### Drives

Each drive's health, temperature and age. Replace a drive that needs attention
with one as big or bigger. The box checks its own disk and the library
for damage once a month; Check now checks the library at once.

### Space

What takes the space on the box's own disk, the biggest first, counted every
few hours.

### Backups

| Part | What it does |
|---|---|
| Choose a backup drive | Your own USB drive, in any format. One used only for backups is best. Nothing on it is erased |
| Back up now | Every app's data and the accounts, as they are now. The box also backs up every night while the drive is plugged in |
| Backup key | Needed to restore. Print it or write it down, and keep it away from the drive |
| Restore backup | On a new box: set it up, install the apps, then choose the drive and the backup and enter the key |

Photos are copied as they are, by person, year and month. The rest is locked
with your backup key. Older copies and deleted files stay 30 days. If one app's
backup fails, the others are still backed up and older backups are kept.

## App Center

### Installed

Each app, its version and whether it is running. Restore goes back to an app's
earlier version. Remove asks whether to keep the app's data. The pin puts an app
on the dock along the bottom or takes it off, for you only. General Settings is pinned
from the start.

### Add from file

Choose an app file (.zapp) on a phone or computer. Only ZOOMRIYA apps install;
each file is checked first.

## Resource Monitor

| Tab | What it shows |
|---|---|
| Overview | The processor, memory, network and disks, live |
| By app | Every app, the busiest first. CPU is a share of the whole box |
| Temperature | The temperatures and fans the box reports |

## Log Center

| Tab | What it shows |
|---|---|
| Box events | Installs, restarts, checks and other events |
| Notifications | The last month's notifications. Choose what shows on the bell in Control Panel › Notifications |
| Admin actions | Every change an admin made, with who and when |
| Sign-ins | Who signed in to Box Desktop, and failed tries |
| Family activity | Sign-ins, new devices, share links and account changes in the apps, for 90 days |
| System log | The OS's own messages, for support |
| Diagnostics | The same page as in Support Center |

## Support Center

### Diagnostics

A bundle of settings, versions and logs for support, with no photos, files or
messages; passwords and keys are taken out. Making one takes a minute, and the
newest five are kept. Support needs the system log for most problems. Review a
bundle, then save it to a USB stick.

### Contact us

How to reach support, and what it asks for: the model, serial number and
version. The box moves to the next version of ZOOMRIYA OS before its security
fixes end.

### Help

Common questions, each with the page that answers it.
