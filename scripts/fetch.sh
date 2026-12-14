#!/usr/bin/env bash
set -euo pipefail

tag=${1:?tag}
commit=${2:-}
root=${GMSCORE_ROOT:-$PWD/gmscore}

[[ $tag == v* ]] || tag="v$tag"

if [[ -d $root/.git ]]; then
  git -C "$root" fetch --depth 1 origin "refs/tags/$tag:refs/tags/$tag"
  git -C "$root" checkout --force "$tag"
  git -C "$root" clean -fdx -e .popcan-patched
else
  rm -rf "$root"
  git clone --depth 1 --branch "$tag" --recurse-submodules --shallow-submodules \
    "https://github.com/microg/GmsCore.git" "$root"
fi

if [[ -n $commit ]]; then
  head=$(git -C "$root" rev-parse HEAD)
  tag_obj=$(git -C "$root" rev-parse "refs/tags/$tag" 2>/dev/null || true)
  if [[ $head != "$commit" && $tag_obj != "$commit" ]]; then
    echo "fetch: $tag resolved to $head (tag $tag_obj), expected $commit" >&2
    exit 1
  fi
fi

"$(dirname "$0")/apply-patches.sh" "$root"
