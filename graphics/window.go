// Package graphics is Icon's graphics, as an extension of gocon (see
// gocon/ext): windows, and the functions and keywords that Icon has for
// them.
//
// The package draws for itself, into an image in memory, so that every
// pixel is what Icon's programs expect whatever shows the image, and
// so that a window can be drawn, and written as a file, with nothing
// to show it.  What does show it is a Display.
package graphics

import (
	"fmt"
	"image"
	"time"

	"gocon/ext"
)

// A Canvas is what Icon calls a canvas: the pixels of a window, its
// text cursor and its events.  A Display shows one.
type Canvas struct {
	serial int
	img    *image.RGBA
	label  string
	state  string // the attribute canvas: "normal", "hidden", ...
	shown  bool   // the display has it
	closed bool   // a window of it was closed: it is shown no more

	x, y               int // where text is written next: the left end of the baseline
	echo, cursor, ceol bool
	resize             bool
	posx, posy         int
	pointerx, pointery int
	bindings           int     // the windows that have the canvas and are open
	first              *window // the window that it was opened as

	// The events that are pending are a list that the program has too,
	// and may change, as Icon has it: for each event, what it is and
	// two integers.  Those that the display has added since the program
	// last called are in arrived, which g.mu guards with gone and
	// lastEvent.
	events    *ext.List
	arrived   []any
	gone      bool        // the user closed it
	newSize   image.Point // the size the user made it, if not zero
	lastEvent time.Time

	initial *image.RGBA     // the attribute image, while the window is opened
	dirty   image.Rectangle // what has changed since the display last took it
	flushed time.Time
	g       *graphics
}

// Image returns the pixels of the canvas.  A Display reads them, in
// Opened and Changed only.
func (c *Canvas) Image() *image.RGBA { return c.img }

// Label returns the label of the window.
func (c *Canvas) Label() string { return c.label }

// Resizable reports whether the user may make the window a new size:
// whether its attribute resize is on.
func (c *Canvas) Resizable() bool { return c.resize }

// ID returns a number that this canvas alone has.
func (c *Canvas) ID() int { return c.serial }

// Dirty returns the rectangle of the pixels that have changed since it
// was last called.
func (c *Canvas) Dirty() image.Rectangle {
	r := c.dirty
	c.dirty = image.Rectangle{}
	return r
}

// A context is what Icon calls a graphics context: how things are
// drawn.
type context struct {
	serial    int
	fg, bg    colour
	reverse   bool // the attribute reverse: fg and bg have been exchanged
	font      *font
	leading   int
	dx, dy    int
	clipping  bool
	clip      image.Rectangle // if clipping, as it was given: not yet moved by dx, dy
	linewidth int
	linestyle string // "solid", "dashed" or "striped"
	fillstyle string // "solid", "masked" or "textured"
	drawop    string
	pattern   string
	bits      *pattern
	gamma     float64
}

// A colour is a colour of a context: as the program named it, and as
// it is on the screen.
type colour struct {
	name    string
	r, g, b uint8
}

// A window is a value of Icon's type window: a canvas with a context.
// It is an ext.Object, and can be written, read and closed as a file
// can.
type window struct {
	c      *Canvas
	x      *context
	closed bool
}

func (w *window) Type() string { return "window" }

func (w *window) Image() string {
	return fmt.Sprintf("window_%d:%d(%s)", w.c.serial, w.x.serial, w.c.label)
}

func (c *Canvas) width() int  { return c.img.Rect.Dx() }
func (c *Canvas) height() int { return c.img.Rect.Dy() }

// touched notes that the pixels of r have changed.  The display is told
// at once if it has not been for a while, so that a program that draws
// and never waits is seen to.
func (c *Canvas) touched(r image.Rectangle) {
	c.dirty = c.dirty.Union(r.Intersect(c.img.Rect))
	if c.shown && time.Since(c.flushed) > 40*time.Millisecond {
		c.flush()
	}
}

// flush has the display show what has changed.
func (c *Canvas) flush() {
	if c.shown && !c.dirty.Empty() {
		c.g.display.Changed(c)
	}
	c.dirty = image.Rectangle{}
	c.flushed = time.Now()
}

// A Display shows canvases, and gives them the events of the user (see
// Canvas.Enqueue and Canvas.Gone).  Its methods are called one at a
// time, from the goroutine that the Icon program's calls come on.
type Display interface {
	// Opened is called when a canvas is to be seen, and Closed when it
	// no longer is.
	Opened(c *Canvas)
	Closed(c *Canvas)
	// Changed is called when the pixels of c.Dirty(), or the size, the
	// label or whether it is Resizable, have changed.
	Changed(c *Canvas)
	// Interactive reports whether events can come.  If they cannot, a
	// program that waits for one ends with run-time error 141, as it
	// would if its window were closed.
	Interactive() bool
	// Size is the size of the screen.
	Size() (width, height int)
	// Poll is called when the program asks whether there are events,
	// without waiting for one: a display that must be given a moment
	// to receive them takes it.
	Poll()
}

// Headless is a Display that shows nothing: the program draws, and can
// write what it drew to a file with WriteImage.
type Headless struct{}

func (Headless) Opened(*Canvas)    {}
func (Headless) Closed(*Canvas)    {}
func (Headless) Changed(*Canvas)   {}
func (Headless) Interactive() bool { return false }
func (Headless) Size() (int, int)  { return 1920, 1080 }
func (Headless) Poll()             {}
