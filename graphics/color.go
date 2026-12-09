package graphics

// This file is a port of the colour parsing of Icon 9, which is in
// src/runtime/rcolor.r.  It keeps the structure of the C code, and its
// single-precision arithmetic, so that every colour has the value that
// Icon gives it.

import (
	"math"
	"strconv"
	"strings"
)

// maxColorName is MAXCOLORNAME: a colour phrase must be shorter than this.
const maxColorName = 40

// A colorName is an entry of the table of the colours that have names.
type colorName struct {
	name string  // name is the basic name of the colour.
	ish  string  // ish is the form of the name that ends in "ish".
	hue  float32 // hue is the hue, in degrees.
	lgt  int     // lgt is the lightness, as a percentage.
	sat  int     // sat is the saturation, as a percentage.
}

// colorTable is the table of the colours that have names.
var colorTable = []colorName{
	{"black", "blackish", 0, 0, 0},
	{"blue", "bluish", 240, 50, 100},
	{"brown", "brownish", 30, 25, 100},
	{"cyan", "cyanish", 180, 50, 100},
	{"gray", "grayish", 0, 50, 0},
	{"green", "greenish", 120, 50, 100},
	{"grey", "greyish", 0, 50, 0},
	{"magenta", "magentaish", 300, 50, 100},
	{"orange", "orangish", 15, 50, 100},
	{"pink", "pinkish", 345, 75, 100},
	{"purple", "purplish", 270, 50, 100},
	{"red", "reddish", 0, 50, 100},
	{"violet", "violetish", 270, 75, 100},
	{"white", "whitish", 0, 100, 0},
	{"yellow", "yellowish", 60, 50, 100},
}

// A colorMod is a word that modifies a colour, and its value as a percentage.
type colorMod struct {
	word string
	val  int
}

// lightTable is the table of the words that modify lightness.
var lightTable = []colorMod{
	{"dark", 0},
	{"deep", 0}, // "deep" means "very dark".
	{"light", 100},
	{"medium", 50},
	{"pale", 100}, // "pale" means "very light".
}

// satTable is the table of the levels of saturation.
var satTable = []colorMod{
	{"moderate", 50},
	{"strong", 75},
	{"vivid", 100},
	{"weak", 25},
}

// parseColor parses an Icon colour specification, as Icon 9 does, into
// 16-bit components.  ok is false if s is not a colour.
//
// A colour specification has one of these forms.
//
//	#rgb                 (hexadecimal digits)
//	#rrggbb
//	#rrrgggbbb
//	#rrrrggggbbbb
//	nnnnn,nnnnn,nnnnn    (numbers from 0 to 65535)
//	an Icon colour phrase
//
// Icon passes any other string to the window system, which may know it as
// the name of a colour.  There is no window system here, so that such a
// string is not a colour.
func parseColor(s string) (r, g, b uint16, ok bool) {
	// The C code sees a string that ends at its first NUL character.
	if i := strings.IndexByte(s, 0); i >= 0 {
		s = s[:i]
	}

	// The leading spaces are not part of the specification.
	for len(s) > 0 && isSpace(s[0]) {
		s = s[1:]
	}

	// The first form to try is three numbers with commas between them.
	if dr, dg, db, matched := scanThreeNumbers(s); matched {
		lr, okR := truncate(dr)
		lg, okG := truncate(dg)
		lb, okB := truncate(db)
		if !okR || !okG || !okB {
			return 0, 0, 0, false
		}
		if lr < 0 || lr > 65535 || lg < 0 || lg > 65535 || lb < 0 || lb > 65535 {
			return 0, 0, 0, false
		}
		return uint16(lr), uint16(lg), uint16(lb), true
	}

	// The second form to try is a hexadecimal value.
	if len(s) > 0 && s[0] == '#' {
		return parseHexColor(s[1:])
	}

	// The last form to try is a colour phrase.
	lr, lg, lb, ok := colorPhrase(s)
	if !ok {
		return 0, 0, 0, false
	}
	return uint16(lr), uint16(lg), uint16(lb), true
}

