#!/bin/sh
# Runs inside the VM (scripts/test-vm.sh), after each boot: one check per thing
# the image promises. Prints PASS or FAIL lines. The test takes three boots:
#   1. the image as built; then a restore point, and a kernel update;
#   2. the new kernel, started once from its entry and marked good; then a
#      restore to the point before the kernel update;
#   3. the restored OS, on the kernel it had; then a newer kernel entry that
#      can't start, with two tries;
#   4. the good kernel again, after the broken one used up its tries; then
#      Erase everything in Box Desktop;
#   5. the box as it left the factory, with nothing of the family's left.
# The phase is kept in /data, which a restore never touches. After the last
# phase it prints ZOOMRIYA-CHECK-DONE and powers the VM off.

fails=0
pass() { echo "PASS $1"; }
fail() { echo "FAIL $1: $2"; fails=$((fails + 1)); }
check() {  # check NAME EXPECTED ACTUAL
    if [ "$2" = "$3" ]; then pass "$1"; else fail "$1" "expected '$2', got '$3'"; fi
}

state=$(systemctl is-system-running --wait)
check "boot finished cleanly" running "$state"
if [ "$state" != running ]; then
    systemctl --failed --no-legend --plain
    for unit in $(systemctl --failed --no-legend --plain | awk '{ print $1 }'); do
        journalctl -q -b -u "$unit" -o cat | tail -5 | sed "s/^/INFO $unit: /"
        # Who keeps starting it (a unit hitting its start limit).
        journalctl -q -b -o short-monotonic _PID=1 | grep -E "auditd|audit-rules" | head -12 | sed "s/^/INFO $unit: /"
        journalctl -q -b -o cat _COMM=auditd | head -12 | sed "s/^/INFO $unit (auditd): /"
    done
fi

# The test's own notes live on the EFI partition, which no restore or reset
# touches; $testdir is in /data, to see what a restore keeps and an erase
# doesn't.
esp=$(bootctl --print-esp-path 2>/dev/null)
state=$esp/zoomriya-test
testdir=/data/zoomriya-test
mkdir -p "$state"
phase=$(cat "$state/phase" 2>/dev/null || echo 1)
[ "$phase" -ge 5 ] || mkdir -p "$testdir"
echo "PHASE $phase"
agent=/usr/lib/zoomriya-agent/zoomriya-agent

# A change as Box Desktop asks for it: the agent, in a signed-in admin's name.
act() {  # act REQUEST: "ok" or "refused"
    "$agent" ask "$1" >/dev/null 2>&1 && echo ok || echo refused
}

# ZOOMRIYA ID (its own repository, in the image as zoomriya-id): set up at the
# first start, and again after an erase, with no account and no default password.
id_status() {  # id_status METHOD PATH [JSON]: the HTTP code (python3: curl comes and goes)
    python3 - "$@" <<'PY'
import http.client, socket, sys, urllib.error, urllib.request
method, path = sys.argv[1], sys.argv[2]
data = sys.argv[3].encode() if len(sys.argv) > 3 else None
SOCKET = "/run/zoomriya/id.sock"
class Unix(http.client.HTTPConnection):
    def connect(self):
        self.sock = socket.socket(socket.AF_UNIX)
        self.sock.settimeout(10)
        self.sock.connect(SOCKET)
class Handler(urllib.request.HTTPHandler):
    def http_open(self, req):
        return self.do_open(Unix, req)
urllib.request.urlopen = urllib.request.build_opener(urllib.request.ProxyHandler({}), Handler()).open
url = "http://localhost/id/api/v1" + path
request = urllib.request.Request(url, data=data, method=method, headers={"Content-Type": "application/json"})
try:
    print(urllib.request.urlopen(request, timeout=10).status)
except urllib.error.HTTPError as error:
    print(error.code)
except OSError as error:
    print(type(error).__name__)
PY
}
id_answer() {  # id_answer METHOD PATH [JSON]: the HTTP code and ZOOMRIYA ID's code, if it gives one
    python3 - "$@" <<'PY'
import http.client, json, socket, sys, urllib.error, urllib.request
method, path = sys.argv[1], sys.argv[2]
data = sys.argv[3].encode() if len(sys.argv) > 3 else None
SOCKET = "/run/zoomriya/id.sock"
class Unix(http.client.HTTPConnection):
    def connect(self):
        self.sock = socket.socket(socket.AF_UNIX)
        self.sock.settimeout(10)
        self.sock.connect(SOCKET)
class Handler(urllib.request.HTTPHandler):
    def http_open(self, req):
        return self.do_open(Unix, req)
urllib.request.urlopen = urllib.request.build_opener(urllib.request.ProxyHandler({}), Handler()).open
url = "http://localhost/id/api/v1" + path
request = urllib.request.Request(url, data=data, method=method, headers={"Content-Type": "application/json"})
try:
    print(urllib.request.urlopen(request, timeout=10).status)
except urllib.error.HTTPError as error:
    try:
        code = json.loads(error.read()).get("code", "")
    except ValueError:
        code = ""
    print(f"{error.code} {code}".strip())
except OSError as error:
    print(type(error).__name__)
PY
}
id_checks() {
check "PostgreSQL's cluster is online" online "$(pg_lsclusters -h | awk '{ print $4 }')"
check "Valkey running" active "$(systemctl is-active valkey-server.service)"
check "ZOOMRIYA ID set up" yes "$([ -f /var/lib/zoomriya-id/set-up ] && echo yes)"
check "ZOOMRIYA ID running" active "$(systemctl is-active zoomriya-id.service)"
check "ZOOMRIYA ID on its socket" "666 zoomriya-id" \
    "$(stat -c '%a %U' /run/zoomriya/id.sock 2>&1)"
for _ in 1 2 3 4 5 6 7 8 9 10; do
    [ "$(id_status GET /health)" = 200 ] && break
    sleep 2
done
check "ZOOMRIYA ID answers" 200 "$(id_status GET /health)"
check "ZOOMRIYA ID has no accounts" 0 "$(runuser -u postgres -- psql -qtA zoomriya_id -c 'SELECT count(*) FROM users' 2>&1)"
check "ZOOMRIYA ID has no default password" 401 \
    "$(id_status POST /auth/login '{"username": "admin", "password": "admin123"}')"
check "ZOOMRIYA ID's settings are root's alone" "600 root" "$(stat -c '%a %U' /etc/zoomriya/id.env 2>&1)"
check "ZOOMRIYA ID's folder is its own" "700 zoomriya-id" "$(stat -c '%a %U' /data/zoomriya-id 2>&1)"
}

