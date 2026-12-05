// Package web carries the static shell that the LoopLite platform serves.
//
// The shell is a small single-page app with no build step: the work order
// board, the requirement pool, the resource repository and the manual gate,
// all reading the public HTTP contract. Because the binary must serve the
// interface on its own, every file of the shell is embedded here instead of
// being read from disk.
package web

import "embed"

var (
	// Files is the embedded static shell. The list must name exactly the
	// files that live next to this one: a missing pattern fails the build,
	// and a file that stays in the tree without being declared is served
	// never.
	//
	//go:embed app.css app.js boot.js boot-theme.js favicon.svg index.html login.html login.js
	Files embed.FS
)
