package graphics

import (
	"fmt"
	"image"
	"math"
	"strconv"
	"strings"
	"sync"

	"gocon/ext"
)

// A graphics is the state of Icon's graphics for one program: its
// windows, and the keywords.
type graphics struct {
	display              Display
	ncanvases, ncontexts int
	open                 []*Canvas // the canvases that have open windows

	mu sync.Mutex // guards the events of every canvas: a display adds them from its own goroutines

	current ext.Value // &window: a *window, or nil

	// of the last event
	x, y, row, col, interval int
	control, meta, shift     bool
	last                     *font // the font of the window it came from
	lastLeading              int

	turn  int           // which canvas Active looks at first
	woken chan struct{} // see wake
}

// New returns Icon's graphics as an extension, anew, with its windows
// on the display d.
func New(d Display) *ext.Package {
	g := &graphics{display: d, last: defaultFont(), lastLeading: defaultFont().height(), woken: make(chan struct{}, 1)}
	p := &ext.Package{Name: "gocon-graphics", Funcs: g.funcs(), Keywords: g.keywords(), Features: []string{"graphics"}}
	return p
}

// ---- run-time errors

var messages = map[int]string{
	101: "integer expected or out of range",
	102: "numeric expected",
	103: "string expected",
	109: "string or file expected",
	140: "window expected",
	141: "program terminated by window manager",
	142: "attempt to read/write on closed window",
	143: "malformed event queue",
	144: "window system error",
	145: "bad window attribute",
	146: "incorrect number of arguments to drawing function",
	147: "window attribute cannot be read or written as requested",
	205: "invalid value",
}

// failure is the run-time error n, for the offending value v.
func failure(n int, v ext.Value) error { return ext.Errorf(n, v, "%s", messages[n]) }

// failed is the run-time error n, which has no offending value.
func failed(n int) error { return &ext.Error{Number: n, Message: messages[n]} }

// ---- arguments

// window returns the window that a function is to use, and its other
// arguments: the first argument, if that is a window, and otherwise
// &window.
func (g *graphics) window(args []ext.Value) (*window, []ext.Value, error) {
	if len(args) > 0 {
		if w, ok := args[0].(*window); ok {
			if w.closed {
				return nil, nil, failure(142, w)
			}
			return w, args[1:], nil
		}
	}
	w, ok := g.current.(*window)
	if !ok {
		return nil, nil, failure(140, g.current)
	}
	if w.closed {
		return nil, nil, failure(142, w)
	}
	return w, args, nil
}

// toInt returns v as an integer, as Icon makes one of a number or of a
// string that is a number: what a real has after its point is dropped.
func toInt(v ext.Value) (int, bool) {
	switch x := v.(type) {
	case int:
		return x, true
	case float64:
		if math.IsNaN(x) || math.Abs(x) > 1e15 {
			return 0, false
		}
		return int(x), true
	case string:
		x = strings.TrimSpace(x)
		if n, err := strconv.Atoi(x); err == nil {
			return n, true
		}
		if f, err := strconv.ParseFloat(x, 64); err == nil {
			return toInt(f)
		}
	}
	return 0, false
}

func toFloat(v ext.Value) (float64, bool) {
	switch x := v.(type) {
	case int:
		return float64(x), true
	case float64:
		return x, true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	}
	return 0, false
}

func toString(v ext.Value) (string, bool) {
	if v == nil {
		return "", false
	}
	s, err := ext.String(v, "")
	return s, err == nil
}

// ints returns the arguments as integers; it is run-time error 101 if
// one is not.
func ints(args []ext.Value) ([]int, error) {
	out := make([]int, len(args))
	for i, a := range args {
		n, ok := toInt(a)
		if !ok {
			return nil, failure(101, a)
		}
		out[i] = n
	}
	return out, nil
}

// rectangle returns the rectangle that the four arguments from i say,
// as Icon reads them everywhere: x and y, which are the corner of the
// canvas if they are null or not there, and a width and height, which
// then go to its far edge, and may be negative.  The rectangle has been
// moved by dx and dy.
func (w *window) rectangle(args []ext.Value, i int) (image.Rectangle, error) {
	arg := func(i, dflt int) (int, error) {
		if i >= len(args) || args[i] == nil {
			return dflt, nil
		}
		n, ok := toInt(args[i])
		if !ok {
			return 0, failure(101, args[i])
		}
		return n, nil
	}
	x, err := arg(i, -w.x.dx)
	if err != nil {
		return image.Rectangle{}, err
	}
	y, err := arg(i+1, -w.x.dy)
	if err != nil {
		return image.Rectangle{}, err
	}
	x, y = x+w.x.dx, y+w.x.dy
	width, err := arg(i+2, w.c.width()-x)
	if err != nil {
		return image.Rectangle{}, err
	}
	height, err := arg(i+3, w.c.height()-y)
	if err != nil {
		return image.Rectangle{}, err
	}
	if width < 0 {
		x, width = x+width, -width
	}
	if height < 0 {
		y, height = y+height, -height
	}
	return image.Rect(x, y, x+width, y+height), nil
}

