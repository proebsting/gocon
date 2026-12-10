package graphics

import (
	"image"
	"time"

	"gocon/ext"
)

// This file is the events of a window.  A canvas has them in a queue,
// in the form that Icon gives a program in the list of Pending: for
// each event, what it is, and two integers that have where it was,
// which keys were held, and how long it was after the one before.

const (
	modControl = 1 << 16
	modMeta    = 1 << 17
	modShift   = 1 << 18
)

// The events of the mouse, as Icon numbers them.
const (
	LeftPress     = -1
	MiddlePress   = -2
	RightPress    = -3
	LeftRelease   = -4
	MiddleRelease = -5
	RightRelease  = -6
	LeftDrag      = -7
	MiddleDrag    = -8
	RightDrag     = -9
	Resize        = -10
)

// Enqueue adds an event to those of the canvas: a Display calls it,
// from any goroutine.  What is a string of one character for a key
// that has one, the number that Icon has for another key (X's number
// for it, as 65361 for the left arrow), or the number of an event of
// the mouse.  (x, y) is where the mouse was.
func (c *Canvas) Enqueue(what any, x, y int, control, meta, shift bool) {
	g := c.g
	g.mu.Lock()
	defer g.mu.Unlock()
	now := time.Now()
	interval := 0
	if !c.lastEvent.IsZero() {
		interval = int(now.Sub(c.lastEvent).Milliseconds())
	}
	c.lastEvent = now
	// the interval is twelve bits, and three more that say how many
	// times to multiply it by sixteen
	scale := 0
	for interval >= 0x1000 {
		interval >>= 4
		scale += 0x1000
	}
	mods := 0
	if control {
		mods |= modControl
	}
	if meta {
		mods |= modMeta
	}
	if shift {
		mods |= modShift
	}
	c.arrived = append(c.arrived, what, mods|x&0xFFFF, (interval+scale)<<16|y&0xFFFF)
	c.pointerx, c.pointery = x, y
	g.wake()
}

// Resized tells the canvas that the user has made its window a new
// size: a Display calls it, from any goroutine, if the canvas is
// Resizable.  The program is given a &resize event, and the canvas is
// made the size when the program next looks at its events.
func (c *Canvas) Resized(width, height int) {
	if width < 1 || height < 1 {
		return
	}
	c.g.mu.Lock()
	c.newSize = image.Pt(width, height)
	c.g.mu.Unlock()
	c.Enqueue(Resize, width, height, false, false, false)
}

// Gone tells the canvas that the user has closed its window: a Display
// calls it, from any goroutine.  The program ends when it next waits
// for an event, as Icon's does.
func (c *Canvas) Gone() {
	c.g.mu.Lock()
	c.gone = true
	c.g.mu.Unlock()
	c.g.wake()
}

// wake is how a program that waits for an event (see wait) is told that
// one has arrived.
func (g *graphics) wake() {
	select {
	case g.woken <- struct{}{}:
	default:
	}
}

// pending returns the events that are pending for the canvas, after
// those that have arrived have been put with them.
func (c *Canvas) pending() []ext.Value {
	c.g.mu.Lock()
	arrived, size := c.arrived, c.newSize
	c.arrived, c.newSize = nil, image.Point{}
	c.g.mu.Unlock()
	if size != (image.Point{}) && !c.closed {
		// the user has made the window a new size: the canvas is
		// made that size as its event is seen, as in Icon
		c.first.resize(size.X, size.Y)
	}
	q := c.events.Get()
	if len(arrived) > 0 {
		q = append(q, arrived...)
		c.events.Set(q)
	}
	return q
}

// wait waits until an event has arrived for the canvas, or for any if
// it is nil.  It is an error if none can.
func (g *graphics) wait(c *Canvas) error {
	for {
		g.mu.Lock()
		any, gone := false, c != nil && c.gone
		for _, o := range g.open {
			any = any || (c == nil || o == c) && len(o.arrived) > 0
		}
		g.mu.Unlock()
		switch {
		case any:
			return nil
		case gone || !g.display.Interactive():
			return failed(141)
		}
		<-g.woken
	}
}

// event is Event(w): the next event of the window, which it waits for.
// The keywords are then those of the event.
func (g *graphics) event(w *window) (ext.Value, error) {
	c := w.c
	c.flush()
	q := c.pending()
	for len(q) == 0 {
		if err := g.wait(c); err != nil {
			return nil, err
		}
		q = c.pending()
	}
	if len(q) < 3 {
		return nil, failed(143)
	}
	what := q[0]
	xword, ok1 := q[1].(int)
	yword, ok2 := q[2].(int)
	if !ok1 || !ok2 {
		return nil, failed(143)
	}
	c.events.Set(q[3:])
	signed := func(n int) int {
		n &= 0xFFFF
		if n >= 0x8000 {
			n -= 0x10000
		}
		return n
	}
	g.x, g.y = signed(xword)-w.x.dx, signed(yword)-w.x.dy
	g.col, g.row = 1+w.xToCol(g.x), w.yToRow(g.y)
	g.control, g.meta, g.shift = xword&modControl != 0, xword&modMeta != 0, xword&modShift != 0
	g.interval = (yword >> 16 & 0xFFF) << (4 * (yword >> 28 & 7))
	g.last, g.lastLeading = w.x.font, w.x.leading
	return what, nil
}

// key is the next event of the window that is a key: the others are
// dropped.  It is an error if none can come.
func (g *graphics) key(w *window) (string, error) {
	for {
		e, err := g.event(w)
		if err != nil {
			return "", err
		}
		if s, ok := e.(string); ok {
			return s, nil
		}
	}
}

// keywords are the keywords of graphics.
func (g *graphics) keywords() map[string]ext.Keyword {
	integer := func(p *int, also func()) ext.Keyword {
		return ext.Keyword{
			Get: func() ([]ext.Value, error) { return ext.One(*p) },
			Set: func(v ext.Value) error {
				n, ok := v.(int)
				if !ok {
					return failure(101, v)
				}
				*p = n
				also()
				return nil
			},
		}
	}
	held := func(p *bool) ext.Keyword {
		return ext.Keyword{Get: func() ([]ext.Value, error) {
			if *p {
				return ext.One(nil)
			}
			return ext.Fail()
		}}
	}
	// &x and &col are one place, and so are &y and &row: to assign to
	// one changes the other, by the font of the window of the last event
	return map[string]ext.Keyword{
		"window": {
			Get: func() ([]ext.Value, error) { return ext.One(g.current) },
			Set: func(v ext.Value) error {
				if _, ok := v.(*window); !ok && v != nil {
					return failure(140, v)
				}
				g.current = v
				return nil
			},
		},
		"x":        integer(&g.x, func() { g.col = 1 + g.x/g.last.width() }),
		"y":        integer(&g.y, func() { g.row = g.y/g.lastLeading + 1 }),
		"col":      integer(&g.col, func() { g.x = (g.col - 1) * g.last.width() }),
		"row":      integer(&g.row, func() { g.y = (g.row-1)*g.lastLeading + g.last.ascent() }),
		"interval": {Get: func() ([]ext.Value, error) { return ext.One(g.interval) }},
		"control":  held(&g.control),
		"meta":     held(&g.meta),
		"shift":    held(&g.shift),
	}
}
