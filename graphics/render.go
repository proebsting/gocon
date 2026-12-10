package graphics

import (
	"image"
	"math"
)

// This file is the drawing.  Everything that is drawn is first a
// shape, which is the set of its pixels, and then painted: so each
// pixel is changed once, as a drawing operation such as reverse needs,
// and what clips, patterns and combines the pixels is in one place.

// A shape is a set of pixels of a canvas.
type shape struct {
	area image.Rectangle // the pixels that can be in it
	on   []bool
	box  image.Rectangle // those that are (or more)
}

// shape returns an empty shape for what is drawn in the window: only
// the pixels of the canvas that the context does not clip can be in it.
func (w *window) shape() *shape {
	area := w.c.img.Rect
	if w.x.clipping {
		area = area.Intersect(w.x.clip)
	}
	return &shape{area: area, on: make([]bool, area.Dx()*area.Dy())}
}

func (s *shape) set(x, y int) {
	if !(image.Point{x, y}).In(s.area) {
		return
	}
	s.on[(y-s.area.Min.Y)*s.area.Dx()+x-s.area.Min.X] = true
	s.box = s.box.Union(image.Rect(x, y, x+1, y+1))
}

func (s *shape) has(x, y int) bool {
	return s.on[(y-s.area.Min.Y)*s.area.Dx()+x-s.area.Min.X]
}

// span adds the pixels of row y from x0 up to x1.
func (s *shape) span(y, x0, x1 int) {
	if y < s.area.Min.Y || y >= s.area.Max.Y {
		return
	}
	x0, x1 = max(x0, s.area.Min.X), min(x1, s.area.Max.X)
	for x := x0; x < x1; x++ {
		s.on[(y-s.area.Min.Y)*s.area.Dx()+x-s.area.Min.X] = true
	}
	if x0 < x1 {
		s.box = s.box.Union(image.Rect(x0, y, x1, y+1))
	}
}

func (s *shape) rect(r image.Rectangle) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		s.span(y, r.Min.X, r.Max.X)
	}
}

// drawops are Icon's drawing operations, which are X's: what a pixel
// becomes, of what is drawn (s) and what was there (d), bit by bit.
var drawops = map[string]func(s, d uint8) uint8{
	"and":          func(s, d uint8) uint8 { return s & d },
	"andInverted":  func(s, d uint8) uint8 { return ^s & d },
	"andReverse":   func(s, d uint8) uint8 { return s &^ d },
	"clear":        func(s, d uint8) uint8 { return 0 },
	"copy":         func(s, d uint8) uint8 { return s },
	"copyInverted": func(s, d uint8) uint8 { return ^s },
	"equiv":        func(s, d uint8) uint8 { return ^s ^ d },
	"invert":       func(s, d uint8) uint8 { return ^d },
	"nand":         func(s, d uint8) uint8 { return ^(s & d) },
	"noop":         func(s, d uint8) uint8 { return d },
	"nor":          func(s, d uint8) uint8 { return ^(s | d) },
	"or":           func(s, d uint8) uint8 { return s | d },
	"orInverted":   func(s, d uint8) uint8 { return ^s | d },
	"orReverse":    func(s, d uint8) uint8 { return s | ^d },
	"set":          func(s, d uint8) uint8 { return 0xFF },
	"xor":          func(s, d uint8) uint8 { return s ^ d },
	// reverse makes a pixel of the foreground one of the background,
	// and the other way about: what is drawn is fg xor bg (see draw)
	"reverse": func(s, d uint8) uint8 { return s ^ d },
}

// draw paints the shape as the context draws: in the foreground, by
// its fill style and pattern, and combined with what is there by its
// drawing operation.
func (w *window) draw(s *shape) {
	x := w.x
	fg, bg := x.fg, x.bg
	if x.drawop == "reverse" {
		fg = colour{r: fg.r ^ bg.r, g: fg.g ^ bg.g, b: fg.b ^ bg.b}
	}
	op := drawops[x.drawop]
	pix, stride := w.c.img.Pix, w.c.img.Stride
	for py := s.box.Min.Y; py < s.box.Max.Y; py++ {
		for px := s.box.Min.X; px < s.box.Max.X; px++ {
			if !s.has(px, py) {
				continue
			}
			c := fg
			if x.fillstyle != "solid" && !x.bits.at(px, py) {
				if x.fillstyle == "masked" {
					continue
				}
				c = bg
			}
			p := pix[py*stride+px*4:]
			p[0], p[1], p[2], p[3] = op(c.r, p[0]), op(c.g, p[1]), op(c.b, p[2]), 0xFF
		}
	}
	w.c.touched(s.box)
}

