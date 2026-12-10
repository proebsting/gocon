package graphics

import (
	"bufio"
	"compress/gzip"
	"embed"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
)

// The fonts are those that Icon has an X server give it when a program
// asks for one by its families mono, typewriter, sans and serif: the
// Misc Fixed fonts, and Adobe's Courier, Helvetica and Times, each at
// the sizes that X has them.  (Icon asks for Lucida Typewriter as mono,
// which is not free to give; the fixed fonts are mono as well.)  They
// are in the directory fonts, in X's form for fonts (BDF), with the
// characters 0 to 255; see fonts/README.md.
//
//go:embed fonts/*.bdf.gz
var fontFiles embed.FS

// A font is a face, as a program asked for it.  A face that is to be
// larger than any there is is one of them, each of whose pixels is a
// square of scale pixels.  One that is to be bold, of a family that has
// no bold at its size, is made bold: each pixel is one more wide.
type font struct {
	name  string // as the program asked for it
	face  *face
	scale int
	bold  bool
}

func (f *font) ascent() int  { return f.face.ascent * f.scale }
func (f *font) descent() int { return f.face.descent * f.scale }
func (f *font) height() int  { return f.ascent() + f.descent() }

// width is the width of the widest character, which Icon gives as the
// width of the font and uses as the width of a column of text.
func (f *font) width() int { return f.face.widest * f.scale }

func (f *font) textWidth(s string) int {
	n := 0
	for i := 0; i < len(s); i++ {
		if g := f.face.glyphs[s[i]]; g != nil {
			n += g.advance
		}
	}
	return n * f.scale
}

// A face is one font of X: the glyphs of the characters 0 to 255,
// which are nil for those it does not have.
type face struct {
	ascent, descent int // above and below the baseline
	widest          int // the greatest advance
	glyphs          [256]*glyph
}

// A glyph is the picture of a character.  Its rows go down from y
// pixels below the baseline (y is negative if it begins above), and are
// w pixels wide, from x pixels to the right of where the character is
// written: in a row, the first pixel is the highest bit of the first
// byte.  The next character is written advance pixels to the right.
type glyph struct {
	advance, x, y, w int
	rows             [][]byte
}

// on reports whether the pixel in row r and column c of the glyph is
// drawn.
func (g *glyph) on(r, c int) bool { return g.rows[r][c/8]&(0x80>>(c%8)) != 0 }

// A faceFile is a face that there is, and the file it is in.
type faceFile struct {
	family  string // in lower case, as fixed or helvetica
	bold    bool
	slanted bool // italic or oblique
	size    int  // the height in pixels that it was made for
	file    string
}

var (
	faceFiles []faceFile // all there are
	loaded    = map[string]*face{}
	loading   sync.Mutex
)

// The name of each file says what it is: family-weight-slant-size.
func init() {
	files, _ := fontFiles.ReadDir("fonts")
	for _, f := range files {
		parts := strings.Split(strings.TrimSuffix(f.Name(), ".bdf.gz"), "-")
		size, err := strconv.Atoi(parts[len(parts)-1])
		if len(parts) != 4 || err != nil {
			panic("graphics: a font file of no name that is a font's: " + f.Name())
		}
		faceFiles = append(faceFiles, faceFile{family: parts[0], bold: parts[1] == "bold",
			slanted: parts[2] != "r", size: size, file: "fonts/" + f.Name()})
	}
}

// load returns the face in the file, which it reads the first time.
func load(file string) *face {
	loading.Lock()
	defer loading.Unlock()
	if f, ok := loaded[file]; ok {
		return f
	}
	r, err := fontFiles.Open(file)
	if err == nil {
		var z io.Reader
		if z, err = gzip.NewReader(r); err == nil {
			var f *face
			if f, err = readBDF(z); err == nil {
				loaded[file] = f
				return f
			}
		}
	}
	panic(fmt.Sprintf("graphics: the font %s: %v", file, err))
}

// readBDF reads a font in the form of X's fonts called BDF ("Glyph
// Bitmap Distribution Format", of Adobe).  A character that the font
// does not have is its default character, if it has one, as X has it.
func readBDF(r io.Reader) (*face, error) {
	f := &face{}
	defaultChar := -1
	var g *glyph
	code, bitmap := -1, false // bitmap is true in the rows of a glyph
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) == 0 {
			continue
		}
		n := make([]int, len(fields)-1) // the numbers after the word
		for i, s := range fields[1:] {
			n[i], _ = strconv.Atoi(s)
		}
		switch word := fields[0]; {
		case word == "FONT_ASCENT":
			f.ascent = n[0]
		case word == "FONT_DESCENT":
			f.descent = n[0]
		case word == "DEFAULT_CHAR":
			defaultChar = n[0]
		case word == "STARTCHAR":
			g = &glyph{}
		case word == "ENCODING":
			code = n[0]
		case word == "DWIDTH":
			g.advance = n[0]
		case word == "BBX": // width, height, and the bottom left from the origin
			g.w, g.x, g.y = n[0], n[2], -(n[1] + n[3])
		case word == "BITMAP":
			bitmap = true
		case word == "ENDCHAR":
			if code >= 0 && code < 256 {
				f.glyphs[code] = g
				f.widest = max(f.widest, g.advance)
			}
			g, code, bitmap = nil, -1, false
		case bitmap: // a row of the bitmap, in hexadecimal
			row := make([]byte, len(word)/2)
			for i := range row {
				b, err := strconv.ParseUint(word[2*i:2*i+2], 16, 8)
				if err != nil {
					return nil, fmt.Errorf("a row of a glyph that is not hexadecimal: %s", word)
				}
				row[i] = byte(b)
			}
			g.rows = append(g.rows, row)
		}
	}
	if defaultChar >= 0 && defaultChar < 256 {
		if d := f.glyphs[defaultChar]; d != nil {
			for c := range f.glyphs {
				if f.glyphs[c] == nil {
					f.glyphs[c] = d
				}
			}
		}
	}
	return f, sc.Err()
}

