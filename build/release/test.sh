#!/bin/bash
# Tries version.sh and release.sh against a pretended GitHub, without the internet:
#   build/release/test.sh
# Needs jq.
set -euo pipefail
cd "$(dirname "$0")/../.."
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
export GITHUB_REPOSITORY=somebody/something HUB=$tmp/hub PATH=$tmp/bin:$PATH
mkdir "$tmp/bin"

# git: the commit is called "here", and the tags of the server are in $HUB/tags.
cat > "$tmp/bin/git" << 'EOF'
#!/bin/bash
case $1 in
  rev-parse) echo here ;;
  ls-remote)
    # The number in $HUB/offline says which question gets no answer.
    echo x >> "$HUB/asked"
    [ ! -e "$HUB/offline" ] || [ "$(wc -l < "$HUB/asked")" != "$(cat "$HUB/offline")" ] || exit 128
    grep -F "$3" "$HUB/tags" || true ;;
  *) echo "unexpected: git $*" >&2; exit 1 ;;
esac
EOF

# gh: each release is a folder $HUB/releases/<id> with tag, draft, kind, notes and files.
cat > "$tmp/bin/gh" << 'EOF'
#!/bin/bash
set -euo pipefail
release_of() { dirname "$(grep -lx "$1" "$HUB"/releases/*/tag)"; }
case "$1 $2" in
  "api --paginate")
    for r in "$HUB"/releases/*/; do
      [ -d "$r" ] || continue
      jq -n --arg id "$(basename "$r")" --arg tag "$(cat "$r/tag")" --argjson draft "$(cat "$r/draft")" \
        '{id: $id, tag_name: $tag, draft: $draft}'
    done | jq -s . | jq -r "$5" ;;
  "api -X") [ "$3" = DELETE ]; rm -r "$HUB/releases/${4##*/}" ;;
  "api repos/"*/git/refs) printf '%s\t%s\n' "${6#sha=}" "${4#ref=}" >> "$HUB/tags" ;;
  "release create")
    [ "$6 $7 ${11}" = "--draft --target --notes-file" ]
    r=$HUB/releases/1$RANDOM; mkdir -p "$r/files"
    echo "$3" > "$r/tag"; echo true > "$r/draft"; cp "${12}" "$r/notes"
    shift 12; cp "$@" "$r/files/"
    if [ -e "$HUB/damage" ]; then echo x >> "$r/files/SHA256SUMS.txt"; fi ;;
  "release download") [ "$6" = --dir ]; cp -R "$(release_of "$3")/files" "$7" ;;
  "release edit")
    if [ -e "$HUB/down" ]; then echo "HTTP 502" >&2; exit 1; fi
    [ "$6" = --draft=false ]
    r=$(release_of "$3"); echo false > "$r/draft"; echo "${*:7}" > "$r/kind" ;;
  *) echo "unexpected: gh $*" >&2; exit 1 ;;
esac
EOF

# curl: the address is the last argument.
cat > "$tmp/bin/curl" << 'EOF'
#!/bin/bash
cp "$HUB"/releases/*/files/"$(basename "${!#}")" .
EOF
chmod +x "$tmp"/bin/*

failed=0
fail() { echo "FAILED: $*"; failed=1; }
same() { [ "$2" = "$3" ] || fail "$1: got '$2', want '$3'"; }
# try <ok|refused> <what> <arguments of release.sh...>
try() {
  local want=$1 what=$2 got=ok; shift 2
  build/release/release.sh "$@" > "$tmp/out" 2>&1 || got=refused
  [ $got = "$want" ] || { fail "$what: $got"; cat "$tmp/out"; }
}
fresh() { rm -rf "$HUB"; mkdir -p "$HUB/releases"; : > "$HUB/tags"; }
# existing <id> <tag> <is a draft>
existing() { mkdir "$HUB/releases/$1"; echo "$2" > "$HUB/releases/$1/tag"; echo "$3" > "$HUB/releases/$1/draft"; }
tag_at() { printf '%s\trefs/tags/v%s\n' "$1" "$VERSION" >> "$HUB/tags"; }
published() { cat "$HUB"/releases/*/kind; }
make_files() {
  local f
  rm -rf "$tmp/files"; mkdir "$tmp/files"
  for f in windows-x64-setup.exe windows-x64-portable.zip mac-apple-silicon.dmg mac-intel.dmg source.tar.gz licences.zip; do
    echo "$f" > "$tmp/files/Teeter-Totter-$VERSION-$f"
  done
  echo e > "$tmp/files/espeak-ng-0123abc.tar.gz"; echo l > "$tmp/files/lame-3.100.tar.gz"
}

