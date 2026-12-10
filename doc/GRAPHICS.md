# Graphics

Icon's graphics is here as an extension (see [EXTENSIONS.md](EXTENSIONS.md)),
in a module of its own, `graphics`, so that gocon itself needs nothing
of it.  A program opens a window as Icon's does:

```icon
procedure main()
   &window := open("hello", "g", "size=300,200") | stop("no window")
   Fg("blue")
   FillCircle(150, 100, 60)
   WriteImage("hello.png")
end
```

## How it is put together

The module draws for itself, into an image in memory: lines, arcs,
polygons, text and the rest are its own code, and the font is the one
that X calls "fixed".  So every pixel is the same wherever a window is
shown, and a window need not be shown at all.  What shows one is a
`Display`, a small interface; there are two:

| Display | Where | What it does |
|---------|-------|--------------|
| none (`Headless`) | the helper `gocon-graphics` | Nothing is shown.  A program draws, and writes what it drew with `WriteImage`.  A program that waits for an event ends with run-time error 141, as it would if its window were closed. |
| the page | `graphics/cmd/goconweb`, which is what `web/build` makes | A window is a canvas above the output, and the mouse and the keys go to the program. |

There is no display yet that opens a window on a desktop.

## Having it

**In the browser** there is nothing to do: the page has it, and three of
its examples use it.

**With the commands**, build the helper and write its manifest where
the Icon system has its extensions, which is the directory `ext` beside
the commands (or a directory of `$GOCONEXT`):

```
cd graphics
go build -o ../bin/ext/gocon-graphics ./cmd/gocon-graphics
../bin/ext/gocon-graphics -manifest > ../bin/ext/gocon-graphics.ext
```

Every program then has graphics, with no `link`, under `gocon`,
`gocont` and `goconx`, and as Go that `goconc` wrote.  The helper is
started when a program first uses a function or keyword of graphics.

## What is there

- `open(name, "g", attributes...)`, and `close`, `write`, `writes`,
  `read` and `reads` on a window; `type(w)` is `"window"`.
- The functions of Icon 9 for graphics, but those that are only for
  Microsoft Windows (`WinButton` and the like): 48 of them.
- The keywords `&window`, `&x`, `&y`, `&row`, `&col`, `&interval`,
  `&control`, `&meta` and `&shift`.
- The attributes that `WAttrib` knows, with Icon's errors for those
  that are not attributes or cannot be set.
- Colours as Icon names them ("light greenish blue", "#F80",
  "65535,0,0"), and the palettes c1 to c6 and g2 to g256: a port of
  Icon's own code.
- The drawing operations (`drawop=reverse` and X's sixteen), the fill
  styles and patterns, the line styles and widths, clipping, `dx` and
  `dy`.
- Image strings of both kinds, and image files: GIF as Icon has, and
  PNG too (`WriteImage` writes one if the name ends in `.png`), and
  JPEG to read.
- Text in a window as on a terminal: the cursor, tabs, backspace, and
  scrolling.

Icon's library of graphics procedures (`ipl/gprocs`, which has `WOpen`,
`WDone` and the rest, written in Icon) is translated and linked with
these functions, and no name is left undeclared.  The 177 programs of
`ipl/gprogs` were each run with nothing to show their windows: none
failed for a reason of graphics (most draw and then wait for an event,
which ends them, or want a file).  With the page, a dialog box of the
library is drawn, and takes the keys.  Little else of the library has
been used by hand.

## What differs from Icon on X

- **The font.**  There is one, X's "fixed" (6 by 13).  Another family
  or size is that font at the scale nearest the size asked for, and
  bold is the same made heavier.  Text is therefore never proportional.
- **Gamma.**  The attribute `gamma` begins as 1.0, so a colour is the
  value it is given.  Icon on X begins at 2.5, which lightens every
  colour that is not pure; set `gamma=2.5` for that.
- **Colours that can be changed** (`NewColor`, `Color`) are not there:
  `NewColor` fails, as it does in Icon on a screen of full colour.
- **Colours that X names** and Icon does not ("navy", "SlateBlue") are
  not colours.
- **Lines wider than one pixel** are not dashed.  Arcs may differ from
  X's by a pixel here and there.
- **Where a window is** (`pos`, `posx`, `posy`), whether it is an icon,
  `Raise`, `Lower`, the shape of the pointer and `Alert` are accepted
  and do nothing.  `WDefault` fails.
- A program cannot be told that the user has made a window a new size.
- `close(w)` takes the window from the screen though other windows
  share its canvas, as in Icon, and they can still draw on it.

The Icon on this machine was built without graphics, so nothing could
be run beside it.  What there is to compare with is the picture that
comes with Icon of what its own test of graphics draws
(`ipl/gprogs/gpxtest.icn`, and `ipl/gdata/gpxtest.gif`).  That program
runs here, and of its tests that do not depend on the font, the
colours of the screen or the version of the program, most draw that
picture exactly, pixel for pixel (lines of every width, rectangles,
the filled star, the curve but for 3 pixels, patterns, images and
palettes); arcs and circles differ by a few pixels along their edges.

The helper writes each window as a file when it is closed, if
`$GOCON_GRAPHICS_DUMP` names a directory: that is how to see what a
program drew that writes no image.  The tests compare what
programs write and draw with what they wrote and drew when they were
looked at and found right (`graphics/testdata`).

## In the browser

A program that draws and never waits is still seen to draw: the page is
sent what has changed forty times a second or so.  Events come when the
program asks for one (`Event()`), or asks whether there are any
(`Pending()`).  `Stop` ends the program as before.  A window has the
keys when it opens, and after it has been clicked.

A program there can link Icon's library of graphics procedures (`link
graphics`, and the rest of `ipl/gprocs`), which is fetched when it is
first linked.  A dialog box of the library is a window of its own, as
it is in Icon, and so a second canvas, below the first; a window that
has been closed stays to be seen until the program opens another.

## Where it is

| | |
|---|---|
| `graphics/window.go` | windows, canvases, contexts, and `Display` |
| `graphics/render.go` | the drawing |
| `graphics/funcs.go`, `attrib.go` | Icon's functions and attributes |
| `graphics/event.go`, `text.go` | events and keywords; a window as a file |
| `graphics/color.go`, `palette.go` | colours and palettes, from Icon's `rcolor.r` |
| `graphics/image.go` | image strings and files |
| `graphics/font.go`, `fontdata.go` | the font, which is in the public domain |
| `graphics/cmd/gocon-graphics` | the helper |
| `graphics/cmd/goconweb` | gocon for the page, with graphics |
