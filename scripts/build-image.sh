#!/bin/sh
# Build the system disk image into build/image/zoomriya-os.raw.
# Runs as your own user; mkosi needs no root.
# Usage: scripts/build-image.sh [--test] [--factory-apps DIR] [extra mkosi options]
#
# --factory-apps DIR: the factory's image, build/image/zoomriya-os-factory.raw,
# with the apps installed at the box's first start (design §6.9): every
# signed .zapp in DIR is checked against the image's app keys
# (zoomriya-base's app-keys), then put in the data volume,
# /data/zoomriya-factory, where zoomriya-factory-apps.service installs each
# through App Center and deletes it. The OS names no app: whatever packages
# are in DIR. One file per app; the app it comes with (General Settings) is inside.
#
# --factory-bundle DIR: until the apps come as .zapp packages, a folder with
# an install.sh (zoomriya-apps' platform/factory/make-bundle.sh makes it),
# put in the data volume at /data/zoomriya-factory-bundle, where
# zoomriya-factory-bundle.service runs install.sh once at the first start,
# as root, then deletes the folder. Also a factory image
# (zoomriya-os-factory.raw); may be given with --factory-apps.
#
# Either one also puts Myira's model in the data volume, /data/models/llms
# (scripts/factory-model.sh: from this computer, else downloaded; each file
# checked by SHA-256), so a box we ship answers without a download. The other
# AI models are the apps' and come with them.
#
# --test: a prototype's test image, build/image/zoomriya-os-test.raw
# (docs/model-faster.md §8.3, docs/real-box-test.md): zoomriya-bench, btop,
# Ctrl+Alt+T for the terminal window as tester, grim (screenshots of the
# box's screen), a tester account with sudo on the text console (password from ZOOMRIYA_TEST_PASSWORD, or asked),
# and "Test build, not for families" on every Box Desktop screen. Never for
# a family: a normal build fails if any of it is in the image.
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)

test=0 factory= bundle=
while [ $# -gt 0 ]; do
    case "$1" in
        --test) test=1; shift ;;
        --factory-apps)
            [ $# -ge 2 ] || { echo "--factory-apps needs the folder of .zapp packages" >&2; exit 2; }
            factory=$(cd "$2" && pwd); shift 2 ;;
        --factory-bundle)
            [ $# -ge 2 ] || { echo "--factory-bundle needs the bundle's folder" >&2; exit 2; }
            bundle=$(cd "$2" && pwd); shift 2
            [ -f "$bundle/install.sh" ] || { echo "$bundle has no install.sh" >&2; exit 2; } ;;
        *) break ;;
    esac
done
if [ -n "$factory$bundle" ] && [ "$test" = 1 ]; then
    echo "A factory image is a family's image: not with --test" >&2
    exit 2
fi

"$root/scripts/build-packages.sh"

# The factory image version is the build date (design §9).
version=$(date -u +%Y.%-m.%-d)

mkdir -p "$root/build/image" "$root/build/cache"

