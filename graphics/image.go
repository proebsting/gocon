package graphics

import (
	"bufio"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	_ "image/jpeg" // (read only)
	"image/png"
	"os"
	"strings"

	"gocon/ext"
)

// This file is images: the files that ReadImage reads and WriteImage
// writes, the strings that DrawImage draws, and what Pixel and
// CopyArea do with the pixels of a canvas.

// readImageFile reads an image file: a GIF, as Icon reads, or a PNG or
// JPEG.
func readImageFile(name string) (image.Image, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(bufio.NewReader(f))
	return img, err
}

// set makes the pixel (x, y) the colour, if the context does not clip
// it: for images, which are put as they are, whatever the drawing
// operation.
func (w *window) set(area image.Rectangle, x, y int, r, g, b uint8) {
	if (image.Point{x, y}).In(area) {
		p := w.c.img.Pix[y*w.c.img.Stride+x*4:]
		p[0], p[1], p[2], p[3] = r, g, b, 0xFF
	}
}

// area is the pixels that the window can draw: those of the canvas
// that the context does not clip.
func (w *window) area() image.Rectangle {
	if w.x.clipping {
		return w.c.img.Rect.Intersect(w.x.clip)
	}
	return w.c.img.Rect
}

// putImage puts the image with its corner at (x, y).  What is
// transparent in it is left as it was.
func (w *window) putImage(img image.Image, x, y int) {
	b := img.Bounds()
	area := w.area()
	for iy := b.Min.Y; iy < b.Max.Y; iy++ {
		for ix := b.Min.X; ix < b.Max.X; ix++ {
			r, g, bl, a := img.At(ix, iy).RGBA()
			if a < 0x8000 {
				continue
			}
			w.set(area, x+ix-b.Min.X, y+iy-b.Min.Y, uint8(r>>8), uint8(g>>8), uint8(bl>>8))
		}
	}
	w.c.touched(image.Rect(x, y, x+b.Dx(), y+b.Dy()))
}

// drawImage is DrawImage(w, x, y, s), with x and y moved by dx and dy.
// The string is "width,#digits", an image of two colours whose rows
// are hexadecimal numbers, with "~" for "#" if the pixels that are not
// set are to be left alone; or "width,palette,characters", an image
// with a character for each pixel.  It fails if the string is neither.
func (w *window) drawImage(x, y int, s string) ([]ext.Value, error) {
	number := func() int {
		s = strings.TrimLeft(s, " ")
		n := 0
		for len(s) > 0 && s[0] >= '0' && s[0] <= '9' {
			n = 10*n + int(s[0]-'0')
			s = s[1:]
		}
		s = strings.TrimLeft(s, " ")
		return n
	}
	width := number()
	if width == 0 || !strings.HasPrefix(s, ",") {
		return ext.Fail()
	}
	s = strings.TrimLeft(s[1:], " ")
	if s == "" {
		return ext.Fail()
	}
	area := w.area()
	punctuation := func(c byte) bool { return c == ' ' || c == ',' }

	if kind := s[0]; kind == '#' || kind == '~' {
		var digits []byte
		for i := 1; i < len(s); i++ {
			c := s[i]
			switch {
			case c >= '0' && c <= '9':
				digits = append(digits, c-'0')
			case c >= 'a' && c <= 'f':
				digits = append(digits, c-'a'+10)
			case c >= 'A' && c <= 'F':
				digits = append(digits, c-'A'+10)
			case !punctuation(c):
				return ext.Fail()
			}
		}
		per := (width + 3) / 4
		if len(digits) == 0 || len(digits)%per != 0 {
			return ext.Fail()
		}
		// a row is a number, whose lowest bit is the leftmost pixel
		for row := 0; row*per < len(digits); row++ {
			for col := 0; col < width; col++ {
				d := digits[row*per+per-1-col/4]
				switch {
				case d>>(col%4)&1 != 0:
					w.set(area, x+col, y+row, w.x.fg.r, w.x.fg.g, w.x.fg.b)
				case kind == '#':
					w.set(area, x+col, y+row, w.x.bg.r, w.x.bg.g, w.x.bg.b)
				}
			}
		}
		w.c.touched(image.Rect(x, y, x+width, y+len(digits)/per))
		return ext.One(nil)
	}

	comma := strings.IndexByte(s, ',')
	if comma < 0 {
		return ext.Fail()
	}
	pal := strings.TrimRight(s[:comma], " ")
	if palNum(pal) == 0 {
		return ext.Fail()
	}
	entries := palSetup(palNum(pal))
	var data []byte
	for i := comma + 1; i < len(s); i++ {
		c := s[i]
		if entries[c].valid || entries[c].transpt {
			data = append(data, c)
		} else if !punctuation(c) {
			return ext.Fail()
		}
	}
	if len(data) == 0 || len(data)%width != 0 {
		return ext.Fail()
	}
	for i, c := range data {
		e := entries[c]
		if !e.valid {
			continue // transparent
		}
		w.set(area, x+i%width, y+i/width, uint8(e.r>>8), uint8(e.g>>8), uint8(e.b>>8))
	}
	w.c.touched(image.Rect(x, y, x+width, y+len(data)/width))
	return ext.One(nil)
}

