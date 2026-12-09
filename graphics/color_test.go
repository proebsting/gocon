package graphics

import (
	"strings"
	"testing"
)

// TestParseColor checks colour specifications whose values were found by
// evaluating the C code of Icon 9 by hand.
func TestParseColor(t *testing.T) {
	tests := []struct {
		spec    string
		r, g, b uint16
	}{
		// Three numbers with commas between them.
		{"0,0,0", 0, 0, 0},
		{"65535,65535,65535", 65535, 65535, 65535},
		{"1,2,3", 1, 2, 3},
		{"  1,2,3", 1, 2, 3},
		{"1, 2,\t3", 1, 2, 3},
		{"+1,2,3", 1, 2, 3},
		{"1.9,2.5,3e1", 1, 2, 30},
		{"-0.5,0,0", 0, 0, 0},
		{"0x10,0X.8p1,1.", 16, 1, 1},
		{"65535.9,0,0", 65535, 0, 0},

		// Hexadecimal values.
		{"#000", 0, 0, 0},
		{"#fff", 65535, 65535, 65535},
		{"#f00", 65535, 0, 0},
		{" #123", 0x1111, 0x2222, 0x3333},
		{"#ff0000", 65535, 0, 0},
		{"#123456", 0x1212, 0x3434, 0x5656},
		{"#ABCDEF", 0xABAB, 0xCDCD, 0xEFEF},
		{"#123456789", 0x1230, 0x4560, 0x7890},
		{"#fffFFFfff", 0xFFF0, 0xFFF0, 0xFFF0},
		{"#123456789abc", 0x1234, 0x5678, 0x9ABC},
		// The "%x" conversion of sscanf accepts "0x" before the digits.
		{"#0x1234000a00", 0x0012, 0x3400, 0x0A00},

		// The colours that have names.
		{"black", 0, 0, 0},
		{"blue", 0, 0, 65535},
		{"brown", 32767, 16383, 0},
		{"cyan", 0, 65535, 65535},
		{"gray", 32767, 32767, 32767},
		{"green", 0, 65535, 0},
		{"grey", 32767, 32767, 32767},
		{"magenta", 65535, 0, 65535},
		{"orange", 65535, 16383, 0},
		{"pink", 65535, 32767, 40959},
		{"purple", 32767, 0, 65535},
		{"red", 65535, 0, 0},
		{"violet", 49151, 32767, 65535},
		{"white", 65535, 65535, 65535},
		{"yellow", 65535, 65535, 0},

		// Letters of either case, and spaces before and after.
		{"RED", 65535, 0, 0},
		{"  red  ", 65535, 0, 0},
		{"Light-Blue", 21845, 21845, 65535},

		// Lightness.
		{"medium red", 65535, 0, 0},
		{"very medium red", 65535, 0, 0},
		{"light red", 65535, 21845, 21845},
		{"light blue", 21845, 21845, 65535},
		{"dark red", 43690, 0, 0},
		{"deep red", 21845, 0, 0},
		{"very dark red", 21845, 0, 0},
		{"very deep red", 21845, 0, 0},
		{"dark gray", 21845, 21845, 21845},
		{"light gray", 43690, 43690, 43690},
		{"dark white", 43690, 43690, 43690},
		// The single-precision arithmetic of Icon makes the largest
		// component of a pale colour 65534.
		{"pale red", 65534, 43690, 43690},
		{"very light red", 65534, 43690, 43690},
		{"pale yellow", 65534, 65534, 43690},

		// Saturation.
		{"vivid red", 65535, 0, 0},
		{"strong red", 57343, 8191, 8191},
		{"moderate red", 49151, 16383, 16383},
		{"weak red", 40959, 24575, 24575},
		{"weak gray", 32767, 32767, 32767},

		// Two colours.
		{"purple-magenta", 49151, 0, 65535},
		{"purple magenta", 49151, 0, 65535},
		{"greenish blue", 0, 32767, 65535},
		{"dark greenish blue", 0, 21845, 43690},
		{"red-magenta", 65535, 0, 32767},
		{"magenta-red", 65535, 0, 32767},
		{"reddish gray", 40959, 24575, 24575},
		{"grayish red", 57343, 8191, 8191},
		{"red-yellow", 65535, 32767, 0},
		{"blue cyan", 0, 32767, 65535},
		{"whitish black", 16383, 16383, 16383},
		{"red red", 65535, 0, 0},
		{"reddish red", 65535, 0, 0},
	}
	for _, tt := range tests {
		r, g, b, ok := parseColor(tt.spec)
		if !ok {
			t.Errorf("parseColor(%q) is not a colour, want %d,%d,%d", tt.spec, tt.r, tt.g, tt.b)
		} else if r != tt.r || g != tt.g || b != tt.b {
			t.Errorf("parseColor(%q) = %d,%d,%d, want %d,%d,%d", tt.spec, r, g, b, tt.r, tt.g, tt.b)
		}
	}
}

