// Package desktop shows the windows of Icon's graphics (gocon/graphics)
// on the screen, with GLFW: a graphics.Display.
//
// GLFW must be used from the main thread of the process, and from no
// other: Open and Run are to be called there, and the program's calls,
// which come on another goroutine, are sent to it.  So the command
// that has a Display locks the main goroutine to its thread first:
//
//	func init() { runtime.LockOSThread() }
//
//	func main() {
//		d, err := desktop.Open()
//		...
//		d.Run(func() { ext.Serve(graphics.New(d)) })
//	}
//
// The module is one of its own, since GLFW is C, and needs cgo, which
// gocon/graphics does not.
package desktop

import (
	"errors"
	"image"
	"math"

	"github.com/go-gl/gl/v2.1/gl"
	"github.com/go-gl/glfw/v3.3/glfw"

	"gocon/graphics"
)

// A Display is the screen.  Its methods that are those of
// graphics.Display are called from the program's goroutine; what they
// do is done by the main thread, in Run.
type Display struct {
	do      chan func() // what the main thread is to do
	windows map[int]*window
	glReady bool
	width   int // of the screen
	height  int
}

// A window is a window on the screen, and what it shows: the main
// thread's alone.
type window struct {
	d    *Display
	c    *graphics.Canvas
	w    *glfw.Window
	pix  []byte // the pixels of the canvas, RGBA, as it last was
	size image.Point
	// asked is the size that the program gave the window: the change
	// of size that follows is not the user's
	asked   image.Point
	tex     uint32
	texSize image.Point // what tex has been made for
	fresh   bool        // pix has changed since tex was given them
	held    int         // the button of the mouse that is down, or -1
	x, y    int         // where the mouse is
}

// Open starts GLFW, from the main thread, and returns the Display.  It
// fails if there is no screen to use.
func Open() (*Display, error) {
	if !haveScreen() {
		return nil, errors.New("this process cannot use the screen")
	}
	// the files a program names are where it is, not in an application's
	glfw.InitHint(glfw.CocoaChdirResources, glfw.False)
	if err := glfw.Init(); err != nil {
		return nil, err
	}
	d := &Display{do: make(chan func(), 256), windows: map[int]*window{}, width: 1280, height: 800}
	if m := glfw.GetPrimaryMonitor(); m != nil {
		if v := m.GetVideoMode(); v != nil {
			d.width, d.height = v.Width, v.Height
		}
	}
	return d, nil
}

// Run calls serve on a goroutine of its own, and does what the
// Display is asked on this, the main thread, until serve returns.  The
// windows are then closed.
func (d *Display) Run(serve func()) {
	done := make(chan struct{})
	go func() {
		defer func() {
			close(done)
			glfw.PostEmptyEvent()
		}()
		serve()
	}()
	for {
		glfw.WaitEvents()
		d.drain()
		select {
		case <-done:
			d.drain()
			for _, w := range d.windows {
				w.destroy()
			}
			glfw.Terminate()
			return
		default:
		}
		for _, w := range d.windows {
			if w.fresh {
				w.show()
			}
		}
	}
}

// drain does what the program's calls asked of the main thread.
func (d *Display) drain() {
	for {
		select {
		case f := <-d.do:
			f()
		default:
			return
		}
	}
}

// main has the main thread do f.
func (d *Display) main(f func()) {
	d.do <- f
	glfw.PostEmptyEvent()
}

// A picture is pixels of a canvas, copied for the main thread.
type picture struct {
	size     image.Point // of the canvas
	r        image.Rectangle
	pix      []byte // of r, a row after another
	label    string
	resizing bool
}

// take copies the pixels of r of the canvas, and what else the main
// thread is to know of it.
func take(c *graphics.Canvas, r image.Rectangle) picture {
	img := c.Image()
	r = r.Intersect(img.Rect)
	p := picture{size: img.Rect.Size(), r: r, label: c.Label(), resizing: c.Resizable(),
		pix: make([]byte, 0, r.Dx()*r.Dy()*4)}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		i := img.PixOffset(r.Min.X, y)
		p.pix = append(p.pix, img.Pix[i:i+r.Dx()*4]...)
	}
	return p
}

// Opened opens a window for the canvas.
func (d *Display) Opened(c *graphics.Canvas) {
	p := take(c, c.Image().Rect)
	c.Dirty()
	d.main(func() { d.open(c, p) })
}

