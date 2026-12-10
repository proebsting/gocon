package graphics

import (
	"fmt"
	"image"
	"math"

	"gocon/ext"
)

// This file is Icon's graphics functions: what each takes and gives is
// as Icon's fwindow.r has it.  Every function that draws takes the
// window as its first argument, or uses &window if it is given none.

// A drawing is a function that has been given its window and its
// other arguments.  Most give the window as their result.
type drawing func(w *window, args []ext.Value) ([]ext.Value, error)

// funcs are the functions of graphics.
func (g *graphics) funcs() map[string]ext.Func {
	// on makes a function of a drawing
	on := func(f drawing) ext.Func {
		return func(args []ext.Value) ([]ext.Value, error) {
			w, rest, err := g.window(args)
			if err != nil {
				return nil, err
			}
			return f(w, rest)
		}
	}
	nothing := func(w *window, args []ext.Value) ([]ext.Value, error) { return ext.One(w) }
	flush := func(w *window, args []ext.Value) ([]ext.Value, error) { w.c.flush(); return ext.One(w) }
	fails := func(w *window, args []ext.Value) ([]ext.Value, error) { return ext.Fail() }

	return map[string]ext.Func{
		"open(g)": g.openWindow,
		"open(x)": g.openWindow,

		"Active":        g.active,
		"Alert":         on(nothing),
		"Bg":            on(func(w *window, a []ext.Value) ([]ext.Value, error) { return w.colourOf(&w.x.bg, a) }),
		"Fg":            on(func(w *window, a []ext.Value) ([]ext.Value, error) { return w.colourOf(&w.x.fg, a) }),
		"Clip":          on(clip),
		"Clone":         on(g.clone),
		"Color":         on(fails), // (there are no colours that can be changed)
		"NewColor":      on(fails),
		"FreeColor":     on(nothing),
		"ColorValue":    colorValue,
		"CopyArea":      on(copyArea),
		"Couple":        g.couple,
		"Uncouple":      uncouple,
		"DrawArc":       on(func(w *window, a []ext.Value) ([]ext.Value, error) { return arcs(w, a, false) }),
		"FillArc":       on(func(w *window, a []ext.Value) ([]ext.Value, error) { return arcs(w, a, true) }),
		"DrawCircle":    on(func(w *window, a []ext.Value) ([]ext.Value, error) { return circles(w, a, false) }),
		"FillCircle":    on(func(w *window, a []ext.Value) ([]ext.Value, error) { return circles(w, a, true) }),
		"DrawCurve":     on(drawCurve),
		"DrawImage":     on(drawImage),
		"DrawLine":      on(drawLine),
		"DrawPoint":     on(drawPoint),
		"DrawPolygon":   on(drawPolygon),
		"FillPolygon":   on(fillPolygon),
		"DrawRectangle": on(func(w *window, a []ext.Value) ([]ext.Value, error) { return rectangles(w, a, w.outline) }),
		"FillRectangle": on(func(w *window, a []ext.Value) ([]ext.Value, error) { return rectangles(w, a, w.filled) }),
		"EraseArea":     on(func(w *window, a []ext.Value) ([]ext.Value, error) { return rectangles(w, a, w.erase) }),
		"DrawSegment":   on(drawSegment),
		"DrawString":    on(drawString),
		"Event": on(func(w *window, a []ext.Value) ([]ext.Value, error) {
			e, err := g.event(w)
			if err != nil {
				return nil, err
			}
			return ext.One(e)
		}),
		"Font":         on(setFont),
		"GotoRC":       on(gotoRC),
		"GotoXY":       on(gotoXY),
		"Lower":        on(nothing),
		"Raise":        on(nothing),
		"PaletteChars": paletteCharsOf,
		"PaletteColor": paletteColorOf,
		"PaletteKey":   paletteKeyOf,
		"Pattern":      on(setPatternOf),
		"Pending":      on(g.pending),
		"Pixel":        on(pixel),
		"QueryPointer": g.queryPointer,
		"ReadImage":    on(readImage),
		"TextWidth":    on(textWidth),
		"WAttrib":      g.wattrib,
		"WDefault":     on(fails),
		"WFlush":       on(flush),
		"WSync": func(args []ext.Value) ([]ext.Value, error) {
			switch w := ext.Arg(args, 0).(type) {
			case nil:
			case *window:
				w.c.flush()
			default:
				return nil, failure(140, w)
			}
			return ext.One(ext.Arg(args, 0))
		},
		"WriteImage": on(writeImage),
	}
}

