package graphics

import (
	"bytes"
	"flag"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gocon/ext"
	"gocon/internal/sandbox"
)

var update = flag.Bool("update", false, "write what the programs of testdata give as what they are to give")

// run runs the Icon program of testdata called name, with graphics in
// this process on the display d, and returns what it wrote and the
// image that it wrote with WriteImage(args[1]).
func run(t *testing.T, name string, d Display) (string, *image.RGBA) {
	t.Helper()
	source, err := os.ReadFile(filepath.Join("testdata", name+".icn"))
	if err != nil {
		t.Fatal(err)
	}
	c := sandbox.Check(string(source), New(Headless{}))
	if !c.OK || len(c.Problems) != 0 {
		t.Fatalf("%s: not translated: %+v", name, c.Problems)
	}
	file := filepath.Join(t.TempDir(), name+".png")
	var out strings.Builder
	sandbox.Run{U1: c.U1, U2: c.U2, Args: []string{file}, Output: &out, Errout: &out,
		Extensions: []*ext.Package{New(d)}}.Do()
	return out.String(), readPNG(t, file)
}

func readPNG(t *testing.T, file string) *image.RGBA {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		return nil // (the program wrote none)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	rgba := image.NewRGBA(img.Bounds())
	for y := rgba.Rect.Min.Y; y < rgba.Rect.Max.Y; y++ {
		for x := rgba.Rect.Min.X; x < rgba.Rect.Max.X; x++ {
			rgba.Set(x, y, img.At(x, y))
		}
	}
	return rgba
}

// compare compares what a program wrote and drew with name.std and
// name.png of testdata, which -update writes.
func compare(t *testing.T, name, out string, img *image.RGBA) {
	t.Helper()
	std, pic := filepath.Join("testdata", name+".std"), filepath.Join("testdata", name+".png")
	if *update {
		os.WriteFile(std, []byte(out), 0o644)
		if img != nil {
			var b bytes.Buffer
			png.Encode(&b, img)
			os.WriteFile(pic, b.Bytes(), 0o644)
		}
		return
	}
	want, _ := os.ReadFile(std)
	if out != string(want) {
		t.Errorf("%s wrote\n%s\nand not\n%s", name, out, want)
	}
	if img == nil {
		return
	}
	expected := readPNG(t, pic)
	if expected == nil || expected.Rect != img.Rect {
		t.Errorf("%s: an image of another size, or none, was expected", name)
		return
	}
	differ := 0
	for i := range img.Pix {
		if img.Pix[i] != expected.Pix[i] {
			differ++
		}
	}
	if differ > 0 {
		t.Errorf("%s: the image differs in %d bytes of %d", name, differ, len(img.Pix))
	}
}

// TestPrograms runs the programs of testdata that need no events, and
// compares what they write and draw with what they are to.
func TestPrograms(t *testing.T) {
	for _, name := range []string{"shapes", "text", "images", "fonts", "dashes", "nargs"} {
		out, img := run(t, name, Headless{})
		compare(t, name, out, img)
	}
}

// TestHelper runs a program with graphics as a helper of the
// interpreter: the Icon system has it among its extensions, and the
// program gets it by drawing.
func TestHelper(t *testing.T) {
	bin := t.TempDir()
	dir := filepath.Join(bin, "ext")
	build := func(out, pkg string) {
		t.Helper()
		if msg, err := exec.Command("go", "build", "-o", out, pkg).CombinedOutput(); err != nil {
			t.Fatalf("go build %s: %v\n%s", pkg, err, msg)
		}
	}
	build(filepath.Join(bin, "gocon"), "gocon/cmd/gocon")
	build(filepath.Join(dir, "gocon-graphics"), "./cmd/gocon-graphics")
	manifest, err := exec.Command(filepath.Join(dir, "gocon-graphics"), "-manifest").Output()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "gocon-graphics.ext"), manifest, 0o644); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "shapes.png")
	cmd := exec.Command(filepath.Join(bin, "gocon"), filepath.Join("testdata", "shapes.icn"), file)
	cmd.Env = append(os.Environ(), "GOCONEXT=")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	compare(t, "shapes", string(out), readPNG(t, file))
}

// A scripted display has a user who does the same things each time a
// window is opened, and then no more.
type scripted struct{ Headless }

func (scripted) Opened(c *Canvas) {
	c.Enqueue("a", 10, 20, false, false, false)
	c.Enqueue(65361, 10, 20, true, false, true) // the left arrow
	c.Enqueue(LeftPress, 100, 50, false, true, false)
	c.Enqueue(LeftRelease, 101, -3, false, false, false)
	for _, k := range "hex\bllo\rab" {
		c.Enqueue(string(k), 0, 0, false, false, false)
	}
	c.Enqueue("q", 7, 8, false, false, false)
}

// TestEvents runs a program that waits for events, with a display that
// has some.
func TestEvents(t *testing.T) {
	out, img := run(t, "events", scripted{})
	compare(t, "events", out, img)
}

// resizer is a display whose user makes the window of the program a new
// size.
type resizer struct{ Headless }

func (resizer) Opened(c *Canvas) { c.Resized(100, 50) }

// TestResize runs a program whose window the user makes a new size: it
// is told, and draws on the larger canvas.
func TestResize(t *testing.T) {
	out, img := run(t, "resize", resizer{})
	compare(t, "resize", out, img)
}

// A watcher is a display that writes down when canvases are shown and
// no longer shown.
type watcher struct {
	Headless
	seen *[]string
}

func (d watcher) Opened(c *Canvas) { *d.seen = append(*d.seen, "opened") }
func (d watcher) Closed(c *Canvas) { *d.seen = append(*d.seen, "closed") }

// TestUncouple runs a program that uncouples a clone of a window, which
// is still shown.
func TestUncouple(t *testing.T) {
	var seen []string
	out, img := run(t, "uncouple", watcher{seen: &seen})
	compare(t, "uncouple", out, img)
	if got := strings.Join(seen, " "); got != "opened" {
		t.Errorf("the window was %s", got)
	}
}
