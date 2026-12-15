// Package web holds the site's static files (served under /static/) and, in src/, the islands' TypeScript that
// esbuild bundles into static/app.js (go generate ./web).
package web

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
)

//go:generate go run ../tools/buildweb

//go:embed static
var files embed.FS

// Static is the folder of static files.
var Static, _ = fs.Sub(files, "static")

// Versions are the static files' hashes (name: the first 10 hex digits of its SHA-256), for their addresses.
func Versions() map[string]string {
	out := map[string]string{}
	entries, _ := fs.ReadDir(Static, ".")
	for _, e := range entries {
		data, err := fs.ReadFile(Static, e.Name())
		if err != nil {
			continue
		}
		sum := sha256.Sum256(data)
		out[e.Name()] = hex.EncodeToString(sum[:])[:10]
	}
	return out
}