// TestParseColorFails checks strings that are not colours.
func TestParseColorFails(t *testing.T) {
	specs := []string{
		"",
		"   ",
		// Numbers.
		"65536,0,0",
		"0,65536,0",
		"0,0,65536",
		"-1,0,0",
		"1,2",
		"1,2,",
		"1,2,3,4",
		"1,2,3 ",
		"1 ,2,3",
		"1;2;3",
		"1e,2,3",
		"1e99,2,3",
		"nan,0,0",
		// Hexadecimal values.
		"#",
		"#ff",
		"#ffff",
		"#fffff",
		"#fffffff",
		"#ffffffffffffff",
		"#ggg",
		"#ffg",
		"#fff ",
		"# fff",
		"#ff ff ff",
		// Phrases.
		"very",
		"very red",
		"very vivid red",
		"light",
		"light vivid",
		"vivid light red",
		"reddish",
		"reddish bluish",
		"red green blue",
		"red  blue",
		"red--blue",
		"-red",
		"red-",
		"redish blue",
		"light very red",
		"red\t",
		"light\tred",
		"pale pale red",
		"medium",
		// The names that only a window system knows.
		"navy",
		"LightSteelBlue",
		"rgb:ff/00/00",
	}
	for _, spec := range specs {
		if r, g, b, ok := parseColor(spec); ok {
			t.Errorf("parseColor(%q) = %d,%d,%d, want not a colour", spec, r, g, b)
		}
	}
}

// TestParseColorTrailing checks what follows a phrase.  Spaces may follow
// it, and other white space may follow those spaces.
func TestParseColorTrailing(t *testing.T) {
	for _, spec := range []string{"red ", "red   ", "red \t", "red \n"} {
		if r, g, b, ok := parseColor(spec); !ok || r != 65535 || g != 0 || b != 0 {
			t.Errorf("parseColor(%q) = %d,%d,%d,%v, want 65535,0,0,true", spec, r, g, b, ok)
		}
	}
	// The string ends at a NUL character, as a C string does.
	if r, g, b, ok := parseColor("red\x00blue"); !ok || r != 65535 || g != 0 || b != 0 {
		t.Errorf("parseColor(\"red\\x00blue\") = %d,%d,%d,%v, want 65535,0,0,true", r, g, b, ok)
	}
}

// TestParseColorLength checks the longest phrase.  A phrase must be shorter
// than 40 characters, and the longest phrase of the grammar has 39.
func TestParseColorLength(t *testing.T) {
	longest := "very medium moderate magentaish magenta"
	if len(longest) != 39 {
		t.Fatalf("the phrase has %d characters, want 39", len(longest))
	}
	if _, _, _, ok := parseColor(longest); !ok {
		t.Errorf("parseColor(%q) is not a colour", longest)
	}
	// The trailing spaces do not count.
	if _, _, _, ok := parseColor(longest + "     "); !ok {
		t.Errorf("parseColor(%q) is not a colour", longest+"     ")
	}
}

// TestColorPhraseGrammar checks that every phrase of the grammar is a
// colour, with a space or a hyphen between the words.
func TestColorPhraseGrammar(t *testing.T) {
	lights := []string{"", "pale", "light", "medium", "dark", "deep",
		"very pale", "very light", "very medium", "very dark", "very deep"}
	sats := []string{"", "weak", "moderate", "strong", "vivid"}
	firsts := []string{""}
	for _, c := range colorTable {
		firsts = append(firsts, c.name, c.ish)
	}
	count := 0
	for _, light := range lights {
		for _, sat := range sats {
			for _, first := range firsts {
				for _, c := range colorTable {
					var words []string
					for _, w := range []string{light, sat, first, c.name} {
						if w != "" {
							words = append(words, w)
						}
					}
					for _, sep := range []string{" ", "-"} {
						spec := strings.Join(words, sep)
						lr, lg, lb, ok := colorPhrase(spec)
						if !ok {
							t.Errorf("colorPhrase(%q) is not a colour", spec)
							continue
						}
						if lr < 0 || lr > 65535 || lg < 0 || lg > 65535 || lb < 0 || lb > 65535 {
							t.Errorf("colorPhrase(%q) = %d,%d,%d, out of range", spec, lr, lg, lb)
						}
						count++
					}
				}
			}
		}
	}
	if want := 11 * 5 * 31 * 15 * 2; count != want {
		t.Errorf("%d phrases are colours, want %d", count, want)
	}
}

