#!/bin/bash
# The steps of .github/workflows/release.yml that need GitHub or its files:
#   release.sh check               may this version be released from this commit?
#   release.sh sums <folder>       checks that all files are there, and adds SHA256SUMS.txt
#   release.sh publish <folder>    makes a draft, compares it with the folder, and publishes it
#   release.sh download <folder>   gets the published files as everybody does, and checks them
# All need VERSION, and GITHUB_REPOSITORY as in GitHub Actions; check and publish
# also GH_TOKEN. Every step can be repeated.
set -euo pipefail
cd "$(dirname "$0")/../.."
. build/version.sh
tag=v$VERSION name=Teeter-Totter-$VERSION sums=SHA256SUMS.txt
: "${GITHUB_REPOSITORY:?}"

die() { echo "::error::$*"; exit 1; }

# releases prints "<id> <is a draft>" for every release of this version. Drafts
# are only shown to those who may write.
releases() {
  gh api --paginate "repos/$GITHUB_REPOSITORY/releases?per_page=100" \
    --jq ".[] | select(.tag_name == \"$tag\") | \"\(.id) \(.draft)\""
}

# tag_commit prints the commit of the tag, or nothing. The second line, if there
# is one, is what a tag with a message points to.
tag_commit() { git ls-remote origin "refs/tags/$tag" "refs/tags/$tag^{}" | tail -n 1 | cut -f 1; }

check() {
  local known at commit
  known=$(releases)
  [[ $known != *false* ]] || die "$tag is published already and is never replaced. Use a new version number."
  at=$(tag_commit) # on a line of its own, or a failure would go unnoticed
  commit=$(git rev-parse HEAD)
  [[ -z $at || $at = "$commit" ]] || die "The tag $tag is at commit $at, not at $commit. See docs/RELEASING.md."
}

sums() {
  local folder=$1 lines
  rm -f "$folder/$sums"
  diff - <(find "$folder" -mindepth 1 -printf '%P\n' | sed -E 's/^(espeak-ng|lame)-[0-9a-f.]+\.tar\.gz$/\1-*.tar.gz/' | LC_ALL=C sort) << LIST || die "These are not the files of a release (< missing, > too many)."
$name-licences.zip
$name-mac-apple-silicon.dmg
$name-mac-intel.dmg
$name-source.tar.gz
$name-windows-x64-portable.zip
$name-windows-x64-setup.exe
espeak-ng-*.tar.gz
lame-*.tar.gz
LIST
  lines=$(cd "$folder" && sha256sum -- *)
  echo "$lines" | tee "$folder/$sums"
}

publish() {
  local tmp known id draft at kind=(--latest)
  [[ $VERSION != *-* ]] || kind=(--prerelease --latest=false)
  tmp=$(mktemp -d)
  check
  known=$(releases)
  while read -r id draft; do # drafts of runs that were broken off
    [ "$draft" != true ] || gh api -X DELETE "repos/$GITHUB_REPOSITORY/releases/$id"
  done <<< "$known"

  sed "s/@VERSION@/$VERSION/g" build/release/notes.md > "$tmp/notes.md"
  gh release create "$tag" --repo "$GITHUB_REPOSITORY" --draft --target "$(git rev-parse HEAD)" \
    --title "Teeter Totter $VERSION" --notes-file "$tmp/notes.md" "$1"/*
  gh release download "$tag" --repo "$GITHUB_REPOSITORY" --dir "$tmp/uploaded"
  diff -r "$1" "$tmp/uploaded" || die "GitHub has other files than were uploaded. The draft was not published."

  check # the upload took a while
  at=$(tag_commit)
  if [ -z "$at" ]; then
    gh api "repos/$GITHUB_REPOSITORY/git/refs" -f "ref=refs/tags/$tag" -f "sha=$(git rev-parse HEAD)" > /dev/null
  fi
  gh release edit "$tag" --repo "$GITHUB_REPOSITORY" --draft=false "${kind[@]}"
  rm -r "$tmp"
}

download() {
  local file
  mkdir -p "$1"; cd "$1"
  get "$sums"
  while read -r _ file; do get "$file"; done < "$sums"
  if command -v sha256sum > /dev/null; then sha256sum -c "$sums"; else shasum -a 256 -c "$sums"; fi
}

get() {
  curl -fsSL --retry 5 --retry-all-errors --connect-timeout 30 -o "$1" \
    "https://github.com/$GITHUB_REPOSITORY/releases/download/$tag/$1"
}

case ${1:-} in
  check) check ;;
  sums | publish | download) "$1" "${2:?folder}" ;;
  *) echo "usage: release.sh check | sums <folder> | publish <folder> | download <folder>" >&2; exit 2 ;;
esac