// families are the families that a program can ask for, and the
// families of faces that they are.  Any other is fixed.
var families = map[string]string{
	"mono": "fixed", "fixed": "fixed", "lucidatypewriter": "fixed",
	"typewriter": "courier", "courier": "courier",
	"sans": "helvetica", "helvetica": "helvetica",
	"serif": "times", "times": "times",
}

// defaultFont is X's font "fixed", which a window begins with.
func defaultFont() *font {
	f, _ := parseFont("fixed")
	return f
}

// parseFont returns the font that a program asks for as s.  That is in
// Icon's form, a family and then words, such as bold and a size, with
// commas between; or is the name of a font of X, which is a name such
// as 9x15, or one in the long form of X's names
// (-adobe-helvetica-bold-r-normal--14-*).  It is false if s is neither.
//
// The face is the one of the family that is nearest the size, which is
// 14 if none is given: of those that are, one that is bold if it is to
// be, and slanted if it is to be.  Icon asks X for one that is the size
// exactly, and does not have one if X does not; this has one, as near
// as it can be.
func parseFont(s string) (*font, bool) {
	family, bold, slanted, size, ok := "", false, false, 14, false
	switch {
	case s == "fixed": // the X font, not the family of Icon
		family, size, ok = "fixed", 13, true
	case strings.HasPrefix(s, "-"):
		family, bold, slanted, size, ok = parseXLFD(s)
	default:
		if family, bold, slanted, size, ok = parseCell(s); !ok {
			family, bold, slanted, size, ok = parseIcon(s)
		}
	}
	if !ok {
		return nil, false
	}
	if f, known := families[family]; known {
		family = f
	} else {
		family = "fixed"
	}
	return choose(s, family, bold, slanted, size), true
}

// parseIcon parses a font of Icon's form.  The first word is the
// family, as in Icon, and a word that Icon does not know is not heeded.
func parseIcon(s string) (family string, bold, slanted bool, size int, ok bool) {
	size = -1
	for _, word := range strings.Split(s, ",") {
		word = strings.ToLower(strings.TrimSpace(word))
		if word == "" {
			continue
		}
		if family == "" {
			family = word
			continue
		}
		if n, err := strconv.Atoi(word); err == nil && n > 0 {
			if size != -1 && size != n {
				return "", false, false, 0, false // two sizes
			}
			size = n
			continue
		}
		bold = bold || word == "bold" || word == "demibold"
		slanted = slanted || word == "italic" || word == "oblique"
	}
	if size == -1 {
		size = 14
	}
	return family, bold, slanted, size, family != ""
}

// parseCell parses a name of X such as 9x15 or 7x13bold: a fixed font
// that is 9 pixels wide and 15 high.
func parseCell(s string) (family string, bold, slanted bool, size int, ok bool) {
	wide, rest, found := strings.Cut(s, "x")
	if _, err := strconv.Atoi(wide); err != nil || !found {
		return
	}
	high := strings.TrimRight(rest, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ")
	size, err := strconv.Atoi(high)
	if err != nil || size <= 0 {
		return
	}
	style := strings.ToLower(rest[len(high):])
	return "fixed", strings.HasPrefix(style, "b"), style == "o" || style == "oblique", size, true
}

// parseXLFD parses a name of X's long form: -foundry-family-weight-
// slant-setwidth-style-pixels-points-..., in which any field may be *.
func parseXLFD(s string) (family string, bold, slanted bool, size int, ok bool) {
	f := strings.Split(strings.ToLower(s), "-")
	field := func(i int) string {
		if i < len(f) && f[i] != "*" {
			return f[i]
		}
		return ""
	}
	family = strings.ReplaceAll(field(2), " ", "")
	bold = strings.Contains(field(3), "bold")
	slanted = field(4) == "i" || field(4) == "o"
	size = 14
	if n, err := strconv.Atoi(field(7)); err == nil && n > 0 {
		size = n
	} else if n, err := strconv.Atoi(field(8)); err == nil && n > 0 {
		size = (n + 5) / 10 // tenths of a point, which at 72 dots an inch are pixels
	}
	return family, bold, slanted, size, true
}

// choose returns the font of the family that is nearest what is asked
// for.
func choose(name, family string, bold, slanted bool, size int) *font {
	largest := 0
	for _, f := range faceFiles {
		if f.family == family {
			largest = max(largest, f.size)
		}
	}
	scale := max(1, (size+largest/2)/largest)
	size = (size + scale/2) / scale
	// better says whether a is better than b: nearer the size, then
	// bold if it is to be, then slanted if it is to be, then smaller
	better := func(a, b faceFile) bool {
		da, db := abs(a.size-size), abs(b.size-size)
		if da != db {
			return da < db
		}
		if (a.bold == bold) != (b.bold == bold) {
			return a.bold == bold
		}
		if (a.slanted == slanted) != (b.slanted == slanted) {
			return a.slanted == slanted
		}
		return a.size < b.size
	}
	var best faceFile
	for _, f := range faceFiles {
		if f.family == family && (best.file == "" || better(f, best)) {
			best = f
		}
	}
	return &font{name: name, face: load(best.file), scale: scale, bold: bold && !best.bold}
}
