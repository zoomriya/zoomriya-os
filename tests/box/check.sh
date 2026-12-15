#!/bin/sh
# Checks on a real box that is already set up (docs/real-box-test.md): what the
# box is, whether its hardware works without any setup, whether its services
# run, and the hardening list (tests/hardening/check.sh). Unlike
# tests/vm/check.sh it changes nothing of the family's: no setup, no restarts,
# no SSH or console turned off. Run as root: from this PC with
# scripts/box-check.sh, or at the box from the console with sudo.
# Prints PASS, FAIL, NOTE and INFO lines; exits 1 if anything failed.
# Usage: check.sh [hardening check.sh]
set -u

here=$(cd "$(dirname "$0")" && pwd)
hardening=${1:-$here/../hardening/check.sh}
[ "$(id -u)" = 0 ] || { echo "Run as root (sudo)." >&2; exit 2; }

fails=0
# The hardening list expects advanced access off, as a family's box keeps it.
# While SSH or the console is on for testing, those few checks are noted, not failed.
expected=""
pass() { echo "PASS $1"; }
fail() {
    if [ -n "$expected" ] && printf '%s\n' "$expected" | grep -qFx "$1"; then
        echo "NOTE $1: $2 (advanced access is on for testing)"
    else
        echo "FAIL $1: $2"; fails=$((fails + 1))
    fi
}
check() {  # check NAME EXPECTED ACTUAL
    if [ "$2" = "$3" ]; then pass "$1"; else fail "$1" "expected '$2', got '$3'"; fi
}
info() { echo "INFO $1: $2"; }
agent=/usr/lib/zoomriya-agent/zoomriya-agent

# --- What this box is ------------------------------------------------------------
. /usr/lib/os-release
info "OS" "$PRETTY_NAME, image $IMAGE_VERSION"
[ -e /etc/zoomriya/test-build ] && info "build" "$(cat /etc/zoomriya/test-build)" || info "build" "normal"
info "kernel" "$(uname -r)"
info "firmware" "$(cat /sys/class/dmi/id/sys_vendor /sys/class/dmi/id/product_name /sys/class/dmi/id/bios_version 2>/dev/null | tr '\n' ' ')"
info "CPU" "$(sed -n 's/^model name\t*: //p' /proc/cpuinfo | head -1), $(nproc) threads"
info "memory" "$(awk '/MemTotal/ {printf "%.1f GiB", $2 / 1048576}' /proc/meminfo)"
info "boot time" "$(systemd-analyze 2>/dev/null | head -1)"

# --- Started cleanly -------------------------------------------------------------
state=$(systemctl is-system-running)
check "boot finished cleanly" running "$state"
for unit in $(systemctl --failed --no-legend --plain | awk '{print $1}'); do
    fail "unit $unit" "$(journalctl -q -b -u "$unit" -o cat | tail -3 | tr '\n' ' ')"
done
errors=$(journalctl -q -b -k -p err -o cat | sort | uniq -c | sort -rn | head -10)
[ -z "$errors" ] && pass "no kernel errors" || info "kernel errors (count, message)" "$(echo "$errors" | tr '\n' '|')"

# --- Hardware, with no setup -------------------------------------------------------
# Graphics: the Radeon's driver bound, its firmware loaded, a render node for the model.
gpu=$(for d in /sys/bus/pci/devices/*; do
    [ "$(cat "$d/class")" = 0x030000 ] || [ "$(cat "$d/class")" = 0x038000 ] || continue
    echo "$(basename "$d") $(basename "$(readlink "$d/driver" 2>/dev/null)" 2>/dev/null)"
done)
info "graphics" "$gpu"
echo "$gpu" | grep -q ' amdgpu$' && pass "graphics driver amdgpu" || fail "graphics driver amdgpu" "$gpu"
fw=$(journalctl -q -b -k -o cat | grep -i -E 'amdgpu.*(firmware|failed|error)' | head -3)
[ -z "$fw" ] && pass "graphics firmware loaded" || fail "graphics firmware loaded" "$fw"
[ -e /dev/dri/renderD128 ] && pass "render node for the model" || fail "render node for the model" "no /dev/dri/renderD128"
for c in /sys/class/drm/card*-*; do
    [ -e "$c/status" ] && info "screen ${c##*/}" "$(cat "$c/status")$(head -1 "$c/modes" 2>/dev/null | sed 's/^/ /')"