// multiple reports that the arguments are in groups of n: it is
// run-time error 146 if they are not, or if there is none.
func multiple(args []ext.Value, n int) error {
	if len(args) == 0 || len(args)%n != 0 {
		return failed(146)
	}
	return nil
}

// points returns the arguments, which are x and y by turns, as points
// that have been moved by dx and dy.
func (w *window) points(args []ext.Value) ([]image.Point, error) {
	if err := multiple(args, 2); err != nil {
		return nil, err
	}
	n, err := ints(args)
	if err != nil {
		return nil, err
	}
	pts := make([]image.Point, len(n)/2)
	for i := range pts {
		pts[i] = image.Pt(n[2*i]+w.x.dx, n[2*i+1]+w.x.dy)
	}
	return pts, nil
}

func drawLine(w *window, args []ext.Value) ([]ext.Value, error) {
	pts, err := w.points(args)
	if err != nil {
		return nil, err
	}
	w.lines(pts)
	return ext.One(w)
}

func drawPolygon(w *window, args []ext.Value) ([]ext.Value, error) {
	pts, err := w.points(args)
	if err != nil {
		return nil, err
	}
	w.lines(append([]image.Point{pts[len(pts)-1]}, pts...))
	return ext.One(w)
}

func drawSegment(w *window, args []ext.Value) ([]ext.Value, error) {
	if err := multiple(args, 4); err != nil {
		return nil, err
	}
	pts, err := w.points(args)
	if err != nil {
		return nil, err
	}
	for i := 0; i < len(pts); i += 2 {
		w.lines(pts[i : i+2])
	}
	return ext.One(w)
}

func drawPoint(w *window, args []ext.Value) ([]ext.Value, error) {
	pts, err := w.points(args)
	if err != nil {
		return nil, err
	}
	s := w.shape()
	for _, p := range pts {
		s.set(p.X, p.Y)
	}
	w.draw(s)
	return ext.One(w)
}

func fillPolygon(w *window, args []ext.Value) ([]ext.Value, error) {
	pts, err := w.points(args)
	if err != nil {
		return nil, err
	}
	corners := make([]point, len(pts))
	for i, p := range pts {
		// a corner is at the centre of its pixel, as in X
		corners[i] = point{float64(p.X) + 0.5, float64(p.Y) + 0.5}
	}
	s := w.shape()
	s.polygon(corners)
	w.draw(s)
	return ext.One(w)
}

// drawCurve is DrawCurve: a smooth curve through the points, which is
// closed if the first is the last.  It is Icon's own curve, a
// Catmull-Rom spline that is drawn as short lines.
func drawCurve(w *window, args []ext.Value) ([]ext.Value, error) {
	pts, err := w.points(args)
	if err != nil {
		return nil, err
	}
	n := len(pts)
	if n < 3 {
		w.lines(pts)
		return ext.One(w)
	}
	// a point before the first and one after the last, which say how
	// the curve leaves and arrives
	p := make([]image.Point, 0, n+2)
	if pts[0] == pts[n-1] {
		p = append(append(append(p, pts[n-2]), pts...), pts[1])
	} else {
		p = append(append(append(p, pts[0]), pts...), pts[n-1])
	}
	// The curve between each two points is drawn as lines of its own,
	// as Icon draws it.
	for i := 3; i < len(p); i++ {
		x := func(j int) float32 { return float32(p[j].X) }
		y := func(j int) float32 { return float32(p[j].Y) }
		ax := x(i) - 3*x(i-1) + 3*x(i-2) - x(i-3)
		ay := y(i) - 3*y(i-1) + 3*y(i-2) - y(i-3)
		bx := 2*x(i-3) - 5*x(i-2) + 4*x(i-1) - x(i)
		by := 2*y(i-3) - 5*y(i-2) + 4*y(i-1) - y(i)
		steps := max(abs(p[i-1].X-p[i-2].X), abs(p[i-1].Y-p[i-2].Y)) + 10
		step := 1 / float32(steps)
		step2 := step * step
		step3 := step * step2
		px, py := x(i-2), y(i-2)
		dx := (step3*0.5)*ax + (step2*0.5)*bx + (step*0.5)*(x(i-1)-x(i-3))
		dy := (step3*0.5)*ay + (step2*0.5)*by + (step*0.5)*(y(i-1)-y(i-3))
		d2x, d2y := (step3*3)*ax+step2*bx, (step3*3)*ay+step2*by
		d3x, d3y := (step3*3)*ax, (step3*3)*ay
		curve := []image.Point{p[i-2]}
		for range steps {
			px, py = px+dx, py+dy
			dx, dy = dx+d2x, dy+d2y
			d2x, d2y = d2x+d3x, d2y+d3y
			curve = append(curve, image.Pt(int(px), int(py)))
		}
		w.lines(curve)
	}
	return ext.One(w)
}

