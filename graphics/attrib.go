package graphics

import (
	"fmt"
	"image"
	"math"
	"strconv"
	"strings"

	"gocon/ext"
)

// This file is the attributes of a window, which are Icon's: see
// wattrib in Icon's rwindow.r, which it follows.

// readOnly are the attributes that cannot be set, and unknown ones are
// those that are not in attributes.
var readOnly = map[string]bool{"depth": true, "displayheight": true, "displaywidth": true,
	"fheight": true, "fwidth": true, "ascent": true, "descent": true}

var attributes = map[string]bool{}

func init() {
	for _, a := range strings.Fields(`ascent bg canvas ceol cliph clipw clipx clipy col columns cursor
		depth descent display displayheight displaywidth drawop dx dy echo fg fheight fillstyle font
		fwidth gamma geometry height iconic iconimage iconlabel iconpos image label leading lines
		linestyle linewidth pattern pointer pointercol pointerrow pointerx pointery pos posx posy
		resize reverse row rows size visual width windowlabel x y`) {
		attributes[a] = true
	}
}

// Rows and columns of text, and pixels: a row is leading high, and its
// baseline is the font's ascent below its top.
func (w *window) rowToY(row int) int { return (row-1)*w.x.leading + w.x.font.ascent() }
func (w *window) colToX(col int) int { return (col - 1) * w.x.font.width() }
func (w *window) xToCol(x int) int   { return x / w.x.font.width() }
func (w *window) yToRow(y int) int {
	if y > 0 {
		return y/w.x.leading + 1
	}
	return y / w.x.leading
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

// setColour makes name the colour that c is, if it is the name of one.
func (w *window) setColour(c *colour, name string) bool {
	r, g, b, ok := parseColor(name)
	if !ok {
		return false
	}
	correct := func(v uint16) uint8 {
		if w.x.gamma != 1 {
			v = uint16(65535*math.Pow(float64(v)/65535, 1/w.x.gamma) + 0.5)
		}
		return uint8(v >> 8)
	}
	*c = colour{name: name, r: correct(r), g: correct(g), b: correct(b)}
	return true
}

// pair reads "a,b", two integers.
func pair(s string) (a, b int, ok bool) {
	x, y, found := strings.Cut(s, ",")
	if !found {
		return 0, 0, false
	}
	a, ok1 := toInt(x)
	b, ok2 := toInt(y)
	return a, b, ok1 && ok2
}

// setAttrib is the assignment name=val of WAttrib or open.  It is false
// if the assignment fails, and an error if Icon makes it one.
func (g *graphics) setAttrib(w *window, name, val string) (bool, error) {
	c, x := w.c, w.x
	n, isInt := toInt(val)
	if _, err := strconv.ParseFloat(strings.TrimSpace(val), 64); err != nil {
		isInt = false
	}
	flag := func(to *bool) (bool, error) {
		if val != "on" && val != "off" {
			return false, nil
		}
		*to = val == "on"
		return true, nil
	}
	integer := func(to *int, add int) (bool, error) {
		if isInt {
			*to = n + add
		}
		return isInt, nil
	}
	switch name {
	case "lines", "rows":
		return isInt && n >= 1 && w.resize(c.width(), w.rowToY(n)+x.font.descent()), nil
	case "columns":
		return isInt && n >= 1 && w.resize(w.colToX(n+1), c.height()), nil
	case "height":
		return isInt && n >= 1 && w.resize(c.width(), n), nil
	case "width":
		return isInt && n >= 1 && w.resize(n, c.height()), nil
	case "size":
		width, height, ok := pair(val)
		return ok && w.resize(width, height), nil
	case "geometry":
		// widthxheight, and then perhaps +x+y
		size, pos := val, ""
		if i := strings.IndexAny(val, "+-"); i >= 0 {
			size, pos = val[:i], val[i:]
		}
		if size != "" {
			width, height, ok := pair(strings.Replace(size, "x", ",", 1))
			if !ok || !w.resize(width, height) {
				return false, nil
			}
		}
		if pos != "" {
			i := strings.LastIndexAny(pos, "+-")
			px, ok1 := toInt(strings.TrimPrefix(pos[:i], "+"))
			py, ok2 := toInt(strings.TrimPrefix(pos[i:], "+"))
			if i <= 0 || !ok1 || !ok2 {
				return false, nil
			}
			c.posx, c.posy = px, py
		}
		return true, nil
	case "resize":
		ok, err := flag(&c.resize)
		if c.shown {
			c.g.display.Changed(c) // whether it is Resizable
		}
		return ok, err
	case "row":
		if isInt {
			c.y = w.rowToY(n) + x.dy
		}
		return isInt, nil
	case "col":
		if isInt {
			c.x = w.colToX(n) + x.dx
		}
		return isInt, nil
	case "canvas":
		switch val {
		case "normal", "hidden", "iconic", "maximal":
			c.state = val
			if c.bindings > 0 && len(g.open) > 0 {
				g.show(c)
			}
			return true, nil
		}
		return false, nil
	case "iconic", "iconlabel", "iconpos", "pointer", "display", "visual":
		return true, nil // (there is nothing for them to change)
	case "iconimage":
		return val != "", nil
	case "label", "windowlabel":
		c.label = val
		if c.shown {
			g.display.Changed(c)
		}
		return true, nil
	case "cursor":
		return flag(&c.cursor)
	case "echo":
		return flag(&c.echo)
	case "font":
		f, ok := parseFont(val)
		if ok {
			x.font, x.leading = f, f.height()
		}
		return ok, nil
	case "pattern":
		return w.setPattern(val)
	case "pos":
		px, py, ok := pair(val)
		if ok {
			c.posx, c.posy = px, py
		}
		return ok, nil
	case "posx":
		return integer(&c.posx, 0)
	case "posy":
		return integer(&c.posy, 0)
	case "fg":
		return w.setColour(&x.fg, val), nil
	case "bg":
		return w.setColour(&x.bg, val), nil
	case "gamma":
		f, err := strconv.ParseFloat(val, 64)
		if err != nil || f <= 0 {
			return false, nil
		}
		x.gamma = f
		w.setColour(&x.fg, x.fg.name)
		w.setColour(&x.bg, x.bg.name)
		return true, nil
	case "fillstyle":
		switch val {
		case "solid":
			x.fillstyle = "solid"
		case "masked", "stippled", "patterned":
			x.fillstyle = "masked"
		case "textured", "opaquestippled", "opaquepatterned":
			x.fillstyle = "textured"
		default:
			return false, failed(145)
		}
		return true, nil
	case "linestyle":
		switch val {
		case "solid":
			x.linestyle = "solid"
		case "onoff", "dashed":
			x.linestyle = "dashed"
		case "doubledash", "striped":
			x.linestyle = "striped"
		default:
			return false, failed(145)
		}
		return true, nil
	case "linewidth":
		if isInt && n < 0 {
			return false, nil
		}
		return integer(&x.linewidth, 0)
	case "drawop":
		if _, ok := drawops[val]; !ok {
			return false, failed(145)
		}
		x.drawop = val
		return true, nil
	case "x":
		return integer(&c.x, x.dx)
	case "y":
		return integer(&c.y, x.dy)
	case "dx":
		return integer(&x.dx, 0)
	case "dy":
		return integer(&x.dy, 0)
	case "leading":
		return integer(&x.leading, 0)
	case "image":
		img, err := readImageFile(val)
		if err != nil {
			return false, nil
		}
		b := img.Bounds()
		if !w.resize(b.Dx(), b.Dy()) {
			return false, nil
		}
		w.putImage(img, 0, 0)
		c.initial = c.img
		return true, nil
	case "clipx", "clipy", "clipw", "cliph":
		if val == "" {
			x.clipping = false
			return true, nil
		}
		if !isInt {
			return false, nil
		}
		if !x.clipping {
			x.clipping, x.clip = true, c.img.Rect
		}
		r := x.clip
		switch name {
		case "clipx":
			r = image.Rect(n, r.Min.Y, n+r.Dx(), r.Max.Y)
		case "clipy":
			r = image.Rect(r.Min.X, n, r.Max.X, n+r.Dy())
		case "clipw":
			r.Max.X = r.Min.X + n
		case "cliph":
			r.Max.Y = r.Min.Y + n
		}
		x.clip = r
		return true, nil
	case "reverse":
		if val != "on" && val != "off" {
			return false, nil
		}
		if x.reverse != (val == "on") {
			x.fg, x.bg = x.bg, x.fg
			x.reverse = !x.reverse
		}
		return true, nil
	case "pointerx":
		return integer(&c.pointerx, x.dx)
	case "pointery":
		return integer(&c.pointery, x.dy)
	case "pointercol":
		if isInt {
			c.pointerx = w.colToX(n) + x.dx
		}
		return isInt, nil
	case "pointerrow":
		if isInt {
			c.pointery = w.rowToY(n) + x.dy
		}
		return isInt, nil
	}
	if readOnly[name] {
		return false, failed(147)
	}
	return false, failed(145)
}

// getAttrib is the value of the attribute name.  It is false if there
// is none to give, and an error if Icon makes it one.
func (g *graphics) getAttrib(w *window, name string) (ext.Value, bool, error) {
	c, x := w.c, w.x
	clip := func(n int) (ext.Value, bool, error) {
		if !x.clipping {
			return nil, true, nil
		}
		return n, true, nil
	}
	var v ext.Value
	switch name {
	case "image":
		return nil, false, failed(147)
	case "visual":
		return nil, false, nil
	case "depth":
		v = 24
	case "display":
		v = ""
	case "ascent":
		v = x.font.ascent()
	case "descent":
		v = x.font.descent()
	case "fheight":
		v = x.font.height()
	case "fwidth":
		v = x.font.width()
	case "row":
		v = w.yToRow(c.y - x.dy)
	case "col":
		v = 1 + w.xToCol(c.x-x.dx)
	case "pointerrow":
		v = w.yToRow(c.pointery - x.dy)
	case "pointercol":
		v = 1 + w.xToCol(c.pointerx-x.dx)
	case "lines", "rows":
		v = w.yToRow(c.height() - x.font.descent())
	case "columns":
		v = w.xToCol(c.width())
	case "pos":
		v = fmt.Sprintf("%d,%d", c.posx, c.posy)
	case "posx":
		v = c.posx
	case "posy":
		v = c.posy
	case "fg":
		v = x.fg.name
	case "bg":
		v = x.bg.name
	case "gamma":
		v = x.gamma
	case "fillstyle":
		v = x.fillstyle
	case "linestyle":
		v = x.linestyle
	case "linewidth":
		v = x.linewidth
	case "height":
		v = c.height()
	case "width":
		v = c.width()
	case "size":
		v = fmt.Sprintf("%d,%d", c.width(), c.height())
	case "resize":
		v = onOff(c.resize)
	case "displayheight":
		_, v = g.display.Size()
	case "displaywidth":
		v, _ = g.display.Size()
	case "cursor":
		v = onOff(c.cursor)
	case "echo":
		v = onOff(c.echo)
	case "reverse":
		v = onOff(x.reverse)
	case "font":
		v = x.font.name
	case "x":
		v = c.x - x.dx
	case "y":
		v = c.y - x.dy
	case "dx":
		v = x.dx
	case "dy":
		v = x.dy
	case "leading":
		v = x.leading
	case "pointerx":
		v = c.pointerx - x.dx
	case "pointery":
		v = c.pointery - x.dy
	case "pointer":
		v = "arrow"
	case "drawop":
		v = x.drawop
	case "geometry":
		v = fmt.Sprintf("%dx%d+%d+%d", c.width(), c.height(), c.posx, c.posy)
	case "canvas":
		v = c.state
	case "iconic":
		v = "window"
	case "iconimage":
		v = ""
	case "iconlabel", "iconpos":
		return nil, false, nil
	case "label", "windowlabel":
		v = c.label
	case "pattern":
		v = x.pattern
	case "clipx":
		return clip(x.clip.Min.X)
	case "clipy":
		return clip(x.clip.Min.Y)
	case "clipw":
		return clip(x.clip.Dx())
	case "cliph":
		return clip(x.clip.Dy())
	default:
		return nil, false, failed(145)
	}
	return v, true, nil
}

// wattrib is WAttrib(w, s1, s2, ...): it assigns the attributes of the
// arguments that say name=value, and then generates the values of all
// that are named, but for those whose assignment failed.  A window
// among the arguments is the one for those after it.
func (g *graphics) wattrib(args []ext.Value) ([]ext.Value, error) {
	first, args, err := g.window(args)
	if err != nil {
		return nil, err
	}
	type named struct {
		w    *window
		name string
	}
	var names []named
	w := first
	for _, a := range args {
		if other, ok := a.(*window); ok {
			w = other
			continue
		}
		switch a.(type) {
		case nil:
			return nil, failure(109, a)
		case int, float64:
			return nil, failure(145, a)
		}
		s, ok := toString(a)
		if !ok {
			return nil, failure(109, a)
		}
		if len(s) > 127 {
			return nil, failure(145, a)
		}
		name, val, assigns := strings.Cut(s, "=")
		if assigns {
			ok, err := g.setAttrib(w, name, val)
			if err != nil {
				return nil, withValue(err, a)
			}
			if !ok {
				continue
			}
		}
		names = append(names, named{w, name})
	}
	var results []ext.Value
	for _, n := range names {
		v, ok, err := g.getAttrib(n.w, n.name)
		if err != nil {
			return nil, withValue(err, n.name)
		}
		if ok {
			results = append(results, v)
		}
	}
	first.c.flush()
	return results, nil
}

// ---- patterns

// patterns are the patterns that have names: eight rows of eight bits.
var patterns = map[string]*pattern{}

func init() {
	bits := []uint32{
		0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF,
		0xFE, 0xFF, 0xEF, 0xFF, 0xFE, 0xFF, 0xEF, 0xFF,
		0x77, 0xDD, 0x77, 0xDD, 0x77, 0xDD, 0x77, 0xDD,
		0x55, 0xAA, 0x55, 0xAA, 0x55, 0xAA, 0x55, 0xAA,
		0x11, 0x44, 0x11, 0x44, 0x11, 0x44, 0x11, 0x44,
		0x01, 0x00, 0x10, 0x00, 0x01, 0x00, 0x10, 0x00,
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
		0x10, 0x10, 0x10, 0x10, 0x10, 0x10, 0x10, 0x10,
		0x80, 0x40, 0x20, 0x10, 0x08, 0x04, 0x02, 0x01,
		0x00, 0x00, 0x00, 0xFF, 0x00, 0x00, 0x00, 0x00,
		0x10, 0x10, 0x10, 0xFF, 0x10, 0x10, 0x10, 0x10,
		0x82, 0x44, 0x28, 0x10, 0x28, 0x44, 0x82, 0x01,
		0x0F, 0x0F, 0x0F, 0x0F, 0xF0, 0xF0, 0xF0, 0xF0,
		0x1B, 0x18, 0x81, 0xB1, 0x36, 0x06, 0x60, 0x63,
		0x02, 0x02, 0x05, 0xF8, 0x20, 0x20, 0x50, 0x8F,
		0x03, 0x84, 0x48, 0x30, 0x03, 0x84, 0x48, 0x30,
	}
	for i, name := range strings.Fields(`black verydark darkgray gray lightgray verylight white
		vertical diagonal horizontal grid trellis checkers grains scales waves`) {
		patterns[name] = &pattern{width: 8, rows: bits[i*8 : i*8+8]}
	}
}

// setPattern makes s the pattern of the context: a name, or a width
// and rows of bits, which are "#" and hexadecimal digits or decimal
// numbers with commas between.
func (w *window) setPattern(s string) (bool, error) {
	if s == "" || s[0] < '0' || s[0] > '9' {
		p, ok := patterns[s]
		if ok {
			w.x.pattern, w.x.bits = s, p
		}
		return ok, nil
	}
	head, rest, found := strings.Cut(s, ",")
	width, err := strconv.Atoi(head)
	if err != nil || !found || rest == "" {
		return false, failed(145)
	}
	if width < 1 || width > 32 {
		return false, nil
	}
	p := &pattern{width: width}
	if rest[0] == '#' {
		digits := rest[1:]
		per := (width + 3) / 4
		if digits == "" {
			return false, failed(145)
		}
		for len(digits) > 0 {
			n := min(per, len(digits))
			v, err := strconv.ParseUint(digits[:n], 16, 32)
			if err != nil {
				return false, failed(145)
			}
			p.rows = append(p.rows, uint32(v))
			digits = digits[n:]
		}
	} else {
		for _, f := range strings.Split(rest, ",") {
			v, err := strconv.ParseUint(f, 10, 32)
			if err != nil {
				return false, failed(205)
			}
			p.rows = append(p.rows, uint32(v))
		}
	}
	w.x.pattern, w.x.bits = s, p
	return true, nil
}
