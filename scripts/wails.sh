#!/usr/bin/env bash
# Installs wails3, the Wails command line program, in the version of go.mod.
# Without cgo it needs no GTK packages.
set -euo pipefail
cd "$(dirname "$0")/.."
version=$(go list -m -f '{{.Version}}' github.com/wailsapp/wails/v3)
CGO_ENABLED=0 go install "github.com/wailsapp/wails/v3/cmd/wails3@$version"
echo "wails3 $version is in $(go env GOPATH)/bin"