// truncate converts a number to an integer as a C cast to long does.  ok is
// false if the number has no value as a long.
func truncate(d float64) (n int64, ok bool) {
	if math.IsNaN(d) || d >= 1<<63 || d < -(1<<63) {
		return 0, false
	}
	return int64(d), true
}

// parseHexColor parses the part of a hexadecimal colour that follows the
// "#".  The part must be 3, 6, 9 or 12 hexadecimal digits and nothing else.
func parseHexColor(s string) (r, g, b uint16, ok bool) {
	// The length of the value is the length of its letters and digits.
	n := 0
	for n < len(s) && isAlnum(s[n]) {
		n++
	}

	var width int
	var mul uint
	switch n {
	case 3:
		width, mul = 1, 0x1111
	case 6:
		width, mul = 2, 0x0101
	case 9:
		width, mul = 3, 0x0010
	case 12:
		width, mul = 4, 0x0001
	default:
		return 0, 0, 0, false
	}

	// A character after the value makes the string not a colour.
	if len(s) != n {
		return 0, 0, 0, false
	}

	var v [3]uint
	for i := range v {
		v[i], ok = scanHexField(s[i*width : (i+1)*width])
		if !ok {
			return 0, 0, 0, false
		}
	}
	return uint16(v[0] * mul), uint16(v[1] * mul), uint16(v[2] * mul), true
}

// scanHexField converts one component of a hexadecimal colour, as the
// "%x" conversion of sscanf does with a field of the width of the component.
func scanHexField(field string) (v uint, ok bool) {
	// The "%x" conversion accepts the prefix "0x" before the digits, if the
	// field has room for a digit after it.
	if len(field) >= 3 && field[0] == '0' && (field[1] == 'x' || field[1] == 'X') {
		field = field[2:]
	}
	for i := 0; i < len(field); i++ {
		d, isDigit := hexDigit(field[i])
		if !isDigit {
			return 0, false
		}
		v = v*16 + d
	}
	return v, true
}

// hexDigit returns the value of a hexadecimal digit.
func hexDigit(c byte) (v uint, ok bool) {
	switch {
	case c >= '0' && c <= '9':
		return uint(c - '0'), true
	case c >= 'a' && c <= 'f':
		return uint(c-'a') + 10, true
	case c >= 'A' && c <= 'F':
		return uint(c-'A') + 10, true
	}
	return 0, false
}

// scanThreeNumbers does what sscanf does with the format "%lf,%lf,%lf%c".
// matched is true if s is three numbers with commas between them and
// nothing after them, which is when sscanf returns 3.
func scanThreeNumbers(s string) (a, b, c float64, matched bool) {
	var v [3]float64
	pos := 0
	for i := range v {
		if i > 0 {
			if pos >= len(s) || s[pos] != ',' {
				return 0, 0, 0, false
			}
			pos++
		}
		var ok bool
		v[i], pos, ok = scanNumber(s, pos)
		if !ok {
			return 0, 0, 0, false
		}
	}
	// A character after the third number makes sscanf return 4.
	if pos != len(s) {
		return 0, 0, 0, false
	}
	return v[0], v[1], v[2], true
}

// scanNumber does what the "%lf" conversion of sscanf does at s[pos:].  It
// skips white space, and then it converts a decimal or a hexadecimal
// floating-point number.  It returns the number and the position after it.
// It does not accept "inf" or "nan", which are not colour components.
func scanNumber(s string, pos int) (v float64, next int, ok bool) {
	for pos < len(s) && isSpace(s[pos]) {
		pos++
	}
	start := pos
	if pos < len(s) && (s[pos] == '+' || s[pos] == '-') {
		pos++
	}

	// The digits are hexadecimal after "0x", and the exponent follows "p".
	isDigit := isDecimalDigit
	expChar := byte('e')
	if pos+1 < len(s) && s[pos] == '0' && (s[pos+1] == 'x' || s[pos+1] == 'X') {
		pos += 2
		isDigit = isHexDigit
		expChar = 'p'
	}

	// The mantissa is digits with at most one point among them.
	digits := 0
	for pos < len(s) && isDigit(s[pos]) {
		pos++
		digits++
	}
	if pos < len(s) && s[pos] == '.' {
		pos++
		for pos < len(s) && isDigit(s[pos]) {
			pos++
			digits++
		}
	}
	if digits == 0 {
		return 0, 0, false
	}

	// An exponent must have a digit.
	hasExp := false
	if pos < len(s) && (s[pos]|0x20) == expChar {
		pos++
		if pos < len(s) && (s[pos] == '+' || s[pos] == '-') {
			pos++
		}
		if pos >= len(s) || !isDecimalDigit(s[pos]) {
			return 0, 0, false
		}
		for pos < len(s) && isDecimalDigit(s[pos]) {
			pos++
		}
		hasExp = true
	}

	// Go requires the exponent of a hexadecimal number, and C does not.
	text := s[start:pos]
	if expChar == 'p' && !hasExp {
		text += "p0"
	}
	// A number that is too large is an infinity, which is not a component.
	v, _ = strconv.ParseFloat(text, 64)
	return v, pos, true
}

