// Package web embeds the frontend: the diary page, its script and styles,
// served as they are (no build step).
package web

import (
	"embed"
	"io/fs"
)

//go:embed static
var files embed.FS

// Static is the frontend, index.html at its root.
var Static, _ = fs.Sub(files, "static")
