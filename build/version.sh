# shellcheck shell=bash
# Source this. It takes VERSION, such as 0.1.0 or 0.1.0-beta.1, and sets BASE
# (0.1.0) and VERSION4 (0.1.0.0) for the places that take only numbers. The form
# is that of semver.org, which the update check needs, without its rarer parts.
version_number='(0|[1-9][0-9]{0,3})' # Windows allows up to 65535
version_word='(0|[1-9][0-9]*|[0-9]*[A-Za-z][0-9A-Za-z]*)'
if ! [[ "${VERSION:-}" =~ ^$version_number\.$version_number\.$version_number(-$version_word(\.$version_word)*)?$ ]]; then
  echo "bad VERSION '${VERSION:-}': it must look like 0.1.0 or 0.1.0-beta.1" >&2; exit 1
fi
# shellcheck disable=SC2034 # used by the scripts that source this
BASE=${VERSION%%-*} VERSION4=${VERSION%%-*}.0
