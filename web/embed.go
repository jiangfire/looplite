// Package web carries the static shell that the LoopLite platform serves.
//
// The shell is deliberately small. It holds a login page and an empty
// landing page; the task board itself is rebuilt later. Because the binary
// must serve the interface on its own, every file of the shell is embedded
// here instead of being read from disk.
package web

import "embed"

var (
	// Files is the embedded static shell. The list must name exactly the
	// files that live next to this one: a missing pattern fails the build,
	// and a file that stays in the tree without being declared is served
	// never.
	//
	//go:embed boot.js boot-theme.js favicon.svg index.html login.html login.js
	Files embed.FS
)