func drawString(w *window, args []ext.Value) ([]ext.Value, error) {
	if err := multiple(args, 3); err != nil {
		return nil, err
	}
	for i := 0; i < len(args); i += 3 {
		x, ok := toInt(args[i])
		if !ok {
			return nil, failure(101, args[i])
		}
		y, ok := toInt(args[i+1])
		if !ok {
			return nil, failure(101, args[i+1])
		}
		str, ok := toString(args[i+2])
		if !ok {
			return nil, failure(103, args[i+2])
		}
		s := w.shape()
		s.glyphs(w.x.font, x+w.x.dx, y+w.x.dy, str)
		w.draw(s)
	}
	return ext.One(w)
}

// outline draws the edge of a rectangle, which has pixels one further
// right and one further down than the rectangle that is filled.
func (w *window) outline(r image.Rectangle) {
	w.lines([]image.Point{r.Min, {r.Max.X, r.Min.Y}, r.Max, {r.Min.X, r.Max.Y}, r.Min})
}

func (w *window) filled(r image.Rectangle) {
	s := w.shape()
	s.rect(r)
	w.draw(s)
}

// rectangles does each to the rectangles of the arguments, which are
// four for each: with no arguments, there is one rectangle, all of the
// canvas.
func rectangles(w *window, args []ext.Value, each func(image.Rectangle)) ([]ext.Value, error) {
	for i := 0; i < len(args) || i == 0; i += 4 {
		r, err := w.rectangle(args, i)
		if err != nil {
			return nil, err
		}
		each(r)
	}
	return ext.One(w)
}

// arcs is DrawArc and FillArc: for each six arguments, an arc of the
// ellipse in a rectangle, from an angle (0 if it is not given) for an
// angle (all the way round).
func arcs(w *window, args []ext.Value, filled bool) ([]ext.Value, error) {
	for i := 0; i < len(args) || i == 0; i += 6 {
		r, err := w.rectangle(args, i)
		if err != nil {
			return nil, err
		}
		a1, a2 := 0.0, 2*math.Pi
		if v := ext.Arg(args, i+4); v != nil {
			f, ok := toFloat(v)
			if !ok {
				return nil, failure(102, v)
			}
			a1 = math.Mod(f, 2*math.Pi)
		}
		if v := ext.Arg(args, i+5); v != nil {
			f, ok := toFloat(v)
			if !ok {
				return nil, failure(102, v)
			}
			if math.Abs(f) > 3*math.Pi {
				return nil, failure(101, v)
			}
			a2 = f
		}
		if math.Abs(a2) >= 2*math.Pi {
			a2 = 2 * math.Pi
		} else if a2 < 0 {
			a1, a2 = a1+a2, -a2
		}
		w.arc(r, a1, a2, filled)
	}
	return ext.One(w)
}

// circles is DrawCircle and FillCircle: for each five arguments, a
// circle about (x, y) of radius r, or the arc of it from an angle for
// an angle.
func circles(w *window, args []ext.Value, filled bool) ([]ext.Value, error) {
	for i := 0; i < len(args); i += 5 {
		if i+2 >= len(args) {
			return nil, failed(146)
		}
		var v [5]float64
		v[4] = 2 * math.Pi
		for j := range v {
			a := ext.Arg(args, i+j)
			if a == nil && j >= 3 {
				continue
			}
			f, ok := toFloat(a)
			if !ok {
				return nil, failure(102, a)
			}
			v[j] = f
		}
		x, y, r, theta, alpha := v[0], v[1], v[2], v[3], v[4]
		if r < 0 {
			r, theta = -r, theta+math.Pi
		}
		if alpha < 0 {
			theta, alpha = theta+alpha, -alpha
		}
		// (the corner and the size are whole numbers, as they are for X)
		left, top := int(x+float64(w.x.dx)-r), int(y+float64(w.x.dy)-r)
		size := int(2 * r)
		w.arc(image.Rect(left, top, left+size, top+size), theta, alpha, filled)
	}
	return ext.One(w)
}