// ---- windows

// openWindow is open(name, "g", attributes...).
func (g *graphics) openWindow(args []ext.Value) ([]ext.Value, error) {
	name, ok := toString(ext.Arg(args, 0))
	if !ok {
		return nil, failure(103, ext.Arg(args, 0))
	}
	g.ncanvases++
	g.ncontexts++
	c := &Canvas{serial: g.ncanvases, label: name, state: "normal", echo: true, g: g, bindings: 1, events: ext.NewList()}
	x := &context{serial: g.ncontexts, fg: colour{name: "black"}, bg: colour{name: "white", r: 255, g: 255, b: 255},
		font: defaultFont(), leading: defaultFont().height(), linestyle: "solid", fillstyle: "solid", drawop: "copy",
		pattern: "black", bits: patterns["black"], gamma: 1}
	w := &window{c: c, x: x}
	c.first = w
	c.img = image.NewRGBA(image.Rect(0, 0, 80*x.font.width(), 12*x.font.height()))
	c.y = x.font.ascent()
	for _, a := range args[min(2, len(args)):] {
		if a == nil {
			continue
		}
		s, ok := toString(a)
		if !ok {
			return nil, failure(109, a)
		}
		name, val, assigns := strings.Cut(s, "=")
		if !assigns {
			return nil, failure(145, a)
		}
		ok, err := g.setAttrib(w, name, val)
		if err != nil {
			return nil, withValue(err, a)
		}
		if !ok {
			return ext.Fail()
		}
	}
	if c.initial == nil {
		w.erase(c.img.Rect)
	}
	c.dirty = c.img.Rect
	g.open = append(g.open, c)
	g.show(c)
	return ext.One(w)
}

// withValue is the run-time error err, with v as its offending value.
func withValue(err error, v ext.Value) error {
	if e, ok := err.(*ext.Error); ok {
		return failure(e.Number, v)
	}
	return err
}

// show has the display show the canvas, or not, as its state says.
func (g *graphics) show(c *Canvas) {
	visible := c.state != "hidden" && c.bindings > 0 && !c.closed
	switch {
	case visible && !c.shown:
		c.shown = true
		g.display.Opened(c)
		c.flush()
	case !visible && c.shown:
		c.shown = false
		g.display.Closed(c)
	}
}

// Close is close(w): the window can no longer be used, and its canvas
// is no longer shown, though other windows have it (those that Clone
// made): they can still draw on it, and read it, as in Icon.
func (w *window) Close() error {
	if !w.closed {
		w.c.closed = true
		w.uncouple()
	}
	return nil
}

// uncouple is Uncouple(w): the window can no longer be used, and its
// canvas is no longer shown if no other window has it.
func (w *window) uncouple() {
	w.closed = true
	c := w.c
	c.flush()
	c.bindings--
	g := c.g
	g.show(c)
	if c.closed || c.bindings == 0 {
		for i, o := range g.open {
			if o == c {
				g.open = append(g.open[:i], g.open[i+1:]...)
				break
			}
		}
	}
}

// erase fills the rectangle with the background, whatever the drawing
// operation.
func (w *window) erase(r image.Rectangle) {
	s := w.shape()
	s.rect(r)
	w.fill(s, w.x.bg)
}

// resize gives the canvas a new size: what it has stays, and what is
// new is the background.
func (w *window) resize(width, height int) bool {
	if width < 1 || height < 1 || width > 16384 || height > 16384 {
		return false
	}
	c := w.c
	if width == c.width() && height == c.height() {
		return true
	}
	old := c.img
	c.img = image.NewRGBA(image.Rect(0, 0, width, height))
	saved := w.x.clipping
	w.x.clipping = false
	w.erase(c.img.Rect)
	w.x.clipping = saved
	for y := 0; y < min(height, old.Rect.Dy()); y++ {
		n := min(width, old.Rect.Dx()) * 4
		copy(c.img.Pix[y*c.img.Stride:][:n], old.Pix[y*old.Stride:][:n])
	}
	c.dirty = c.img.Rect
	if c.shown {
		c.g.display.Changed(c)
		c.dirty = image.Rectangle{}
	}
	return true
}

func (w *window) String() string { return fmt.Sprint(w.Image()) }
