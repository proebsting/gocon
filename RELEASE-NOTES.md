# Release notes

## Version 0.1 (December 2026)

The first release.  `&version` is "Gocon Version 0.1".

### What it is

A compiler from Icon to readable Go, with a run-time system in Go.  It
needs only Go (1.24 or later): the front end is Jcon's translator, an
Icon program, carried in the form gocon itself translates it to.

### What it has

All of Icon 9 but what is listed below: the types, large integers
among them; generators and goal-directed evaluation; string scanning;
co-expressions, as goroutines; files and pipes; `link`; error
conversion; `display` and `variable`; string invocation; Icon 9's
random sequence.

### What it lacks

- graphics, unless the extension for it is there (see Graphics, below)
- tracing (`&trace` can be assigned, and nothing is traced)
- the traceback, file and line of a run-time error that ends a program
- the dump at the end of a program (`&dump` can be assigned)
- `loadfunc` (a call is run-time error 216) and `callout`
- `name` called by way of a procedure value has no variable to name

The interpreter, `goconx`, has the three that concern tracing, the
traceback and `name`: see below.

### Where it differs from Icon 9

- The members of a table or set come in the order in which they were
  inserted, so `!t`, `key(t)` and `?t` give them in another order than
  Icon 9 does.  `sort` is not affected.
- `&allocated`, `&collections`, `&regions` and `&storage` report Go's
  heap.
- `&subject` and `&pos` are shared by all co-expressions.
- A co-expression that the program drops before its last result is
  collected, with its goroutine, some time after Go's collector finds
  that nothing refers to it.  Co-expressions that refer to one another
  in a circle are not.  The collecting is done when the program next
  creates or activates a co-expression, so those dropped after the last
  time it did either stay until the program ends; their number does not
  grow.
- `system` returns the exit status of the command.
- The preprocessor's predefined symbols are those of Jcon.
- String invocation does not need `invocable`.
- An undeclared identifier is reported, as `icont -u` reports it.
- What the program wrote comes before the message of a run-time error,
  and the program then exits with status 2 (Icon 9: 1).

The README has the full lists.

### How it was tested

- gocon's own tests: 22 programs, each compared with what Icon 9
  (`icont` 9.5) writes.
- Jcon's test suite: all 60 programs that need no graphics translate,
  and 59 give the expected output; the other gives what Icon 9 gives.
- Icon's test suite (`tests/general`): 80 of 89 programs give the
  expected output.  Of the rest, four differ only in tracing, two need
  C functions, and three differ for reasons the README gives.
- The Icon program library: 273 of the 275 programs that use no
  graphics translate to Go that compiles and that `go vet` passes.
  They have not been run.
- Jcon's translator, 13,000 lines of Icon, writes the same syntax tree
  of its own source as gocon translates it as it does under Icon 9.

### The interpreter

`gocon file.icn` runs a program with no Go written or compiled.  It is
Icon's interpreter over again: Jcon's translator writes the program as
ucode, and a machine in Go (`internal/interp`, 1,800 lines) carries
that out, with the run-time system that the translated programs have.
It is apart from the translator, which does not need it.

It traces (`&trace`), and the message of a run-time error has the file,
the line and the traceback, as under Icon 9.  It has room for 10,000
calls under way, where Icon has about 500; the next is error 301, as in
Icon.

It passes gocon's 22 tests, the same 59 of Jcon's 60, and 84 of the 89
of Icon's suite; it reads and links the same 273 programs of the Icon
program library; and Jcon's translator, run by it on its own source,
writes the same syntax tree as under Icon 9.  It takes from 0.5 to 2.6
times the CPU time of Icon 9's interpreter on Jcon's benchmarks.

It also runs ucode that is already written (`goconx name.u1`).  Jcon's
translator is in `internal/jtran` as ucode too, so the Go of it can be
made again by way of the interpreter.

### The commands

They are named as Icon's are and take their options: `gocon` runs a
source file, as `icon` does; `gocont` translates and links, as `icont`
does (`-c`, `-o`, `-s`, `-t`, `-u`, `-v`, `-E`, `-N`, `-V`, and `-x`
after the files); `goconx` runs what gocont made, as `iconx` does; and
`goconc` translates to Go, as `iconc` did to C.  The ucode that
`gocont -c` leaves is what `icont -c` leaves.

Jcon's translator runs inside the command, with the source and what it
writes in memory; it can still be a process of its own (`$JTRAN`).

### In the browser

`web` is a page, of files that any server can serve, in which an Icon
program is edited, translated as it is typed, and run: gocon's
translator and interpreter as WebAssembly (`web/build` makes it).  It
is tested under Node, and has been used in a browser.

### Extensions

A Go package can give Icon programs functions, keywords and values of
new types (`ext`, and `doc/EXTENSIONS.md`).  A program has one by
`link name`, or without asking if it is part of the Icon system.  It
runs as a helper process for the interpreter and for translated
programs alike, and in the process where there can be no other, as in
a browser.  Values are copied between the two, and an extension does
not call the program.

### Graphics

Icon's graphics is an extension, in a module of its own (`graphics`,
and `doc/GRAPHICS.md`): `open(name, "g")`, Icon's 48 functions for
windows that are not only for Microsoft Windows, its keywords and
attributes.  It draws for itself, with the fonts that Icon has an X
server give it (Helvetica, Times, Courier and X's fixed fonts), so a
window is the same wherever it is shown, and can be drawn and written
as a file with nothing to show it.  The page in the browser shows
windows as canvases, with the mouse and the keys; and the helper of
`graphics/desktop` (GLFW, with cgo) shows them as windows on the
screen, or shows nothing where it cannot.  A program in the page
can link the Icon program library, of which only what it links is
fetched.  Icon 9 here was built without graphics, so the comparison
with it is of the picture that comes with Icon of its own test of
graphics (gpxtest), most of which is drawn pixel for pixel.

### Speed

On the seven benchmark programs (five of them Icon's own), gocon takes
from 0.07 to 0.54 of the CPU time of Icon 9's interpreter on six, and
about the same time on the seventh (`deal`).  The README has the table.

### Notes for those who build on it

- A translated program must for now be built inside this module, since
  it imports `gocon/rt`.
- An Icon value is `rt.V`, a struct; Go's `==` on two of them does not
  compile, and `rt.Same` is Icon's `===`.
- Package `unsafe` is used in `rt/value.go` and `rt/cat.go`.

### Credits

Icon is the work of Ralph Griswold and many others at the University of
Arizona.  Jcon is by Gregg Townsend and Todd Proebsting; its translator
is gocon's front end.  Denise Todd contributed to that translator, and
Bob Alexander wrote its preprocessor.
