package graphics

import "image"

// This file is a window as a file: what write puts in it, and what
// read takes from it, which is what the user types.

// WriteString is writes(w, s): the text is written at the text cursor,
// on its background, and the cursor moves on.  A newline goes to the
// next row, and the window scrolls when there is no room for one.
func (w *window) WriteString(s string) error {
	if w.closed {
		return failure(142, w)
	}
	for len(s) > 0 {
		n := 0
		for n < len(s) && s[n] >= ' ' && s[n] != 0x7F {
			n++
		}
		if n > 0 {
			w.text(s[:n])
			s = s[n:]
			continue
		}
		w.control(s[0])
		s = s[1:]
	}
	return nil
}

// text writes characters that are printed, at the text cursor.
func (w *window) text(s string) {
	c, f := w.c, w.x.font
	cell := image.Rect(c.x, c.y-f.ascent(), c.x+f.textWidth(s), c.y-f.ascent()+f.height())
	w.erase(cell)
	sh := w.shape()
	sh.glyphs(f, c.x, c.y, s)
	w.fill(sh, w.x.fg)
	c.x += f.textWidth(s)
}

// control writes a character that is not printed.
func (w *window) control(ch byte) {
	c, x := w.c, w.x
	switch ch {
	case '\r':
		c.x = x.dx
	case '\n':
		c.y += x.leading
		c.x = x.dx
		if over := c.y + x.font.descent() - c.height(); over > 0 {
			// scroll: all goes up, and the foot is the background
			c.y -= over
			pix, stride := c.img.Pix, c.img.Stride
			copy(pix, pix[min(over, c.height())*stride:])
			saved := x.clipping
			x.clipping = false
			w.erase(image.Rect(0, c.height()-over, c.width(), c.height()))
			x.clipping = saved
			c.touched(c.img.Rect)
		}
	case '\t':
		w.text("        "[:8-w.xToCol(c.x)&7])
	case '\b', 0x7F:
		// rub out the character before the cursor
		if c.x-x.font.width() >= x.dx {
			c.x -= x.font.width()
			w.erase(image.Rect(c.x, c.y-x.font.ascent(), c.x+x.font.width(), c.y-x.font.ascent()+x.font.height()))
		}
	}
}

// ReadLine is read(w): a line that the user types, which is shown as
// it is typed if the attribute echo is on.  It is an error if no more
// can be typed (run-time error 141 when the window is gone), as in Icon.
func (w *window) ReadLine() (string, error) {
	var line []byte
	for {
		k, err := w.c.g.key(w)
		if err != nil {
			return "", err
		}
		switch ch := k[0]; ch {
		case '\r', '\n':
			if w.c.echo {
				w.control('\n')
			}
			return string(line), nil
		case '\b', 0x7F:
			if len(line) > 0 {
				if w.c.echo {
					w.rubOut(line[len(line)-1])
				}
				line = line[:len(line)-1]
			}
		default:
			line = append(line, k...)
			if w.c.echo {
				w.WriteString(k)
			}
		}
		w.c.flush()
	}
}

// rubOut takes back the character ch, which was the last written: the
// text cursor goes back over it, and where it was is the background.
func (w *window) rubOut(ch byte) {
	c, f := w.c, w.x.font
	width := f.textWidth(string(ch))
	if c.x-width < w.x.dx {
		return
	}
	c.x -= width
	w.erase(image.Rect(c.x, c.y-f.ascent(), c.x+width, c.y-f.ascent()+f.height()))
}

// ReadString is reads(w, n): the next n characters that the user
// types.  It is an error if they cannot all be typed, as in Icon.
func (w *window) ReadString(n int) (string, error) {
	var got []byte
	for len(got) < n {
		k, err := w.c.g.key(w)
		if err != nil {
			return "", err
		}
		got = append(got, k...)
		if w.c.echo {
			w.WriteString(k)
			if k == "\r" {
				w.control('\n')
			}
			w.c.flush()
		}
	}
	return string(got), nil
}
