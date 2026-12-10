//go:build !webui

package web

import (
	"io/fs"
	"testing/fstest"
)

// FS returns a placeholder page: this binary was built without the UI
// (no -tags webui). The API and the feeds work regardless.
func FS() fs.FS {
	return fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte(
		"<!doctype html><title>sendeplan</title><p>Built without the web UI (make build).</p>\n")}}
}