// allPalettes returns the names of all the palettes.
func allPalettes() []string {
	names := []string{"c1", "c2", "c3", "c4", "c5", "c6"}
	for n := 2; n <= 256; n++ {
		names = append(names, "g"+itoa(n))
	}
	return names
}

// itoa returns the decimal form of a number that is not negative.
func itoa(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	return itoa(n/10) + string(rune('0'+n%10))
}

// TestPaletteChars checks the characters of the palettes.
func TestPaletteChars(t *testing.T) {
	lengths := map[string]int{
		"c1": 90, "c2": 9, "c3": 31, "c4": 73, "c5": 141, "c6": 241,
		"g2": 2, "g16": 16, "g64": 64, "g65": 65, "g256": 256,
	}
	for name, want := range lengths {
		chars, ok := paletteChars(name)
		if !ok || len(chars) != want {
			t.Errorf("paletteChars(%q) has %d characters, ok %v, want %d", name, len(chars), ok, want)
		}
	}

	exact := map[string]string{
		"c1":  "0123456789?!nNAa#@oOBb$%pPCc&|qQDd,.rREe;:sSFf+-tTGg*/uUHh`'vVIi<>wWJj()xXKk[]yYLl{}zZMm^=",
		"c2":  "kbgcrmywx",
		"c3":  "@ABCDEFGHIJKLMNOPQRSTUVWXYZabcd",
		"c4":  "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz{}$%&*+-/?@",
		"g2":  "01",
		"g16": "0123456789ABCDEF",
		"g64": "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz{}",
		"g65": allChars[:65],
		"c5":  allChars[:141],
	}
	for name, want := range exact {
		if chars, _ := paletteChars(name); chars != want {
			t.Errorf("paletteChars(%q) = %q, want %q", name, chars, want)
		}
	}

	// The characters of a palette are all different, and each has a colour.
	for _, name := range allPalettes() {
		chars, ok := paletteChars(name)
		if !ok {
			t.Errorf("paletteChars(%q) is not a palette", name)
			continue
		}
		seen := map[byte]bool{}
		for i := 0; i < len(chars); i++ {
			if seen[chars[i]] {
				t.Errorf("paletteChars(%q) has %q twice", name, chars[i])
			}
			seen[chars[i]] = true
		}
		for c := 0; c < 256; c++ {
			if _, _, _, ok := paletteColor(name, byte(c)); ok != seen[byte(c)] {
				t.Errorf("paletteColor(%q, %q) ok is %v, want %v", name, byte(c), ok, seen[byte(c)])
			}
		}
	}
}

// TestPaletteNames checks the names of palettes, which Icon reads with the
// format "%c%d%c" of sscanf.
func TestPaletteNames(t *testing.T) {
	good := map[string]int{
		"c1": 1, "c6": 6, "g2": -2, "g256": -256,
		"c01": 1, "c 3": 3, "c+3": 3, "g\t16": -16, "c1\x00x": 1,
	}
	for name, want := range good {
		if n := palNum(name); n != want {
			t.Errorf("palNum(%q) = %d, want %d", name, n, want)
		}
	}
	bad := []string{"", "c", "g", "c0", "c7", "g0", "g1", "g257", "C1", "G2",
		"x3", "c1 ", "c1x", "c-1", "g-2", "c1.0", "1", "cc1", "c99999999999999999999"}
	for _, name := range bad {
		if n := palNum(name); n != 0 {
			t.Errorf("palNum(%q) = %d, want 0", name, n)
		}
		if _, ok := paletteChars(name); ok {
			t.Errorf("paletteChars(%q) is a palette", name)
		}
		if _, _, _, ok := paletteColor(name, '0'); ok {
			t.Errorf("paletteColor(%q, '0') is a colour", name)
		}
		if _, ok := paletteKey(name, 0, 0, 0); ok {
			t.Errorf("paletteKey(%q, 0, 0, 0) is a key", name)
		}
	}
}

