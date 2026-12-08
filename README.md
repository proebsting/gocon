# gocon

An implementation of the [Icon programming language](https://www2.cs.arizona.edu/icon/) in Go.

Gocon compiles an Icon program to Go source.  It has no parser of its
own: the program is parsed and analyzed by the front end of
[Jcon](../jcon), whose decorated syntax tree (`jcont -A`) is what gocon
translates.  `notes/from-jcon.md` describes what that front end offers.

## Status

A first slice, to try the design on real output.  It translates:

- integers and strings, the null value, named variables (parameters,
  locals, globals)
- arithmetic, concatenation, comparison, assignment and augmented
  assignment, `&`, `\x`, `/x`, `*x`, `not`
- procedures, with `return`, `fail` and `suspend`, called by name
- `if`, `while`, `until`, `repeat`, `every`, `break`, `next`
- the generators `to`-`by` and alternation
- `write` and `writes`

Anything else stops the translation with a message that says what is
not yet supported and where.

## The design, in brief

A procedure with no `suspend` is a Go function that returns
`(rt.V, bool)`; the bool is false if the call fails.  A procedure that
suspends returns an `iter.Seq[rt.V]`, and its callers range over it.
Inside a procedure, a generator is a `for ... range` loop around the
code that uses its results, so backtracking is the nesting of loops and
Icon's `break`, `next` and `return` are Go's.  The package comment of
`internal/gen` gives the rules.

The generated Go is meant to be read.  It is not yet meant to be fast:
`expt/callshape` measures what the calling convention costs.

## Use

Jcon must be built, and `jcont` must be in the search path or named by
`$JCONT`.  The generated program imports `gocon/rt`, so for now it is
built inside this module:

```sh
go build -o gocon ./cmd/gocon
mkdir -p _hello
./gocon -o _hello/main.go test/hello.icn
go run ./_hello
```

## Layout

| Directory | What it holds |
|-----------|---------------|
| `cmd/gocon` | the command |
| `internal/front` | runs `jcont -A` |
| `internal/ast` | reads the tree |
| `internal/gen` | the translator |
| `rt` | the run-time system of the generated programs |
| `test` | Icon programs and the output Icon 9 gives for them; `go test ./test` |
| `expt` | experiments |
| `notes` | what was learned from Jcon |

## Tests

```sh
go test ./...
```

`test/newstd name` makes `name.std` by running `name.icn` under `icont`,
which is the reference.
