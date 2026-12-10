//go:build webui

// Package web holds the SvelteKit UI. With the build tag webui the built
// files (web/build, from `npm run build`) are compiled into the binary.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:build
var build embed.FS

// FS returns the built UI.
func FS() fs.FS {
	sub, err := fs.Sub(build, "build")
	if err != nil {
		panic(err)
	}
	return sub
}
