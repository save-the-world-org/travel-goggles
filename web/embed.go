// Package web carries the glasses' UI, built by Vite into dist, in the binary.
package web

import "embed"

// Dist is the built app. dist/.gitkeep keeps the directory, and so the Go build, there before the first UI build.
//
//go:embed all:dist
var Dist embed.FS
