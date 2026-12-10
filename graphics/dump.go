package graphics

import (
	"bufio"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
)

// A Dump is a display that shows nothing, and writes each canvas as a
// PNG file in a directory when it is no longer shown, or when Finish is
// called: id-label.png, where id is its ID.  It shows what a program
// drew that writes no image itself.
type Dump struct {
	Headless
	dir  string
	open map[int]*Canvas
}

// NewDump returns a Dump that writes its files in dir.
func NewDump(dir string) *Dump { return &Dump{dir: dir, open: map[int]*Canvas{}} }

func (d *Dump) Opened(c *Canvas) { d.open[c.ID()] = c }

func (d *Dump) Closed(c *Canvas) {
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

// Finish writes the canvases that are still shown: the program has
// ended.
func (d *Dump) Finish() {
	for _, c := range d.open {
		d.Closed(c)
	}
}
