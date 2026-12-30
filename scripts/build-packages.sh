#!/bin/sh
# Build our .deb packages from packages/<name>/ into build/packages/.
# Packages with code are built first: the agent in Go, and ZOOMRIYA ID.
# Usage: scripts/build-packages.sh [package...]
# Without names: all of them. With names: only those; the others' files stay.
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)

# The tools the builds need (Go, llama.cpp's compilers and Vulkan headers):
# whatever is missing is downloaded and installed first, asking for sudo.
"$root/scripts/setup.sh" --packages
out="$root/build/packages"
work="$root/build/package-trees"

rm -rf "$work"
if [ $# -eq 0 ]; then
    rm -rf "$out"
    set -- $(cd "$root/packages" && ls)
fi
mkdir -p "$out" "$work"
version=$("$root/scripts/version.sh" --package)

built=""
for name in "$@"; do
    dir="$root/packages/$name/"
    [ -d "$dir" ] || { echo "There is no package $name in packages/" >&2; exit 2; }
    rm -f "$out/$name"_*.deb
    # Copy, so modes are set here and not by the checkout's or the build's
    # umask: readable by all, writable by root, executable where git (or the
    # build) made it executable.
    cp -a "$dir" "$work/$name"
    # All have ZOOMRIYA OS's version, written once (scripts/version.sh).
    sed -i "s/^Version: @VERSION@$/Version: $version/" "$work/$name/DEBIAN/control"
    # A package with code to build has a build script and its source in src/;
    # neither goes into the package.
    if [ -x "$dir/build" ]; then
        "$dir/build" "$work/$name"
        rm -rf "$work/$name/build" "$work/$name/src" "$work/$name/web" "$work/$name/preview" "$work/$name/.gitignore"
    fi
    # Translations of our screens (po/<lang>.po) go in compiled, where gettext
    # looks; the .po files themselves don't. A web page has its own, built in.
    if [ -d "$dir/po" ] && [ ! -d "$dir/web" ]; then
        for po in "$dir"/po/*.po; do
            lang=$(basename "$po" .po)
            python3 -I "$root/scripts/i18n.py" compile "$po" \
                "$work/$name/usr/share/locale/$lang/LC_MESSAGES/$name.mo"
        done
    fi
    rm -rf "$work/$name/po"
    # Python's caches from running the code here aren't part of a package.
    find "$work/$name" -name __pycache__ -prune -exec rm -rf {} +
    chmod -R u+rwX,go+rX,go-w "$work/$name"
    for script in preinst postinst prerm postrm; do
        [ ! -f "$work/$name/DEBIAN/$script" ] || chmod 0755 "$work/$name/DEBIAN/$script"
    done
    # Nothing of the computer it was built on: no home folder, no user's name.
    if found=$(grep -rlaF -e "$HOME/" -e "$root/" "$work/$name"); then
        echo "$name has this computer's folders in it:" >&2
        echo "$found" >&2
        exit 1
    fi
    dpkg-deb --root-owner-group -Zxz --build "$work/$name" "$out" >/dev/null
    built="$built $(ls "$out/$name"_*.deb)"
done

# Each package names, in its Depends, the Debian package of every system
# library its programs link to, so the box installs them every time.
"$root/scripts/check-package-libraries.sh" $built

ls -1 "$out"
