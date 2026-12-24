#!/usr/bin/env bash
# Copies the unsigned APKs of a finished build and their checksums to a directory.
#   scripts/collect.sh <version> <arch> <output directory>
set -euo pipefail
export LC_ALL=C

version=${1:?version}
arch=${2:?arch}
dest=${3:?output directory}
root=${GMSCORE_ROOT:-$PWD/gmscore}

gms=$(find "$root/play-services-core/build/outputs/apk" -name '*.apk' -path '*vtm*default*release*' -o -name '*.apk' -path '*vtmDefault*release*' | sort | head -1)
vending=$(find "$root/vending-app/build/outputs/apk" -name '*.apk' -path '*default*release*' | sort | head -1)
[[ -n $gms ]] || { echo "collect: GmsCore APK not found under $root/play-services-core/build/outputs/apk" >&2; exit 1; }
[[ -n $vending ]] || { echo "collect: vending APK not found under $root/vending-app/build/outputs/apk" >&2; exit 1; }

mkdir -p "$dest"
cp "$gms" "$dest/gms-$version-$arch.apk"
cp "$vending" "$dest/vending-$version-$arch.apk"
cd "$dest"
sha256sum "gms-$version-$arch.apk" "vending-$version-$arch.apk" >"UNSIGNED-$arch.txt"
