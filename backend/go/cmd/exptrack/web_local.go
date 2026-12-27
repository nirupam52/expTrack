//go:build !embedweb

package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

func webFiles() (fs.FS, error) {
	dir := os.Getenv("EXPTRACK_WEB_DIR")
	if dir == "" {
		dir = "frontend/build"
	}
	site := os.DirFS(dir)
	index := filepath.Join(dir, "index.html")
	info, err := fs.Stat(site, "index.html")
	if err != nil {
		return nil, fmt.Errorf("load frontend %q (build the frontend or set EXPTRACK_WEB_DIR): %w", index, err)
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return nil, fmt.Errorf("frontend %q must be a nonempty regular file", index)
	}
	return site, nil
}