# The box's model service (box-desktop.md §4, Myira): running with no model
# yet (none is in the image), on loopback only, asking for a sign-in.
model_ask() {  # model_ask METHOD PATH [JSON]: the answer's body and HTTP code
    python3 - "$@" <<'PY'
import http.client, socket, sys, urllib.error, urllib.request
method, path = sys.argv[1], sys.argv[2]
data = sys.argv[3].encode() if len(sys.argv) > 3 else None
SOCKET = "/run/zoomriya/model.sock"
class Unix(http.client.HTTPConnection):
    def connect(self):
        self.sock = socket.socket(socket.AF_UNIX)
        self.sock.settimeout(10)
        self.sock.connect(SOCKET)
class Handler(urllib.request.HTTPHandler):
    def http_open(self, req):
        return self.do_open(Unix, req)
urllib.request.urlopen = urllib.request.build_opener(urllib.request.ProxyHandler({}), Handler()).open
url = "http://localhost/myira/api/v1" + path
request = urllib.request.Request(url, data=data, method=method, headers={"Content-Type": "application/json"})
try:
    with urllib.request.urlopen(request, timeout=10) as answer:
        print(answer.read().decode().strip(), answer.status)
except urllib.error.HTTPError as error:
    print(error.read().decode().strip(), error.code)
except OSError as error:
    # The reason too, for the log (a timeout, nothing listening).
    print(type(error).__name__, getattr(error, "reason", "") or "", file=sys.stderr)
    print(type(error).__name__)
PY
}
# No service of the box has a TCP port of its own (design §8.3): PostgreSQL,
# Valkey, ZOOMRIYA ID and the model service are on their sockets only.
socket_checks() {
check "no TCP port for PostgreSQL, Valkey, ZOOMRIYA ID or the model service" "" \
    "$(ss -ltnH '( sport = :5432 or sport = :6379 or sport = :8050 or sport = :8070 or sport = :8071 )' | awk '{print $4}' | tr '\n' ' ' | sed 's/ $//')"
check "PostgreSQL has room for every app at its busiest" 350 "$(runuser -u postgres -- psql -qtA -c 'SHOW max_connections' 2>&1)"
check "PostgreSQL on its socket" yes "$([ -S /run/postgresql/.s.PGSQL.5432 ] && echo yes)"
check "Valkey on its socket" PONG "$(valkey-cli -s /run/valkey/valkey-server.sock ping 2>&1)"
}
model_checks() {
check "the model service running" active "$(systemctl is-active zoomriya-model.service)"
check "the model service on its socket" "666 zoomriya-model" \
    "$(stat -c '%a %U' /run/zoomriya/model.sock 2>&1)"
check "the model service answers" '{"status":"ok"} 200' "$(model_ask GET /health)"
check "no model on a new box" '{"file":"gemma-4-E2B-it-QAT-Q4_0.gguf","loaded":null,"sees":false} 200' "$(model_ask GET /model/current)"
answer=$(model_ask POST /complete '{"messages": [{"role": "user", "content": "hi"}]}' 2>/tmp/model-ask.err)
check "the model service asks for a sign-in" '{"detail":"Sign in first"} 401' "$answer"
if [ "$answer" != '{"detail":"Sign in first"} 401' ]; then
    # Why, for the log: the error, then the service's and its socket's last lines.
    sed 's/^/INFO model: /' /tmp/model-ask.err
    journalctl -b -u zoomriya-model.service -u zoomriya-model.socket -n 30 --no-pager 2>&1 | sed 's/^/INFO model: /'
fi
check "the model service's folder is its own" "700 zoomriya-model" "$(stat -c '%a %U' /var/lib/zoomriya-model 2>&1)"
check "the model's download has its own account" "zoomriya-model-fetch" "$(getent passwd zoomriya-model-fetch | cut -d: -f1)"
check "the model's folder is the download's" "755 zoomriya-model-fetch" "$(stat -c '%a %U' /data/models/llms 2>&1)"
check "the model's download is a declared connection" "model" \
    "$(python3 -c 'import json; print(json.load(open("/etc/zoomriya/outbound.d/model.json"))["id"])' 2>&1)"
# In any order (systemd prints the list as it keeps it).
check "the model service can't reach the internet" "0.0.0.0/0 ::/0" \
    "$(systemctl show -p IPAddressDeny --value zoomriya-model.service | tr ' ' '\n' | LC_ALL=C sort | tr '\n' ' ' | sed 's/ $//')"
}

# The first setup on the box's screen (design §5), driven here as its page
# drives it: through the agent, as box-desktopd's account, in zoomriya-agent.
ask() { setpriv --reuid=box-desktop --regid=box-desktop --init-groups "$agent" ask "$1" >/dev/null 2>&1; }
# The screen's side of box-desktopd, by the box's own name: an answer's JSON.
screen_side() {  # screen_side METHOD PATH [JSON]
    python3 - "$(hostname).local" "$@" <<'PY' 2>&1
import ssl, sys, urllib.error, urllib.request
name, method, path = sys.argv[1], sys.argv[2], sys.argv[3]
data = sys.argv[4].encode() if len(sys.argv) > 4 else None
context = ssl.create_default_context(cafile="/etc/zoomriya/tls/ca.crt")
origin = f"https://{name}:7444"
request = urllib.request.Request(origin + path, data=data, method=method,
                                 headers={"Origin": origin, "Content-Type": "application/json"})
try:
    print(urllib.request.urlopen(request, timeout=15, context=context).read().decode())
except urllib.error.HTTPError as error:
    print(error.read().decode())
PY
}
setup_checks() {
check "the box's screen shows the first setup" active "$(systemctl is-active box-desktop-screen.service)"
check "no login prompt on tty1 before setup" inactive "$(systemctl is-active getty@tty1.service)"
for _ in $(seq 30); do screen_side GET /api/session | grep -q '"setup":true' && break; sleep 2; done
screen_side GET /api/session | grep -q '"setup":true' && pass "the screen's page is the first setup" \
    || fail "the screen's page is the first setup" "$(screen_side GET /api/session)"
screen_side POST /api/setup/agent '{"request": {"op": "setup-status"}}' | grep -q '"ok":true' \
    && pass "the first setup asks the agent" || fail "the first setup asks the agent" "refused"
screen_side POST /api/setup/agent '{"request": {"op": "factory-reset", "level": "system"}}' | grep -q not_allowed \
    && pass "the first setup asks nothing else" || fail "the first setup asks nothing else" "not refused"
ask '{"op": "setup-status", "by": "test"}' && pass "setup app may ask the agent" || fail "setup app may ask the agent" "refused"
ask '{"op": "first-admin", "by": "test", "username": "emma", "password": "short"}' \
    && fail "first admin with a short password refused" "made" || pass "first admin with a short password refused"
ask '{"op": "setup-finish", "by": "test"}' && fail "setup can't finish without an admin" "finished" \
    || pass "setup can't finish without an admin"
check "no language until one is chosen" C.UTF-8 "$(. /etc/default/locale 2>/dev/null; echo "${LANG:-C.UTF-8}")"
ask '{"op": "language-set", "by": "test", "locale": "fr_CA.UTF-8"}'
check "language set" "LANG=fr_CA.UTF-8" "$(grep '^LANG=' /etc/default/locale 2>&1)"
check "only the chosen language built" "fr_CA.utf8" "$(locale -a 2>&1 | grep -v -E '^(C|C.utf8|POSIX)$' | tr '\n' ' ' | sed 's/ $//')"
check "the language kept when locales is updated" "fr_CA.UTF-8 UTF-8" "$(grep -x 'fr_CA.UTF-8 UTF-8' /etc/locale.gen 2>&1)"
ask '{"op": "region-set", "by": "test", "region": "CA"}'
check "region set" CA "$(cat /etc/zoomriya/region 2>&1)"
# Always on (design §8): nothing can put the box to sleep.
check "suspend is masked" masked "$(systemctl is-enabled suspend.target 2>&1)"
check "hibernate is masked" masked "$(systemctl is-enabled hibernate.target 2>&1)"
"$agent" ask '{"op": "status"}' | grep -q '"always_on":true' \
    && pass "status says the box is always on" || fail "status says the box is always on" "$("$agent" ask '{"op": "status"}')"
check "every script has a font" yes "$(fc-list :lang=ta | grep -q . && fc-list :lang=zh | grep -q . && echo yes)"
ask '{"op": "time-zone-set", "by": "test", "zone": "America/Toronto"}'
check "time zone set" America/Toronto "$(timedatectl show --property=Timezone --value)"
ask '{"op": "first-admin", "by": "test", "username": "emma", "password": "a long passphrase"}' \
    && pass "first admin made in ZOOMRIYA ID" || fail "first admin made in ZOOMRIYA ID" "refused"
# The password is right: signed in. The second step (an email code) is the
# member's choice, so a new admin has none yet (ZOOMRIYA ID's auth.py).
check "the admin's password is right" "200" \
    "$(id_answer POST /auth/login '{"username": "emma", "password": "a long passphrase"}')"
ask '{"op": "first-admin", "by": "test", "username": "sam", "password": "another passphrase"}' \
    && fail "a second first admin refused" "made" || pass "a second first admin refused"
check "the password is in no log" 0 "$(journalctl -q -b | grep -c 'a long passphrase')"
screen_side POST /api/setup/agent '{"request": {"op": "setup-finish"}}' | grep -q '"ok":true' \
    && pass "setup finished" || fail "setup finished" "refused"
screen_side POST /api/setup/agent '{"request": {"op": "setup-status"}}' | grep -q set_up \
    && pass "the first setup closes once the box is set up" || fail "the first setup closes once the box is set up" "still open"
ask '{"op": "first-admin", "by": "test", "username": "sam", "password": "another passphrase"}' \
    && fail "no first admin after setup" "made" || pass "no first admin after setup"
box_desktop_checks
}

