// Gocon-graphics is Icon's graphics as a helper of gocon (see
// gocon/ext), with windows on the screen: an Icon system that has it,
// and its manifest gocon-graphics.ext, among its extensions has
// graphics.
//
// If it cannot use the screen (as when it was started by ssh, or on a
// system with no $DISPLAY), it shows nothing, as the helper of
// gocon/graphics does: a program can still draw, and write what it
// drew with WriteImage.  If $GOCON_GRAPHICS_DUMP names a directory, it
// shows nothing either, and writes each window there (see
// graphics.Dump).
package main

import (
	"os"
	"runtime"

	"gocon/ext"
	"gocon/graphics"
	"gocon/graphics/desktop"
)

// GLFW is to be used from the main thread alone.
func init() { runtime.LockOSThread() }

func main() {
	if len(os.Args) == 2 && os.Args[1] == "-manifest" {
		ext.Serve(graphics.New(graphics.Headless{}))
		return
	}
	if dir := os.Getenv("GOCON_GRAPHICS_DUMP"); dir != "" {
		d := graphics.NewDump(dir)
		ext.Serve(graphics.New(d))
		d.Finish()
		return
	}
	d, err := desktop.Open()
	if err != nil {
		ext.Serve(graphics.New(graphics.Headless{}))
		return
	}
	d.Run(func() { ext.Serve(graphics.New(d)) })
}
