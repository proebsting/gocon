// Gocon-graphics is Icon's graphics as a helper of gocon (see
// gocon/ext): an Icon system that has it, and its manifest
// gocon-graphics.ext, among its extensions has graphics.
//
// This one shows nothing: a program draws, and writes what it drew with
// WriteImage.  A program that waits for an event ends, with run-time
// error 141.  (The one of gocon/graphics/desktop shows windows.)
//
// If $GOCON_GRAPHICS_DUMP names a directory, each window is written
// there as it was when it was closed, or when the program ended (see
// graphics.Dump).
package main

import (
	"os"

	"gocon/ext"
	"gocon/graphics"
)

func main() {
	dir := os.Getenv("GOCON_GRAPHICS_DUMP")
	if dir == "" || (len(os.Args) == 2 && os.Args[1] == "-manifest") {
		ext.Serve(graphics.New(graphics.Headless{}))
		return
	}
	d := graphics.NewDump(dir)
	ext.Serve(graphics.New(d))
	d.Finish()
}
