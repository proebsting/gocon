package graphics

// This file is a port of the colour palettes of Icon 9, which are in
// src/runtime/rcolor.r.  The functions PaletteChars, PaletteColor and
// PaletteKey of src/runtime/fwindow.r use them.
//
// The palettes are c1 to c6, which have colours, and g2 to g256, which have
// shades of gray.  A palette has a number, as in the C code: the number of
// the palette cN is N, and the number of the palette gN is -N.

// c1List is the characters of the palette c1.
const c1List = "0123456789?!nNAa#@oOBb$%pPCc&|" +
	"qQDd,.rREe;:sSFf+-tTGg*/uUHh`'vVIi<>wWJj()xXKk[]yYLl{}zZMm^="

// c2List is the characters of the palette c2.
const c2List = "kbgcrmywx"

// c3List is the characters of the palette c3.
const c3List = "@ABCDEFGHIJKLMNOPQRSTUVWXYZabcd"

// c4List is the characters of the palette c4, and those of the palettes
// g2 to g64 are at its start.
const c4List = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz{}$%&*+-/?@"

// allChars is the 256 characters in order.  The characters of the palettes
// c5, c6 and g65 to g256 are at its start.
var allChars = makeAllChars()

// makeAllChars returns the 256 characters in order.
func makeAllChars() string {
	b := make([]byte, 256)
	for i := range b {
		b[i] = byte(i)
	}
	return string(b)
}

// cGrays is, for each of the palettes c1 to c6, the characters of the
// shades of gray of the palette, from black to white.
var cGrays = [6]string{
	"0123456",
	"kxw",
	"@abMcdZ",
	"0$%&L*+-g/?@}",
	"\000}~\177\200\037\201\202\203\204>\205\206\207\210]\211\212\213\214|",
	"\000\330\331\332\333\334+\335\336\337\340\341V\342\343\344\345\346\201" +
		"\347\350\351\352\353\254\354\355\356\357\360\327",
}

// c1Side is the length of one side of the cube c1Cube.
const c1Side = 10

// c1Cube maps the colours of a cube of 10 by 10 by 10 to the characters of
// the palette c1.  The index of a colour is 100 red + 10 green + blue, where
// each component is from 0 to 9.
const c1Cube = "" +
	"00wwwWWWJJ00vvvWWWJJsttvvVVVVJsttuuVVVVIsttuuVVVIISSTTTUUUIISSTTTUUUUISSTTTUUUUHFFTTGGUUHHFFFGGGGHHH" +
	"00xxxWWWJJ!11vvWWWJJr11vvVVVjjrrtuuVVVjjrrtuuVVVIISSTTTUUUIISSTTTUUUiiSSTTTUUUiiFFffGGggHHFFffGGggHH" +
	"nzxxxXXXXJ!11xxXXXjjp1122)Vjjjrr222)Vjjjrr222>>>jjRR--//>>iiRRRT//'iiiRRff//ggiiRffffggghhFffffggghh" +
	"nzzyyXXXXKoozyyXXXjjpp222)Xjjjqq222))jjjqq222>>>jjRR--//>>iiRRR-//''iiRRff//'giiRffffggghhEffffggghh" +
	"nzzyyXXXKKoozyyXXXKK???22]]]jjqq222]]]jjqq2233>>jjRR::33>>iiRR:::/''iiRR:::/''iiEEfffggghhEEfffggghh" +
	"NNZZZYYYKKOOZZZYYYKK???@=]]]kkPP@@=]]]kkPP%%%3]]kkQQ||3344((QQ:::444((QQ:::444<<EEeee++**<EEeee++**`" +
	"NNZZZYYYYKOOZZZYYYkkOOOZ==}kkkPPP@==}}kkPP%%%=}}kkQQ|||444((QQ...444((QQe..444<<Qeeee++**<Eeeee++**`" +
	"NNZZZYYYYLOOZZZYYYkkOOOa==mkkkPPaa==}kkkPP%%%=}888QQ|||44888QQc..444[[QQcc99455<Qeeee;;55<Deeee;;;*`" +
	"AAZZMMYYLLAAaaMMmmLLBBaaammmllBBaaammmllCCbbb77788CCbbb77^[[Qcccc##^[[Qccc99$55[DDdd9&&556DDddd;;;66" +
	"AAAMMMMLLLAAaaMMmmLLBBaaammmllBBaaammmllCCbbb777llCCbbb77^^{Ccccc##^^{Dccc99$$^{DDdd9&&&66DDddd,,,66"

