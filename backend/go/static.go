package main

import "io/fs"

// Serve the root index and individual files, but never list a bundle directory.
type staticFiles struct{ fs.FS }

func (site staticFiles) Open(name string) (fs.File, error) {
	file, err := site.FS.Open(name)
	if err != nil || name == "." {
		return file, err
	}
	info, err := file.Stat()
	if err == nil && !info.IsDir() {
		return file, nil
	}
	file.Close()
	if err != nil {
		return nil, err
	}
	return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
}
