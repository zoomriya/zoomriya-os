#!/bin/sh
# Build a ZOOMRIYA OS update: the signed apt repository that apt.zoomriya.com
# serves (design §6.8), in build/apt/. Our packages get the release's version,
# and one more, zoomriya-os, needs exactly those and carries what's new.
# Upload build/apt/ as it is: packages first, dists/ last.
#
# Usage: ZOOMRIYA_APT_KEY=<gpg key> scripts/build-os-update.sh VERSION NOTES
#   VERSION  as dpkg orders it: 13.0.1, shown to people as 1.0.1
#   NOTES    a text file, one line each: "en: Restore points can be deleted."
#            and the same in "fr: ...", and "debian: 13.9" when this release
#            was tested with that Debian point release and brings it
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
version=${1:?which version? such as 13.0.1}
notes=${2:?which notes file?}
key=${ZOOMRIYA_APT_KEY:?the signing key: ZOOMRIYA_APT_KEY=<gpg key>}
repo="$root/build/apt"
suite=13

printf '%s' "$version" | grep -Eq "^$suite\.[0-9]+\.[0-9]+$" || { echo "The version must be $suite.x.y" >&2; exit 1; }
for lang in en fr; do
    grep -q "^$lang: " "$notes" || { echo "$notes says nothing in $lang" >&2; exit 1; }
done
if grep -q ' | ' "$notes"; then echo "$notes: no ' | ' in a note" >&2; exit 1; fi
if [ -e "$repo/pool/zoomriya-os_${version}_all.deb" ]; then
    echo "$version is already in $repo: a released version never changes" >&2
    exit 1
fi

ZOOMRIYA_PACKAGE_VERSION=$version "$root/scripts/build-packages.sh"

mkdir -p "$repo/pool"
needs=""
for deb in "$root"/build/packages/*.deb; do
    name=$(dpkg-deb --field "$deb" Package)
    # Only on the installer's stick and the test images, never on a box.
    case $name in zoomriya-installer|zoomriya-bench) continue ;; esac
    cp "$deb" "$repo/pool/"
    needs="$needs${needs:+, }$name (= $version)"
done

joined() { sed -n "s/^$1: *//p" "$notes" | awk 'NR > 1 { printf " | " } { printf "%s", $0 }'; }
tree=$(mktemp -d)
trap 'rm -rf "$tree"' EXIT
chmod 0755 "$tree"
mkdir "$tree/DEBIAN"
{
    cat <<EOF
Package: zoomriya-os
Version: $version
Architecture: all
Maintainer: ZOOMRIYA <os@zoomriya.com>
Depends: $needs
Section: admin
Priority: optional
Zoomriya-Notes-En: $(joined en)
Zoomriya-Notes-Fr: $(joined fr)
EOF
    debian=$(joined debian)
    [ -z "$debian" ] || echo "Zoomriya-Debian: $debian"
    echo "Description: ZOOMRIYA OS, one release"
    echo " The exact versions of ZOOMRIYA OS's own packages that were tested together."
} > "$tree/DEBIAN/control"
dpkg-deb --root-owner-group -Zxz --build "$tree" "$repo/pool/zoomriya-os_${version}_all.deb" >/dev/null

cd "$repo"
lists="dists/$suite/main/binary-amd64"
mkdir -p "$lists"
apt-ftparchive packages pool > "$lists/Packages"
gzip -9nkf "$lists/Packages"
rm -f "dists/$suite/InRelease" "dists/$suite/Release"
apt-ftparchive -o APT::FTPArchive::Release::Origin=ZOOMRIYA -o APT::FTPArchive::Release::Label=ZOOMRIYA \
    -o APT::FTPArchive::Release::Suite="$suite" -o APT::FTPArchive::Release::Codename="$suite" \
    -o APT::FTPArchive::Release::Architectures=amd64 -o APT::FTPArchive::Release::Components=main \
    release "dists/$suite" > "$tree/Release"
gpg --batch --yes --local-user "$key" --clearsign --output "dists/$suite/InRelease" "$tree/Release"
echo "$version is in $repo"