// c1RGB is the colours of the characters of the palette c1, in the order
// of c1List.  Each component is from 0 to 48.
var c1RGB = [...][3]uint8{
	{0, 0, 0},    // 0  black
	{8, 8, 8},    // 1  very dark gray
	{16, 16, 16}, // 2  dark gray
	{24, 24, 24}, // 3  gray
	{32, 32, 32}, // 4  light gray
	{40, 40, 40}, // 5  very light gray
	{48, 48, 48}, // 6  white
	{48, 24, 30}, // 7  pink
	{36, 24, 48}, // 8  violet
	{48, 36, 24}, // 9  very light brown
	{24, 12, 0},  // ?  brown
	{8, 4, 0},    // !  very dark brown
	{16, 0, 0},   // n  very dark red
	{32, 0, 0},   // N  dark red
	{48, 0, 0},   // A  red
	{48, 16, 16}, // a  light red
	{48, 32, 32}, // #  very light red
	{30, 18, 18}, // @  weak red
	{16, 4, 0},   // o  very dark orange
	{32, 8, 0},   // O  dark orange
	{48, 12, 0},  // B  orange
	{48, 24, 16}, // b  light orange
	{48, 36, 32}, // $  very light orange
	{30, 21, 18}, // %  weak orange
	{16, 8, 0},   // p  very dark red-yellow
	{32, 16, 0},  // P  dark red-yellow
	{48, 24, 0},  // C  red-yellow
	{48, 32, 16}, // c  light red-yellow
	{48, 40, 32}, // &  very light red-yellow
	{30, 24, 18}, // |  weak red-yellow
	{16, 16, 0},  // q  very dark yellow
	{32, 32, 0},  // Q  dark yellow
	{48, 48, 0},  // D  yellow
	{48, 48, 16}, // d  light yellow
	{48, 48, 32}, // ,  very light yellow
	{30, 30, 18}, // .  weak yellow
	{8, 16, 0},   // r  very dark yellow-green
	{16, 32, 0},  // R  dark yellow-green
	{24, 48, 0},  // E  yellow-green
	{32, 48, 16}, // e  light yellow-green
	{40, 48, 32}, // ;  very light yellow-green
	{24, 30, 18}, // :  weak yellow-green
	{0, 16, 0},   // s  very dark green
	{0, 32, 0},   // S  dark green
	{0, 48, 0},   // F  green
	{16, 48, 16}, // f  light green
	{32, 48, 32}, // +  very light green
	{18, 30, 18}, // -  weak green
	{0, 16, 8},   // t  very dark cyan-green
	{0, 32, 16},  // T  dark cyan-green
	{0, 48, 24},  // G  cyan-green
	{16, 48, 32}, // g  light cyan-green
	{32, 48, 40}, // *  very light cyan-green
	{18, 30, 24}, // /  weak cyan-green
	{0, 16, 16},  // u  very dark cyan
	{0, 32, 32},  // U  dark cyan
	{0, 48, 48},  // H  cyan
	{16, 48, 48}, // h  light cyan
	{32, 48, 48}, // `  very light cyan
	{18, 30, 30}, // '  weak cyan
	{0, 8, 16},   // v  very dark blue-cyan
	{0, 16, 32},  // V  dark blue-cyan
	{0, 24, 48},  // I  blue-cyan
	{16, 32, 48}, // i  light blue-cyan
	{32, 40, 48}, // <  very light blue-cyan
	{18, 24, 30}, // >  weak blue-cyan
	{0, 0, 16},   // w  very dark blue
	{0, 0, 32},   // W  dark blue
	{0, 0, 48},   // J  blue
	{16, 16, 48}, // j  light blue
	{32, 32, 48}, // (  very light blue
	{18, 18, 30}, // )  weak blue
	{8, 0, 16},   // x  very dark purple
	{16, 0, 32},  // X  dark purple
	{24, 0, 48},  // K  purple
	{32, 16, 48}, // k  light purple
	{40, 32, 48}, // [  very light purple
	{24, 18, 30}, // ]  weak purple
	{16, 0, 16},  // y  very dark magenta
	{32, 0, 32},  // Y  dark magenta
	{48, 0, 48},  // L  magenta
	{48, 16, 48}, // l  light magenta
	{48, 32, 48}, // {  very light magenta
	{30, 18, 30}, // }  weak magenta
	{16, 0, 8},   // z  very dark magenta-red
	{32, 0, 16},  // Z  dark magenta-red
	{48, 0, 24},  // M  magenta-red
	{48, 16, 32}, // m  light magenta-red
	{48, 32, 40}, // ^  very light magenta-red
	{30, 18, 24}, // =  weak magenta-red
}