// colorPhrase parses an Icon colour phrase.  A colour phrase is
//
//	[[very] lightness] [saturation] [colour[ish]] colour
//
// where a lightness is "pale", "light", "medium", "dark" or "deep", a
// saturation is "weak", "moderate", "strong" or "vivid", and a colour is a
// name in colorTable.  One space or one hyphen is between each word and
// the next.  "pale" means "very light", and "deep" means "very dark".
//
// The arithmetic is in single precision where the C code uses variables
// of the type float.  Each conversion to float32 is where C rounds a result
// to a float, and it stops the compiler from fusing two operations.
func colorPhrase(s string) (r, g, b int64, ok bool) {
	lgt := float32(-1.0) // The default is no change to the lightness.
	sat := float32(1.0)  // The default saturation is vivid.

	// The trailing spaces are not part of the phrase.
	length := len(s)
	for length > 0 && isSpace(s[length-1]) {
		length--
	}
	if length == 0 || length >= maxColorName {
		return 0, 0, 0, false
	}

	// The buffer is a copy of the string that has lower case letters, and
	// that has a NUL for each space and each hyphen, and a NUL at the end.
	// Each word is then a C string in the buffer.
	buf := make([]byte, len(s)+1)
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'A' && c <= 'Z':
			buf[i] = c - 'A' + 'a'
		case c == ' ' || c == '-':
			buf[i] = 0
		default:
			buf[i] = c
		}
	}

	// wordAt returns the word that starts at a position in the buffer.
	wordAt := func(pos int) string {
		end := pos
		for buf[end] != 0 {
			end++
		}
		return string(buf[pos:end])
	}

	pos := 0      // pos is the position of the current word.
	end := length // end is the position after the last word.

	// The first word may be "very".
	very := false
	if wordAt(pos) == "very" {
		very = true
		pos += len(wordAt(pos)) + 1
		if pos >= end {
			return 0, 0, 0, false
		}
	}

	// The next word may be a lightness.
	if mod := findMod(lightTable, wordAt(pos)); mod != nil {
		if mod.word == "pale" || mod.word == "deep" {
			very = true
		}
		pos += len(wordAt(pos)) + 1
		if pos >= end {
			return 0, 0, 0, false
		}
		// The word "medium" does not change the lightness.
		if mod.val != 50 {
			lgt = float32(float64(mod.val) / 100.0)
		}
	} else if very {
		return 0, 0, 0, false
	}

	// The next word may be a saturation.
	if mod := findMod(satTable, wordAt(pos)); mod != nil {
		sat = float32(float64(mod.val) / 100.0)
		pos += len(wordAt(pos)) + 1
		if pos >= end {
			return 0, 0, 0, false
		}
	}

	var blend, h1, l1, s1 float32
	if pos+len(wordAt(pos)) < end {
		// There are two words or more, and this is the first.
		word := wordAt(pos)
		var c *colorName
		if c = findColor(word); c != nil {
			blend = 0.5
		} else if c = findIsh(word); c != nil {
			blend = 0.25
		} else {
			return 0, 0, 0, false
		}
		h1 = c.hue
		l1 = float32(float64(c.lgt) / 100.0)
		s1 = float32(float64(c.sat) / 100.0)
		pos += len(word) + 1
	}

	// This is the second word, or the only one.  No word may follow it.
	c := findColor(wordAt(pos))
	if c == nil || pos+len(wordAt(pos)) < end {
		return 0, 0, 0, false
	}
	h2 := c.hue
	l2 := float32(float64(c.lgt) / 100.0)
	s2 := float32(float64(c.sat) / 100.0)

	// The phrase is valid.  The two colours are interpolated.
	if blend > 0 {
		bl2 := float32(1.0 - float64(blend))

		switch {
		case s1 == 0.0:
			// The first colour has no hue, and h2 does not change.
		case s2 == 0.0:
			h2 = h1
		case h2-h1 > 180:
			h2 = float32(blend*h1) + float32(bl2*(h2-360))
		case h1-h2 > 180:
			h2 = float32(blend*(h1-360)) + float32(bl2*h2)
		default:
			h2 = float32(blend*h1) + float32(bl2*h2)
		}
		if h2 < 0 {
			h2 += 360
		}

		l2 = float32(blend*l1) + float32(bl2*l2)
		s2 = float32(blend*s1) + float32(bl2*s2)
	}

	// The lightness and the saturation are modified.
	if lgt >= 0.0 {
		if very {
			l2 = float32(float64(float32(2*lgt)+l2) / 3.0)
		} else {
			l2 = float32(float64(lgt+float32(2*l2)) / 3.0)
		}
	}
	s2 = float32(s2 * sat)

	// The hue, lightness and saturation are converted to red, green and
	// blue, by the method of Foley and Van Dam, first edition, page 619.
	var r2, g2, b2 float32
	if s2 == 0 {
		r2, g2, b2 = l2, l2, l2
	} else {
		var m1, m2 float32
		if l2 < 0.5 {
			m2 = float32(l2 * (1 + s2))
		} else {
			m2 = l2 + s2 - float32(l2*s2)
		}
		m1 = float32(2*l2) - m2
		r2 = float32(rgbVal(float64(m1), float64(m2), float64(h2+120)))
		g2 = float32(rgbVal(float64(m1), float64(m2), float64(h2)))
		b2 = float32(rgbVal(float64(m1), float64(m2), float64(h2-120)))
	}

	// The result is scaled and truncated.
	r = int64(float32(65535 * r2))
	g = int64(float32(65535 * g2))
	b = int64(float32(65535 * b2))
	return r, g, b, true
}

