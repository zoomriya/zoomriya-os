#!/bin/sh
# Build the system disk image into build/image/zoomriya-os.raw.
# Runs as your own user; mkosi needs no root.
# Usage: scripts/build-image.sh [--test] [extra mkosi options]
#
# --test: a prototype's test image, build/image/zoomriya-os-test.raw
# (docs/model-faster.md §8.3, docs/real-box-test.md): zoomriya-bench, btop,
# Ctrl+Alt+T for the terminal window as tester, grim (screenshots of the
# box's screen), a tester account with sudo on the text console (password from ZOOMRIYA_TEST_PASSWORD, or asked),
# and "Test build, not for families" on every Box Desktop screen. Never for
# a family: a normal build fails if any of it is in the image.
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)

test=0
if [ "${1:-}" = "--test" ]; then
    test=1
    shift
fi

"$root/scripts/build-packages.sh"

# The factory image version is the build date (design §9).
version=$(date -u +%Y.%-m.%-d)

mkdir -p "$root/build/image" "$root/build/cache"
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

mkosi -C "$root/mkosi/host" --image-version="$version" --force "$@" build

# A family's image: nothing of a test build in it (model-faster.md §8.3).
python3 -I - "$root/build/image/zoomriya-os.manifest" <<'PY'
import json, sys
TEST_ONLY = {"zoomriya-bench", "btop", "grim"}
packages = {p.get("name") for p in json.load(open(sys.argv[1])).get("packages", [])}
if not packages:
    sys.exit("build-image: the image's package list is empty")
found = sorted(packages & TEST_ONLY)
if found:
    sys.exit("build-image: a test build's packages are in a family's image: " + ", ".join(found))
PY

echo "Built $root/build/image/zoomriya-os.raw ($version)"
