// Package page holds the browser page that was built into the program.
package page

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var built embed.FS

// Files returns the page. It has no index.html until someone builds it with
// npm run build --prefix web.
func Files() fs.FS {
	files, _ := fs.Sub(built, "dist") // an error would mean that "dist" is no valid path
	return files
}