func clip(w *window, args []ext.Value) ([]ext.Value, error) {
	if len(args) == 0 {
		w.x.clipping = false
		return ext.One(w)
	}
	r, err := w.rectangle(args, 0)
	if err != nil {
		return nil, err
	}
	w.x.clipping, w.x.clip = true, r
	return ext.One(w)
}

// colourOf is Fg or Bg: it makes the first argument the colour, if
// there is one, and fails if that is not a colour; the result is the
// colour's name.
func (w *window) colourOf(c *colour, args []ext.Value) ([]ext.Value, error) {
	if len(args) > 0 {
		if _, isInt := args[0].(int); isInt {
			return ext.Fail() // (a colour that can be changed, of which there are none)
		}
		name, ok := toString(args[0])
		if !ok {
			return nil, failure(103, args[0])
		}
		if !w.setColour(c, name) {
			return ext.Fail()
		}
	}
	return ext.One(c.name)
}

func setFont(w *window, args []ext.Value) ([]ext.Value, error) {
	if len(args) > 0 {
		name, ok := toString(args[0])
		if !ok {
			return nil, failure(103, args[0])
		}
		f, ok := parseFont(name)
		if !ok {
			return ext.Fail()
		}
		w.x.font, w.x.leading = f, f.height()
	}
	return ext.One(w.x.font.name)
}

func setPatternOf(w *window, args []ext.Value) ([]ext.Value, error) {
	s, ok := toString(ext.Arg(args, 0))
	if !ok {
		return nil, failure(103, nil)
	}
	ok, err := w.setPattern(s)
	if err != nil {
		return nil, withValue(err, s)
	}
	if !ok {
		return ext.Fail()
	}
	return ext.One(w)
}

// clone is Clone(w, attributes...): a window on the same canvas, with
// a context of its own that begins as a copy of w's, or of that of a
// second window if one is given.
func (g *graphics) clone(w *window, args []ext.Value) ([]ext.Value, error) {
	from := w
	if other, ok := ext.Arg(args, 0).(*window); ok {
		if other.closed {
			return nil, failure(142, other)
		}
		from, args = other, args[1:]
	}
	x := *from.x
	g.ncontexts++
	x.serial = g.ncontexts
	n := &window{c: w.c, x: &x}
	for _, a := range args {
		if a == nil {
			continue
		}
		s, ok := toString(a)
		if !ok {
			return nil, failure(109, a)
		}
		name, val, assigns := cut(s)
		if !assigns {
			continue
		}
		ok, err := g.setAttrib(n, name, val)
		if err != nil {
			return nil, withValue(err, a)
		}
		if !ok {
			return ext.Fail()
		}
	}
	w.c.bindings++
	return ext.One(n)
}

func cut(s string) (name, val string, found bool) {
	for i := 0; i < len(s); i++ {
		if s[i] == '=' {
			return s[:i], s[i+1:], true
		}
	}
	return s, "", false
}

// couple is Couple(w1, w2): a window that has the canvas of w1 and the
// context of w2, which the two then share.
func (g *graphics) couple(args []ext.Value) ([]ext.Value, error) {
	w1, ok := ext.Arg(args, 0).(*window)
	if !ok {
		return nil, failure(140, ext.Arg(args, 0))
	}
	w2, ok := ext.Arg(args, 1).(*window)
	if !ok {
		return nil, failure(140, ext.Arg(args, 1))
	}
	w1.c.bindings++
	return ext.One(&window{c: w1.c, x: w2.x})
}

func uncouple(args []ext.Value) ([]ext.Value, error) {
	w, ok := ext.Arg(args, 0).(*window)
	if !ok {
		return nil, failure(140, ext.Arg(args, 0))
	}
	if w.closed {
		return nil, failure(142, w)
	}
	w.uncouple()
	return ext.One(w)
}