// TestPaletteColor checks the colours of some characters, whose values
// were found from the tables and the arithmetic of the C code.
func TestPaletteColor(t *testing.T) {
	tests := []struct {
		palette string
		c       byte
		r, g, b uint16
	}{
		{"c1", '0', 0, 0, 0},
		{"c1", '1', 10922, 10922, 10922},
		{"c1", '3', 32767, 32767, 32767},
		{"c1", '6', 65535, 65535, 65535},
		{"c1", '7', 65535, 32767, 40959}, // pink
		{"c1", '?', 32767, 16383, 0},     // brown
		{"c1", 'A', 65535, 0, 0},
		{"c1", 'D', 65535, 65535, 0},
		{"c1", 'F', 0, 65535, 0},
		{"c1", 'H', 0, 65535, 65535},
		{"c1", 'J', 0, 0, 65535},
		{"c1", 'L', 65535, 0, 65535},
		{"c1", 'n', 21845, 0, 0},
		{"c1", '=', 40959, 24575, 32767},
		{"c2", 'k', 0, 0, 0},
		{"c2", 'b', 0, 0, 65535},
		{"c2", 'g', 0, 65535, 0},
		{"c2", 'c', 0, 65535, 65535},
		{"c2", 'r', 65535, 0, 0},
		{"c2", 'm', 65535, 0, 65535},
		{"c2", 'y', 65535, 65535, 0},
		{"c2", 'w', 65535, 65535, 65535},
		{"c2", 'x', 32767, 32767, 32767},
		{"c3", '@', 0, 0, 0},
		{"c3", 'A', 0, 0, 32767},
		{"c3", 'M', 32767, 32767, 32767},
		{"c3", 'Z', 65535, 65535, 65535},
		{"c3", 'a', 10922, 10922, 10922},
		{"c3", 'd', 54612, 54612, 54612},
		{"c4", '0', 0, 0, 0},
		{"c4", '3', 0, 0, 65535},
		{"c4", '}', 65535, 65535, 65535},
		{"c5", 0, 0, 0, 0},
		{"c5", 124, 65535, 65535, 65535},
		{"c5", 4, 0, 0, 65535},
		{"c6", 0, 0, 0, 0},
		{"c6", 215, 65535, 65535, 65535},
		{"c6", 5, 0, 0, 65535},
		{"g2", '0', 0, 0, 0},
		{"g2", '1', 65535, 65535, 65535},
		{"g3", '1', 32767, 32767, 32767},
		{"g5", '1', 16383, 16383, 16383},
		{"g16", 'F', 65535, 65535, 65535},
		{"g64", '}', 65535, 65535, 65535},
		{"g256", 0, 0, 0, 0},
		{"g256", 1, 257, 257, 257},
		{"g256", 128, 32896, 32896, 32896},
	}
	for _, tt := range tests {
		r, g, b, ok := paletteColor(tt.palette, tt.c)
		if !ok {
			t.Errorf("paletteColor(%q, %q) is not a colour", tt.palette, tt.c)
		} else if r != tt.r || g != tt.g || b != tt.b {
			t.Errorf("paletteColor(%q, %q) = %d,%d,%d, want %d,%d,%d",
				tt.palette, tt.c, r, g, b, tt.r, tt.g, tt.b)
		}
	}

	notInPalette := []struct {
		palette string
		c       byte
	}{
		{"c1", '~'}, {"c1", ' '}, {"c1", '"'}, {"c2", 'K'}, {"c3", 'e'},
		{"c4", '~'}, {"c5", 141}, {"c6", 241}, {"g2", '2'}, {"g16", 'G'}, {"g255", 255},
	}
	for _, tt := range notInPalette {
		if _, _, _, ok := paletteColor(tt.palette, tt.c); ok {
			t.Errorf("paletteColor(%q, %q) is a colour", tt.palette, tt.c)
		}
	}
}