// Changed has the window show what has changed.
func (d *Display) Changed(c *graphics.Canvas) {
	p := take(c, c.Dirty())
	d.main(func() {
		if w := d.windows[c.ID()]; w != nil {
			w.update(p)
		}
	})
}

// Closed closes the window of the canvas.
func (d *Display) Closed(c *graphics.Canvas) {
	d.main(func() {
		if w := d.windows[c.ID()]; w != nil {
			w.destroy()
			delete(d.windows, c.ID())
		}
	})
}

func (d *Display) Interactive() bool { return true }
func (d *Display) Size() (int, int)  { return d.width, d.height }

// Poll does nothing: the events come on the main thread whatever the
// program does.
func (d *Display) Poll() {}

// open opens a window, on the main thread.
func (d *Display) open(c *graphics.Canvas, p picture) {
	glfw.WindowHint(glfw.Resizable, glfwBool(p.resizing))
	glfw.WindowHint(glfw.ContextVersionMajor, 2)
	glfw.WindowHint(glfw.ContextVersionMinor, 1)
	gw, err := glfw.CreateWindow(p.size.X, p.size.Y, p.label, nil, nil)
	if err != nil {
		c.Gone() // as if the user had closed it at once
		return
	}
	w := &window{d: d, c: c, w: gw, held: -1, size: p.size, asked: p.size,
		pix: make([]byte, p.size.X*p.size.Y*4)}
	d.windows[c.ID()] = w
	gw.MakeContextCurrent()
	if !d.glReady {
		if err := gl.Init(); err != nil {
			panic("gocon-graphics: OpenGL: " + err.Error())
		}
		d.glReady = true
	}
	glfw.SwapInterval(0) // several windows are shown in turn: none waits
	w.listen()
	w.update(p)
	w.show()
}

// update takes what has changed of the canvas, on the main thread.
func (w *window) update(p picture) {
	if p.size != w.size {
		w.size, w.asked = p.size, p.size
		w.pix = make([]byte, p.size.X*p.size.Y*4) // (a canvas of a new size is sent whole)
		if x, y := w.w.GetSize(); x != p.size.X || y != p.size.Y {
			w.w.SetSize(p.size.X, p.size.Y)
		}
	}
	for y := 0; y < p.r.Dy(); y++ {
		n := p.r.Dx() * 4
		copy(w.pix[((p.r.Min.Y+y)*w.size.X+p.r.Min.X)*4:][:n], p.pix[y*n:][:n])
	}
	w.w.SetTitle(p.label)
	w.w.SetAttrib(glfw.Resizable, glfwBool(p.resizing))
	w.fresh = true
}

// show draws the pixels in the window, a pixel of the canvas to a
// pixel of the screen as the system counts them (on a screen of Apple's
// that has twice as many, a square of four), from the top left.
func (w *window) show() {
	w.w.MakeContextCurrent()
	w.draw()
	w.w.SwapBuffers()
	w.fresh = false
}

// draw draws the window into the buffer that is not shown.
func (w *window) draw() {
	if w.tex == 0 {
		gl.GenTextures(1, &w.tex)
		gl.BindTexture(gl.TEXTURE_2D, w.tex)
		gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.NEAREST)
		gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.NEAREST)
		gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE)
		gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE)
	}
	gl.BindTexture(gl.TEXTURE_2D, w.tex)
	if w.texSize != w.size {
		gl.TexImage2D(gl.TEXTURE_2D, 0, gl.RGBA, int32(w.size.X), int32(w.size.Y), 0, gl.RGBA, gl.UNSIGNED_BYTE, gl.Ptr(w.pix))
		w.texSize = w.size
	} else {
		gl.TexSubImage2D(gl.TEXTURE_2D, 0, 0, 0, int32(w.size.X), int32(w.size.Y), gl.RGBA, gl.UNSIGNED_BYTE, gl.Ptr(w.pix))
	}
	fw, fh := w.w.GetFramebufferSize()
	ww, _ := w.w.GetSize()
	scale := float64(1)
	if ww > 0 {
		scale = float64(fw) / float64(ww)
	}
	gl.Viewport(0, 0, int32(fw), int32(fh))
	gl.ClearColor(0.85, 0.85, 0.85, 1) // what the canvas does not cover, while it is resized
	gl.Clear(gl.COLOR_BUFFER_BIT)
	gl.MatrixMode(gl.PROJECTION)
	gl.LoadIdentity()
	gl.Ortho(0, float64(fw), float64(fh), 0, -1, 1)
	gl.MatrixMode(gl.MODELVIEW)
	gl.LoadIdentity()
	gl.Enable(gl.TEXTURE_2D)
	tw, th := float32(float64(w.size.X)*scale), float32(float64(w.size.Y)*scale)
	gl.Begin(gl.QUADS)
	gl.TexCoord2f(0, 0)
	gl.Vertex2f(0, 0)
	gl.TexCoord2f(1, 0)
	gl.Vertex2f(tw, 0)
	gl.TexCoord2f(1, 1)
	gl.Vertex2f(tw, th)
	gl.TexCoord2f(0, 1)
	gl.Vertex2f(0, th)
	gl.End()
}