for v in 0.1.0 0.1.0-beta.1 10.20.30 1.0.0-rc1 1.0.0-0a; do
  same "version $v" "$(VERSION=$v bash -c '. build/version.sh; echo "$BASE $VERSION4"')" "${v%%-*} ${v%%-*}.0"
done
# shellcheck disable=SC2016 # it must not be expanded
for v in "" v0.1.0 0.1 0.1.0- 0.1.0-beta..1 0.1.0-beta.01 01.0.0 0.1.0+5 70000.0.0 '0.1.0-$(id)' $'0.1.0\nx=1'; do
  if VERSION=$v bash -c '. build/version.sh' 2> /dev/null; then fail "version '$v' was accepted"; fi
done

export VERSION=0.1.0-beta.1
fresh; try ok "a new version" check
existing 1 v0.1.0 false; existing 2 models-v1 false; try ok "other releases" check
existing 3 v$VERSION true; try ok "a draft" check
existing 4 v$VERSION false; try refused "a published version" check
fresh; tag_at here; try ok "a tag at this commit" check
fresh; tag_at object; printf 'here\trefs/tags/v%s^{}\n' $VERSION >> "$HUB/tags"; try ok "a tag with a message" check
fresh; tag_at elsewhere; try refused "a tag at another commit" check

fresh; tag_at elsewhere; echo 1 > "$HUB/offline"; try refused "a tag that GitHub does not tell" check

make_files; try ok "all files" sums "$tmp/files"
try ok "all files again" sums "$tmp/files"
same "lines in the sums" "$(wc -l < "$tmp/files/SHA256SUMS.txt")" 8
rm "$tmp/files/lame-3.100.tar.gz"; try refused "a missing file" sums "$tmp/files"
make_files; touch "$tmp/files/surprise"; try refused "a file too many" sums "$tmp/files"

make_files; try ok "sums" sums "$tmp/files"
fresh; existing 7 v$VERSION true; try ok "publishing" publish "$tmp/files"
same "a beta, and the old draft is gone" "$(cat "$HUB"/releases/*/draft) $(published)" "false --prerelease --latest=false"
same "the tag" "$(cat "$HUB/tags")" "$(printf 'here\trefs/tags/v%s' $VERSION)"
if grep -q "@" "$HUB"/releases/*/notes; then fail "something was not filled in in the notes"; fi
while read -r f; do
  [ -f "$tmp/files/$f" ] || fail "the notes name $f, which is not in the release"
done < <(grep -oh 'Teeter-Totter-[^ `|)]*' "$HUB"/releases/*/notes | sort -u)
try ok "downloading" download "$tmp/got"
for f in "$HUB"/releases/*/files/*.exe; do echo x >> "$f"; done
try refused "a damaged download" download "$tmp/got"
try refused "publishing twice" publish "$tmp/files"

fresh; touch "$HUB/damage"; try refused "a damaged upload" publish "$tmp/files"
same "it stays a draft, without a tag" "$(cat "$HUB"/releases/*/draft "$HUB/tags")" true
for n in 1 2 3; do
  fresh; echo $n > "$HUB/offline"; try refused "publishing without the answer to question $n about the tag" publish "$tmp/files"
done
fresh; touch "$HUB/down"; try refused "GitHub does not answer" publish "$tmp/files"
rm "$HUB/down"; try ok "the next try" publish "$tmp/files"

VERSION=0.1.0
make_files; try ok "sums" sums "$tmp/files"
fresh; try ok "a version that is no beta" publish "$tmp/files"
same "no beta" "$(published)" "--latest"

[ $failed = 0 ]
echo "The release scripts: ok"
