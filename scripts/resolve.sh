#!/usr/bin/env bash
set -euo pipefail

target=${1:-latest}
arches=${2:-x86_64,arm64}

auth=()
[[ -z ${GH_TOKEN:-} ]] || auth=(-H "Authorization: Bearer $GH_TOKEN")
refs=$(curl --retry 5 --retry-all-errors -fsSL ${auth[@]+"${auth[@]}"} "https://api.github.com/repos/microg/GmsCore/git/matching-refs/tags/v0.3.")

if [[ $target == latest ]]; then
  row=$(jq -c '
    [ .[]
      | (.ref | sub("^refs/tags/"; "")) as $tag
      | select($tag | test("^v0\\.3\\.[0-9]+(\\.[0-9]+)?\\.[0-9]{6}$"))
      | {tag: $tag, version: ($tag | sub("^v"; "")), parts: ($tag | sub("^v"; "") | split(".") | map(tonumber)), sha: .object.sha}
    ] | max_by(.parts | if length == 4 then .[:3] + [0] + .[3:] else . end) // error("no upstream release tag found")
  ' <<<"$refs")
else
  tag=$target
  [[ $tag == v* ]] || tag="v$tag"
  row=$(jq -c --arg t "$tag" '
    [ .[]
      | (.ref | sub("^refs/tags/"; "")) as $tag
      | select($tag == $t)
      | {tag: $tag, version: ($tag | sub("^v"; "")), sha: .object.sha}
    ] | .[0] // error("release tag \($t) not found")
  ' <<<"$refs")
fi

tag=$(jq -r .tag <<<"$row")
version=$(jq -r .version <<<"$row")
sha=$(jq -r .sha <<<"$row")

revisions=$(cd "$(dirname "$0")/.." && pwd)/revisions.toml
revision=$(awk -F ' = ' -v key="\"$version\"" '$1 == key { print $2 }' "$revisions")
revision=${revision:-1}
[[ $revision =~ ^[1-9]$ ]] || { echo "resolve: the revision of $version is '$revision', not one number from 1 to 9" >&2; exit 1; }
[[ $revision == 1 ]] || version="$version-r$revision"

jq -c --arg arches "$arches" --arg tag "$tag" --arg version "$version" --arg sha "$sha" --argjson revision "$revision" \
  '[ ($arches | split(",") | .[] | select(. != "")) as $a | {version: $version, revision: $revision, tag: $tag, commit: $sha, arch: $a} ]' <<<"null"
