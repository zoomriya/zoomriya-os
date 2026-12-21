# The assistant contract

How an assistant answers in Box Desktop's Myira panel ([Box Desktop §4](box-desktop.md#myira)).
The OS's own Myira answers it inside `box-desktopd`; the Myira app, when it is installed
and on for the admin, answers it with its own API. The panel shows either the same way.
Nothing of the app's code is shared with the OS: they meet only here, on the model service's socket (`/run/zoomriya/model.sock`).

## Who answers

| Case | Who |
| --- | --- |
| The Myira app answers `GET {app}/me` with 200 for the admin's token | The Myira app |
| Anything else: not installed, off for this admin, not answering | The OS's own Myira (the box, and ordinary conversation) |

`box-desktopd` asks before each question, so installing, removing or switching off the
app changes the panel at once. `{app}` is `unix:myira.sock:/myira/api/v1`, the
Myira app's socket (`BOX_DESKTOP_MYIRA_APP`, [design §8.3](design.md#83-sockets-not-ports)).

## Requests

`box-desktopd` sends each as the signed-in admin: `Authorization: Bearer` with their
ZOOMRIYA ID token, renewed once if it ran out.

| Request | Body | Answer |
| --- | --- | --- |
| `GET {app}/me` | | 200 when the app is on for this member |
| `POST {app}/ask` | `question`, `lang` (`en`, `fr`), `conversation_id` (or null for a new chat), `tz`, `tools` (the OS's tools, below), `surface` (`box-desktop`: a new chat is marked with Box Desktop's sign in History) | A stream |
| `POST {app}/ask/tool` | `conversation_id`, `question_id`, `app`, `name`, `title`, `arguments`, `result` (the tool's answer, as text), `is_error`, `declined`, `said` (the answer, when code wrote it), `lang`, `earlier`, `tools`, `tz` | A stream: the answer from the tool's result |
| `GET {app}/conversations` | | The admin's chats: `id`, `title`, `mode`, `pinned`, `updated_at` |
| `GET {app}/conversations/{id}` | | One chat: `id`, `title`, `turns` (`role`, `content`, …) |
| `DELETE {app}/conversations/{id}` | | 204 |

## The stream

One JSON object a line (`application/x-ndjson`), in this order:

| `type` | Fields | Meaning |
| --- | --- | --- |
| `route` | `conversation_id`, `question_id`, `mode`, `fixed` | First: the chat the answer belongs to (null for the OS's own Myira, which keeps none) |
| `text` | `text` | A piece of the answer, as it is written |
| `reset` | | The words so far are taken back (a number, time or date in them that the tool's result did not hold); the answer written by code follows as `text` |
| `step` | `app`, `name`, `title`, `arguments`, `result`, `is_error`, `declined` | From `box-desktopd`, first in the answer to a tool, one for each tool run (the `also` tools first): what came of it, with `page` (where that is on the screen), which the panel sends back as `earlier` if Myira picks another tool for the same request (at most three) |
| `tool` | `app`, `name`, `title`, `arguments`, `writes`, and optionally `also` (tools that only read: `app`, `name`, `title`, `arguments`) | A tool picked: the panel has `box-desktopd` run it, after the admin confirms a change on its card, then sends what came of it to `ask/tool`. The `also` tools are needed for the same question: the panel sends them back with the tool, `box-desktopd` runs them at the same time and passes their results on as `earlier` (only tools that read, at most three steps in all) |
| `done` | `answer`, `choices`, `tool`, and from the OS's own Myira `say`, `source`, `open` | Last |
| `error` | `detail`, or `say` | The answer stopped |

`say` is a fixed reply's code, worded by the page in the admin's language:

| `say` | The words |
| --- | --- |
| `hello`, `thanks`, `bye`, `how_are_you`, `who_and_what` | Small talk, answered by code ("Hi! How can I help?") |
| `no_model` | "Myira needs her model to answer (4.4 GB)." |
| `unavailable` | "Myira can't answer right now. Try again in a moment." |
| `declined` | "Nothing was changed." |
| `emergency` | "If someone is hurt or in danger, call {number} now." with `number`, or without one "…call your local emergency number now." |

`source` is a Help topic's name ("From Help: …"), and `open` its tool and section, shown
as a button.

## The OS's tools

Offered with every question from the panel. An admin's full Myira on `/myira` may also read the
box (decided 14 November 2026), never change it. Nowhere else (not to AI
apps through `/mcp`). Each in the apps' tool shape (contract 11): `app` (always `box`),
`name`, `title`, `description`, `input_schema`, `writes`. `box-desktopd` runs a tool only
if it is on this list, as the admin; a change only after the admin presses the card's button.

| Tool | Reads or changes | What |
| --- | --- | --- |
| `guide` | Reads | How to do something in Box Desktop, and where: every page, found by code (`myira_guide.go`) |
| `open_page` | Opens | A page of Box Desktop (`control/network`) or an installed app (`app:photos`); the page opens it. For what only a page does, the answer says how |
| `health` | Reads | Whether anything needs attention: drives, space, the OS's files, the certificate and the last backup, decided by code (`myira_health.go`) |
| `box_status`, `storage`, `drive_health`, `backups`, `security`, `restore_points`, `network`, `resources`, `maintenance_hour`, `sound` | Reads | The box now, as its pages show it |
| `apps`, `remote_access`, `internet_access`, `advanced_access`, `region_and_time` | Reads | Installed apps, paired devices, what may leave the box, SSH, the region and clock |
| `box_events`, `admin_actions`, `sign_ins`, `system_log`, `notifications` | Reads | Log Center's logs: the newest 25, times in the box's time zone |
| `set_look`, `set_screen_times`, `set_notifications`, `set_launcher`, `set_mouse`, `set_keyboard_layout` | Changes | Appearance, when the screen locks and turns off, the bell, the dock, the mouse, the keyboard |
| `set_language`, `set_region`, `set_town`, `set_time_zone`, `set_maintenance_hour` | Changes | Language & Region, the clock, the maintenance hour |
| `set_volume`, `set_muted` | Changes | The speakers |
| `backup_now`, `check_updates_now`, `library_check` | Changes | Starts a backup, security fixes or the library's check |

A change runs only after the admin presses the card's button. What each admin keeps for themselves (style,
accent, notifications, dock, mouse) is checked by `box-desktopd` and applied by the page
(`web/src/lib/myira.ts`). After a change, "Done." is written by code (`said`), not by the model.

Never a tool, only explained and opened (decided 18 December 2026): anything risky. That is what
asks for the password again ([Box Desktop §7](box-desktop.md)), removing an app, remote access,
going offline, the network address and the screen's resolution. Myira never opens or reads a
folder or a file on the box.

## The panel's own routes

What the page asks `box-desktopd` (signed in, the page's token on each change):

| Route | What |
| --- | --- |
| `GET /api/myira` | `who` (`app` or `os`), `chats` (whether chats are kept), `model` (whether the model is loaded) |
| `POST /api/myira/ask` | `question`, `lang`, `conversation_id`, `tz`, `help` (Support Center's Help topics, in the admin's language, for the OS's own Myira): the stream |
| `POST /api/myira/tool` | The picked tool, `declined`, and the question's `conversation_id` and `question_id`: `box-desktopd` runs it, then the stream |
| `GET /api/myira/chats`, `GET` and `DELETE /api/myira/chats/{id}` | The admin's chats, from the app; none from the OS's own Myira |
