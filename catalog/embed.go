// Package catalog holds the built-in model descriptions. Their format is
// core.ModelSpec; internal/catalog reads and checks them.
package catalog

import "embed"

//go:embed *.json
var FS embed.FS
