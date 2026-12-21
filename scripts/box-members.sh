#!/bin/sh
# The bench's test members on a prototype with the bench copied in
# (docs/real-box-test.md step 9): makes Emma, Sam, Maya… (10 adults, no
# second step, each with a random password of their own) in ZOOMRIYA ID and
# writes them to /etc/zoomriya-bench/members for zoomriya-bench. A member who
# is already there is left as is. Only where zoomriya-bench is; needs advanced
# access on, with this computer's key added.
#
# No password is asked: ZOOMRIYA ID's own account on the box signs a short
# token for the admin, which stays on the box and goes only to ZOOMRIYA ID's
# socket, so each member is made through the API (logged in Activity as made
# by the admin), as the Members page would.
# Usage: scripts/box-members.sh <box name> [admin username]
set -eu

box=${1:?Usage: scripts/box-members.sh <box name> [admin username]}
admin=${2:-admin}
case "$admin" in *[!A-Za-z0-9._-]*) echo "$admin: not a plain username" >&2; exit 1 ;; esac
ssh -o BatchMode=yes "admin@$box" command -v zoomriya-bench >/dev/null \
    || { echo "$box has no zoomriya-bench: test members only go where the bench is." >&2; exit 1; }

ssh -o BatchMode=yes "admin@$box" sudo sh -s "$admin" <<'BOX'
set -eu
admin=$1
# The admin's token, signed by ZOOMRIYA ID's key, as its service runs.
token=$(systemd-run --quiet --pipe --wait --collect \
    -p User=zoomriya-id -p EnvironmentFile=/etc/zoomriya/id.env \
    -p WorkingDirectory=/opt/zoomriya/id/backend \
    /opt/zoomriya/id/venv/bin/python -I -c '
import sys
sys.path.insert(0, ".")
from sqlalchemy import select
from app import accounts as identity
from app.db import SessionLocal
from app.models import ROLE_ADMIN, User
from app.security import create_access_token
with SessionLocal() as db:
    user = db.execute(select(User).where(User.username == sys.argv[1])).scalar_one_or_none()
    if user is None or user.role != ROLE_ADMIN or not user.is_active:
        sys.exit("%s is not an admin on this box" % sys.argv[1])
    print(create_access_token(user_id=user.id, token_version=user.token_version,
                              role=user.role, apps=identity.apps_for(db, user)))
' "$admin")

TOKEN=$token python3 -I - <<'PY'
import http.client, json, os, secrets, socket, sys

class Unix(http.client.HTTPConnection):
    def connect(self):
        self.sock = socket.socket(socket.AF_UNIX)
        self.sock.connect("/run/zoomriya/id.sock")

def call(method, path, body=None):
    c = Unix("localhost")
    headers = {"Content-Type": "application/json", "Authorization": "Bearer " + os.environ["TOKEN"]}
    c.request(method, "/id/api/v1" + path, json.dumps(body) if body is not None else None, headers)
    r = c.getresponse()
    return r.status, r.read()

path = "/etc/zoomriya-bench/members"
os.makedirs(os.path.dirname(path), mode=0o700, exist_ok=True)
if not os.path.exists(path):
    with open(path, "w") as f:
        f.write('# The test members zoomriya-bench asks as: one "username password" a line.\n')
have = {}
for line in open(path):
    parts = line.split()
    if len(parts) == 2 and not line.startswith("#"):
        have[parts[0]] = parts[1]
names = ["emma", "sam", "maya", "sarah", "mike", "olivia", "noah", "ava", "liam", "chloe"]
lines = []
for name in names:
    if name in have:
        lines.append("%s %s" % (name, have[name]))
        print("%s: already in the members file" % name)
        continue
    pw = secrets.token_urlsafe(12)
    status, raw = call("POST", "/users", {"username": name, "display_name": name.capitalize(),
                                           "password": pw, "temporary": False})
    if status != 201:
        sys.exit("%s not made (%d): %s" % (name, status, raw.decode()[:200]))
    lines.append("%s %s" % (name, pw))
    print("%s: made" % name)
head = [l for l in open(path) if l.startswith("#")]
with open(path + ".new", "w") as f:
    f.writelines(head)
    f.write("\n".join(lines) + "\n")
os.chmod(path + ".new", 0o600)
os.replace(path + ".new", path)
print("%d test members in %s" % (len(lines), path))
PY
BOX
