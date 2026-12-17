#!/usr/bin/env bash
set -euo pipefail

version=${1:?version}
commit=${2:?commit}

ids=$(gh api "repos/${GH_REPO:?}/releases?per_page=30" \
  | jq -r --arg v "$version" --arg c "$commit" '.[] | select(.draft and .tag_name == $v and .target_commitish != $c) | .id')
for id in $ids; do
  gh api -X DELETE "repos/$GH_REPO/releases/$id"
  echo "drop-stale-drafts: deleted draft $id of $version, another commit started it"
done