# Box Desktop on the box's screen once it's set up (box-desktop.md), with its
# own session and sound server.
box_desktop_checks() {
check "Box Desktop on the box's screen" active "$(systemctl is-active box-desktop-screen.service)"
check "no login prompt on tty1" inactive "$(systemctl is-active getty@tty1.service)"
check "Box Desktop's account may ask the agent, read the certificates and use the sound" "audio zoomriya-agent zoomriya-tls" \
    "$(id -nG box-desktop | tr ' ' '\n' | grep -x -e audio -e zoomriya-agent -e zoomriya-tls | sort | tr '\n' ' ' | sed 's/ $//')"
for _ in 1 2 3 4 5 6 7 8 9 10; do pgrep -u box-desktop -x wireplumber >/dev/null && break; sleep 2; done
pgrep -u box-desktop -x pipewire >/dev/null && pass "PipeWire in Box Desktop's session" \
    || fail "PipeWire in Box Desktop's session" "not running"
layout=$(tr '\0' '\n' < "/proc/$(pgrep -u box-desktop -x sway | head -1)/environ" 2>/dev/null | sed -n 's/^XKB_DEFAULT_LAYOUT=//p')
check "the box's screen has the box's keyboard layout" "$(sed -n 's/^XKBLAYOUT="\(.*\)"$/\1/p' /etc/default/keyboard)" "$layout"
check "the box names itself for its own screen" "127.0.0.1" "$(getent hosts "$(hostname).local" | awk '{print $1}')"
# The screen as an admin keeps it in Control Panel › Display: the agent saves
# it for the box, and the screen starts that way (screen-session).
setpriv --reuid=box-desktop --regid=box-desktop --init-groups "$agent" ask \
    '{"op": "display-set", "by": "test", "output": "Virtual-1", "size": "1280x800", "refresh": 60000, "scale": 1, "transform": "normal"}' >/dev/null 2>&1
check "display kept for the box" "output Virtual-1 mode 1280x800@60.000Hz scale 1 transform normal" \
    "$(grep '^output' /etc/zoomriya/display.conf 2>&1)"
# The screen's window: up once sway has started it (a restart while the screen
# is still starting makes sway give up for a few seconds, then systemd starts
# it again: so wait for the window, and give it time for that).
screen_up() { for _ in $(seq 1 60); do pgrep -u box-desktop -f box-desktop-screen >/dev/null && return 0; sleep 1; done; return 1; }
# The second boot runs Debian's cloud kernel, the stand-in for a kernel update
# (installed at the end of the first boot): it has no graphics drivers, so no screen to
# draw on. A box only ever gets the standard kernel.
standin_kernel=no
case "$(uname -r)" in *-cloud-*) standin_kernel=yes ;; esac
if [ "$standin_kernel" = no ]; then
    screen_up || true
    systemctl restart box-desktop-screen.service
    screen_up || true
    check "the screen starts as kept" "output Virtual-1 mode 1280x800@60.000Hz scale 1 transform normal" \
        "$(grep '^output' "/run/user/$(id -u box-desktop)/sway.conf" 2>&1)"
fi
setpriv --reuid=box-desktop --regid=box-desktop --init-groups "$agent" ask \
    '{"op": "display-set", "by": "test", "output": "Virtual-1", "action": "forget"}' >/dev/null 2>&1
check "display forgotten" "" "$(grep '^output' /etc/zoomriya/display.conf 2>&1)"
# The box's screen: a WebKit window, for Box Desktop's account.
check "Box Desktop's screen has WebKit" ok "$(setpriv --reuid=box-desktop --regid=box-desktop \
    --init-groups python3 -c 'import gi; gi.require_version("WebKit", "6.0")
from gi.repository import WebKit; print("ok")' 2>&1 | tail -1)"
if [ "$standin_kernel" = yes ]; then
    echo "INFO the box's screen isn't checked on the stand-in kernel ($(uname -r)): it has no graphics drivers"
elif screen_up; then
    pass "the box's screen shows Box Desktop"
else
    fail "the box's screen shows Box Desktop" "box-desktop-screen isn't running"
    # Why, for the log: the screen's last lines, logind's sessions and seat,
    # and everything the system said in the last minute (sway, logind, the
    # kernel's DRM).
    {
        journalctl -b -u box-desktop-screen.service -n 12 --no-pager
        loginctl list-sessions --no-legend
        loginctl show-seat seat0 -p ActiveSession -p CanGraphical
        # The graphics side: the DRM devices, the seat's devices, the kernel.
        ls -l /dev/dri
        loginctl seat-status seat0 --no-pager | head -40
        for card in /dev/dri/card*; do udevadm info -q property "$card" | grep -E '^(TAGS|CURRENT_TAGS|ID_SEAT|ID_PATH)='; done
        cat /proc/cmdline
        lsmod | grep -iE 'drm|bochs|virtio_gpu|simpledrm'
        journalctl -b -k --no-pager | grep -iE 'drm|bochs|simpledrm|fb0|vga' | head -20
        journalctl -b --since "-60s" --no-pager -o short-monotonic | grep -v -e pam_unix -e 'check.sh' | tail -n 60
    } 2>&1 | sed 's/^/INFO screen: /'
fi
# Storage Manager › Backups and Appearance's Add Picture ask the agent.
setpriv --reuid=box-desktop --regid=box-desktop --init-groups "$agent" ask \
    '{"op": "backups", "by": "test"}' 2>&1 | grep -q '"set_up"' && pass "the agent answers backups" \
    || fail "the agent answers backups" "no answer"
# Nightly backups stay off until an admin chooses a drive and turns them on.
check "the nightly backup is off" disabled "$(systemctl is-enabled zoomriya-backup.timer 2>&1)"
setpriv --reuid=box-desktop --regid=box-desktop --init-groups "$agent" ask \
    '{"op": "pictures", "by": "test", "action": "usb"}' 2>&1 | grep -q '"found"' && pass "the agent lists pictures on USB sticks" \
    || fail "the agent lists pictures on USB sticks" "no answer"
web_desktop_checks
}

# The web Box Desktop (box-desktop.md §6): box-desktopd on the home network's
# side (HTTPS, 7443, the box's own certificate for <name>.local) and the box's
# screen's (HTTPS on 127.0.0.1:7444), with its guards.
web_desktop_checks() {
check "Box Desktop's server" active "$(systemctl is-active box-desktop.service)"
for _ in 1 2 3 4 5 6 7 8 9 10; do ss -ltnH 'sport = :7443' | grep -q . && break; sleep 1; done
check "Box Desktop listens on 7443, and on 127.0.0.1:7444 only for the box's screen" "*:7443 127.0.0.1:7444" \
    "$(ss -ltnH '( sport = :7443 or sport = :7444 )' | awk '{print $4}' | sed 's/^\[::\]/*/; s/^0\.0\.0\.0/*/' | LC_ALL=C sort | tr '\n' ' ' | sed 's/ $//')"
nft list chain inet zoomriya input | grep -q 'tcp dport 7443 accept' \
    && pass "the firewall lets the home network reach Box Desktop" \
    || fail "the firewall lets the home network reach Box Desktop" "no 7443 rule"
check "Box Desktop over HTTPS: its name, another name, another site's page" "200 421 403" \
    "$(python3 - "$(hostname).local" <<'PY'
import http.client, socket, ssl, sys
name = sys.argv[1]
context = ssl.create_default_context(cafile="/etc/zoomriya/tls/ca.crt")

def ask(method, host, headers=None, body=None):
    """One request over TLS for name (the box's own certificate must check
    out), with this Host header."""
    try:
        conn = http.client.HTTPSConnection("127.0.0.1", 7443, timeout=10, context=context)
        conn.sock = context.wrap_socket(socket.create_connection(("127.0.0.1", 7443), 10), server_hostname=name)
        conn.request(method, "/api/session" if method == "GET" else "/api/sign-in", body=body,
                     headers={"Host": f"{host}:7443", **(headers or {})})
        return str(conn.getresponse().status)
    except Exception as error:  # noqa: BLE001
        return type(error).__name__

print(ask("GET", name), ask("GET", "evil.example"),
      ask("POST", name, {"Origin": "https://evil.example", "Content-Type": "application/json"}, b"{}"))
PY
)"
check "the box's screen's side of Box Desktop, by the box's own name" '"side":"screen"' \
    "$(python3 - "$(hostname).local" <<'PY' 2>&1 | grep -o '"side":"screen"'
