package migrations

import (
	"embed"
	"io/fs"
)

//go:embed core
var embedded embed.FS

// Core returns the embedded core migration filesystem.
func Core() (fs.FS, error) {
	return fs.Sub(embedded, "core")
}