// rgbVal is the helper function of the conversion from hue, lightness and
// saturation to red, green and blue.
func rgbVal(n1, n2, hue float64) float64 {
	if hue > 360 {
		hue -= 360
	} else if hue < 0 {
		hue += 360
	}

	switch {
	case hue < 60:
		return n1 + (n2-n1)*hue/60.0
	case hue < 180:
		return n2
	case hue < 240:
		return n1 + (n2-n1)*(240-hue)/60.0
	default:
		return n1
	}
}

// findMod returns the entry of a table of modifiers for a word, or nil.
func findMod(table []colorMod, word string) *colorMod {
	for i := range table {
		if table[i].word == word {
			return &table[i]
		}
	}
	return nil
}

// findColor returns the colour that has a name, or nil.
func findColor(name string) *colorName {
	for i := range colorTable {
		if colorTable[i].name == name {
			return &colorTable[i]
		}
	}
	return nil
}

// findIsh returns the colour whose form that ends in "ish" is a word, or nil.
func findIsh(word string) *colorName {
	for i := range colorTable {
		if colorTable[i].ish == word {
			return &colorTable[i]
		}
	}
	return nil
}

// isSpace reports whether c is white space, as isspace does in the C locale.
func isSpace(c byte) bool {
	return c == ' ' || (c >= '\t' && c <= '\r')
}

// isAlnum reports whether c is a letter or a digit, as isalnum does in the
// C locale.
func isAlnum(c byte) bool {
	return isDecimalDigit(c) || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// isDecimalDigit reports whether c is a decimal digit.
func isDecimalDigit(c byte) bool {
	return c >= '0' && c <= '9'
}

// isHexDigit reports whether c is a hexadecimal digit.
func isHexDigit(c byte) bool {
	_, ok := hexDigit(c)
	return ok
}
