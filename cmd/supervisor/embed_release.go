//go:build release

package main

import (
	"embed"
	"io/fs"
	"log"
)

// distFS holds the built dashboard, staged into ./dist by `build.ps1 -Release`
// immediately before the compiler runs. The directory is gitignored — it is a
// build artifact, not source.
//
// If it is missing or empty the build fails here rather than producing a
// binary that serves nothing. That is the entire point of the release tag: the
// only way to get a release binary is to have actually built the frontend.
//
//go:embed all:dist
var distFS embed.FS

// spaFS returns an fs.FS rooted at the embedded dist/ directory.
func spaFS() fs.FS {
	sub, err := fs.Sub(distFS, "dist")
	if err != nil {
		log.Printf("embed: dist sub-fs: %v", err)
		return nil
	}
	return sub
}