import ssl, sys, urllib.request
context = ssl.create_default_context(cafile="/etc/zoomriya/tls/ca.crt")
print(urllib.request.urlopen(f"https://{sys.argv[1]}:7444/api/session", timeout=10, context=context).read().decode())
PY
)"
}

first_boot() {
# Advanced access's account: its home made at first boot (the image leaves it
# out: mkosi's /home isn't the image's own).
check "admin's home" "admin admin 700" "$(stat -c '%U %G %a' /home/admin 2>&1)"
# os-release (design §9)
osr() { (. /usr/lib/os-release && eval echo "\$$1"); }
# The one place the OS's name and version are set: zoomriya-base's template.
template() { (. /usr/share/zoomriya-base/os-release.in 2>/dev/null; eval echo "\$$1"); }
check "os-release NAME" "ZOOMRIYA OS" "$(osr NAME)"
check "os-release ID" zoomriya "$(osr ID)"
check "os-release ID_LIKE" debian "$(osr ID_LIKE)"
check "os-release VERSION_ID" "$(template VERSION_ID)" "$(osr VERSION_ID)"
check "os-release PRETTY_NAME" "$(template PRETTY_NAME)" "$(osr PRETTY_NAME)"
debian_codename=$( (. /usr/lib/os-release.debian && echo "$VERSION_CODENAME") )
check "os-release VERSION_CODENAME is Debian's" "$debian_codename" "$(osr VERSION_CODENAME)"
[ -n "$(osr IMAGE_VERSION)" ] && pass "os-release IMAGE_VERSION" || fail "os-release IMAGE_VERSION" "missing"
check "/etc/os-release is ours" zoomriya "$( (. /etc/os-release && echo "$ID") )"

# The box's name and login banner (design §5, §9)
case "$(hostname)" in
    zoomriya-[0-9a-f][0-9a-f][0-9a-f][0-9a-f]) pass "name is zoomriya-<4 characters>" ;;
    *) fail "name is zoomriya-<4 characters>" "$(hostname)" ;;
esac
grep -q 'ZOOMRIYA Box' /etc/issue && ! grep -q Debian /etc/issue \
    && pass "login banner is ours" || fail "login banner is ours" "$(head -1 /etc/issue)"
after_login=$(cat /etc/motd; run-parts /etc/update-motd.d 2>/dev/null)
echo "$after_login" | grep -qF "$(template PRETTY_NAME)" && ! echo "$after_login" | grep -q Debian \
    && pass "message after login is ours" || fail "message after login is ours" "$(echo "$after_login" | grep -m1 Debian)"

# The disk (design §3)
check "/ is Btrfs subvolume @" "btrfs /@" "$(findmnt -no FSTYPE,FSROOT / | tr -s ' ')"
for m in /var/lib/machines:/@machines /var/lib/postgresql:/@postgres /var/lib/valkey:/@valkey \
         /data:/@data /var/log:/@log /.snapshots:/@snapshots; do
    check "$m is subvolume ${m#*:}" "${m#*:}" "$(findmnt -no FSROOT "${m%%:*}")"
done
check "EFI partition" vfat "$(lsblk -no FSTYPE /dev/disk/by-partlabel/EFI)"
[ -e /dev/disk/by-partlabel/recovery ] && pass "recovery partition" || fail "recovery partition" "missing"

# First boot (design §5): the box announces itself, and has a setup code.
check "mDNS (Avahi) running" active "$(systemctl is-active avahi-daemon.service)"
grep -qE '^[2-9A-HJKMNP-Z]{4}-[2-9A-HJKMNP-Z]{4}$' /efi/zoomriya/setup-code 2>/dev/null \
    && pass "a setup code" || fail "a setup code" "$(cat /efi/zoomriya/setup-code 2>&1)"
[ -e "$state/setup-code" ] || cp /efi/zoomriya/setup-code "$state/setup-code"

# Network and time
check "systemd-networkd running" active "$(systemctl is-active systemd-networkd.service)"
[ -n "$(ip -4 route show default)" ] && pass "default route by DHCP" || fail "default route by DHCP" "none"

# Security fixes by themselves, and nothing else (design §6.1)
origins=$(apt-config dump Unattended-Upgrade::Origins-Pattern | grep -c '"origin=')
check "one update origin" 1 "$origins"
apt-config dump Unattended-Upgrade::Origins-Pattern | grep -q 'codename=.*-security,label=Debian-Security' \
    && pass "the origin is Debian's security archive" || fail "the origin is Debian's security archive" "$(apt-config dump Unattended-Upgrade::Origins-Pattern)"
check "automatic restart off" false "$(apt-config dump Unattended-Upgrade::Automatic-Reboot | sed -n 's/.*"\(.*\)";/\1/p')"
check "daily security updates on" enabled "$(systemctl is-enabled apt-daily-upgrade.timer)"

# Restore points (design §4, §6.1)
snapper -c root list --columns description | grep -qx ' *factory *' \
    && pass "factory restore point" || fail "factory restore point" "$(snapper -c root list 2>&1 | tail -3)"
if apt-get -q update >/dev/null 2>&1 && apt-get -q install -y tree >/dev/null 2>&1; then
    check "restore points before and after apt" 2 "$(snapper -c root list --columns description | grep -cx ' *apt *')"
else
    fail "restore points before and after apt" "apt-get couldn't install from Debian (no network?)"
fi

# The agent (design §7): its socket, who may connect, and status.
check "agent's socket is root:zoomriya-agent 660" "660 root zoomriya-agent" "$(stat -c '%a %U %G' /run/zoomriya/agent.sock 2>&1)"
setpriv --reuid=nobody --regid=nogroup --clear-groups "$agent" ask '{"op": "status"}' >/dev/null 2>&1 \
    && fail "others can't ask the agent" "nobody got an answer" || pass "others can't ask the agent"
status=$("$agent" ask '{"op": "status", "by": "test"}')
echo "$status" | grep -qF "\"os\":\"$(template PRETTY_NAME)\"" && pass "agent status" || fail "agent status" "$status"
echo "$status" | grep -q '"kind":"factory"' && pass "agent lists the factory restore point" || fail "agent lists the factory restore point" "$status"
"$agent" ask '{"op": "status", "command": "reboot"}' >/dev/null && fail "agent refuses extra arguments" "it answered ok" || pass "agent refuses extra arguments"

apt-get -q install -y curl >/dev/null 2>&1
id_checks
model_checks
socket_checks
setup_checks

# Drives' health (design §7): the two NVMe stand-ins report SMART; the
# system's virtio disk doesn't.
drives=$("$agent" ask '{"op": "disk-health", "by": "test"}')
for serial in ZLIB0001 ZLIB0002; do
    echo "$drives" | grep -q "\"serial\":\"$serial\"[^}]*\"health\":\"healthy\"" \
        && pass "drive $serial healthy" || fail "drive $serial healthy" "$drives"
done
echo "$drives" | grep -q '"name":"vda"[^}]*"system":true[^}]*"health":"unknown"' \
    && pass "the system drive is marked, not reporting" || fail "the system drive is marked, not reporting" "$drives"
check "smartd stays off" inactive "$(systemctl is-active smartd.service)"

# The network (design §5, §7): QEMU's Ethernet carries the traffic.
net=$("$agent" ask '{"op": "network", "by": "test"}')
echo "$net" | grep -q '"online":true' && echo "$net" | grep -q '"via":"ethernet"' \
    && pass "online by Ethernet" || fail "online by Ethernet" "$net"