done
# Sound: cards found by themselves.
info "sound cards" "$(sed -n 's/^ *[0-9]* \[\([^]]*\)\].*: \(.*\)/\1 (\2)/p' /proc/asound/cards 2>/dev/null | tr '\n' ';')"
# (/proc's files show size 0, so the cards' lines are looked for, not the size.)
grep -q '^ *[0-9]* \[' /proc/asound/cards 2>/dev/null \
    && pass "sound cards found" || fail "sound cards found" "none"
# Network: the cable's link and speed; Wi-Fi present but off (design §5.1).
for n in /sys/class/net/*; do
    name=${n##*/}; [ "$name" = lo ] && continue
    if [ -d "$n/wireless" ]; then
        info "Wi-Fi $name" "$(cat "$n/operstate")"
        check "Wi-Fi $name not connected" down "$(cat "$n/operstate")"
    else
        info "Ethernet $name" "$(cat "$n/operstate"), $(cat "$n/speed" 2>/dev/null || echo ?) Mb/s, driver $(basename "$(readlink "$n/device/driver" 2>/dev/null)")"
    fi
done
ip -4 route show default | grep -q . && pass "a default route" || fail "a default route" "none"
# Drives: health from SMART, as Storage Manager reads it.
for d in $(lsblk -dno NAME,TYPE | awk '$2 == "disk" {print $1}'); do
    info "drive $d" "$(lsblk -dno SIZE,MODEL,TRAN "/dev/$d" | tr -s ' ')"
    smart=$(smartctl -H "/dev/$d" 2>/dev/null | sed -n 's/.*overall-health self-assessment test result: //p; s/^SMART Health Status: //p')
    [ -n "$smart" ] && check "drive $d health" PASSED "$(echo "$smart" | sed 's/^OK$/PASSED/')"
done
# Sensors and the CPU's clock driver.
for h in /sys/class/hwmon/hwmon*; do
    t=$(cat "$h"/temp1_input 2>/dev/null) || continue
    info "temperature $(cat "$h/name")" "$((t / 1000)) °C"
done
info "fans" "$(cat /sys/class/hwmon/hwmon*/fan*_input 2>/dev/null | tr '\n' ' ') rpm"
info "CPU clock driver" "$(cat /sys/devices/system/cpu/cpu0/cpufreq/scaling_driver 2>/dev/null), governor $(cat /sys/devices/system/cpu/cpu0/cpufreq/scaling_governor 2>/dev/null)"
# Always on (design §8).
for t in sleep suspend hibernate hybrid-sleep; do
    check "$t is masked" masked "$(systemctl is-enabled "$t.target" 2>&1)"
done
# The clock: kept by the network.
check "clock synchronised" yes "$(timedatectl show -p NTPSynchronized --value)"

# --- The box's services ----------------------------------------------------------
for unit in box-desktop box-desktop-screen zoomriya-agent.socket zoomriya-id zoomriya-model zoomriya-weather nftables auditd; do
    check "$unit running" active "$(systemctl is-active "$unit" 2>&1)"
done
status=$("$agent" ask '{"op": "status"}' 2>&1)
echo "$status" | grep -q '"ok":true' && pass "agent answers" || fail "agent answers" "$status"
access=$("$agent" ask '{"op": "advanced-access"}' 2>&1)
info "advanced access" "$(echo "$access" | python3 -c 'import json, sys
a = json.load(sys.stdin); print("SSH", "on" if a.get("on") else "off", "| console", "on" if a.get("console", {}).get("on") else "off")' 2>&1)"
models=$(ls /data/models/llms 2>/dev/null | tr '\n' ' ')
[ -n "$models" ] && info "model files" "$models" || info "model files" "none yet (Myira's panel offers the download)"
# The box's screen: sway with Box Desktop's window, drawn in software.
pgrep -u box-desktop -x sway >/dev/null && pass "the box's screen runs" || fail "the box's screen runs" "no sway"

# --- Hardening (design §8) -------------------------------------------------------
if echo "$access" | python3 -c 'import json, sys
a = json.load(sys.stdin); sys.exit(0 if a.get("on") or a.get("console", {}).get("on") else 1)' 2>/dev/null; then
    expected="sshd not running
sshd not started at boot
SSH shut out by the firewall
admin has no password
no open ports"
fi
if [ -r "$hardening" ]; then
    . "$hardening"
else
    fail "hardening checks" "not found at $hardening"
fi

echo "DONE $fails failed"
[ "$fails" = 0 ]
