#!/bin/sh
# ZOOMRIYA OS's version. It is written in one file, os-release.in, which every
# screen reads; the packages get theirs from it when they are built.
#
#   scripts/version.sh            the version now: 0.2.0
#   scripts/version.sh 0.3.0      the next one
#   scripts/version.sh --package  as dpkg orders it, after the major of the
#                                 Debian it is built on: 13.0.2.0
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
release="$root/packages/zoomriya-base/usr/share/zoomriya-base/os-release.in"
now=$(sed -n 's/^VERSION_ID=//p' "$release")

case "${1:-}" in
"") echo "$now" ;;
--package)
    # The packages link to this computer's libraries: its Debian is the box's.
    debian=$(. /etc/os-release && [ "$ID" = debian ] && echo "${VERSION_ID:-}") || debian=""
    [ -n "$debian" ] || { echo "The packages are built on Debian: this is not a released one" >&2; exit 1; }
    echo "$debian.$now"
    ;;
*)
    printf '%s' "$1" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$' || { echo "A version is three numbers, such as 0.3.0" >&2; exit 1; }
    dpkg --compare-versions "$1" gt "$now" || { echo "$1 is not after $now" >&2; exit 1; }
    sed -i -e "s/^PRETTY_NAME=.*/PRETTY_NAME=\"ZOOMRIYA OS $1\"/" -e "s/^VERSION=.*/VERSION=\"$1\"/" \
        -e "s/^VERSION_ID=.*/VERSION_ID=$1/" "$release"
    echo "ZOOMRIYA OS $1"
    ;;
esac