// destroy closes the window, on the main thread.
func (w *window) destroy() {
	if w.tex != 0 {
		w.w.MakeContextCurrent()
		gl.DeleteTextures(1, &w.tex)
	}
	w.w.Destroy()
}

func glfwBool(b bool) int {
	if b {
		return glfw.True
	}
	return glfw.False
}

// listen gives the canvas the events of the window.
func (w *window) listen() {
	w.w.SetKeyCallback(func(_ *glfw.Window, key glfw.Key, _ int, action glfw.Action, mods glfw.ModifierKey) {
		if action != glfw.Release {
			w.key(key, mods)
		}
	})
	w.w.SetCharModsCallback(func(_ *glfw.Window, r rune, mods glfw.ModifierKey) { w.char(r, mods) })
	w.w.SetMouseButtonCallback(func(_ *glfw.Window, b glfw.MouseButton, action glfw.Action, mods glfw.ModifierKey) {
		w.button(b, action == glfw.Press, mods)
	})
	w.w.SetCursorPosCallback(func(gw *glfw.Window, x, y float64) { w.move(x, y, currentMods(gw)) })
	w.w.SetSizeCallback(func(_ *glfw.Window, width, height int) { w.resized(width, height) })
	w.w.SetRefreshCallback(func(*glfw.Window) { w.show() })
	w.w.SetCloseCallback(func(gw *glfw.Window) {
		gw.Hide()
		w.c.Gone()
	})
}

// currentMods is which modifier keys are down.
func currentMods(gw *glfw.Window) glfw.ModifierKey {
	var mods glfw.ModifierKey
	down := func(keys ...glfw.Key) bool {
		for _, k := range keys {
			if gw.GetKey(k) == glfw.Press {
				return true
			}
		}
		return false
	}
	if down(glfw.KeyLeftControl, glfw.KeyRightControl) {
		mods |= glfw.ModControl
	}
	if down(glfw.KeyLeftAlt, glfw.KeyRightAlt) {
		mods |= glfw.ModAlt
	}
	if down(glfw.KeyLeftSuper, glfw.KeyRightSuper) {
		mods |= glfw.ModSuper
	}
	if down(glfw.KeyLeftShift, glfw.KeyRightShift) {
		mods |= glfw.ModShift
	}
	return mods
}

// The events, as the window has them: each is given to the canvas.

func (w *window) send(what any, mods glfw.ModifierKey) {
	control, meta, shift := modifiers(mods)
	w.c.Enqueue(what, w.x, w.y, control, meta, shift)
}

func (w *window) key(key glfw.Key, mods glfw.ModifierKey) {
	if what, ok := keyEvent(key, mods); ok {
		w.send(what, mods)
	}
}

func (w *window) char(r rune, mods glfw.ModifierKey) {
	if what, ok := charEvent(r); ok {
		w.send(what, mods)
	}
}

func (w *window) button(b glfw.MouseButton, down bool, mods glfw.ModifierKey) {
	i, ok := button(b)
	if !ok {
		return
	}
	if down {
		w.held = i
		w.send(press(i), mods)
	} else {
		w.held = -1
		w.send(release(i), mods)
	}
}

func (w *window) move(x, y float64, mods glfw.ModifierKey) {
	w.x, w.y = int(math.Floor(x)), int(math.Floor(y))
	if w.held >= 0 {
		w.send(drag(w.held), mods)
	}
}

func (w *window) resized(width, height int) {
	if image.Pt(width, height) == w.asked {
		return // the program's, not the user's
	}
	w.asked = image.Point{}
	w.c.Resized(width, height)
}
