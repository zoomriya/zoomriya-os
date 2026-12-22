#!/bin/sh
# A built .deb carries everything it needs: every native program and library
# in it finds each system library it links to, either inside the package or in
# a Debian package that its Depends brings to the box. Fails and names what is
# missing. Run by scripts/build-packages.sh on every package it builds.
#
#   scripts/check-package-libraries.sh build/packages/zoomriya-model_13.0.0_amd64.deb
#
# Strict: the Debian package of every library it links to (found on this
# computer, which must be Debian 13 like the box) is named in its own Depends
# (as itself or by a name it provides),
# libc6 included, so apt installs each one every time, whatever else is or
# isn't on the box.
set -eu

[ $# -ge 1 ] || { echo "Usage: $0 <package.deb>..." >&2; exit 2; }
status=0
for deb in "$@"; do
    name="$(dpkg-deb -f "$deb" Package)"
    work="$(mktemp -d)"
    dpkg-deb -x "$deb" "$work"
    # What the package ships itself, by file name.
    # (links too: libggml.so.1 is a link to the file libggml.so.1.2.3)
    shipped="$(find "$work" \( -type f -o -type l \) -name '*.so*' -printf '%f\n' | sort -u)"
    needed="$(find "$work" -type f -exec sh -c 'head -c4 "$1" | grep -q "ELF"' _ {} \; -print |
        while read -r elf; do
            objdump -p "$elf" 2>/dev/null | awk '$1 == "NEEDED" {print $2}'
        done | sort -u)"
    rm -rf "$work"
    [ -n "$needed" ] || continue

    declared="$(dpkg-deb -f "$deb" Depends | tr ',|' '\n\n' | sed 's/^ *//; s/[ (:].*//' | grep . | sort -u)"

    for lib in $needed; do
        echo "$shipped" | grep -qxF "$lib" && continue
        path="$(/sbin/ldconfig -p | awk -v lib="$lib" '$1 == lib && /x86-64/ {print $NF; exit}')"
        if [ -z "$path" ]; then
            echo "$name: $lib isn't on this computer, so its Debian package can't be checked" >&2
            status=1
            continue
        fi
        owner="$(dpkg -S "$(readlink -f "$path")" 2>/dev/null | head -1 | cut -d: -f1)" ||
            owner="$(dpkg -S "$path" 2>/dev/null | head -1 | cut -d: -f1)"
        if [ -z "$owner" ]; then
            echo "$name: $lib ($path) belongs to no Debian package" >&2
            status=1
            continue
        fi
        # Named as itself, or by a name it provides (libgtk-3-0t64 provides
        # libgtk-3-0).
        names="$(printf '%s\n%s\n' "$owner" "$(dpkg-query -W -f '${Provides}' "$owner" 2>/dev/null |
            tr ',' '\n' | sed 's/^ *//; s/[ (:].*//')")"
        found=""
        for one in $names; do
            echo "$declared" | grep -qxF "$one" && found=1
        done
        [ -z "$found" ] || continue
        echo "$name: needs $lib from $owner: add $owner to its Depends" >&2
        status=1
    done
done
[ "$status" = 0 ] && echo "Packages carry what they need: $*"
exit "$status"
