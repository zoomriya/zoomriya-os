# The app signing key

Every app ZOOMRIYA releases is signed with one key. A box shows a package
signed with it as "From ZOOMRIYA"; anything else installs after a "Not from
ZOOMRIYA" warning ([design §6.9](design.md#69-app-center-apps-from-our-server)).
Whoever has the key and its password can make packages every box trusts, so
it stays with ZOOMRIYA's owner and never goes on GitHub.

| Part | What it is | Where it lives |
| --- | --- | --- |
| The key file, `zoomriya-apps.key` | The private key, locked with a password | The release computer, a USB stick, and on paper |
| The password | 12 characters or more | Your memory or a password manager, never beside a copy of the key |
| The public line, `ed25519 …` | What boxes check signatures with; safe to share | `packages/zoomriya-base/usr/share/zoomriya-base/app-keys`, brought to boxes by OS updates |

## Getting the tool

`zapp` is built from this repository; it isn't installed on boxes.

```bash
cd zoomriya-os/packages/zoomriya-agent/src
go build -o ~/bin/zapp ./cmd/zapp
```

## Making the key (once)

On the release computer, in a folder of its own:

```bash
mkdir -p ~/zoomriya-key && cd ~/zoomriya-key
zapp keygen zoomriya-apps
```

| It asks | You type |
| --- | --- |
| `New password (at least 12 characters):` | The password (not shown as you type) |
| `The same password again:` | The same password |

| It gives | What to do with it |
| --- | --- |
| `zoomriya-apps.key` | Copy it to a USB stick now, and keep the stick at home |
| The file's lines from `ZAPP-KEY-1` on (31 groups of four) | Write them on paper; keep the paper somewhere else (a bank safe deposit box) |
| One printed line, `ed25519 <key> zoomriya-apps` | Add it to `app-keys` in this repository, then release an OS update |

`zapp keygen` never replaces a key file that is already there.

## Signing an app

```bash
zapp pack -key ~/zoomriya-key/zoomriya-apps.key \
    -manifest app.json -image image.tar units/*.service
zapp verify -keys packages/zoomriya-base/usr/share/zoomriya-base/app-keys photos-1.5.0.zapp
```

`zapp pack` asks the password each time.

| Package | Command |
| --- | --- |
| General Settings (pages only, made first; `"route": "/"` in settings.json) | `zapp pack -key … -manifest settings.json -pages pages.tar` gives `settings-<version>.zapp` |
| Every other app, with its pages and General Settings inside | `zapp pack -key … -manifest app.json -image image.tar -pages pages.tar -with settings-<version>.zapp units/*.service` |

## Other tasks

| Task | Command or steps |
| --- | --- |
| Check a key and its password | `zapp key-check zoomriya-apps.key`: prints its `ed25519 …` line, which must equal the one in `app-keys` |
| Change the password | `zapp key-lock zoomriya-apps.key`: asks the old password, then the new one twice. Then replace the USB stick and paper copies |
| Lock a key made before 15 December 2026 (unlocked) | `zapp key-lock <file>` |
| Rebuild the release computer | Build `zapp` again, copy `zoomriya-apps.key` back from the USB stick, then `zapp key-check zoomriya-apps.key` |
| Restore from paper | Type `ZAPP-KEY-1` and the 31 groups into a file named `zoomriya-apps.key` (lowercase, spaces or dashes are fine; 0, 1 and 8 count as O, I and B), then `zapp key-check zoomriya-apps.key` |
| A copy lost, password still secret | Nothing breaks: the copy is useless without the password. Make a new copy from another |
| The password may be known, or every copy is lost | Make a new key (`zapp keygen` under a new name), put its line in `app-keys` and remove the old one, then release an OS update. Until a box has that update, new packages show "Not from ZOOMRIYA" there; they still install |

| `zapp` says | Meaning |
| --- | --- |
| `wrong password, or the key was typed wrong` | The password, or a letter typed from paper, is wrong |
| `the key isn't complete: a group is missing or extra` | A group of four was skipped or typed twice |
| `… isn't locked with a password` | An older key: lock it with `zapp key-lock` |

## Testing

The dev box and the prototype use a separate key named `test`, never the real
one: `zapp keygen test`, and its line goes into that box's `app-keys` through
advanced access only.
