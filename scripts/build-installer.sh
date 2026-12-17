#!/bin/sh
# Build the USB installer into build/installer/zoomriya-installer.raw, carrying
# the system image from scripts/build-image.sh. Write it to a stick with
#   sudo dd if=build/installer/zoomriya-installer.raw of=/dev/sdX bs=4M conv=fsync
# Usage: scripts/build-installer.sh [--test] [extra mkosi options]
#
# --test: the installer carries the prototype's test image instead
# (scripts/build-image.sh --test), as build/installer/zoomriya-installer-test.raw.
# Never for a family.
# --factory: the installer carries the factory image, the OS with the apps
# (scripts/build-image.sh --factory-apps/--factory-bundle), as
# build/installer/zoomriya-installer-factory.raw.
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)

image=zoomriya-os
output=zoomriya-installer
build="scripts/build-image.sh"
if [ "${1:-}" = "--test" ]; then
    image=zoomriya-os-test
    output=zoomriya-installer-test
    build="scripts/build-image.sh --test"
    shift
elif [ "${1:-}" = "--factory" ]; then
    image=zoomriya-os-factory
    output=zoomriya-installer-factory
    build="scripts/build-image.sh --factory-bundle DIR"
    shift
fi
if [ ! -f "$root/build/image/$image.raw" ]; then
    echo "No image yet: run $build first." >&2
    exit 1
fi
"$root/scripts/build-packages.sh"

# The chosen image where mkosi/installer takes it from: a hard link, not a
# copy of several GB (a copy where the link can't be made).
mkdir -p "$root/build/installer" "$root/build/cache" "$root/build/installer-image"
ln -f "$root/build/image/$image.raw" "$root/build/installer-image/zoomriya-os.raw" 2>/dev/null \
    || cp "$root/build/image/$image.raw" "$root/build/installer-image/zoomriya-os.raw"
mkosi -C "$root/mkosi/installer" --image-version="$(date -u +%Y.%-m.%-d)" --output="$output" --force "$@" build

echo "Built $root/build/installer/$output.raw (carrying $image.raw)"
