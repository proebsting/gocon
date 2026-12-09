//go:build js && wasm

// Goconweb is gocon for a page in a browser, with graphics: what
// gocon/cmd/goconweb is, and Icon's windows as canvases of the page.
//
//	GOOS=js GOARCH=wasm go build -o ../web/gocon.wasm ./cmd/goconweb
//
// To what gocon/internal/webworker says and is asked, it adds these
// messages to the page:
//
//	{type: "window", id, width, height, label}
//	    there is a window, or it has a new size or label
//	{type: "pixels", id, x, y, width, height, data}
//	    the pixels of a rectangle of it, four bytes each (RGBA)
//	{type: "unwindow", id}
//	    it is no more
//
// and these requests of the page, which are what the user does:
//
//	{type: "event", id, what, x, y, control, meta, shift}
//	    what is a string for a key that has a character, and otherwise
//	    Icon's number for the key or for the event of the mouse
//	{type: "gone", id}
//	    the user closed the window
package main

import (
	"syscall/js"
	"time"

	"gocon/ext"
	"gocon/graphics"
	"gocon/internal/webworker"
)

// A page is the display that is the page.
type page struct {
	canvases map[int]*graphics.Canvas
	sizes    map[int][2]int
	labels   map[int]string
}

func (p *page) Opened(c *graphics.Canvas) {
	p.canvases[c.ID()] = c
	p.Changed(c)
}

func (p *page) Closed(c *graphics.Canvas) {
	delete(p.canvases, c.ID())
	delete(p.sizes, c.ID())
	webworker.Post(map[string]any{"type": "unwindow", "id": c.ID()})
}

func (p *page) Changed(c *graphics.Canvas) {
	img := c.Image()
	size := [2]int{img.Rect.Dx(), img.Rect.Dy()}
	r := c.Dirty()
	if p.sizes[c.ID()] != size || p.labels[c.ID()] != c.Label() {
		p.sizes[c.ID()], p.labels[c.ID()] = size, c.Label()
		webworker.Post(map[string]any{"type": "window", "id": c.ID(), "width": size[0], "height": size[1], "label": c.Label()})
		r = img.Rect // (a canvas of a new size is empty)
	}
	if r.Empty() {
		return
	}
	data := js.Global().Get("Uint8ClampedArray").New(r.Dx() * r.Dy() * 4)
	row := js.Global().Get("Uint8Array").New(data.Get("buffer"))
	for y := r.Min.Y; y < r.Max.Y; y++ {
		line := img.Pix[img.PixOffset(r.Min.X, y):][:r.Dx()*4]
		js.CopyBytesToJS(row.Call("subarray", (y-r.Min.Y)*r.Dx()*4), line)
	}
	webworker.Post(map[string]any{"type": "pixels", "id": c.ID(), "x": r.Min.X, "y": r.Min.Y,
		"width": r.Dx(), "height": r.Dy(), "data": data})
}

func (p *page) Interactive() bool { return true }
func (p *page) Size() (int, int)  { return 1280, 800 }

// Poll lets the page's messages in: they come only when Go waits.
func (p *page) Poll() { time.Sleep(time.Millisecond) }

func main() {
	current := &page{} // of the program that runs
	webworker.Serve(
		func() []*ext.Package {
			current = &page{canvases: map[int]*graphics.Canvas{}, sizes: map[int][2]int{}, labels: map[int]string{}}
			return []*ext.Package{graphics.New(current)}
		},
		func(r js.Value) {
			c := current.canvases[r.Get("id").Int()]
			if c == nil {
				return
			}
			switch r.Get("type").String() {
			case "event":
				var what any
				if w := r.Get("what"); w.Type() == js.TypeString {
					what = w.String()
				} else {
					what = w.Int()
				}
				c.Enqueue(what, r.Get("x").Int(), r.Get("y").Int(),
					r.Get("control").Bool(), r.Get("meta").Bool(), r.Get("shift").Bool())
			case "gone":
				c.Gone()
			}
		})
}
