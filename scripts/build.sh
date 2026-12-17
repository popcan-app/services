#!/usr/bin/env bash
set -euo pipefail

arch=${1:?arch}
revision=${2:?revision}
root=${GMSCORE_ROOT:-$PWD/gmscore}

case $arch in
  x86_64) abi=x86_64 ;;
  arm64) abi=arm64-v8a ;;
  *) echo "unknown arch $arch" >&2; exit 2 ;;
esac

export GRADLE_MICROG_VERSION_WITHOUT_GIT=${GRADLE_MICROG_VERSION_WITHOUT_GIT:-0}
(
  cd "$root"
  ./gradlew --no-daemon -PpopcanAbi="$abi" -PpopcanRevision="$revision" \
    :play-services-core:assembleVtmDefaultRelease \
    :vending-app:assembleDefaultRelease
)
