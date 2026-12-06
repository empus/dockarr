// Package web embeds the built single-page app (web/dist) into the binary.
// Run `npm run build` in this directory before `go build` for a real UI.
package web

import "embed"

// Dist holds the Vite build output.
//
//go:embed all:dist
var Dist embed.FS
