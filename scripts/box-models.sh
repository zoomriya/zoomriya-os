#!/bin/sh
# Model files from this computer to a real box over SSH, for the bench
# (docs/real-box-test.md step 9): each .gguf in the folder, under the name it
# has there, into /data/models/llms. Sent as <file>.part (Myira's panel shows
# the copy), its SHA-256 checked on the box, then renamed; a file already on
# the box with the same SHA-256 is skipped. Needs advanced access on, with
# this computer's key added.
# Usage: scripts/box-models.sh <box name> <folder of .gguf files>
set -eu

box=${1:?Usage: scripts/box-models.sh <box name> <folder>}
dir=${2:?Usage: scripts/box-models.sh <box name> <folder>}
models=/data/models/llms
owner=zoomriya-model-fetch

for path in "$dir"/*.gguf; do
    [ -e "$path" ] || continue
    name=$(basename "$path")
    case "$name" in *[!A-Za-z0-9._-]*) echo "$name: skipped, not a plain file name" >&2; continue ;; esac
    want=$(sha256sum < "$path" | cut -d' ' -f1)
    have=$(ssh -o BatchMode=yes "admin@$box" "sudo sha256sum $models/$name 2>/dev/null | cut -d' ' -f1")
    if [ "$have" = "$want" ]; then
        echo "$name: already on the box"
        continue
    fi
    start=$(date +%s)
    ssh -o BatchMode=yes "admin@$box" "sudo -u $owner dd of=$models/$name.part bs=4M status=none" < "$path"
    got=$(ssh -o BatchMode=yes "admin@$box" "sudo sha256sum $models/$name.part | cut -d' ' -f1")
    if [ "$got" != "$want" ]; then
        ssh -o BatchMode=yes "admin@$box" "sudo rm -f $models/$name.part"
        echo "$name: FAILED, the copy's SHA-256 differs" >&2
        exit 1
    fi
    ssh -o BatchMode=yes "admin@$box" "sudo -u $owner mv $models/$name.part $models/$name"
    echo "$name: copied and checked in $(( $(date +%s) - start )) s"
done