func copyArea(w *window, args []ext.Value) ([]ext.Value, error) {
	to := w
	if other, ok := ext.Arg(args, 0).(*window); ok {
		if other.closed {
			return nil, failure(142, other)
		}
		to, args = other, args[1:]
	}
	r, err := w.rectangle(args, 0)
	if err != nil {
		return nil, err
	}
	// where it goes: x2 and y2, which are the corner of the canvas if
	// they are not given
	at, err := to.rectangle(args[:min(len(args), 6)], 4)
	if err != nil {
		return nil, err
	}
	w.copyArea(to, r, at.Min.X, at.Min.Y)
	return ext.One(w)
}

func drawImage(w *window, args []ext.Value) ([]ext.Value, error) {
	at, err := w.rectangle(args[:min(len(args), 2)], 0)
	if err != nil {
		return nil, err
	}
	if len(args) < 3 {
		return nil, failed(103)
	}
	s, ok := toString(args[2])
	if !ok {
		return nil, failure(103, args[2])
	}
	return w.drawImage(at.Min.X, at.Min.Y, s)
}

func readImage(w *window, args []ext.Value) ([]ext.Value, error) {
	name, ok := toString(ext.Arg(args, 0))
	if !ok {
		return nil, failure(103, ext.Arg(args, 0))
	}
	at, err := w.rectangle(args[min(len(args), 1):min(len(args), 3)], 0)
	if err != nil {
		return nil, err
	}
	pal := 0
	if p := ext.Arg(args, 3); p != nil {
		s, ok := toString(p)
		if !ok {
			return nil, failure(103, p)
		}
		if pal = palNum(s); pal == 0 {
			return ext.Fail()
		}
	}
	img, rerr := readImageFile(name)
	if rerr != nil {
		return ext.Fail()
	}
	if pal != 0 {
		img = inPalette(img, pal)
	}
	w.putImage(img, at.Min.X, at.Min.Y)
	return ext.One(nil)
}

// inPalette returns the image with each pixel the colour of the
// palette that is nearest to it.
func inPalette(img image.Image, pal int) image.Image {
	b := img.Bounds()
	out := image.NewRGBA(b)
	entries := palSetup(pal)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, a := img.At(x, y).RGBA()
			if a < 0x8000 {
				continue
			}
			e := entries[rgbKey(pal, float64(r)/65535, float64(g)/65535, float64(bl)/65535)]
			p := out.Pix[out.PixOffset(x, y):]
			p[0], p[1], p[2], p[3] = uint8(e.r>>8), uint8(e.g>>8), uint8(e.b>>8), 0xFF
		}
	}
	return out
}

func writeImage(w *window, args []ext.Value) ([]ext.Value, error) {
	name, ok := toString(ext.Arg(args, 0))
	if !ok {
		return nil, failure(103, ext.Arg(args, 0))
	}
	r, err := w.rectangle(args[min(len(args), 1):], 0)
	if err != nil {
		return nil, err
	}
	r = r.Intersect(w.c.img.Rect)
	if r.Empty() || !w.writeImage(name, r) {
		return ext.Fail()
	}
	return ext.One(w)
}

func pixel(w *window, args []ext.Value) ([]ext.Value, error) {
	r, err := w.rectangle(args, 0)
	if err != nil {
		return nil, err
	}
	return w.pixels(r), nil
}

func textWidth(w *window, args []ext.Value) ([]ext.Value, error) {
	s, ok := toString(ext.Arg(args, 0))
	if !ok {
		return nil, failure(103, ext.Arg(args, 0))
	}
	return ext.One(w.x.font.textWidth(s))
}

func gotoRC(w *window, args []ext.Value) ([]ext.Value, error) {
	n, err := ints(args[:min(len(args), 2)])
	if err != nil {
		return nil, err
	}
	n = append(n, 1, 1)
	if len(args) < 2 {
		n[1] = 1
	}
	w.c.y, w.c.x = w.rowToY(n[0])+w.x.dy, w.colToX(n[1])+w.x.dx
	return ext.One(w)
}

func gotoXY(w *window, args []ext.Value) ([]ext.Value, error) {
	n, err := ints(args[:min(len(args), 2)])
	if err != nil {
		return nil, err
	}
	n = append(n, 0, 0)
	if len(args) < 2 {
		n[1] = 0
	}
	w.c.x, w.c.y = n[0]+w.x.dx, n[1]+w.x.dy
	return ext.One(w)
}

