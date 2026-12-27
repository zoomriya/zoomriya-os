# Testing on the M6 prototype

The first test of ZOOMRIYA OS on real hardware: the GMKtec M6 Ultra prototype
(Ryzen 5 7640HS, Radeon 760M, 16 GB, 1 TB SSD). Until now everything was
tested in a VM (`scripts/test-vm.sh`) and in the browser preview. This is
[design §13](design.md#13-plan) step 8, and the M6 half of
[model-faster.md §8](model-faster.md#8-measuring).

Planned 14 December 2026.

## 1. Goal

| Question | Answered by |
|---|---|
| Does the image install, start and set itself up on the box, from the USB installer? | Steps 2–3 |
| Does the hardware work without any setup (graphics, sound, network, drives, sensors)? | Step 4 |
| Does everything Box Desktop offers work on the box's own screen, and from a laptop and a phone? | Step 5 |
| Do backups, updates, restore points, reset and reinstall work on a real drive and real power? | Steps 6–8 |
| How fast is Myira on this box, and with which settings? | Steps 9–10 |
| Does it stay up for days, quietly, at a sensible temperature and power draw? | Step 11 |

Two images, in this order: the **normal image** first (what families get),
then the **test image** (`--test`) for the bench, which erases the box.

## 2. Before going to the box

### 2.1 Who does what

Claude is not at the box. You are the hands and eyes there; Claude works
from the development PC over SSH and a browser, on the same home network.

| At the box (you) | From the development PC (Claude) |
|---|---|
| BIOS settings; BIOS version and RAM written down | The same read back from the firmware's tables |
| Installing from the stick; the first setup; the setup code written down | The install checked: partitions, boot entry, failed units |
| Advanced access on, with the PC's key (once, in step 3) | `scripts/box-check.sh`: hardware, services, hardening |
| Plugging and unplugging: HDMI, USB drives, Ethernet, RAM | What the box made of each: drive found, link speed, screen back |
| Pulling the power when asked | Whether it came back cleanly: restore points, updates, backups |
| Looking and listening: picture, sound, fan, power meter | Box Desktop in a browser at 390, 768 and 1440, every tool |
| The phone on mobile data | Bench runs, numbers, bugs in §5, fixes and new images |
| Anything odd on the screen: say so | `scripts/box-screenshot.sh` (test image) to see it |

### 2.2 Tools

| Tool | Where | Does |
|---|---|---|
| Terminal | Every image: Control Panel › Advanced access › Terminal on, then **Open Terminal** at the box | A window over Box Desktop, `admin` with the terminal's password; `sudo` without a password. Locking closes it |
| SSH | Every image: Advanced access, the PC's key added | `ssh admin@<name>.local`, with `sudo` |
| `scripts/box-check.sh <name>.local` | Run on the PC | `tests/box/check.sh` on the box: what it is, hardware, services, the hardening list. Changes nothing of the family's; saved in `build/box/<date>/` |
| Terminal as tester | Test image only: **Ctrl+Alt+T** | The same window, signed in as `tester` (sudo) |
| `scripts/box-screenshot.sh <name>.local` | Test image only, run on the PC | What the box's own screen shows (drawn in software, so it can differ from a browser) |
| `scripts/build-installer.sh --test` | On the PC | The installer carrying the test image |

While advanced access is on, the hardening list's SSH and admin password
checks show as NOTE, not FAIL. On a family's box they are off.

The first setup shows a self-made setup code once, to be written down, so
Erase everything in step 8 has it. If it is lost:
`sudo cat /efi/zoomriya/setup-code`.

### 2.3 To bring

| Thing | For |
|---|---|
| HDMI screen, USB keyboard and mouse | Install, first setup, the box's screen |
| Ethernet cable to the home router | Setup waits for it |
| USB stick, 8 GB or more | The installer (normal, then test) |
| Second USB stick | Bench results, the model "From a USB stick", diagnostics |
| USB drives: exFAT, NTFS, ext4, FAT32 | Backups (OS-19) |
| Laptop and phone on the same network | Box Desktop over the network, ZOOMRIYA Connect |
| Power meter (plug-in) | Idle and loaded power draw |
| 2 × 16 GB DDR5-5600 | Step 10 (H-1) |
| This page, printed or on the laptop | Results go in the tables |

### 2.4 Builds

| Command | Gives |
|---|---|
| `scripts/build-image.sh` | `build/image/zoomriya-os.raw` |
| `scripts/build-installer.sh` | `build/installer/zoomriya-installer.raw` |
| `ZOOMRIYA_TEST_PASSWORD=… scripts/build-image.sh --test` | `build/image/zoomriya-os-test.raw` |
| `scripts/build-installer.sh --test` | `build/installer/zoomriya-installer-test.raw` |
| `scripts/test-vm.sh` | Passes before going: no surprises the VM could have found |
| Gemma E2B and E4B files on the second stick | Step 5 "From a USB stick", step 9 |

Write down the commit (`git rev-parse --short HEAD`) and the image version of each build.

## 3. Steps

Each row: **Pass** if it does what it says with no help, otherwise a note
and, if it is a bug, a line in §5.

### Step 1: Firmware (BIOS)

| Check | Set or record | Result |
|---|---|---|
| BIOS version | Record | |
| Boot mode | UEFI only | |
| Secure Boot | Off for now ([install.md](install.md#3-install)); record whether the stick starts with it on | |
| Power on after power loss | **On**: the box is always on | |
| Power mode | Record the default; it stays | |
| UMA graphics memory | Record the default; it stays | |
| Wi-Fi, Bluetooth | **On** for steps 2–8, to check Box Desktop shows Wi-Fi off (OS-14); off for the bench | |
| Firmware password | Set one, note it | |
| RAM | Record sticks, speed, single or dual channel | |

### Step 2: Install (normal image)

| Check | Result |
|---|---|
| The stick starts from the boot menu (record which key) | |
| Welcome: UEFI, memory and drive pass; internet found | |
| Drive: the internal SSD is offered, the stick is not, with what each holds | |
| Summary, Erase and install; time taken | |
| Done: Restart now; the box starts from its SSD with the stick out | |
| Boot entry named ZOOMRIYA OS in the firmware's boot menu | |
| Time from power button to the first setup's screen | |

### Step 3: First setup and sign-in

| Check | Result |
|---|---|
| Setup on the box's own screen, right resolution, sharp text | |
| Language and keyboard; typed letters match the keyboard | |
| Network: waits for the cable, carries on when it is plugged in | |
| Region and time zone mandatory; Next off until filled | |
| Town for weather found | |
| The setup code shown, ticked as written down | |
| Admin made; Box Desktop's sign-in appears | |
| Advanced access on with the PC's key; terminal on; Open Terminal signs in as admin | |
| `scripts/box-check.sh` from the PC: all pass | |
| Sign-in card: blurred and tinted, text readable (fixed 14 December); a photo, as the normal image has no screenshot | |
| Top-bar logo smooth (fixed 14 December) | |
| From the laptop: `https://<name>.local:7443` opens, certificate accepted as the guide says | |
| From the phone: the same | |

### Step 4: Hardware, with no setup

| Part | Check | Result |
|---|---|---|
| Graphics | 760M in use (not software); Display shows the screen; another resolution and back | |
| HDMI | Unplug and plug back: the screen comes back | |
| USB-C display | A screen on USB-C works, or note that it does not | |
| Sound | Over HDMI and the headphone jack, chosen without asking | |
| Microphone | Found by itself | |
| Ethernet | Link speed; address; a fixed address set and back ([design §5.2](design.md#52-a-fixed-address)) | |
| Wi-Fi | Shown turned off (OS-14) | |
| Bluetooth | Not offered | |
| SSD | Storage Manager: size, health (SMART), temperature | |
| USB drives | Each of the four drives seen; an unformatted one offered for formatting | |
| Sensors | CPU and graphics temperatures, fan speed in Resource Monitor | |
| Power button | Short press: asks or shuts down cleanly (record which); never sleeps | |
| Sleep | Nothing can put the box to sleep (lid, idle, menu) | |
| Screen off and lock | Lock after 5 min, screen off after 10; a key wakes it; lock card blurred | |
| Clock | Right time after a power cut with no network (RTC) | |

### Step 5: Box Desktop

Every tool once, on the box's screen and from the laptop; phone layout from the phone.

| Area | Check | Result |
|---|---|---|
| Top bar | Weather button and its details; icons spaced; clock | |
| Widgets | Box health, CPU & memory, Network tabs; the tab kept after signing in again; Space | |
| Myira | No model: Download (4.4 GB, record time) and From a USB stick both work; answers a box question | |
| Control Panel | Each page opens; Appearance (Midnight, Daylight, background, own picture) | |
| Terminal | Turn on with a new password; Open Terminal at the box signs in as admin; locking closes it; Change password; Turn off closes it | |
| SSH | Advanced access: key added, `ssh admin@<name>.local` works, turned off again | |
| Restarts | Maintenance hour set to 10 minutes from now (used in step 7) | |
| Diagnostics | Bundle made and saved to the stick; it holds no passwords | |
| Remote access | ZOOMRIYA Connect from the phone away from home Wi-Fi (mobile data) | |
| Languages | French throughout; back to English | |

### Step 6: Backups (OS-19)

| Check | Result |
|---|---|
| Each drive (exFAT, NTFS, ext4, FAT32) chosen in Storage Manager › Backups | |
| FAT32: a file over 4 GiB still backed up (split or refused clearly) | |
| Backup now; time and size | |
| Nightly backup runs at night by itself | |
| Backup key printed or written down from the box's screen | |
| Drive pulled out during a backup: clear message, next backup fine | |
| Apps installed manually are in What's backed up, and their photos, documents and data are on the drive | |
| Each app's Settings show whether it is backed up, with a link to Backups | |

The restore onto a fresh box is in step 8.

### Step 7: Updates, restore points, power

| Check | Result |
|---|---|
| Maintenance hour: security fixes installed, restore points before and after, restart if needed | |
| Restore to the point before: the update held back | |
| A kernel update (if Debian has one waiting): new kernel starts and is marked good | |
| Power pulled while idle: starts by itself (step 1 setting), no repair needed | |
| Power pulled during an update: starts, update finished or rolled back, restore points intact | |
| Power pulled during a backup: next backup fine | |

### Step 8: Erase and reinstall

| Check | Result |
|---|---|
| Erase everything with the password and setup code: back to first setup, nothing of the family left | |
| Reinstall from the stick over the installed system | |
| Restore the step 6 backup onto this fresh box: members, logins, Photos, Vault as they were ([restore keeps old logins](design.md#610-backups)) | |
| The restore notice appears (OS-18) | |

### Step 9: Myira's speed (test image, 16 GB)

[model-faster.md §8.3](model-faster.md#83-test-image-prototypes-only-never-shipped), on the test image installed with `build-installer.sh --test`.

| Check | Result |
|---|---|
| BIOS: Wi-Fi and Bluetooth off, UMA default, power default | |
| First setup; advanced access on with the PC's key; `scripts/box-members.sh <box>` makes the 10 test members (asks the admin's password) and fills `/etc/zoomriya-bench/members` | |
| "Test build, not for families" on every screen | |
| Ctrl+Alt+T opens the terminal window; `box-screenshot.sh` from the PC | |
| `scripts/box-check.sh` again: all pass | |
| Lynis index | |
| `zoomriya-bench all`: T-1, T-2 (1 to 6 people at once, the families the box is for, and 10 above the range), T-4, T-6, T-9 | 14–15 December, normal image, E2B QAT Q4_0 + drafter 2 ahead on the 760M: 1 at once 22–26 pieces/s, first words 0.67 s; 6 at once 19–26 pieces/s each, slowest first words 2.8–3.3 s; 10 at once 19.1 each, slowest 7.2 s. No failures |
| 760M in use: Vulkan, shaders' first time (~3 s), `ZOOMRIYA_MODEL_GPU_LAYERS` | Radeon 760M (Phoenix1, 8 CUs). Not used at first (B-12); fixed, then all layers on it |
| Graphics memory against `MemoryMax=8G` (OS-21) | 6 GB share, 1.9 GB of it used; the service 1.45 GB of the box's memory, none locked (B-13) |
| `zoomriya-bench model`: slots, context, cache, CPU only (T-5, T-7, T-8) | Slots 4, 6, 8 nearly the same: 6 kept. CPU only 11.9 pieces/s alone (the 760M 21) |
| `zoomriya-bench heat`: 30 min, 3+ askers (T-10) | On the 760M 70 °C steady, 1356 → 1241 MHz. On the CPU alone up to 85 °C |
| Model files: QAT Q4_0, Q4_K_M, IQ4_XS, E2B and E4B (H-4) | E2B QAT Q4_0 with its drafter 2 ahead: fastest and the best answers. Q4_K_M kept as the backup (weaker on the polite rewrite). E4B: about half the speed on the CPU, answers no better, and with its drafter it stopped the box (B-13): set aside for 32 GB, see the note below. Q5_K_M, Q6_K and two Q8_0 compared on 15 December: slower and no more accurate, see the tables under the decision below |

Pick N: the most askers where 3 people each still get first words under 2 s.

> **Decided 15 December 2026: we go ahead with E2B.** The box ships Gemma 4 E2B in Google's QAT Q4_0 with its drafter (2 words ahead; the drafter comes with the OS), and lmstudio-community's E2B Q4_K_M as the one backup. Every other file is off the box and out of its download list. **E4B is for the future 32 GB hardware**: all E4B testing (its files, its drafter, E2B drafting for E4B, S-6) waits until memory is cheap enough to fit 32 GB, and is not part of step 9 or step 10 now.

**E2B files compared, 15 December 2026** (M6, Radeon 760M, single-channel 16 GB). Accuracy with each file's drafter (Google's MTP drafter converted by us, AtomicChat's for unsloth's Q8_0); speed as marked, Q4_K_M's without one (the backup has none on the box); Q5_K_M and Q6_K were not timed. Speed: `zoomriya-bench model files`. Accuracy: zoomriya-apps `myira/scripts/model_eval.py`, 134 questions in English and French, every answer scored by code, greedy. The new sum wording was run on every file (134 questions, the two dropped sums back); with it, QAT stays first with or without the drafter and the others still miss the same family fact. Closeness: llama.cpp's `llama-perplexity --kl-divergence` against the full BF16 model, on an English and a French public-domain book (Project Gutenberg).

| File | Size | Speed alone (pieces/s) | 6 at once, in all (pieces/s) | Right (of 132) | Accuracy | Accuracy with the new sum wording | Following instructions (64) | Family's facts (30) | Worded sums (18) | Kind of help (20) |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| **QAT Q4_0 + drafter** (chosen) | 3.3 GB | 22.4–26.1 | 49–60 | **126** | **95.5%** | **97.8%** (131/134) | **63** | **30** | 13 | 20 |
| QAT Q4_0, no drafter | 3.3 GB | 21.6 | 42–54 | 125 | 94.7% | **97.8%** (131/134) | 62 | 30 | 13 | 20 |
| Q4_K_M (backup), no drafter for speed | 3.4 GB | 20.2 | 39–42 | 124 | 93.9% | 95.5% (128/134) | 62 | 28 | 14 | 20 |
| Q5_K_M | 3.4 GB | — | — | 123 | 93.2% | 96.3% (129/134) | 62 | 28 | 13 | 20 |
| Q6_K | 4.5 GB | — | — | 124 | 93.9% | 96.3% (129/134) | 62 | 28 | 14 | 20 |
| Q8_0 lmstudio + drafter | 5.0 GB | 14.5–19.2 | 40–41 | 123 | 93.2% | 96.3% (129/134) | 62 | 28 | 13 | 20 |
| Q8_0 unsloth + AtomicChat drafter | 5.0 GB | 16.1–17.2 | 36–40 | 123 | 93.2% | 95.5% (128/134) | 62 | 28 | 13 | 20 |

| File | Same next word as the full model | KL divergence (lower: closer) | Perplexity against the full model (lower: predicts the text better) |
|---|---:|---:|---:|
| Q8_0 unsloth | 96.7% | 0.009 | 1.09× |
| Q8_0 lmstudio | 96.1% | 0.012 | 1.10× |
| Q6_K | 91.9% | 0.048 | 1.07× |
| Q5_K_M | 89.6% | 0.080 | 1.07× |
| QAT Q4_0 | 76.2% | 0.392 | **0.34×** |
| Q4_K_M | 75.3% | 0.489 | 1.26× |

| What is measured | Best |
|---|---|
| Closest to the original model | Q8_0 |
| Right answers on Myira's jobs | QAT Q4_0 |
| Predicts real text best | QAT Q4_0 |
| Fastest | QAT Q4_0 |

| Why QAT and not Q8_0 | |
|---|---|
| Q8_0 | A near-copy of the original Gemma 4 E2B: it shares the original's mistakes as well as its answers |
| QAT Q4_0 | Google's model trained further at 4 bits: a different model, so less like the original word by word, but more often right on Myira's jobs and better at predicting real text |
| The family's facts | Only QAT answered all 30; Q5_K_M, Q6_K and both Q8_0 named the phone bill (due the 28th) as due next instead of Hydro (the 20th) |
| The drafter | No change to accuracy (131 of 134 with and without it on the new wording); only speed |

| On a development PC's processor (llama-server, the same 134 questions and prompts, greedy, new wording, code as on the box) | Right | Missed |
|---|---:|---|
| The full model (BF16, 9.3 GB, not shrunk at all) | 129 of 134 (96.3%) | the same as Q8_0: Hydro bill, shopping list count, two-line rhyme, polite French, 15 × 14 × 2 |
| QAT Q4_0, no drafter | **134 of 134 (100%)** | none |

The full model scores like Q8_0, with the same misses: Q8_0 copies the original's mistakes, QAT is retrained and makes fewer. QAT missed 2 on the box and none here (a grammar fix worded differently, and a French discount the model bracketed wrongly, which Myira's code answers itself in a real chat); the graphics chip and the processor round slightly differently, which most likely tips these two.

| Sum-reading wording (`prompts/numbers.py` READ_SUM) | Worded sums right | QAT Q4_0 + drafter, all 134 |
|---|---:|---:|
| Before ("write a percentage as N/100"): the model added /100 where no percentage was | 24 of 35 (68.6%) | 126 of 132 (95.5%) |
| Now: only the question's numbers, nothing worked out by the model, /100 only for a given percentage | 34 of 35 (97.1%) | 131 of 134 (97.8%) |
| And the code accepts a written span in smaller units ("two weeks" as 14 days): every file had written 15 * 14 and been refused | — | 132 of 134 (98.5%) |

**Which model (decided by step 9):** the fastest file that passes the 10 rule checks ([model-faster.md](model-faster.md) H-4), for E2B and E4B. `zoomriya-bench model` runs each file in `/data/models/llms` with the service's settings, then with its drafter 1 and 2 ahead where `drafter-<file>` is beside it; each with 1 and 3 askers and the 10 questions one by one, answers kept (`answers-<variant>.json`) to be read and judged. An admin's saved choice of model is set aside while it runs.

| File on the box | From | Size |
|---|---|---:|
| `gemma-4-E2B-it-Q4_K_M.gguf` (today's default) | lmstudio-community | 3.4 GB |
| `gemma-4-E2B-it-QAT-Q4_0.gguf` | google/gemma-4-E2B-it-qat-q4_0-gguf | 3.3 GB |
| `gemma-4-E2B-it-UD-Q4_K_XL.gguf` | unsloth | 3.2 GB |
| `gemma-4-E2B-it-IQ4_XS.gguf` | unsloth | 3.0 GB |
| `gemma-4-E2B-it-Q5_K_M.gguf` | unsloth | 3.4 GB |
| `gemma-4-E4B-it-Q4_K_M.gguf` | lmstudio-community | 5.3 GB |
| `gemma-4-E4B-it-QAT-Q4_0.gguf` | google/gemma-4-E4B-it-qat-q4_0-gguf | 5.2 GB |
| `gemma-4-E4B-it-UD-Q4_K_XL.gguf` | unsloth | 5.1 GB |
| `gemma-4-E4B-it-IQ4_XS.gguf` | unsloth | 4.7 GB |
| `gemma-4-E4B-it-Q5_K_M.gguf` | unsloth | 5.5 GB |
| `mmproj-gemma-4-E2B-it-BF16.gguf`, `mmproj-gemma-4-E4B-it-BF16.gguf` | lmstudio-community (vision, paired by name) | 1.0 GB each |
| `drafter-gemma-4-E2B-it-Q4_K_M.gguf`, `drafter-gemma-4-E2B-it-QAT-Q4_0.gguf` | Google's MTP assistants, converted by us (q8_0, §6.1) | 0.1 GB each |
| `drafter-gemma-4-E4B-it-Q4_K_M.gguf` | unsloth's `mtp-gemma-4-E4B-it.gguf` (to check it loads) | 0.1 GB |

Copied with `scripts/box-models.sh <box> /data/models/llms/m6-bench` (each file staged there under its box name; sent over SSH as `.part`, SHA-256 checked on the box, then renamed; about 40 s for 4.4 GB on the cable). E2B drafting for E4B (S-6) waits for the 32 GB hardware (see the note above).

### Step 10: 32 GB

| Check | Result |
|---|---|
| 2 × 16 GB fitted; BIOS shows dual channel at 5600 (H-1) | |
| `zoomriya-bench all` and `model` again (E2B; E4B only once 32 GB hardware is chosen) | |
| H-5 starting points replaced with the M6's numbers (16 GB and 32 GB) | |

### Step 11: Soak

| Check | Result |
|---|---|
| 72 hours on, normal image, two nights of maintenance hour and backup | |
| Power draw: idle, screen off, Myira answering | |
| Fan noise idle and under load (quiet room, 1 m) | |
| No failed units; no errors repeating in the journal; memory steady | |

## 4. Where results go

| What | Where |
|---|---|
| Pass and notes | The tables above, committed after the visit |
| Bench numbers | `/data/bench/<date>/` and the results stick; summary in model-faster.md |
| Diagnostics bundles | The results stick, not git |
| Screenshots, photos of the screen | The results stick; the ones worth keeping in `docs/images` |

## 5. Bugs found

| # | Step | What happened | Fixed |
|---|---|---|---|
| B-1 | 3 | Control Panel › Network with DHCP on shows 192.168.1.40, 255.255.255.0 and 192.168.1.1 in the address, mask, router and name server fields. They are the empty fields' example hints (Network.svelte), not the box's settings, and this network is 192.168.2.x, so they mislead. Fix: hide the four fields while DHCP is on and show them only for Static | Built 14 December, not yet in an image: the fields show only for Static, filled from the router's address, mask, router and name servers when first chosen |
| B-2 | 2 | Black screen when starting from the USB installer: the installer had no AMD graphics firmware, so the Radeon 760M's driver failed. The system image had it | Yes, 14 December: `firmware-amd-graphics` added to mkosi/installer |
| B-3 | 3 | Ctrl+Alt+F2 (and F1) do nothing, so the console's sign-in on tty2 can't be reached. Cause: the image has no polkit, so logind lets only root switch text screens; sway, as Box Desktop's account, is refused (`libseat … Could not switch session: Permission denied`, reproduced in the VM). Fix: the terminal moves into Box Desktop, a window on the box's screen (Control Panel › Advanced access › Open Terminal) | Built 14 December, not yet in an image |
| B-4 | 5 | Every boot waits 2 minutes and ends "degraded": `systemd-networkd-wait-online` waits for both Ethernet ports, and the family plugs in one (enp3s0 stays without a cable) | Built 14 December, not yet in an image: wait-online `--any` (zoomriya-base) |
| B-5 | 5 | `r8169: Unable to load firmware rtl_nic/rtl8125b-2.fw` on both ports; the network works, without the chip's own fixes | Built 14 December, not yet in an image: `firmware-realtek` in the image |
| B-6 | 5 | The box check said "sound cards found: none" though both cards were there: /proc's files show size 0 (the check's own bug, not the box's) | Yes, 14 December: tests/box/check.sh |
| B-7 | 5 | Security › AppArmor listed 102 programs, 99 of them "Watched only": desktop programs that are not on the box (Debian's apparmor package ships their profiles), named on screen. 76 are marked unconfined and watch nothing | Built 14 December, not yet in an image: the image drops profiles marked unconfined or whose program is missing (4 left); the agent leaves out unconfined ones |
| B-8 | 4 | Resource Monitor › Temperature showed the chips' labels: "temp1", "Tctl", "temp1", "edge" | Built 14 December, not yet in an image: Motherboard, Processor, Memory, Graphics (numbered when there are two) |
| B-9 | 5 | On a phone (360–390 px) windows kept their desktop size and ran off the screen, section lists took half the width, row titles broke one letter a line, and the top bar and launcher ran past the edges | Built 14 December, not yet in an image: a window fills the screen with its sections as tabs across the top; text fields on a line of their own; no clock or window tabs in the top bar; smaller launcher tiles |
| B-10 | 4 | Box Desktop's account had `/` as its home, so WirePlumber could not keep the sound's settings (`failed to create directory /.local/state/wireplumber`). Cause: zoomriya-connect's sysusers file also added box-desktop to a group, and when it ran first systemd-sysusers made the account with its defaults | Built 14 December, not yet in an image: the line is only in box-desktop.conf now (tested: `/var/lib/box-desktop` whichever file runs first) |
| B-11 | 5 | Open Terminal did nothing, with no message. box-desktop.service's `ProtectHome=yes` also hides `/run/user`, where sway's socket is, so box-desktopd never reached sway: the terminal window, and the keyboard layout and mouse handedness too, silently did nothing. The page also ignored the server's "not opened" | Built 14 December, not yet in an image: `InaccessiblePaths=/home /root` instead (sway's folder is 0700, this account's only); the page says when the window didn't open. Tested on the M6 with the same setting in `/run`: the window opened |

| B-12 | 9 | Myira ran on the processor alone, never the 760M: zoomriya-model.service's `PrivateDevices=yes` hid `/dev/dri`, so llama-server found no graphics chip | Built 14 December, not yet in an image: `DevicePolicy=closed`, `DeviceAllow=char-drm rw`, group render, a shader cache. Tested on the M6 (in `/run`): all layers on the 760M, about twice as fast |
| B-13 | 9 | E4B with its drafter stopped the box (mouse frozen, power cycled). With no swap, the model service could take 8 GB of the 9.5 GB the OS sees, and it kept the model file mapped and locked in memory (2.3 GB locked) even with every layer on the graphics chip | Built 15 December, not yet in an image: on the graphics chip the file is mapped, not locked (the service 1.45 GB, none locked; tested on the M6, as fast); a model too big for the memory is refused before loading ("This model is too big for this box's memory"), and the running model keeps running. E4B is set aside for 32 GB |
| B-14 | 9 | The box set itself up as a small box (3 answers at once): it counted only the 9.5 GB the OS sees, not the 6 GB set aside for the graphics chip, where the model's layers go | Built 15 December, not yet in an image: the graphics share counts (amdgpu's `mem_info_vram_total`), so the M6 gets 6 at once. Tested on the M6 |
| B-15 | 9 | `zoomriya-bench` stopped at ZOOMRIYA ID's sign-in limit (10 a minute from one address; on the box every caller is one address) | Yes, 14 December: the bench keeps each member's sign-in 10 minutes and waits when refused |
| B-16 | 9 | `scripts/box-members.sh` refused the normal image (it checked for the test image's mark) and asked for the admin's password | Yes, 14 December: it checks for the bench and asks for nothing (ZOOMRIYA ID's own account signs a short token for the admin, on the box) |
| B-17 | 9 | The apps' gateway did not start: `listen udp :443: address already in use`. ZOOMRIYA Connect uses UDP 443 for direct connections, and Caddy wanted it for HTTP/3 | Yes, 14 December (zoomriya-apps' Caddyfile): HTTP/1.1 and HTTP/2 only. Tested on the M6 |

Seen on the first M6 (14 December), not bugs:

| What | Notes |
|---|---|
| Memory: 9.5 GiB of 16 GB | One 16 GB DDR5-4800 SO-DIMM (GMKN48D16TCX2630), second slot empty, so single channel; the BIOS gives 6 GB to the graphics chip (UMA frame buffer). The model uses 1.9 GB of that share. A second module (dual channel) is step 10 |
| Drive: 512 GB (HOGE H750L) | This unit's drive, not the 1 TB of the box's specs |
| Wi-Fi and Bluetooth (MediaTek MT7921) have no firmware | Wi-Fi stays off by design (§5.1), so `firmware-mediatek` is not added |
| No sound on 14 December | Correct for what was plugged in: the M6 has **no built-in speaker** (its manual: one 3.5 mm CTIA jack "to connect audio output devices such as speakers or headphones"; the BIOS's pin table has only that jack and its mic; pin 0x17 tried as a speaker, silent). The screen, an HP 27fw, has no speakers (its EDID has no audio). With nothing in the jack, PipeWire rightly turns both cards off. Step 4's sound check needs headphones or powered speakers in the jack, or a screen with speakers |
| No fan speed | The M6's fan is run by its board's controller, which Linux has no driver for; Temperature shows the four sensors and no fan |
| No AppArmor profiles of the box's own yet | Known: design §8, still to add |
| SSH key added, SSH on | Worked at once on the fresh install; the log shows `key-add … done`. The earlier refusal was on the old install and its cause is unknown |
