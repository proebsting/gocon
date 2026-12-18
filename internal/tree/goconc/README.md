# goconc: Icon translated to Go

This package is gocon's compiler.  The command `goconc` (and `gocon`,
which builds and runs at once) uses it to translate an Icon program to
Go, which Go's compiler builds.

## Goals

- **Go that can be read.**  The Go is meant to look like what a person
  would write for the same program: a procedure is a Go function, a
  call is a Go call, a named variable is a Go variable.  Where being
  read and being fast differ, it is read, unless a measurement showed
  the difference was worth it; [`doc/FINDINGS.md`](../../../doc/FINDINGS.md),
  "The translator (gocon)", lists each such exception and what it bought.
- **Icon, all of it.**  Everything that goconx does, the translated
  program does, but for the last line of a traceback (see below).
- **Programs pay for what they use.**  Error conversion, frames for
  `display` and `variable`, and the counting of calls for `&level` are
  in a program's Go only if it uses them.

## The design

An expression is translated with its continuation: the code to run for
each of its results.  So an expression that always has one result is a
Go expression, one that may fail is an `if` around the code that
follows, and a generator is a `for` over its results.  Operands nest, and
backtracking is the nesting of the loops; failure is never a jump.  A
procedure that never suspends is a function that returns its result
and whether it succeeded; one that suspends returns an `iter.Seq`, which
its callers range over.

The package comment (in `gen.go`) has the rules: how an alternation's
continuation is written once, what is never resumed, how variables are
dereferenced as late as Icon does it, and how error conversion is
written (`guard.go`).

## What it is like

- The fastest of gocon's runners: its median time on the performance
  suite is about 0.4 of icont's (`doc/TIMINGS.md`).
- Translating takes longer than starting an interpreter: Go must
  build the program.  A translated program must be built inside gocon's
  module, since it imports `gocon/rt`.
- It reads the whole program at once, so it knows which procedures may
  suspend and which variables never change, which an interpreter of one
  file at a time does not.

## Where it differs

From Icon 9, as the tests name them (`test/run_test.go`): the traceback
of a run-time error does not end with the operation that raised it,
and in a co-expression begins without `main()` (or, for an error of the
first activation, has no file, line or traceback); for `f ! l` the
line is that of the expression; and a call that begins a line of a
longer expression is traced with its own line, where Icon gives the
line of what uses its result.  [`doc/DIFFERENCES.md`](../../../doc/DIFFERENCES.md)
says why.

As every runner of gocon does, it also differs from `icont` in two
programs whose output is Arizona's Icon's own: `icon/arizona/ilib`
writes a set in another order, and `icon/arizona/kwds` another
`&regions` and `&progname`.

And in `jcon/emptyexp`, which expects `icont`'s reading of `{}` and
`()`, where gocon's front end follows the book's (see
[`doc/DIFFERENCES.md`](../../../doc/DIFFERENCES.md)).

## Tests

`go test ./test` translates the programs of icon-tests and gocon's own
in `test`, builds and runs them, and compares what they write with what
Icon 9 wrote.