// writeImage is WriteImage: it writes the pixels of r as the file
// name, as a PNG if the name ends in .png, and otherwise as a GIF, as
// Icon does.  A GIF has 256 colours at most, and an image of more is
// written in those that are nearest.
func (w *window) writeImage(name string, r image.Rectangle) bool {
	sub := w.c.img.SubImage(r)
	f, err := os.Create(name)
	if err != nil {
		return false
	}
	out := bufio.NewWriter(f)
	if strings.HasSuffix(strings.ToLower(name), ".png") {
		err = png.Encode(out, sub)
	} else {
		err = gif.Encode(out, exact(sub), nil)
	}
	if err == nil {
		err = out.Flush()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err == nil
}

// exact returns the image with a palette of just its colours, if they
// are 256 at most, so that a GIF has them as they are; and otherwise
// the image as it is.
func exact(img image.Image) image.Image {
	b := img.Bounds()
	index := map[color.RGBA]uint8{}
	var pal color.Palette
	out := image.NewPaletted(image.Rect(0, 0, b.Dx(), b.Dy()), nil)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
			i, ok := index[c]
			if !ok {
				if len(pal) == 256 {
					return img
				}
				i = uint8(len(pal))
				index[c] = i
				pal = append(pal, c)
			}
			out.SetColorIndex(x-b.Min.X, y-b.Min.Y, i)
		}
	}
	out.Palette = pal
	return out
}

// copyArea is CopyArea: the pixels of the rectangle r of w go to to,
// with their corner at (x, y).  What r has outside the canvas comes as
// the background of to.
func (w *window) copyArea(to *window, r image.Rectangle, x, y int) {
	src := image.NewRGBA(r)
	bg := to.x.bg
	draw.Draw(src, r, image.NewUniform(color.RGBA{bg.r, bg.g, bg.b, 0xFF}), image.Point{}, draw.Src)
	draw.Draw(src, r.Intersect(w.c.img.Rect), w.c.img, r.Intersect(w.c.img.Rect).Min, draw.Src)
	to.putImage(src, x, y)
}

// pixels is Pixel: the colours of the pixels of r, row by row, each as
// "r,g,b" with numbers to 65535.
func (w *window) pixels(r image.Rectangle) []ext.Value {
	var out []ext.Value
	var last string // (one string for a run of pixels of one colour)
	var lr, lg, lb uint8
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			cr, cg, cb := w.x.bg.r, w.x.bg.g, w.x.bg.b
			if (image.Point{x, y}).In(w.c.img.Rect) {
				p := w.c.img.Pix[y*w.c.img.Stride+x*4:]
				cr, cg, cb = p[0], p[1], p[2]
			}
			if last == "" || cr != lr || cg != lg || cb != lb {
				lr, lg, lb = cr, cg, cb
				last = fmt.Sprintf("%d,%d,%d", int(cr)*257, int(cg)*257, int(cb)*257)
			}
			out = append(out, last)
		}
	}
	return out
}