// pending is Pending(w, x...): the list of the events that are
// pending, after the arguments have been added to it.  The list is the
// one that Event takes events from: the program may change it.
func (g *graphics) pending(w *window, args []ext.Value) ([]ext.Value, error) {
	c := w.c
	c.flush()
	g.display.Poll()
	g.mu.Lock()
	gone := c.gone
	g.mu.Unlock()
	if gone {
		return nil, failed(141)
	}
	q := c.pending()
	if len(args) > 0 {
		c.events.Set(append(q, args...))
	}
	return ext.One(c.events)
}

// active is Active(): a window that has an event pending, which it
// waits for.  It fails if there are no windows.
func (g *graphics) active(args []ext.Value) ([]ext.Value, error) {
	if len(g.open) == 0 {
		return ext.Fail()
	}
	for {
		for i := range g.open {
			c := g.open[(g.turn+i)%len(g.open)]
			c.flush()
			if len(c.pending()) > 0 {
				g.turn = (g.turn + i + 1) % len(g.open)
				return ext.One(c.first)
			}
		}
		if err := g.wait(nil); err != nil {
			return nil, err
		}
	}
}

// queryPointer is QueryPointer(w): where the mouse is, x and then y.
func (g *graphics) queryPointer(args []ext.Value) ([]ext.Value, error) {
	w, ok := ext.Arg(args, 0).(*window)
	if !ok {
		if ext.Arg(args, 0) != nil {
			return nil, failure(140, ext.Arg(args, 0))
		}
		return []ext.Value{0, 0}, nil
	}
	return []ext.Value{w.c.pointerx, w.c.pointery}, nil
}

// ---- colours and palettes, which need no window

// skipWindow drops a window that is the first argument.
func skipWindow(args []ext.Value) []ext.Value {
	if len(args) > 0 {
		if _, ok := args[0].(*window); ok {
			return args[1:]
		}
	}
	return args
}

func colorValue(args []ext.Value) ([]ext.Value, error) {
	args = skipWindow(args)
	if len(args) == 0 {
		return nil, failed(103)
	}
	if _, isInt := args[0].(int); isInt {
		return ext.Fail()
	}
	s, ok := toString(args[0])
	if !ok {
		return nil, failure(103, args[0])
	}
	r, g, b, ok := parseColor(s)
	if !ok {
		return ext.Fail()
	}
	return ext.One(fmt.Sprintf("%d,%d,%d", r, g, b))
}

// paletteOf is the palette that the argument names: c1 if it is null.
// It is 0 if it names none.
func paletteOf(v ext.Value) (int, error) {
	if v == nil {
		return 1, nil
	}
	s, ok := v.(string)
	if !ok {
		return 0, failure(103, v)
	}
	return palNum(s), nil
}

func paletteCharsOf(args []ext.Value) ([]ext.Value, error) {
	p, err := paletteOf(ext.Arg(skipWindow(args), 0))
	if err != nil || p == 0 {
		return nil, err
	}
	return ext.One(palChars(p))
}

func paletteColorOf(args []ext.Value) ([]ext.Value, error) {
	args = skipWindow(args)
	if len(args) < 2 {
		return nil, failed(103)
	}
	p, err := paletteOf(args[0])
	if err != nil || p == 0 {
		return nil, err
	}
	s, ok := toString(args[1])
	if !ok {
		return nil, failure(103, args[1])
	}
	if len(s) != 1 {
		return nil, failure(205, s)
	}
	e := palSetup(p)[s[0]]
	if !e.valid {
		return ext.Fail()
	}
	return ext.One(fmt.Sprintf("%d,%d,%d", e.r, e.g, e.b))
}

func paletteKeyOf(args []ext.Value) ([]ext.Value, error) {
	args = skipWindow(args)
	if len(args) < 2 {
		return nil, failed(103)
	}
	p, err := paletteOf(args[0])
	if err != nil || p == 0 {
		return nil, err
	}
	if _, isInt := args[1].(int); isInt {
		return ext.Fail()
	}
	s, ok := toString(args[1])
	if !ok {
		return nil, failure(103, args[1])
	}
	r, g, b, ok := parseColor(s)
	if !ok {
		return ext.Fail()
	}
	return ext.One(string(rgbKey(p, float64(r)/65535, float64(g)/65535, float64(b)/65535)))
}
