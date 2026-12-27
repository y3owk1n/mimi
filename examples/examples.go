// Package examples holds the example layouts, for mimi tiling init to copy.
package examples

import "embed"

// Layouts is the tiling directory.
//
//go:embed tiling/*.py tiling/README.md
var Layouts embed.FS