echo "$net" | grep -q '"ipv4":\["10\.0\.2\.15/24"\]' && echo "$net" | grep -q '"gateway":"10\.0\.2\.2"' \
    && pass "the address and the router" || fail "the address and the router" "$net"
check "both Ethernet ports listed" 2 "$(echo "$net" | grep -o '"kind":"ethernet"' | wc -l)"
echo "$net" | grep -q "\"name\":\"$(hostname)\.local\"" && pass "the box's name on the network" || fail "the box's name on the network" "$net"

# CPU and memory (design §7), for the widget.
res=$("$agent" ask '{"op": "resources", "by": "test"}')
echo "$res" | grep -qE '"cpu_percent":[0-9.]+' && echo "$res" | grep -qE '"memory_total_bytes":[1-9][0-9]{8,}' \
    && pass "CPU and memory" || fail "CPU and memory" "$res"
check "reads are audited at debug level" 7 \
    "$(journalctl -q -o export SYSLOG_IDENTIFIER=zoomriya-agent ZOOMRIYA_OP=resources | sed -n 's/^PRIORITY=//p' | tail -1)"

# Resource Monitor's readings: the ports' and drives' activity, and each
# service's use.
echo "$res" | grep -q '"network":{"in_bps":' && echo "$res" | grep -q '"disks":{"drives":\[[^]]*"name":"vda"' \
    && pass "network and drive activity" || fail "network and drive activity" "$res"
echo "$res" | grep -q '"unit":"zoomriya-agent.service"' && pass "each service's use" || fail "each service's use" "$res"

