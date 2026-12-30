# Myira's tools on the box

What Myira can look up, change and open at the box, as built on 19 December 2026: 40 tools. Taken from the code (`packages/box-desktop/src/myira_tools.go` and `myira_sets.go`). Both Myiras at the box use the same tools: the Myira app's, and the OS's own.

Use the **Notes** column to mark what is missing or wrong.

## 1. Answers without a tool

| Ask | Answer comes from | Notes |
|---|---|---|
| "What time is it?", "What's the date?" | The box's clock | |
| "Hi", "Thanks", "Who are you?" | Fixed words | |
| An emergency, someone hurt | Fixed words, with the country's emergency number | |
| Everyday questions, recipes, writing, homework, feelings | The model, with no access to the box | |

## 2. Looks up (23)

| Tool | What she can tell | Try asking | Notes |
|---|---|---|---|
| `health` | Whether everything is OK: drives, space, security, backups | "Is everything OK?" | |
| `box_status` | The OS version, and until when it is supported | "Which version is the box on?" | |
| `storage` | Free and used space: the family's library and the box's own disk | "How full is the box?" | |
| `drive_health` | Each drive's health, temperature and age | "Is the drive healthy?" | |
| `backups` | The backup drive, the last backup and how it went, the nightly backup | "When was the last backup?" | |
| `security` | Security fixes, the firewall, the certificate | "Are the security fixes up to date?" | |
| `restore_points` | The OS's restore points | "What restore points are there?" | |
| `network` | The address, cable or Wi-Fi, the router, DNS | "What is the box's address?" | |
| `resources` | Processor, memory, disk, network, temperatures, fans, each app's use | "What is using the memory?" | |
| `maintenance_hour` | The hour the box restarts by itself | "When does the box restart by itself?" | |
| `weather` | The weather now, the next days, weather alerts, for the family's town | "Weather now", "Will it snow tomorrow?" | New |
| `sound` | The speakers, the microphone and their volume | "What is the volume?" | |
| `apps` | Installed apps: version, when installed, running or not | "Which apps are installed?" | |
| `box_events` | What happened on the box lately | "Did anything happen last night?" | |
| `admin_actions` | Who changed which setting, and when | "Who changed the network?" | |
| `sign_ins` | Who signed in, when, from where, and refused tries | "Who signed in today?" | |
| `system_log` | Errors and warnings from the box's programs | "Any errors in the log?" | |
| `notifications` | The last month's notifications | "What notifications did I miss?" | |
| `remote_access` | Remote access on or off, paired phones and laptops, who is connected | "Which phones are paired?" | |
| `internet_access` | What each app may send out, what was blocked, offline or not | "Which apps can use the internet?" | |
| `advanced_access` | SSH and the terminal on or off, the SSH keys | "Is SSH on?" | |
| `region_and_time` | Language, region, town, time zone, whether the clock is right | "Which town is the box set to?" | |
| `guide` | How to do something, and where a setting is | "How do I pair a phone?" | |

## 3. Changes (16)

| Tool | What she can change | Choices | Try saying | Notes |
|---|---|---|---|---|
| `set_look` | Style, accent colour, background | Midnight, Daylight; 9 colours; 7 backgrounds | "Make it dark" | |
| `set_screen_times` | When the screen locks or turns off | Lock: never to 30 min. Off: never to 60 min | "Lock after 10 minutes" | |
| `set_volume` | The speaker volume | 0 to 100 | "Volume at 40" | |
| `set_muted` | Mute the speakers, or turn the sound back on | | "Mute the box" | |
| `set_mouse` | Speed, main button, scroll direction | Slow, normal, fast; left, right | "Slow down the mouse" | |
| `set_keyboard_layout` | The keyboard layout | | "Use a French (Canada) keyboard" | |
| `set_notifications` | Show or hide one kind of notification | Drive, update, restart, check, network, secure, sign-in, access, apps, backup | "Hide sign-in notifications" | |
| `set_launcher` | Add an app to the dock, or take it off | | "Put Family Photos on the dock" | |
| `set_language` | The language of the box's screens | English, French | "Switch to French" | |
| `set_region` | The country, and the state or province | | "We live in Alberta now" | |
| `set_town` | The town the weather is for | | "Change the town to Halifax" | |
| `set_time_zone` | The time zone | | "Use Vancouver's time zone" | |
| `set_maintenance_hour` | The hour the box restarts by itself | | "Restart at 4 in the morning" | |
| `backup_now` | Start a backup | | "Back up now" | |
| `check_updates_now` | Check for and install security fixes | | "Check for security fixes" | |
| `library_check` | The check of the family's library | Start, pause, resume | "Pause the library check" | |

## 4. Opens a page (1)

`open_page` opens any of these, or an installed app.

| Window | Pages |
|---|---|
| Control Panel | Network, Devices, Remote access, People, Sign-in codes, Notifications, Appearance, Display, Sound, Keyboard & mouse, Language & region, Date & time, Security, Advanced access, OS update, Restarts, Restore & reset, System info |
| Storage Manager | Overview, Drives, Space, Backups |
| App Center | Installed, Add from file |
| Resource Monitor | Overview, By app, Temperature |
| Log Center | Box events, Notifications, Admin actions, Sign-ins, Family activity, System log |
| Support Center | Diagnostics, Contact us, Help |

## 5. Explains and opens the page, never does it

These are risky, so the admin does them on the page.

| Task | Page she opens |
|---|---|
| Restart or shut down | Control Panel > Restarts |
| Erase, reset, restore | Control Panel > Restore & reset |
| Add or change people | Control Panel > People |
| Remove an app | App Center > Installed |
| Turn remote access on or off | Control Panel > Remote access |
| Pair a phone | Control Panel > Devices |
| Take the apps or the box offline | Control Panel > Security |
| Change the network address | Control Panel > Network |
| Screen resolution | Control Panel > Display |
| SSH keys | Control Panel > Advanced access |
| Set up backups | Storage Manager > Backups |

Opening folders or files is not allowed at all.

## 6. Gaps found while making this list

No tool exists for these yet.

| Missing | Today | Add it? |
|---|---|---|
| Who has an account, and who is an admin | Opens People | |
| The look now: style, colour, background | Can change it, can't say what it is | |
| When the screen locks or turns off now | Can change it, can't say what it is | |
| Mouse and keyboard settings now | Can change them, can't say what they are | |
| Which notifications are shown or hidden now | Can change them, can't say what they are | |
| What is on the dock now | Can change it, can't say what it is | |
| Microphone volume | Can say it, can't change it | |
| Family activity in Log Center | Opens the page | |
| The weather in another town | Says she can't know it | |

## 7. Not in this list

The family apps (Planner, Photos, Vault, Health, Chat, Tracker) have their own tools, about 170 in all. They work in those apps and in full Myira, not in Box Desktop's panel.