// TestPaletteRoundTrip checks that the key of the colour of a character is
// the character, for every character of every palette.  This includes the
// palette c1, whose keys are from a cube of 10 by 10 by 10.
func TestPaletteRoundTrip(t *testing.T) {
	for _, name := range allPalettes() {
		chars, _ := paletteChars(name)
		failed := ""
		for i := 0; i < len(chars); i++ {
			c := chars[i]
			r, g, b, _ := paletteColor(name, c)
			key, ok := paletteKey(name, r, g, b)
			if !ok {
				t.Errorf("paletteKey(%q, %d, %d, %d) is not a key", name, r, g, b)
			} else if key != c {
				failed += string(c)
			}
		}
		if failed != "" {
			t.Errorf("palette %q: the characters %q do not round trip", name, failed)
		}
	}
}

// TestPaletteKey checks the keys of some colours.
func TestPaletteKey(t *testing.T) {
	tests := []struct {
		palette string
		r, g, b uint16
		key     byte
	}{
		{"c1", 0, 0, 0, '0'},
		{"c1", 65535, 65535, 65535, '6'},
		{"c1", 32768, 32768, 32768, '3'},
		{"c1", 65535, 0, 0, 'A'},
		{"c1", 0, 65535, 0, 'F'},
		{"c1", 0, 0, 65535, 'J'},
		{"c1", 65535, 65535, 0, 'D'},
		{"c1", 0, 65535, 65535, 'H'},
		{"c1", 65535, 0, 65535, 'L'},
		{"c1", 65535, 65535, 65534, '6'}, // The last entry of the cube.
		{"c2", 0, 0, 0, 'k'},
		{"c2", 65535, 65535, 65535, 'w'},
		{"c2", 30000, 30000, 30000, 'x'},
		{"c2", 30000, 30000, 30001, 'k'}, // An extra gray needs equal components.
		{"c2", 65535, 0, 0, 'r'},
		{"c2", 40000, 20000, 50000, 'm'},
		{"c3", 65535, 32767, 0, 'U'},
		{"c4", 65535, 65535, 65535, '}'},
		{"c5", 65535, 65535, 65535, 124},
		{"c6", 65535, 65535, 65535, 215},
		{"g2", 65535, 0, 0, '0'},
		{"g2", 0, 65535, 0, '1'},
		{"g16", 65535, 65535, 65535, 'F'},
		{"g256", 65535, 65535, 65535, 255},
		{"g256", 0, 0, 0, 0},
	}
	for _, tt := range tests {
		key, ok := paletteKey(tt.palette, tt.r, tt.g, tt.b)
		if !ok || key != tt.key {
			t.Errorf("paletteKey(%q, %d, %d, %d) = %q, %v, want %q",
				tt.palette, tt.r, tt.g, tt.b, key, ok, tt.key)
		}
	}

	// Every colour has a key that is a character of the palette.
	for _, name := range allPalettes() {
		chars, _ := paletteChars(name)
		for r := 0; r <= 65535; r += 4369 {
			for g := 0; g <= 65535; g += 4369 {
				for b := 0; b <= 65535; b += 4369 {
					key, _ := paletteKey(name, uint16(r), uint16(g), uint16(b))
					if strings.IndexByte(chars, key) < 0 {
						t.Errorf("paletteKey(%q, %d, %d, %d) = %q, not in the palette", name, r, g, b, key)
					}
				}
			}
		}
	}
}

// TestTransparent checks the transparent characters.
func TestTransparent(t *testing.T) {
	for c := 0; c < 256; c++ {
		want := c == '~' || c == 0xFF
		if got := isTransparent(byte(c)); got != want {
			t.Errorf("isTransparent(%q) = %v, want %v", byte(c), got, want)
		}
	}
	tests := []struct {
		palette string
		c       byte
		want    bool
	}{
		{"c1", '~', true}, {"c1", 0xFF, true}, {"c1", '0', false}, {"c1", ' ', false},
		{"c4", '~', true}, {"g64", '~', true}, {"g126", '~', true},
		// A character of the palette is a colour.
		{"c5", '~', false}, {"c5", 0xFF, true},
		{"c6", '~', false}, {"c6", 0xFF, true},
		{"g127", '~', false}, {"g255", 0xFF, true},
		{"g256", '~', false}, {"g256", 0xFF, false},
		{"zz", '~', false},
	}
	for _, tt := range tests {
		if got := paletteTransparent(tt.palette, tt.c); got != tt.want {
			t.Errorf("paletteTransparent(%q, %q) = %v, want %v", tt.palette, tt.c, got, tt.want)
		}
	}
}
