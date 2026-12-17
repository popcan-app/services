#!/usr/bin/env bash
set -euo pipefail
export LC_ALL=C

version=${1:?version}
remote=${2:-origin}

tag=$(git ls-remote --tags "$remote" "refs/tags/$version")
if [[ -z $tag ]]; then
  echo "check-revision: $version is not released yet"
  exit 0
fi
git fetch -q --depth 1 "$remote" "refs/tags/$version"
if ! git diff --quiet FETCH_HEAD HEAD -- patches scripts/build.sh; then
  echo "check-revision: $version is released and its patches have changed since; raise its revision in revisions.toml" >&2
  exit 1
fi
echo "check-revision: $version is released and unchanged"
