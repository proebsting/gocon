# seq: an interpreter of the IR, with generators as sequences

seq interprets icon-in-icon's IR (see [`..`](../README.md)), with every
operation that can have more than one result in the shape of Go's
`iter.Seq`: it is given a function, `yield`, that it calls with each
result, and it stops when `yield` returns false.  It is not in the
distribution.

## Goals

- **To try Jcon's design for a run-time system of Icon in Go**,
  described in [`DESIGN.md`](DESIGN.md), on the whole language.
- **To see how fast such an interpreter is**, beside goconx.

## The design

The code that uses a result of an invocation that may be resumed runs
inside that invocation's `yield`: the interpreter calls itself (`run`)
for it.  That run ends when the code comes to the site's `ResumeSite`
(`yield` returns true, and the invocation gives its next result) or to
a `Cut` that names the site (`yield` returns false, and the invocation is
abandoned).  So what waits to be resumed is always on Go's stack, and
nothing else keeps it.  The package comment (`doc.go`) has the rest.

## What it is like

- About 1.2 times icont's time (`doc/TIMINGS.md`): faster than goconx,
  the interpreter of ucode, on all 12 programs of the suite.
- It needs no change to `rt`: the run-time system's generators are
  already sequences.
- It has no extensions, such as graphics.  For `f ! l`, a traceback
  gives the line of the `!`.
- [`FRONTEND.md`](FRONTEND.md) has what it asked of the IR, most of
  which revision 1 of the IR did.

## Running it

    iconf -fd -i prog.icn
    go run ./internal/ir/seq/seqrun prog.json [-- args ...]

`go test ./internal/ir/seq` runs the IR in `testdata` (62 programs of
icon-tests, mostly those of error messages and tracing), which
`testdata/regen` makes again.
