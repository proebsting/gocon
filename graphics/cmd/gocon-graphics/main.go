// Gocon-graphics is Icon's graphics as a helper of gocon (see
// gocon/ext): an Icon system that has it, and its manifest
// gocon-graphics.ext, among its extensions has graphics.
//
// It shows nothing: a program draws, and writes what it drew with
// WriteImage.  A program that waits for an event ends, with run-time
// error 141.
//
// If $GOCON_GRAPHICS_DUMP names a directory, each window is written
// there as it was when it was closed, or when the program ended:
// name.png, where name is the window's number and its label.  That
// shows what a program drew that writes no image itself.
package main

import (
	"bufio"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"

	"gocon/ext"
	"gocon/graphics"
)

// dumper is a display that shows nothing, and writes each window as a
// file in dir when it is closed.
type dumper struct {
	graphics.Headless
	dir  string
	open map[int]*graphics.Canvas
}

func (d *dumper) Opened(c *graphics.Canvas) { d.open[c.ID()] = c }

func (d *dumper) Closed(c *graphics.Canvas) {
	delete(d.open, c.ID())
	label := strings.Map(func(r rune) rune {
		if r == '/' || r < ' ' {
			return '_'
		}
		return r
	}, c.Label())
	f, err := os.Create(filepath.Join(d.dir, fmt.Sprintf("%d-%s.png", c.ID(), label)))
	if err != nil {
		fmt.Fprintln(os.Stderr, "gocon-graphics:", err)
		return
	}
	defer f.Close()
	w := bufio.NewWriter(f)
	png.Encode(w, c.Image())
	w.Flush()
}

func main() {
	dir := os.Getenv("GOCON_GRAPHICS_DUMP")
	if dir == "" || (len(os.Args) == 2 && os.Args[1] == "-manifest") {
		ext.Serve(graphics.New(graphics.Headless{}))
		return
	}
	d := &dumper{dir: dir, open: map[int]*graphics.Canvas{}}
	ext.Serve(graphics.New(d))
	for _, c := range d.open { // the program has ended
		d.Closed(c)
	}
}