# A fixed address for the second port, kept; then a change nobody keeps,
# which undoes itself (design §5.1). QEMU's second network: 10.0.2.0/24.
second=$(grep -l 52:54:00:12:34:57 /sys/class/net/*/address | cut -d/ -f5)
fixed='{"mode": "fixed", "address": "10.0.2.50/24", "gateway": "10.0.2.2", "dns": ["10.0.2.3"]}'
check "a fixed address, from Box Desktop" ok "$(act "{\"op\": \"network-set\", \"by\": \"test-admin\", \"link\": \"$second\", ${fixed#\{}")"
for _ in $(seq 20); do
    ip -4 -o address show dev "$second" | grep -q ' 10\.0\.2\.50/24 ' && break
    sleep 1
done
ip -4 -o address show dev "$second" | grep -q ' 10\.0\.2\.50/24 ' \
    && pass "the port takes the fixed address" || fail "the port takes the fixed address" "$(ip -4 -o address show dev "$second")"
check "the change undoes itself unless kept" active "$(systemctl is-active "zoomriya-network-undo-$second.timer")"
"$agent" ask '{"op": "network", "by": "test"}' | grep -q "\"name\":\"$second\"[^}]*\"mode\":\"fixed\"" \
    && pass "the network shows the fixed address" || fail "the network shows the fixed address" "$("$agent" ask '{"op": "network"}')"
check "keep the new settings" ok "$(act '{"op": "network-keep", "by": "test-admin"}')"
check "kept: no undo waiting" inactive "$(systemctl is-active "zoomriya-network-undo-$second.timer")"
check "an address on another network is refused" refused \
    "$(act "{\"op\": \"network-set\", \"by\": \"test-admin\", \"link\": \"$second\", \"mode\": \"fixed\", \"address\": \"10.0.2.50/24\", \"gateway\": \"192.168.9.1\", \"dns\": [\"10.0.2.3\"]}")"
check "back to DHCP, not kept" ok "$(act "{\"op\": \"network-set\", \"by\": \"test-admin\", \"link\": \"$second\", \"mode\": \"dhcp\"}")"
[ ! -e "/etc/systemd/network/50-zoomriya-$second.network" ] && pass "DHCP has no file of its own" || fail "DHCP has no file of its own" "still there"
systemctl start "zoomriya-network-undo-$second.service"  # the two minutes, now
grep -q '^Address=10\.0\.2\.50/24$' "/etc/systemd/network/50-zoomriya-$second.network" 2>/dev/null \
    && pass "not kept: the fixed address is back" || fail "not kept: the fixed address is back" "$(cat "/etc/systemd/network/50-zoomriya-$second.network" 2>&1)"
check "back to DHCP, kept" ok "$(act "{\"op\": \"network-set\", \"by\": \"test-admin\", \"link\": \"$second\", \"mode\": \"dhcp\"}")"
check "kept again" ok "$(act '{"op": "network-keep", "by": "test-admin"}')"

# Log Center (design §7: logs): the admins' actions, the box's events and the
# system log, newest first.
audit=$("$agent" ask '{"op": "logs", "by": "test-admin", "kind": "audit"}')
echo "$audit" | grep -q '"op":"network-undo"' && echo "$audit" | grep -q '"detail":"'"$second"' fixed 10.0.2.50/24 router 10.0.2.2' \
    && pass "admin actions, with what changed" || fail "admin actions, with what changed" "$audit"
echo "$audit" | grep -q '"op":"resources"' && fail "reads kept out of admin actions" "$audit" || pass "reads kept out of admin actions"
events=$("$agent" ask '{"op": "logs", "by": "test-admin", "kind": "events"}')
echo "$events" | grep -q '"message":"Startup finished' \
    && pass "box events: the box started" || fail "box events: the box started" "$(echo "$events" | head -c 600)"
found=$("$agent" ask '{"op": "logs", "by": "test-admin", "kind": "system", "search": "startup FINISHED", "priority": "everything"}')
echo "$found" | grep -q '"message":"Startup finished' \
    && pass "searching the system log" || fail "searching the system log" "$(echo "$found" | head -c 600)"
"$agent" ask '{"op": "logs", "by": "test-admin", "kind": "system", "search": "zzq-nothing-like-this"}' | grep -q '"entries":\[\]' \
    && pass "a search that finds nothing" || fail "a search that finds nothing" "$("$agent" ask '{"op": "logs", "kind": "system", "search": "zzq-nothing-like-this"}')"
check "an unknown log is refused" refused "$(act '{"op": "logs", "by": "test-admin", "kind": "secrets"}')"

# The library (design §3, §7): the two NVMe stand-ins as one Btrfs filesystem,
# each a copy of the other, mounted where Photos' drive helper mounts it.
library=/data/zoomriya/volumes/test-library
set -- $(lsblk -dn -o PATH,SERIAL | awk '$2 ~ /^ZLIB/ { print $1 }')
mkfs.btrfs -q -f -L library -d raid1 -m raid1 "$1" "$2" >/dev/null 2>&1
mkdir -p "$library" && mount "$1" "$library"
dd if=/dev/urandom of="$library/photo.bin" bs=1M count=256 status=none && sync
storage=$("$agent" ask '{"op": "storage", "by": "test"}')
echo "$storage" | grep -q '"mirror":true' && pass "the library is a mirror" || fail "the library is a mirror" "$storage"
check "the library's two drives" 2 "$(echo "$storage" | grep -o '"path":"/dev/nvme[0-9]n1"' | sort -u | wc -l)"
echo "$storage" | grep -q '"never_run":true' && pass "the library's copies not checked yet" || fail "the library's copies not checked yet" "$storage"
check "check the copies, from Box Desktop" ok "$(act '{"op": "storage-check", "by": "test-admin", "action": "start"}')"
for _ in $(seq 60); do
    "$agent" ask '{"op": "storage"}' | grep -q '"finished":true' && break
    sleep 2
done
"$agent" ask '{"op": "storage"}' | grep -q '"finished":true,"never_run":false' \
    && pass "both copies match" || fail "both copies match" "$("$agent" ask '{"op": "storage"}')"
journalctl -q -b -u zoomriya-storage-check.service | grep -q . \
    && pass "the check ran in its own unit" || fail "the check ran in its own unit" "nothing in its journal"
umount "$library"

# Secure connections at home (design §8.1): the box's own certificate, made
# at the first start for its name, readable by the gateway's group only, and
# trusted through the box's authority.
check "the certificate's timer" enabled "$(systemctl is-enabled zoomriya-certificate.timer)"
check "the certificate was made" "0" "$(systemctl show -p ExecMainStatus --value zoomriya-certificate.service)"
check "the certificates' folder" "root zoomriya-tls 750" "$(stat -c '%U %G %a' /etc/zoomriya/tls/certs)"
check "the authority's key" "root root 600" "$(stat -c '%U %G %a' /etc/zoomriya/tls/ca.key)"
openssl verify -CAfile /etc/zoomriya/tls/ca.crt /etc/zoomriya/tls/certs/box.pem >/dev/null 2>&1 \
    && openssl x509 -in /etc/zoomriya/tls/certs/box.pem -noout -checkhost "$(hostname).local" | grep -q "does match" \
    && pass "the box's certificate is good for its name" \
    || fail "the box's certificate is good for its name" "$(openssl x509 -in /etc/zoomriya/tls/certs/box.pem -noout -text 2>&1 | head -20)"

# Notifications (box-desktop.md §3): the watcher's timer, and what it wrote:
# the library's check, finished, and the network settings nobody kept.
check "the watcher's timer" enabled "$(systemctl is-enabled zoomriya-watch.timer)"
check "the monthly disk check's timer" active "$(systemctl is-active zoomriya-disk-check.timer)"
for _ in $(seq 15); do
    "$agent" ask '{"op": "notifications", "by": "test-admin"}' | grep -q '"kind":"check"' && break
    sleep 1
done
notes=$("$agent" ask '{"op": "notifications", "by": "test-admin"}')
echo "$notes" | grep -q '"kind":"check","level":"info","message":"The library'"'"'s check finished: both copies match."' \
    && pass "told when the library's check finished" || fail "told when the library's check finished" "$notes"
echo "$notes" | grep -q '"kind":"network"' && pass "told when network settings weren't kept" || fail "told when network settings weren't kept" "$notes"
"$agent" watch >/dev/null 2>&1; check "the watcher keeps what it saw" 600 "$(stat -c '%a' /var/lib/zoomriya-agent/watch.json 2>&1)"

# Security & Privacy (design §8), read only.
sec=$("$agent" ask '{"op": "security", "by": "test"}')
echo "$sec" | grep -q '"firewall":{"on":true,"open":\[' && echo "$sec" | grep -q '"port":443,"protocol":"tcp"' && echo "$sec" | grep -q '"port":5353,"protocol":"udp"' \
    && pass "what the firewall lets in" || fail "what the firewall lets in" "$sec"
echo "$sec" | grep -qE '"apparmor":\{"enforced":[1-9][0-9]*,"on":true[,}]' && pass "AppArmor on, with profiles enforced" || fail "AppArmor on, with profiles enforced" "$sec"
echo "$sec" | grep -qE '"secure_boot":"(on|off)"' && pass "Secure Boot's state" || fail "Secure Boot's state" "$sec"
echo "$sec" | grep -q '"host":"deb.debian.org"' && pass "where the box connects to" || fail "where the box connects to" "$sec"
grep -rhs 'http://' /etc/apt/sources.list.d/*.sources /etc/apt/sources.list | grep -q debian.org \
    && fail "OS updates over HTTPS" "$(grep -rhs 'http://' /etc/apt/sources.list.d/ /etc/apt/sources.list)" || pass "OS updates over HTTPS"
echo "$sec" | grep -q '"automatic":true' && pass "security updates automatic" || fail "security updates automatic" "$sec"
dpkg -s popularity-contest >/dev/null 2>&1 && fail "nothing reports usage" "popularity-contest is installed" || pass "nothing reports usage"

# The keyboard layout of the box's own screen, Debian's way.
check "keyboard layout to French, from Box Desktop" ok "$(act '{"op": "keyboard-set", "by": "test-admin", "layout": "fr"}')"
grep -q '^XKBLAYOUT="fr"$' /etc/default/keyboard && pass "kept in /etc/default/keyboard" || fail "kept in /etc/default/keyboard" "$(cat /etc/default/keyboard)"
check "a layout the box doesn't offer" refused "$(act '{"op": "keyboard-set", "by": "test-admin", "layout": "klingon"}')"
check "keyboard back to English (US)" ok "$(act '{"op": "keyboard-set", "by": "test-admin", "layout": "us"}')"

# Found on the home network as the phone app finds it.
apt-get -q install -y avahi-utils >/dev/null 2>&1
avahi-browse -rpt _zoomriya._tcp 2>/dev/null | grep -q "^=;.*;_zoomriya\._tcp;local;$(hostname)\.local;.*;443;" \
    && pass "announced as _zoomriya._tcp at $(hostname).local" || fail "announced as _zoomriya._tcp" "$(avahi-browse -rpt _zoomriya._tcp 2>&1 | head -3)"

# A restore point before the kernel update, to restore in the second boot,
# and a change to the OS after it, which the restore must undo.
snapper -c root create -p --description "test restore point" > "$state/restore-point"
uname -r > "$state/old-kernel"
# What the apps need stays through a restore (design §4): a key and an app's
# account, made after the point.
install -d -m 0755 /etc/zoomriya
echo "a key" > /etc/zoomriya/vmtest.key
useradd --system --shell /usr/sbin/nologin zoomriya-vmtest
id -u zoomriya-vmtest > "$state/app-account"
touch /etc/zoomriya-test-after-restore-point

# A kernel update, through apt as unattended-upgrades does it: dpkg, the
# initrd, then systemd-boot's hook runs kernel-install, which gives the new
# entry three tries (design §4). Debian's small cloud kernel stands in for a
# newer kernel; the next boot starts from it once.
check "kernel command line for new kernels" "root=PARTLABEL=system rootflags=subvol=@ rw panic=10" "$(cat /etc/kernel/cmdline)"
apt-get -q install -y linux-image-cloud-amd64 >/dev/null 2>&1 || fail "kernel installs through apt" "apt-get failed"
entry=$(ls "$esp"/loader/entries/*-cloud-amd64+3.conf 2>/dev/null | head -1)
if [ -n "$entry" ]; then
    pass "new kernel's entry has three tries"
    grep -q '^initrd ' "$entry" && pass "new kernel's entry has an initrd" || fail "new kernel's entry has an initrd" "$(cat "$entry")"
    id=$(basename "$entry"); id="${id%+3.conf}.conf"
    echo "$id" > "$state/entry"
    sed -n 's/^version *//p' "$entry" > "$state/kernel"
    bootctl set-oneshot "$id"
else
    fail "new kernel's entry has three tries" "$(ls "$esp"/loader/entries/)"
fi

# The maintenance hour (design §6.1), moved in Box Desktop.
check "maintenance hour is 03:30 to start with" 03:30 "$("$agent" ask '{"op": "maintenance-hour"}' | sed -n 's/.*"maintenance_hour":"\([0-9:]*\)".*/\1/p')"
check "moving the maintenance hour" ok "$(act '{"op": "maintenance-hour", "by": "test-admin", "hour": "02:00"}')"
systemctl show -p TimersCalendar zoomriya-maintenance.timer | grep -q '02:00:00' \
    && pass "the maintenance timer moved" || fail "the maintenance timer moved" "$(systemctl show -p TimersCalendar zoomriya-maintenance.timer)"
check "an hour that isn't one is refused" refused "$(act '{"op": "maintenance-hour", "by": "test-admin", "hour": "25:00"}')"

# Advanced access (design §7.1): refused with no key; with the test's key, SSH
# as admin from the box itself works, with sudo; shut again when turned off.
check "advanced access needs a key" refused "$(act '{"op": "advanced-access", "by": "test-admin", "action": "on"}')"
rm -f "$testdir/admin" "$testdir/admin.pub"
ssh-keygen -q -t ed25519 -N '' -C test-admin -f "$testdir/admin"
check "a private key is refused" refused "$(act "{\"op\": \"advanced-access\", \"by\": \"test-admin\", \"action\": \"key-add\", \"key\": \"-----BEGIN OPENSSH PRIVATE KEY-----\"}")"
check "add a key" ok "$(act "{\"op\": \"advanced-access\", \"by\": \"test-admin\", \"action\": \"key-add\", \"name\": \"test\", \"key\": \"$(cat "$testdir/admin.pub")\"}")"
check "advanced access on" ok "$(act '{"op": "advanced-access", "by": "test-admin", "action": "on"}')"
check "sshd running" active "$(systemctl is-active ssh.service)"
nft list chain inet zoomriya remote_access | grep -q 'tcp dport 22 accept' \
    && pass "the firewall lets SSH in" || fail "the firewall lets SSH in" "$(nft list chain inet zoomriya remote_access)"
[ -s /etc/ssh/ssh_host_ed25519_key ] && pass "the box made its own host key" || fail "the box made its own host key" "none"
ssh_as() {  # ssh_as USER COMMAND...
    user=$1; shift
    ssh -i "$testdir/admin" -o BatchMode=yes -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR \
        -o ConnectTimeout=5 "$user@127.0.0.1" "$@"
}
check "admin signs in, with sudo" root "$(ssh_as admin sudo -n id -un 2>&1)"
ssh_as root true >/dev/null 2>&1 && fail "no root over SSH" "root signed in" || pass "no root over SSH"
"$agent" ask '{"op": "advanced-access", "by": "test"}' | grep -q '"last_used":"' \
    && pass "the key's last sign-in" || fail "the key's last sign-in" "$("$agent" ask '{"op": "advanced-access"}')"
systemctl restart nftables.service
sleep 1
nft list chain inet zoomriya remote_access | grep -q 'tcp dport 22 accept' \
    && pass "a firewall reload keeps SSH open" || fail "a firewall reload keeps SSH open" "$(nft list chain inet zoomriya remote_access)"
check "advanced access off" ok "$(act '{"op": "advanced-access", "by": "test-admin", "action": "off"}')"
check "sshd stopped" inactive "$(systemctl is-active ssh.service)"
ssh_as admin true >/dev/null 2>&1 && fail "off: admin can't sign in" "signed in" || pass "off: admin can't sign in"
check "remove the key" ok "$(act "{\"op\": \"advanced-access\", \"by\": \"test-admin\", \"action\": \"key-remove\", \"fingerprint\": \"$(ssh-keygen -lf "$testdir/admin.pub" | cut -d' ' -f2)\"}")"

# The console on the box's screen (design §7.1): no sign-in prompt on any
# text console at first; on, admin's console password works on tty2; off,
# admin has no password again and tty2 is quiet.
check "no sign-in prompt on tty2 at first" inactive "$(systemctl is-active getty@tty2.service)"
check "no reserved sign-in prompt on tty6" inactive "$(systemctl is-active autovt@tty6.service)"
check "admin has no password at first" '!*' "$(getent shadow admin | cut -d: -f2)"
check "a short console password is refused" refused "$(act '{"op": "advanced-access", "by": "test-admin", "action": "console-on", "password": "short"}')"
check "console on" ok "$(act '{"op": "advanced-access", "by": "test-admin", "action": "console-on", "password": "a long console password"}')"
check "tty2's sign-in prompt" active "$(systemctl is-active getty@tty2.service)"
hash=$(getent shadow admin | cut -d: -f2)
check "admin's console password works" 1 "$(perl -e 'print crypt($ARGV[0], $ARGV[1]) eq $ARGV[1] ? 1 : 0' 'a long console password' "$hash")"
check "SSH is still off" inactive "$(systemctl is-active ssh.service)"
systemctl restart zoomriya-ssh-apply.service
check "a start keeps the console's password" "$hash" "$(getent shadow admin | cut -d: -f2)"
check "console off" ok "$(act '{"op": "advanced-access", "by": "test-admin", "action": "console-off"}')"
check "tty2's sign-in prompt stopped" inactive "$(systemctl is-active getty@tty2.service)"
check "off: admin has no password" '!*' "$(getent shadow admin | cut -d: -f2)"

# App Center (design §6.9): it answers; with no app key on the box nothing
# installs, and a package name that isn't one is refused. Installing from a
# real USB stick needs one attached to the VM (scripts/test-vm.sh), later.
"$agent" ask '{"op": "apps", "by": "test"}' | grep -q '"apps":\[\]' \
    && pass "App Center: no apps at first" || fail "App Center: no apps at first" "$("$agent" ask '{"op": "apps"}')"
check "App Center: not a package name" refused "$(act '{"op": "apps", "by": "test-admin", "action": "install", "device": "/dev/sdz1", "name": "../../etc/shadow"}')"

# The diagnostics bundle (design §7.2): made, reviewed, a part read, deleted.
check "a diagnostics bundle" ok "$(act '{"op": "diagnostics", "by": "test-admin", "action": "make", "note": "VM test"}')"
bundle=$(ls -t /var/lib/zoomriya-agent/diagnostics/ | head -1)
"$agent" ask "{\"op\": \"diagnostics\", \"by\": \"test\", \"action\": \"show\", \"name\": \"$bundle\"}" | grep -q '"format":1' \
    && pass "the bundle's manifest" || fail "the bundle's manifest" "$bundle"
"$agent" ask "{\"op\": \"diagnostics\", \"by\": \"test\", \"action\": \"read\", \"name\": \"$bundle\", \"part\": \"journal.txt\"}" | grep -q 'systemd\[1\]: ' \
    && pass "the bundle has the system log" || fail "the bundle has the system log" "$bundle"
check "the bundle is root's only" 600 "$(stat -c %a "/var/lib/zoomriya-agent/diagnostics/$bundle")"
check "saving to a stick that isn't there is refused" refused "$(act "{\"op\": \"diagnostics\", \"by\": \"test-admin\", \"action\": \"export\", \"name\": \"$bundle\", \"device\": \"/dev/vda\"}")"
check "delete the bundle" ok "$(act "{\"op\": \"diagnostics\", \"by\": \"test-admin\", \"action\": \"delete\", \"name\": \"$bundle\"}")"

# The hardening list (design §8), now that everything has run once.
. "$CREDENTIALS_DIRECTORY/zoomriya-hardening.sh"

# Lynis's view of general hardening drift beyond our list (design §8):
# reported, not a pass or fail.
if apt-get -q install -y lynis >/dev/null 2>&1; then
    lynis audit system --quick --no-colors --quiet >/dev/null 2>&1
    echo "INFO Lynis hardening index: $(sed -n 's/^hardening_index=//p' /var/log/lynis-report.dat)"
fi
}

