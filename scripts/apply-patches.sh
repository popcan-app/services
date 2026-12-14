#!/usr/bin/env bash
set -euo pipefail

root=${1:-${GMSCORE_ROOT:-$PWD/gmscore}}
repo_dir=$(cd "$(dirname "$0")/.." && pwd)
marker="$root/.popcan-patched"

if [[ -f $marker ]]; then
  exit 0
fi

for patch in "$repo_dir"/patches/*.patch; do
  [[ -e $patch ]] || continue
  git -C "$root" apply --check "$patch"
  git -C "$root" apply "$patch"
done

git -C "$root" -c user.name="Popcan" -c user.email="noreply@popcan.app" add -A
git -C "$root" -c user.name="Popcan" -c user.email="noreply@popcan.app" commit -qm "popcan patches"
date -u +%Y-%m-%dT%H:%M:%SZ >"$marker"
