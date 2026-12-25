# Source this. It takes VERSION, such as 0.1.0 or 0.1.0-beta.1, and sets BASE
# (0.1.0) and VERSION4 (0.1.0.0).
if ! [[ "${VERSION:-}" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$ ]]; then
  echo "bad VERSION '${VERSION:-}'" >&2; exit 1
fi
BASE=${VERSION%%-*}
VERSION4=$BASE.0