# The factory's packages: each checked against the image's own app keys (a
# package the box would refuse fails the build here), then staged as an
# extra tree at /data/zoomriya-factory, with the system partition's layout
# copied and one more line that puts them in the data volume (@data), not in
# the OS's snapshots.
factory_stage() {
    stage="$root/build/factory"
    rm -rf "$stage"
    mkdir -p "$stage/tree/data" "$stage/repart"
    cp "$root/mkosi/host/mkosi.repart/"*.conf "$stage/repart/"
    if [ -n "$bundle" ]; then
        # A hard-linked copy where it can be (the bundle is gigabytes).
        cp -al "$bundle" "$stage/tree/data/zoomriya-factory-bundle" 2>/dev/null ||
            cp -a "$bundle" "$stage/tree/data/zoomriya-factory-bundle"
        cat >>"$stage/repart/20-system.conf" <<'CONF'
# The factory's bundle (scripts/build-image.sh --factory-bundle): into @data.
CopyFiles=/data/zoomriya-factory-bundle:/@data/zoomriya-factory-bundle
ExcludeFilesTarget=/@/data/zoomriya-factory-bundle/
CONF
        echo "build-image: the factory bundle from $bundle ($(du -sh "$bundle" | cut -f1))" >&2
    fi
    [ -z "$factory" ] || factory_packages
    # Myira's model, where the box's model service looks for it.
    "$root/scripts/factory-model.sh" "$root/build/models/factory"
    mkdir -p "$stage/tree/data/models/llms"
    for file in "$root/build/models/factory/"*.gguf; do
        ln "$file" "$stage/tree/data/models/llms/" 2>/dev/null ||
            cp "$file" "$stage/tree/data/models/llms/"
    done
    cat >>"$stage/repart/20-system.conf" <<'CONF'
# Myira's model (scripts/factory-model.sh): into @data.
CopyFiles=/data/models/llms:/@data/models/llms
ExcludeFilesTarget=/@/data/models/
CONF
    # The system partition is at least 8 GB and doesn't grow to fit what is
    # copied in: room for all of the above too, and 2 GB to spare.
    gib=$(( ($(du -sk "$stage/tree/data" | cut -f1) + 1048575) / 1048576 + 10 ))
    echo "SizeMinBytes=${gib}G" >>"$stage/repart/20-system.conf"
    echo "build-image: $(du -sh "$stage/tree/data" | cut -f1) for the data volume; system partition ${gib}G" >&2
}
factory_packages() {
    mkdir -p "$stage/tree/data/zoomriya-factory"
    keys="$root/packages/zoomriya-base/usr/share/zoomriya-base/app-keys"
    found=0
    for pkg in "$factory"/*.zapp; do
        [ -f "$pkg" ] || continue
        if ! (cd "$root/packages/zoomriya-agent/src" && go run ./cmd/zapp verify -keys "$keys" "$pkg") >&2; then
            echo "build-image: $(basename "$pkg") isn't signed by a key in app-keys" >&2
            exit 1
        fi
        cp "$pkg" "$stage/tree/data/zoomriya-factory/"
        found=$((found + 1))
    done
    [ "$found" -gt 0 ] || { echo "build-image: no .zapp packages in $factory" >&2; exit 1; }
    cat >>"$stage/repart/20-system.conf" <<'CONF'
# The factory's apps (scripts/build-image.sh --factory-apps): into @data.
CopyFiles=/data/zoomriya-factory:/@data/zoomriya-factory
ExcludeFilesTarget=/@/data/zoomriya-factory/
CONF
    echo "build-image: $found factory package(s) from $factory" >&2
}
if [ "$test" = 1 ]; then
    if [ -z "${ZOOMRIYA_TEST_PASSWORD:-}" ]; then
        printf 'Password for the tester account: ' >&2
        stty -echo 2>/dev/null || true
        read -r ZOOMRIYA_TEST_PASSWORD
        stty echo 2>/dev/null || true
        echo >&2
    fi
    [ -n "$ZOOMRIYA_TEST_PASSWORD" ] || { echo "No tester password" >&2; exit 1; }
    # Passed by name, never on the command line where other accounts see it.
    export ZOOMRIYA_TEST_PASSWORD
    mkosi -C "$root/mkosi/host" --image-version="$version" --force \
        --output=zoomriya-os-test --package=btop --package=grim \
        --environment=ZOOMRIYA_TEST_BUILD=1 --pass-environment=ZOOMRIYA_TEST_PASSWORD \
        "$@" build
    echo "Built $root/build/image/zoomriya-os-test.raw ($version): a TEST build, never for a family"
    exit 0
fi

output=zoomriya-os
if [ -n "$factory$bundle" ]; then
    output=zoomriya-os-factory
    factory_stage
    # The empty --repart-directory first: without it mkosi keeps its own
    # layout ahead of this one, and the packages land in @, not @data.
    set -- --extra-tree="$root/build/factory/tree" --repart-directory= \
        --repart-directory="$root/build/factory/repart" "$@"
fi
mkosi -C "$root/mkosi/host" --image-version="$version" --force --output="$output" "$@" build

# A family's image: nothing of a test build in it (model-faster.md §8.3).
python3 -I - "$root/build/image/$output.manifest" <<'PY'
import json, sys
TEST_ONLY = {"zoomriya-bench", "btop", "grim"}
packages = {p.get("name") for p in json.load(open(sys.argv[1])).get("packages", [])}
if not packages:
    sys.exit("build-image: the image's package list is empty")
found = sorted(packages & TEST_ONLY)
if found:
    sys.exit("build-image: a test build's packages are in a family's image: " + ", ".join(found))
PY

echo "Built $root/build/image/$output.raw ($version)"
