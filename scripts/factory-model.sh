#!/bin/sh
# Myira's model for a factory image, gathered into DIR (called by
# scripts/build-image.sh for --factory-bundle and --factory-apps). The files,
# their sizes and SHA-256 are the box's own list (zoomriya-agent's model.go),
# so the box takes them as complete. Each comes from DIR when it is there
# already, else from MODELS_FROM (default /data/models/llms, at any depth,
# under any name), else it is downloaded. A file that doesn't match its
# SHA-256 fails the build.
#
# Usage: scripts/factory-model.sh DIR
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
dir=${1:?Usage: scripts/factory-model.sh DIR}
from=${MODELS_FROM:-/data/models/llms}
mkdir -p "$dir"

matches() { # matches FILE SIZE SHA256
    [ -f "$1" ] && [ "$(stat -Lc %s "$1")" = "$2" ] && [ "$(sha256sum <"$1" | cut -d' ' -f1)" = "$3" ]
}

list=$(cd "$root/packages/zoomriya-agent/src" && go run . model-files e2b)
[ -n "$list" ] || { echo "factory-model: the agent lists no files" >&2; exit 1; }
printf '%s\n' "$list" | while read -r name size sha url; do
    file="$dir/$name"
    if matches "$file" "$size" "$sha"; then
        echo "factory-model: $name is ready" >&2
        continue
    fi
    rm -f "$file"
    find "$from" -type f -size "${size}c" 2>/dev/null >"$dir/.found" || true
    while read -r found; do
        if matches "$found" "$size" "$sha"; then
            echo "factory-model: $name from $found" >&2
            cp "$found" "$file.part"
            break
        fi
    done <"$dir/.found"
    rm -f "$dir/.found"
    if ! matches "$file.part" "$size" "$sha"; then
        echo "factory-model: downloading $name" >&2
        curl -fL --retry 3 -C - -o "$file.part" "$url"
        matches "$file.part" "$size" "$sha" || {
            rm -f "$file.part"
            echo "factory-model: $name isn't the file it should be (size or SHA-256)" >&2
            exit 1
        }
    fi
    chmod 0644 "$file.part"
    mv "$file.part" "$file"
done