second_boot() {
box_desktop_checks
journalctl -q -b -1 -o cat SYSLOG_IDENTIFIER=zoomriya-agent ZOOMRIYA_OP=restart ZOOMRIYA_BY=test-admin | grep -q ': done' \
    && pass "restarted by Restart now, in the audit log" || fail "restarted by Restart now, in the audit log" "no entry"
id=$(cat "$state/entry" 2>/dev/null)
current=$(bootctl status 2>/dev/null | sed -n 's/^ *Current Entry: //p')
check "started from the new kernel's entry" "$id" "$current"
check "running the new kernel" "$(cat "$state/kernel" 2>/dev/null)" "$(uname -r)"
check "the box came up before the kernel was marked good" active "$(systemctl is-active zoomriya-boot-check.service)"
systemctl start systemd-bless-boot.service >/dev/null 2>&1
[ -e "$esp/loader/entries/$id" ] && pass "new kernel's entry marked good" || fail "new kernel's entry marked good" "$(ls "$esp"/loader/entries/)"

# Restore, as an admin does it in Box Desktop, to the point before the kernel
# update; /data must not change. Box Desktop asks the agent.
touch "$testdir/kept"
point=$(cat "$state/restore-point")
check "restore through Box Desktop" ok \
    "$(act "{\"op\": \"restore-point-restore\", \"by\": \"test-admin\", \"number\": $point}")"
"$agent" ask '{"op": "status"}' | grep -q "\"restart_reasons\":\[\"restore point $point\"\]" \
    && pass "status says the restore needs a restart" || fail "status says the restore needs a restart" "$("$agent" ask '{"op": "status"}')"
ausearch -k zoomriya-agent -f restore-snapshot >/dev/null 2>&1 \
    && pass "auditd recorded the restore" || fail "auditd recorded the restore" "no record"
journalctl -q -o cat SYSLOG_IDENTIFIER=zoomriya-agent ZOOMRIYA_OP=restore-point-restore ZOOMRIYA_BY=test-admin | grep -q "test-admin asked for restore-point-restore $point: done" \
    && pass "the restore is in the audit log" || fail "the restore is in the audit log" "$(journalctl -q -o cat SYSLOG_IDENTIFIER=zoomriya-agent | tail -3)"
}

