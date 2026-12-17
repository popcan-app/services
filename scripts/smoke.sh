#!/usr/bin/env bash
# Runs a build on the real Android image; docs/SMOKE.md says how and what it needs.
#   IT_HOST=lima:popcan scripts/smoke.sh <gmscore checkout, built> [prepare|run|clean]
set -euo pipefail
export LC_ALL=C

root=$(cd "$(dirname "$0")/.." && pwd)
gmscore=${1:?the gmscore checkout that build.sh has built}
device=${DEVICE_DIR:-$root/../device}
base=${IMAGE:-ghcr.io/popcan-app/device:16}
first=0.3.18.252432
name=popcan-services-smoke
remote=/tmp/$name
host=${IT_HOST:-lima:popcan}
case $host in
  lima:*) on() { limactl shell --workdir / "${host#lima:}" -- "$@"; } ;;
  local) on() { "$@"; } ;;
  *) echo "smoke: IT_HOST is lima:<vm> or local, not $host" >&2; exit 2 ;;
esac

prepare() {
  local arch goarch work tools f side
  case $(on uname -m) in
    aarch64 | arm64) arch=arm64 goarch=arm64 ;;
    x86_64 | amd64) arch=x86_64 goarch=amd64 ;;
    *) echo "smoke: unsupported architecture" >&2; exit 2 ;;
  esac
  tools=$(find "${ANDROID_HOME:?}/build-tools" -name apksigner -type f | sort | tail -1)
  tools=$(dirname "$tools")
  umask 077
  work=$(mktemp -d)
  # shellcheck disable=SC2064
  trap "rm -rf '$work'" EXIT
  mkdir -p "$work/send/old" "$work/send/new" "$work/first"

  cp "$(find "$gmscore/play-services-core/build/outputs/apk" -name '*.apk' -path '*vtmDefault*release*' | head -1)" "$work/send/new/gms.apk"
  cp "$(find "$gmscore/vending-app/build/outputs/apk" -name '*.apk' -path '*default*release*' | head -1)" "$work/send/new/vending.apk"
  gh release download "$first" -R popcan-app/services -p "*$arch*" -D "$work/first"
  (cd "$work/first" && shasum -a 256 -c "SHA256SUMS-$arch.txt")
  for f in gms vending; do cp "$work/first/$f-$first-$arch.apk" "$work/send/old/$f.apk"; done
  (cd "$root" && mise exec -- go run ./cmd/servicesctl check-apk "$work/send/new/gms.apk" "$work/send/new/vending.apk")

  mkdir -p "$work/probe"
  javac --release 17 -Xlint:-options -cp "$ANDROID_HOME/platforms/android-35/android.jar" -d "$work/probe" "$root/smoke/probe/Probe.java"
  "$tools/d8" --release --min-api 35 --lib "$ANDROID_HOME/platforms/android-35/android.jar" --output "$work/probe" "$work"/probe/app/example/probe/*.class
  "$tools/aapt2" link -I "$ANDROID_HOME/platforms/android-35/android.jar" --manifest "$root/smoke/probe/AndroidManifest.xml" -o "$work/send/new/probe.apk"
  (cd "$work/probe" && zip -q "$work/send/new/probe.apk" classes.dex)

  openssl req -x509 -newkey rsa:3072 -nodes -days 1 -subj "/CN=throwaway.example" -keyout "$work/key.pem" -out "$work/cert.pem" 2>/dev/null
  openssl pkcs8 -topk8 -nocrypt -outform DER -in "$work/key.pem" -out "$work/key.pk8"
  for f in "$work"/send/*/*.apk; do
    "$tools/zipalign" -p -f 4 "$f" "$f.aligned"
    mv "$f.aligned" "$f"
    "$tools/apksigner" sign --v2-signing-enabled true --v3-signing-enabled true --v4-signing-enabled false --key "$work/key.pk8" --cert "$work/cert.pem" "$f"
  done
  for side in old new; do
    mkdir -p "$work/send/image-$side/rootfs/priv-app/GmsCore" "$work/send/image-$side/rootfs/priv-app/FakeStore" "$work/send/image-$side/rootfs/etc/permissions"
    cp "$work/send/$side/gms.apk" "$work/send/image-$side/rootfs/priv-app/GmsCore/GmsCore.apk"
    cp "$work/send/$side/vending.apk" "$work/send/image-$side/rootfs/priv-app/FakeStore/FakeStore.apk"
    cp "$root/permissions/privapp-permissions-popcan-services.xml" "$work/send/image-$side/rootfs/etc/permissions/"
    cp "$root/smoke/Dockerfile" "$work/send/image-$side/"
  done
  cp "$root/smoke/smoke.py" "$device/scripts/boot.sh" "$work/send/"

  on rm -rf "$remote"
  on mkdir -p "$remote"
  COPYFILE_DISABLE=1 tar -C "$work/send" -cf - . | on tar -C "$remote" -xf -
  on sh -euc '
    cd "$1"
    docker pull -q --platform "linux/$2" "$3"
    peek=$(docker create --platform "linux/$2" "$3")
    docker cp -q "$peek:/system/product/etc/build.prop" - | tar -xO >product.prop
    docker rm "$peek" >/dev/null
    printf "\nro.control_privapp_permissions=log\n" >>product.prop
    for side in old new; do
      cp product.prop "image-$side/"
      docker buildx build --platform "linux/$2" --build-arg "BASE=$3" --load -t "$4:$side" "image-$side"
    done' sh "$remote" "$goarch" "$base" "$name"
}

run() {
  # shellcheck disable=SC2086
  on python3 -I "$remote/smoke.py" "$name" ${KEEP:+keep}
}

clean() {
  on docker rm -f "$name" >/dev/null 2>&1 || true
  on docker volume rm "$name-data" >/dev/null 2>&1 || true
  on docker image rm "$name:old" "$name:new" >/dev/null 2>&1 || true
  on rm -rf "$remote"
}

case ${2:-} in
  '') prepare; run ;;
  prepare | run | clean) "$2" ;;
  *) echo "usage: $0 <gmscore checkout> [prepare|run|clean]" >&2; exit 2 ;;
esac
