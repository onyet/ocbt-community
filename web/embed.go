package web

import (
	"embed"
	"io/fs"
	"net/http"
)

// Build the frontend with npm run build before compiling Go.
//
//go:embed dist
var assets embed.FS

func Handler() http.Handler {
	root, err := fs.Sub(assets, "dist")
	if err != nil {
		panic(err)
	}
	return http.FileServer(http.FS(root))
}