// fill paints the shape in the colour c, whatever the context.
func (w *window) fill(s *shape, c colour) {
	pix, stride := w.c.img.Pix, w.c.img.Stride
	for py := s.box.Min.Y; py < s.box.Max.Y; py++ {
		for px := s.box.Min.X; px < s.box.Max.X; px++ {
			if s.has(px, py) {
				p := pix[py*stride+px*4:]
				p[0], p[1], p[2], p[3] = c.r, c.g, c.b, 0xFF
			}
		}
	}
	w.c.touched(s.box)
}

// ---- lines

// A dasher says which pixels of a line that is dashed are drawn: the
// dashes go on from one line to the next that is joined to it.
type dasher struct {
	length int // of a dash, and of the space after it; 0 if the line is solid
	n      int // the pixels so far
	off    *shape
}

// thin adds the line from (x0, y0) to (x1, y1), one pixel wide, with
// both its ends.  The pixels between the dashes go to d.off.
func (s *shape) thin(x0, y0, x1, y1 int, d *dasher) {
	dx, dy := abs(x1-x0), -abs(y1-y0)
	sx, sy := 1, 1
	if x0 > x1 {
		sx = -1
	}
	if y0 > y1 {
		sy = -1
	}
	err := dx + dy
	for {
		if d.length > 0 && d.n/d.length%2 == 1 {
			d.off.set(x0, y0)
		} else {
			s.set(x0, y0)
		}
		d.n++
		if x0 == x1 && y0 == y1 {
			return
		}
		e2 := 2 * err
		if e2 >= dy {
			err += dy
			x0 += sx
		}
		if e2 <= dx {
			err += dx
			y0 += sy
		}
	}
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

type point struct{ x, y float64 }

// polygon adds the inside of the polygon: the pixels whose centres are
// inside, where a point is inside if a line from it crosses the edges
// an odd number of times.  A pixel's centre is at its coordinates and
// a half.
func (s *shape) polygon(pts []point) {
	if len(pts) < 3 {
		return
	}
	ymin, ymax := pts[0].y, pts[0].y
	for _, p := range pts {
		ymin, ymax = math.Min(ymin, p.y), math.Max(ymax, p.y)
	}
	y0, y1 := max(int(math.Floor(ymin)), s.area.Min.Y), min(int(math.Ceil(ymax)), s.area.Max.Y)
	var xs []float64
	for y := y0; y < y1; y++ {
		cy := float64(y) + 0.5
		xs = xs[:0]
		for i, p := range pts {
			q := pts[(i+1)%len(pts)]
			if (p.y <= cy) != (q.y <= cy) {
				xs = append(xs, p.x+(cy-p.y)*(q.x-p.x)/(q.y-p.y))
			}
		}
		sortFloats(xs)
		for i := 0; i+1 < len(xs); i += 2 {
			s.span(y, int(math.Ceil(xs[i]-0.5)), int(math.Ceil(xs[i+1]-0.5)))
		}
	}
}

func sortFloats(a []float64) {
	for i := 1; i < len(a); i++ {
		for j := i; j > 0 && a[j] < a[j-1]; j-- {
			a[j], a[j-1] = a[j-1], a[j]
		}
	}
}

// wide adds the lines that join the points, each to the next, width
// wide, as X draws the lines that Icon asks it for.
func (s *shape) wide(pts []image.Point, width int) {
	s.path(centres(pts), float64(width)/2, true, true)
}

// centres are the centres of the pixels of pts, without those that
// repeat.
func centres(pts []image.Point) []point {
	var at []point
	for _, p := range pts {
		q := point{float64(p.X) + 0.5, float64(p.Y) + 0.5}
		if len(at) == 0 || q != at[len(at)-1] {
			at = append(at, q)
		}
	}
	return at
}

// path adds the lines that join the points, each to the next, h to
// either side of them, as X draws wide lines: each line is a
// rectangle; the first goes h beyond its start if capStart, and the
// last beyond its end if capEnd; and where two meet, the corner is
// filled out to a point (mitred), or cut off if the angle between them
// is under 11 degrees.  If the last point is the first, the lines meet
// there too.
func (s *shape) path(at []point, h float64, capStart, capEnd bool) {
	var dir []point // the direction of each line
	for i := 0; i+1 < len(at); i++ {
		a, b := at[i], at[i+1]
		d := math.Hypot(b.x-a.x, b.y-a.y)
		dir = append(dir, point{(b.x - a.x) / d, (b.y - a.y) / d})
	}
	if len(at) == 1 { // a line of no length
		dir, at = []point{{1, 0}}, append(at, at[0])
	}
	closed := len(at) > 2 && at[0] == at[len(at)-1]
	for i, d := range dir {
		a, b := at[i], at[i+1]
		if capStart && !closed && i == 0 {
			a = point{a.x - d.x*h, a.y - d.y*h}
		}
		if capEnd && !closed && i == len(dir)-1 {
			b = point{b.x + d.x*h, b.y + d.y*h}
		}
		s.polygon([]point{
			{a.x + d.y*h, a.y - d.x*h}, {b.x + d.y*h, b.y - d.x*h},
			{b.x - d.y*h, b.y + d.x*h}, {a.x - d.y*h, a.y + d.x*h}})
	}
	for i := range dir {
		if i+1 < len(dir) {
			s.join(at[i+1], dir[i], dir[i+1], h)
		} else if closed {
			s.join(at[0], dir[i], dir[0], h)
		}
	}
}

// dashes cuts the path that joins the points into pieces each long
// along it, but the last, which may be shorter: the first is a dash,
// the second the space after it, and so on.
func dashes(at []point, long float64) [][]point {
	var pieces [][]point
	piece := []point{at[0]}
	left := long // of the piece
	for i := 0; i+1 < len(at); i++ {
		a, b := at[i], at[i+1]
		length := math.Hypot(b.x-a.x, b.y-a.y)
		gone := 0.0 // along the line from a
		for length-gone > left {
			gone += left
			p := point{a.x + (b.x-a.x)*gone/length, a.y + (b.y-a.y)*gone/length}
			pieces = append(pieces, append(piece, p))
			piece, left = []point{p}, long
		}
		left -= length - gone
		piece = append(piece, b)
	}
	return append(pieces, piece)
}

// join fills the corner at p where a line that comes in the direction
// d1 meets one that leaves in the direction d2, each h to either side.
func (s *shape) join(p, d1, d2 point, h float64) {
	turn := d1.x*d2.y - d1.y*d2.x // positive if it turns to the side that (-d.y, d.x) is
	if turn == 0 {
		return
	}
	// the corner to fill is on the other side
	if turn > 0 {
		h = -h
	}
	n1, n2 := point{-d1.y * h, d1.x * h}, point{-d2.y * h, d2.x * h}
	corner := []point{p, {p.x + n1.x, p.y + n1.y}, {p.x + n2.x, p.y + n2.y}}
	cos := d1.x*d2.x + d1.y*d2.y
	if cos >= math.Cos(169*math.Pi/180) { // the lines are 11 degrees apart or more
		k := 1 / (1 + cos)
		corner = []point{corner[0], corner[1], {p.x + (n1.x+n2.x)*k, p.y + (n1.y+n2.y)*k}, corner[2]}
	}
	s.polygon(corner)
}

// lines draws the lines that join the points, each to the next, as the
// context draws lines.
func (w *window) lines(pts []image.Point) {
	if len(pts) == 0 {
		return
	}
	x := w.x
	if x.linewidth > 1 {
		w.wideLines(pts)
		return
	}
	s := w.shape()
	d := &dasher{}
	if x.linestyle != "solid" {
		d.length, d.off = 4, w.shape()
	}
	if len(pts) == 1 {
		s.thin(pts[0].X, pts[0].Y, pts[0].X, pts[0].Y, d)
	}
	for i := 0; i+1 < len(pts); i++ {
		if i > 0 {
			d.n-- // the point that joins two lines is one pixel
		}
		s.thin(pts[i].X, pts[i].Y, pts[i+1].X, pts[i+1].Y, d)
	}
	if x.linestyle == "striped" {
		w.fill(d.off, x.bg)
	}
	w.draw(s)
}

// wideLines draws lines wider than a pixel.  As Icon has X draw them,
// a dash and the space after it are each three times the width long,
// and a dash goes on from one line to the next that is joined to it.
// A line that is dashed has a dash's ends as it has its own, half the
// width beyond the dash.  One that is striped has its spaces in the
// background colour, and the dashes and spaces meet where they end.
func (w *window) wideLines(pts []image.Point) {
	x, s := w.x, w.shape()
	at := centres(pts)
	h := float64(x.linewidth) / 2
	if x.linestyle == "solid" || len(at) < 2 {
		s.path(at, h, true, true)
		w.draw(s)
		return
	}
	pieces := dashes(at, float64(3*x.linewidth))
	spaces := w.shape()
	for i, p := range pieces {
		if i%2 == 1 {
			spaces.path(p, h, false, false)
		} else if x.linestyle == "dashed" {
			s.path(p, h, true, true)
		} else {
			s.path(p, h, i == 0, i == len(pieces)-1)
		}
	}
	if x.linestyle == "striped" {
		if len(pieces)%2 == 0 { // the path ends with a space
			spaces.path(pieces[len(pieces)-1], h, false, true)
		}
		w.fill(spaces, x.bg)
	}
	w.draw(s)
}

// ---- arcs

// arc adds an arc of the ellipse that the rectangle r holds: from the
// angle a1, for the angle a2, which is not negative.  Angles are in
// radians, and go clockwise from the right, as Icon has them.  If it
// is filled, it is the slice between the arc and the centre.
func (w *window) arc(r image.Rectangle, a1, a2 float64, filled bool) {
	s := w.shape()
	rx, ry := float64(r.Dx())/2, float64(r.Dy())/2
	cx, cy := float64(r.Min.X)+rx, float64(r.Min.Y)+ry
	whole := a2 >= 2*math.Pi
	switch {
	case filled:
		if rx == 0 || ry == 0 {
			return
		}
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				px, py := (float64(x)+0.5-cx)/rx, (float64(y)+0.5-cy)/ry
				if px*px+py*py > 1 {
					continue
				}
				if !whole {
					a := math.Mod(math.Atan2(py, px)-a1, 2*math.Pi)
					if a < 0 {
						a += 2 * math.Pi
					}
					if a > a2 {
						continue
					}
				}
				s.set(x, y)
			}
		}
	default:
		// points along the arc, near enough that the lines between
		// them are the arc
		n := int(a2*math.Max(rx, ry)) + 8
		pts := make([]image.Point, n+1)
		for i := range pts {
			a := a1 + a2*float64(i)/float64(n)
			pts[i] = image.Pt(int(math.Floor(cx+rx*math.Cos(a)+0.5)), int(math.Floor(cy+ry*math.Sin(a)+0.5)))
		}
		w.lines(pts)
		return
	}
	w.draw(s)
}

// ---- text

// glyphs adds the characters of str, the left end of whose baseline is
// at (x, y).
func (s *shape) glyphs(f *font, x, y int, str string) {
	k, wider := f.scale, 0
	if f.bold {
		wider = 1
	}
	for i := 0; i < len(str); i++ {
		g := f.face.glyphs[str[i]]
		if g == nil {
			continue
		}
		left, top := x+g.x*k, y+g.y*k
		for r := range g.rows {
			for c := 0; c < g.w; c++ {
				if g.on(r, c) {
					s.rect(image.Rect(left+c*k, top+r*k, left+(c+1)*k+wider, top+(r+1)*k))
				}
			}
		}
		x += g.advance * k
	}
}

// ---- patterns

// A pattern is the pattern of a context: rows of bits, which repeat
// across and down the canvas.
type pattern struct {
	width int
	rows  []uint32 // the lowest bit of a row is its leftmost pixel
}

func (p *pattern) at(x, y int) bool {
	return p.rows[y%len(p.rows)]>>(x%p.width)&1 != 0
}