// transparent1 is the usual transparent character of an image string.
const transparent1 = '~'

// transparent2 is the alternate transparent character of an image string.
const transparent2 = 0377

// A palEntry is what a palette says about one character.
type palEntry struct {
	r, g, b uint16 // r, g and b are the colour of the character.
	valid   bool   // valid is true if the character is in the palette.
	transpt bool   // transpt is true if the character is transparent.
}

// palNum returns the number of the palette that has a name, or 0 if there
// is no such palette.  It is 1 to 6 for "c1" to "c6", and -2 to -256 for
// "g2" to "g256".  The name is read as sscanf reads it with the format
// "%c%d%c", so that white space and a sign may precede the digits.
func palNum(name string) int {
	// The C code sees a string that ends at its first NUL character.
	for i := 0; i < len(name); i++ {
		if name[i] == 0 {
			name = name[:i]
			break
		}
	}
	if len(name) == 0 {
		return 0
	}
	c := name[0]

	pos := 1
	for pos < len(name) && isSpace(name[pos]) {
		pos++
	}
	negative := false
	if pos < len(name) && (name[pos] == '+' || name[pos] == '-') {
		negative = name[pos] == '-'
		pos++
	}
	if pos >= len(name) {
		return 0
	}
	n := 0
	for ; pos < len(name); pos++ {
		if !isDecimalDigit(name[pos]) {
			return 0
		}
		// A number this large is no palette, and it must not overflow.
		if n < 100000 {
			n = n*10 + int(name[pos]-'0')
		}
	}
	if negative {
		n = -n
	}

	if c == 'c' && n >= 1 && n <= 6 {
		return n
	}
	if c == 'g' && n >= 2 && n <= 256 {
		return -n
	}
	return 0
}

// palChars returns the characters of the palette that has the number p, in
// the order of PaletteChars.
func palChars(p int) string {
	switch p {
	case 1:
		return c1List
	case 2:
		return c2List
	case 3:
		return c3List
	case 4:
		return c4List
	case 5:
		return allChars[:141]
	case 6:
		return allChars[:241]
	}
	// The palette is a palette of shades of gray.
	if p >= -64 {
		return c4List[:-p]
	}
	return allChars[:-p]
}

