package graphics

import (
	"strconv"
	"strings"
)

// A font is X's font "fixed", each of its pixels a square of scale
// pixels, and bold if each is one more wide.  There is no other font
// here: a program that asks for one by family and size is given this
// one, at the scale that is nearest the size.
type font struct {
	name  string // as the program asked for it
	scale int
	bold  bool
}

const (
	glyphWidth  = 6
	glyphHeight = 13
	glyphAscent = 11
)

func (f *font) width() int   { return glyphWidth * f.scale }
func (f *font) height() int  { return glyphHeight * f.scale }
func (f *font) ascent() int  { return glyphAscent * f.scale }
func (f *font) descent() int { return (glyphHeight - glyphAscent) * f.scale }

func (f *font) textWidth(s string) int { return len(s) * f.width() }

// set reports whether the pixel (x, y) of the cell of the character c
// is one of the glyph's: (0, 0) is the top left of the cell.
func (f *font) set(c byte, x, y int) bool {
	row := fixed6x13[c][y/f.scale]
	col := x / f.scale
	if row&(0x80>>col) != 0 {
		return true
	}
	// bold: a pixel is also set if the one to its left is
	return f.bold && x > 0 && row&(0x80>>((x-1)/f.scale)) != 0
}

// fontWords are the words of a font's name that say what it is like,
// and not which family or size it is.
var fontWords = map[string]bool{"bold": true, "condensed": true, "demi": true, "demibold": true,
	"extended": true, "italic": true, "light": true, "medium": true, "mono": true, "narrow": true,
	"normal": true, "oblique": true, "proportional": true, "roman": true, "sans": true, "serif": true,
	"wide": true}

// parseFont returns the font that a program asks for as s, in Icon's
// form: a family, and then words such as bold and a size, with commas
// between.  It is false if s is not of that form.
func parseFont(s string) (*font, bool) {
	f := &font{name: s, scale: 1}
	parts := strings.Split(s, ",")
	if strings.TrimSpace(parts[0]) == "" {
		return nil, false
	}
	for _, p := range parts[1:] {
		p = strings.ToLower(strings.TrimSpace(p))
		if n, err := strconv.Atoi(p); err == nil {
			if n <= 0 {
				return nil, false
			}
			// the size is the height in pixels, and the font is 13 high
			f.scale = max(1, (n+glyphHeight/2)/glyphHeight)
			continue
		}
		if !fontWords[p] {
			return nil, false
		}
		f.bold = f.bold || p == "bold" || p == "demibold"
	}
	return f, true
}