third_boot() {
journalctl -q -b -1 -o cat SYSLOG_IDENTIFIER=zoomriya-agent ZOOMRIYA_OP=maintenance | grep -q 'restarting for restore point' \
    && pass "the maintenance hour restarted for the restore" || fail "the maintenance hour restarted for the restore" "$(journalctl -q -b -1 -o cat SYSLOG_IDENTIFIER=zoomriya-agent | tail -3)"
[ ! -e /etc/zoomriya-test-after-restore-point ] && pass "OS restored" || fail "OS restored" "the change after the restore point is still there"
check "an app's key stays through a restore" "a key" "$(cat /etc/zoomriya/vmtest.key 2>&1)"
check "an app's account stays through a restore" "$(cat "$state/app-account")" "$(id -u zoomriya-vmtest 2>&1)"
[ -e "$testdir/kept" ] && pass "/data untouched by restore" || fail "/data untouched by restore" "$testdir/kept is gone"
check "/ is Btrfs subvolume @ after restore" "btrfs /@" "$(findmnt -no FSTYPE,FSROOT / | tr -s ' ')"
btrfs subvolume list / | grep -q '@\.replaced-' && fail "replaced OS removed" "$(btrfs subvolume list / | grep '@\.replaced-')" || pass "replaced OS removed"
snapper -c root list --columns description | grep -q 'Before restoring' \
    && pass "restore can be undone" || fail "restore can be undone" "no 'Before restoring' restore point"
/usr/lib/zoomriya-agent/zoomriya-agent ask '{"op": "status"}' | grep -q '"restart_needed":false' \
    && pass "no restart needed after it" || fail "no restart needed after it" "$(/usr/lib/zoomriya-agent/zoomriya-agent ask '{"op": "status"}')"
check "running the kernel the restored OS has" "$(cat "$state/old-kernel")" "$(uname -r)"
ls "$esp"/loader/entries/ | grep -q cloud-amd64 \
    && fail "the removed kernel's entry is gone" "$(ls "$esp"/loader/entries/)" || pass "the removed kernel's entry is gone"

# A newer kernel that can't start (design §4): the same kernel with Debian's
# initrd, looking for a root partition that isn't there, with two tries.
# panic=5 restarts it each time; then systemd-boot should start the good one.
kver=$(uname -r)
uname -r > "$state/good-kernel"
good=$(ls "$esp"/loader/entries/ | head -1)
mkdir -p "$esp/zoomriya-broken"
cp "/boot/vmlinuz-$kver" "$esp/zoomriya-broken/linux"
# mkinitramfs, not update-initramfs: it runs no hooks, so no real entry is added.
if mkinitramfs -o "$esp/zoomriya-broken/initrd" "$kver" >/dev/null 2>&1; then
    {
        echo "title ZOOMRIYA OS (a kernel that can't start)"
        grep '^sort-key ' "$esp/loader/entries/$good"
        echo "version 99"
        echo "linux /zoomriya-broken/linux"
        echo "initrd /zoomriya-broken/initrd"
        echo "options root=PARTLABEL=not-here rw panic=5 rootdelay=5"
    } > "$esp/loader/entries/zoomriya-99-broken+2.conf"
    sync
    pass "a kernel that can't start, with two tries"
else
    fail "a kernel that can't start, with two tries" "mkinitramfs failed"
fi
}

fourth_boot() {
check "back on the good kernel by itself" "$(cat "$state/good-kernel")" "$(uname -r)"
check "the broken kernel used up its tries" zoomriya-99-broken+0-2.conf \
    "$(ls "$esp"/loader/entries/ | grep broken)"
current=$(bootctl status 2>/dev/null | sed -n 's/^ *Current Entry: //p')
case "$current" in
    *broken*) fail "started from the good entry" "$current" ;;
    *) pass "started from the good entry" ;;
esac

# Erase everything (design §4), as an admin does it in Box Desktop: the
# password again, and the setup code from the sticker.
code=$(cat /efi/zoomriya/setup-code)
check "erase with the wrong setup code is refused" refused \
    "$(act '{"op": "factory-reset", "by": "test-admin", "level": "everything", "setup_code": "AAAA-AAAA"}')"
check "erase everything in Box Desktop" ok \
    "$(act "{\"op\": \"factory-reset\", \"by\": \"test-admin\", \"level\": \"everything\", \"setup_code\": \"$code\"}")"
"$agent" ask '{"op": "status"}' | grep -q '"restart_reasons":\["erase everything"\]' \
    && pass "status says the erase waits for a restart" || fail "status says the erase waits for a restart" "$("$agent" ask '{"op": "status"}')"
}

fifth_boot() {
# What comes back by itself: ZOOMRIYA ID, Box Desktop's empty admin folder,
# the agent's empty folders for App Center and advanced access's keys, and
# ZOOMRIYA Connect's (a new box key, made at its start); their tmpfiles.d, at
# every start. The erase made @data new, so nothing of what was there is kept.
check "/data erased" "" "$(ls -A /data | grep -vx 'zoomriya-id\|zoomriya\|apps\|zoomriya-os\|models\|zoomriya-connect' | tr '\n' ' ')$(ls -A /data/zoomriya | grep -vx admin | tr '\n' ' ')"
check "nothing kept in App Center's and advanced access's folders" "" \
    "$(find /data/apps /data/zoomriya-os /data/zoomriya/admin -mindepth 1 -not -type d 2>&1 | tr '\n' ' ')"
id_checks
model_checks
socket_checks
setup_checks
check "Box Desktop starts again, with no admin's desktop" "" "$(ls -A /data/zoomriya/admin 2>/dev/null)"
journalctl -q -b -1 >/dev/null 2>&1 && fail "logs erased" "an earlier boot's journal is still there" || pass "logs erased"
[ -d "/var/log/journal/$(cat /etc/machine-id)" ] && pass "journal is persistent after the erase" \
    || fail "journal is persistent after the erase" "$(ls -la /var/log/journal 2>&1 | head -3)"
check "auditd running after the erase" active "$(systemctl is-active auditd.service)"
check "only the factory restore point is left" factory \
    "$(snapper -c root list --columns description | tail -n +3 | sed 's/^ *//; s/ *$//' | grep -v '^current$' | tr '\n' ' ' | sed 's/ $//')"
check "the setup code stays" "$(cat "$state/setup-code")" "$(cat /efi/zoomriya/setup-code)"
command -v curl >/dev/null && fail "the OS as it left the factory" "curl, installed by the test, is still there" \
    || pass "the OS as it left the factory"
check "no erase left waiting" "" "$(ls /var/lib/zoomriya-base/erase-pending 2>/dev/null)"
}

# The restarts between boots are the box's own: Restart now in Box Desktop
# after the first, the maintenance hour's job after the second (a restore waits
# for it). If either doesn't restart the box within a minute, that's a failure.
case "$phase" in
    1) first_boot; echo 2 > "$state/phase"; sync
       check "Restart now in Box Desktop" ok "$(act '{"op": "restart", "by": "test-admin"}')"
       sleep 60; fail "Restart now in Box Desktop" "the box didn't restart"; systemctl reboot --no-block ;;
    2) second_boot; echo 3 > "$state/phase"; sync
       systemctl start --no-block zoomriya-maintenance.service
       sleep 60; fail "the maintenance hour restarts for a restore" "the box didn't restart"; systemctl reboot --no-block ;;
    3) third_boot; echo 4 > "$state/phase"; sync; systemctl reboot --no-block ;;
    4) fourth_boot; echo 5 > "$state/phase"; sync
       "$agent" ask '{"op": "restart", "by": "test"}' >/dev/null
       sleep 60; fail "restart for the erase" "the box didn't restart"; systemctl reboot --no-block ;;
    *) fifth_boot
       echo ZOOMRIYA-CHECK-DONE
       sync; systemctl poweroff --no-block ;;
esac
