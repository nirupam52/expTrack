//go:build embedweb

package main

import (
	"embed"
	"io/fs"
)

//go:embed all:web web/index.html
var assets embed.FS

func webFiles() (fs.FS, error) {
	return fs.Sub(assets, "web")
}
