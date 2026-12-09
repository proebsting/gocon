// Gocon-graphics is Icon's graphics as a helper of gocon (see
// gocon/ext): an Icon system that has it, and its manifest
// gocon-graphics.ext, among its extensions has graphics.
//
// It shows nothing: a program draws, and writes what it drew with
// WriteImage.
package main

import (
	"gocon/ext"
	"gocon/graphics"
)

func main() { ext.Serve(graphics.New(graphics.Headless{})) }
