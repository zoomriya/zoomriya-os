#!/bin/sh
# Run tests/box/check.sh on a real box over SSH (docs/real-box-test.md), and
# keep what it printed in build/box/<date>/check-<time>.txt. Needs advanced
# access on in Control Panel, with this computer's key added; nothing on the
# box is changed but a refreshed file-integrity baseline (the hardening list).
# Usage: scripts/box-check.sh <box name, e.g. smith.local>
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
box=${1:?Usage: scripts/box-check.sh <box name, e.g. smith.local>}
out="$root/build/box/$(date +%Y-%m-%d)"
mkdir -p "$out"
log="$out/check-$(date +%H%M%S).txt"

# The checks go over as a tar stream and are removed after: the box keeps nothing of them.
tmp=/tmp/zoomriya-box-check
{
    tar -C "$root" -cf - tests/box/check.sh tests/hardening/check.sh \
        | ssh -o BatchMode=yes "admin@$box" "rm -rf $tmp && mkdir -p $tmp && tar -C $tmp -xf - &&
            sudo sh $tmp/tests/box/check.sh $tmp/tests/hardening/check.sh </dev/null; s=\$?; rm -rf $tmp; exit \$s" \
        && echo 0 > "$log.status" || echo $? > "$log.status"
} 2>&1 | tee "$log"
status=$(cat "$log.status"); rm -f "$log.status"
echo "Kept in $log"
exit "$status"
