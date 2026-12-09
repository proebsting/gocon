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

- graphics
- tracing (`&trace` can be assigned, and nothing is traced)
- the traceback, file and line of a run-time error that ends a program
- the dump at the end of a program (`&dump` can be assigned)
- `loadfunc` (a call is run-time error 216) and `callout`
- `name` called by way of a procedure value has no variable to name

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

The README has the full lists.

### How it was tested

- gocon's own tests: 21 programs, each compared with what Icon 9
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
