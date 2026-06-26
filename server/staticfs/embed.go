// Package staticfs exposes the built SPA as an fs.FS.
//
// The embed source lives in this package's dist/ subdirectory rather than
// next to the main package, so that the Go source files (this embed.go in
// particular) are NOT themselves embedded into the binary and served by the
// SPA fallback. Go's //go:embed only sees regular files under the embedded
// directory; placing the source one level up keeps it out of the FS.
//
// The Docker build overlays the freshly built SPA into ./dist/ before
// `go build`. For local development a tiny placeholder index.html lives
// here so the binary still compiles without a prior `npm run build`.
package staticfs

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var distFS embed.FS

// FS returns the SPA root filesystem (the contents of dist/, with the
// "dist/" prefix stripped). Files like assets/index-*.js are served at
// /assets/index-*.js by the HTTP layer.
func FS() fs.FS {
	sub, err := fs.Sub(distFS, "dist")
	if err != nil {
		panic(err)
	}
	return sub
}
