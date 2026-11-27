//go:build !wasm

package esm

import . "webtyp.com/fmt"

var (
	// ErrUnsupportedConstruct reports a Go language feature forbidden in client ESM packages
	// (unsafe, reflect, map, go, chan, select, generics).
	ErrUnsupportedConstruct = Err("esm", "unsupported Go construct")
	// ErrCompileFailed reports a Go parse or type-check failure before ESM emission.
	ErrCompileFailed = Err("esm", "compile failed")
)