// palSetup returns the table of the palette that has the number p.  The
// table has an entry for each of the 256 characters.
func palSetup(p int) *[256]palEntry {
	var pal [256]palEntry
	pal[transparent1].transpt = true
	pal[transparent2].transpt = true

	// set makes a character a valid character that has a colour.
	set := func(c byte, r, g, b uint) {
		pal[c] = palEntry{r: uint16(r), g: uint16(g), b: uint16(b), valid: true}
	}

	// A palette of shades of gray has them at equal steps.
	if p < 0 {
		n := -p
		s := palChars(p)
		m := 1.0 / float64(n-1)
		for i := 0; i < n; i++ {
			gg := uint(65535 * m * float64(i))
			set(s[i], gg, gg, gg)
		}
		return &pal
	}

	// The palette c1 is special, and it has a table of its colours.
	if p == 1 {
		for i := 0; i < len(c1List); i++ {
			t := c1RGB[i]
			set(c1List[i],
				uint(65535*(float64(t[0])/48.0)),
				uint(65535*(float64(t[1])/48.0)),
				uint(65535*(float64(t[2])/48.0)))
		}
		return &pal
	}

	// The other palettes are a colour cube and then the extra grays.
	s := palChars(p)
	next := 0
	m := 1.0 / float64(p-1)
	for r := 0; r < p; r++ {
		rr := uint(65535 * m * float64(r))
		for g := 0; g < p; g++ {
			gg := uint(65535 * m * float64(g))
			for b := 0; b < p; b++ {
				bb := uint(65535 * m * float64(b))
				set(s[next], rr, gg, bb)
				next++
			}
		}
	}
	m = 1.0 / float64(p*(p-1))
	for g := 0; g < p*(p-1); g++ {
		if g%p != 0 {
			gg := uint(65535 * m * float64(g))
			set(s[next], gg, gg, gg)
			next++
		}
	}
	return &pal
}

// rgbKey returns the character of the closest colour in the palette that
// has the number p.  The components are from 0.0 to 1.0.  In a colour
// cube, it finds an extra gray only if r, g and b are equal.
func rgbKey(p int, r, g, b float64) byte {
	// A palette of shades of gray takes the luminance of the colour.
	if p < 0 {
		s := c4List
		if p < -64 {
			s = allChars
		}
		return s[int(0.5+(0.299*r+0.587*g+0.114*b)*float64(-p-1))]
	}

	// A gray is a character of the grays of the palette.
	if r == g && g == b {
		m := float64(p * (p - 1))
		if p == 1 {
			m = 6
		}
		return cGrays[p-1][int(0.501+m*g)]
	}

	// Any other colour is a character of the cube of the palette.
	n := p
	if p == 1 {
		n = c1Side
	}
	m := float64(n - 1)
	i := int(0.501 + m*r)
	i = n*i + int(0.501+m*g)
	i = n*i + int(0.501+m*b)
	if p == 1 {
		return c1Cube[i]
	}
	return palChars(p)[i]
}

// paletteChars is PaletteChars(p): the characters of the palette named p
// (e.g. "c1", "c3", "g16"), in Icon's order; ok false if p is no palette.
func paletteChars(p string) (chars string, ok bool) {
	n := palNum(p)
	if n == 0 {
		return "", false
	}
	return palChars(n), true
}

// paletteColor is PaletteColor(p, c): the colour of the character c in
// the palette p.  ok false if p is no palette or c is not a character of it.
func paletteColor(p string, c byte) (r, g, b uint16, ok bool) {
	n := palNum(p)
	if n == 0 {
		return 0, 0, 0, false
	}
	e := palSetup(n)[c]
	if !e.valid {
		return 0, 0, 0, false
	}
	return e.r, e.g, e.b, true
}

// paletteKey is PaletteKey(p, colour): the character of palette p that is
// closest to the colour, by Icon's own rule.  ok false if p is no palette.
func paletteKey(p string, r, g, b uint16) (key byte, ok bool) {
	n := palNum(p)
	if n == 0 {
		return 0, false
	}
	return rgbKey(n, float64(r)/65535.0, float64(g)/65535.0, float64(b)/65535.0), true
}

// isTransparent reports whether c is one of the two characters that are
// transparent in an image string drawn with DrawImage: "~" and "\377".
// A palette that has one of them as a character gives it a colour, and
// paletteTransparent allows for that.
func isTransparent(c byte) bool {
	return c == transparent1 || c == transparent2
}

// paletteTransparent reports whether the character c is transparent in an
// image string that DrawImage draws with the palette p.  A transparent
// character that is a character of the palette is not transparent: "~" is
// a colour in c5, c6 and g127 to g256, and "\377" is a colour in g256.
func paletteTransparent(p string, c byte) bool {
	n := palNum(p)
	if n == 0 {
		return false
	}
	return palSetup(n)[c].transpt
}
