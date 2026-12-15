#!/bin/sh
# A screenshot of what a real box's own screen shows, over SSH, as a PNG:
# the screen is drawn in software there, so it can differ from a browser.
# Test images only (box-screenshot, from zoomriya-bench); needs advanced
# access on, with this computer's key added.
# Usage: scripts/box-screenshot.sh <box name> [file.png]   (default build/box/<date>/screen-<time>.png)
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
box=${1:?Usage: scripts/box-screenshot.sh <box name> [file.png]}
out=${2:-$root/build/box/$(date +%Y-%m-%d)/screen-$(date +%H%M%S).png}
mkdir -p "$(dirname "$out")"
ssh -o BatchMode=yes "admin@$box" sudo box-screenshot > "$out"
echo "$out"
