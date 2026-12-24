#!/usr/bin/env bash
# Publishes a directory as the release <version>. An unfinished draft of the same version is deleted first, a published one is left alone.
#   scripts/publish.sh <version> <directory> <notes file>
set -euo pipefail
export LC_ALL=C

version=${1:?version}
dir=${2:?directory}
notes=${3:?notes file}

releases=$(gh api --paginate "repos/${GH_REPO:?}/releases?per_page=100")
published=$(jq -r --arg v "$version" '.[] | select((.draft | not) and .tag_name == $v) | .id' <<<"$releases")
[[ -z $published ]] || { echo "publish: $version is already published" >&2; exit 1; }
for id in $(jq -r --arg v "$version" '.[] | select(.draft and .tag_name == $v) | .id' <<<"$releases"); do
  gh api -X DELETE "repos/$GH_REPO/releases/$id"
  echo "publish: deleted the unfinished draft $id of $version"
done

gh release create "$version" --draft --target "${GITHUB_SHA:?}" --title "Popcan Services $version" --notes-file "$notes" "$dir"/*
gh release edit "$version" --draft=false --latest
