// Package web embeds the admin web UI (plain HTML, CSS and JS modules).
package web

import (
	"embed"
	"io/fs"
)

//go:embed index.html css js img
var files embed.FS

// FS returns the UI files.
func FS() fs.FS { return files }
