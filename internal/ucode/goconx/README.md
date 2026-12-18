# goconx: Icon's interpreter, in Go

This package is gocon's interpreter.  `gocont` has icon-in-icon's
translator write a program as ucode, links it, and writes an
executable file; `goconx` runs that file.  The page in a browser uses it
too, since a browser cannot build Go.

## Goals

- **Icon's own interpreter over again**, in about 2,000 lines of Go: the
  same virtual machine, so that it behaves as Icon 9 does in all that a
  program can see, tracing, tracebacks and the termination dump
  included.
- **No build step.**  A program runs as soon as it is translated, which
  matters where Go is not there to build it (the browser) and when
  trying a program out.

## The design

A stack of values, and three kinds of frame beside it, as in Icon's
interpreter: a procedure frame for a call, an expression frame that
bounds an expression and says where to go if it fails, and a generator
frame for something that has given a result and can give another.  When
something fails, the machine goes back to the newest generator frame
and goes on from there.  So backtracking needs no recursion: a
procedure that suspends stays where it is, under its generator frame.
A generator of `rt` is a Go sequence, which `iter.Pull` makes into what
a generator frame needs.

The package comment (`machine.go`) has the rest.  The linker
(`link.go`) also finds variables whose value is all that is ever used,
and gives the machine shortcuts for them (`shortcut.go`).

## What it is like

- About 1.7 times icont's time (`doc/TIMINGS.md`): slower than Icon's
  interpreter, which is written in C, and than the Go goconc writes.
- It gives what Icon 9 gives on all the programs of icon-tests but
  three: two whose output is Arizona's Icon's own, `icon/arizona/ilib`
  (the order of a set) and `icon/arizona/kwds` (`&regions` and
  `&progname`); and `jcon/emptyexp`, where `{}` and `()` follow the
  book and not `icont` (see `doc/DIFFERENCES.md`).
- "The interpreter (goconx)" in
  [`doc/FINDINGS.md`](../../../doc/FINDINGS.md) has where its time goes
  and what was tried.

## Tests

`go test ./internal/ucode/goconx` runs the programs of icon-tests and of
`test`, the profiler and extensions, and links icon-in-icon's
translator itself, as ucode.
