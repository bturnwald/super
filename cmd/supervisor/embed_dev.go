//go:build !release

package main

import "io/fs"

// Development builds do not embed the dashboard.
//
// The previous arrangement embedded a committed placeholder page so that
// `go build` always had something to point `//go:embed` at. That made a plain
// `.\build.ps1` produce a binary that looked complete, served the API
// correctly, and showed "production build placeholder" to whoever opened it —
// a failure with no symptom until someone else hit it.
//
// Splitting on a build tag makes the two cases impossible to confuse. A dev
// build has no SPA at all (Vite serves it at :5174, which is how development
// works anyway), and a release build fails to compile unless web/dist has been
// staged into ./dist. See embed_release.go and build.ps1 -Release.
func spaFS() fs.FS { return nil }
