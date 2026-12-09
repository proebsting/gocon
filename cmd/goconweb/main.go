//go:build js && wasm

// Goconweb is gocon for a page in a browser: the translator and the
// interpreter as WebAssembly, to run in a Web Worker (see web, and
// internal/webworker for what it is asked and answers).
//
//	GOOS=js GOARCH=wasm go build -o web/gocon.wasm ./cmd/goconweb
//
// It has no extensions: graphics/cmd/goconweb is the same with
// graphics, and is what web/build makes for the page.
package main

import "gocon/internal/webworker"

func main() { webworker.Serve(nil, nil) }
