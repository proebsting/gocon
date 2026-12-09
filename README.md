# gocon

An implementation of the [Icon programming language](https://www2.cs.arizona.edu/icon/) in Go.

Gocon compiles an Icon program to Go source.  It has no parser of its
own: the program is parsed and analyzed by the front end of
[Jcon](../jcon), whose decorated syntax tree (`jcont -A`) is what gocon
translates.  That front end, `jtran`, is an Icon program, and gocon
carries it as gocon itself translates it to Go (`internal/jtran`), so
Jcon is not needed to use gocon.  `notes/from-jcon.md` describes what
the front end offers.

## Status

An early slice, to try the design on real output.  It translates:

- integers of any size, reals, strings, csets and the null value
- lists, tables, sets and records, with subscripting, sections, fields,
  `!x`, `?x` and `*x`
- variables: parameters, locals, statics and globals, and the variables
  that are not names (`l[i]`, `r.f`, `!x`, a procedure's result), which
  can be assigned to wherever Icon allows it
- arithmetic, concatenation, comparison, the cset operators, assignment
  and augmented assignment (including `x <:= y` and `x ?:= e`),
  reversible assignment and exchange (`<-`, `:=:`, `<->`), list
  concatenation, the set operators, `&`, `\x`, `/x`, `not`
- random selection with Icon 9's generator, and `&random`
- string scanning (`s ? e`, `=s`, `&subject`, `&pos`), including leaving
  a scanning expression by `break`, `next`, `return`, `fail` or `suspend`
- procedures, with `initial`, `return`, `fail` and `suspend`, called by
  name
- `if`, `case`, `while`, `until`, `repeat`, `every`, `break` with or
  without an operand, `next`, `|e`, `e \ n`
- parameter lists that end in `name[]`
- co-expressions (`create e`, `@c`, `v @ c`, `^c`, `*c`, `p{e1, e2}`,
  `&current`, `&source`, `&main`), each a goroutine, of which one runs
  at a time; a co-expression shares `&subject` and `&pos` with the rest
  of the program
- files: `open`, `close`, `read`, `reads`, `write` and `writes` to a
  file, `seek`, `where`, `flush`, `remove`, `rename`, `!f`, `&input`,
  `&output`, `&errout`, pipes; also `exit`, `getenv`, `system`
- `&level`, `&features`, `&date`, `&clock`, `&dateline`, `&time`, `&host`,
  `&version`, `&progname`, `&e`, `&pi`, `&phi`
- the generators `to`-`by` and alternation
- assignment to the name of a procedure or function
- procedures, functions and record constructors as values; calls of a
  value, a string or an integer (`f(x)`, `"p"(x)`, `2(a, b)`), `p ! L`
- these functions: `abs`, `acos`, `any`, `args`, `asin`, `atan`, `bal`,
  `center`, `char`, `copy`, `cos`, `cset`, `delete`, `detab`, `display`, `dtor`,
  `entab`, `exp`, `find`, `get`, `iand`, `icom`, `image`, `insert`,
  `integer`, `ior`, `ishift`, `ixor`, `key`, `left`, `list`, `log`,
  `many`, `map`, `match`, `member`, `move`, `numeric`, `ord`, `pop`,
  `name`, `pos`, `proc`, `pull`, `push`, `put`, `read`, `real`, `repl`,
  `reverse`, `right`, `rtod`, `runerr`, `seq`, `serial`, `set`, `sin`, `sort`, `sortf`, `sqrt`,
  `stop`, `string`, `tab`, `table`, `tan`, `trim`, `type`, `upto`, `variable`,
  `write`, `writes`

Anything else stops the translation with a message that says what is
not yet supported and where.  What is missing: graphics, tracing
(`&trace` can be assigned, but does nothing), the traceback of a
run-time error, and `loadfunc` (a call of it is a run-time error).

Error conversion (`&error`, `&errornumber`, `&errortext`, `&errorvalue`,
`errorclear`) is there for a program that mentions `&error`.  In such a
program each operation that can raise a run-time error is written so
that it can fail instead (`internal/gen/guard.go`); the Go of other
programs is as it was.

All 60 programs of Jcon's test suite that need no linking or graphics
translate.  59 of them give the expected output, and `substring` gives
Icon 9's output where Jcon's expected output differs from it
(`s[3+:-8]`).  Of Jcon's other test programs, the 21 that translate and
that Icon 9 runs give the output that Icon 9 gives, but for what depends
on the machine and for `tracing`.

Of the 275 programs of the Icon program library that use no graphics
(`ipl/progs`), 273 translate, with the library procedures they link, to
Go that compiles and that `go vet` passes; the other two link a file
that the build of Icon makes from C.  `test/library` does this.  None
of them has been run.

Where it differs from Icon 9 on purpose: the elements of a table or set
come in the order in which they were inserted, so `?x` on a table or
set does not choose the element that Icon 9 would.

## The design, in brief

A procedure with no `suspend` is a Go function that returns
`(rt.V, bool)`; the bool is false if the call fails.  A procedure that
suspends returns an `iter.Seq[rt.V]`, and its callers range over it.
Inside a procedure, a generator is a `for ... range` loop around the
code that uses its results, so backtracking is the nesting of loops and
Icon's `break`, `next` and `return` are Go's.

A value is an `rt.V`, which is Go's `any`: null is `nil`, an integer an
`int`, a string a `string`, and a structure a pointer.  An integer that
does not fit an `int` is an `rt.Big`, a value that `==` compares.  A named variable
is a Go variable.  Any other variable is an `rt.Var`, made only where an
expression is used as a variable.

A procedure is called directly, by its name.  Where a program uses one
as a value it gets an `*rt.Proc`, which wraps the Go function so that it
takes a slice of arguments and returns a sequence; `rt.Call` calls one.

The package comment of `internal/gen` gives the rules.

The generated Go is meant to be read.  It is not yet meant to be fast:
`expt/callshape` measures what the calling convention costs and
`expt/valrep` what the representation of values costs.

## Use

The generated program imports `gocon/rt`, so for now it is built inside
this module:

```sh
go build -o gocon ./cmd/gocon
mkdir -p _hello
./gocon -o _hello/main.go test/hello.icn
go run ./_hello
```

`link name` adds the declarations of `name.icn`, which is looked for in
the directory of the file that links it, that of the main file, the
current directory, and the directories of `$IPATH` and `$LPATH`.

If `$JCONT` is set, that `jcont` of Jcon is run for the tree in place
of gocon's own copy of the translator.  `internal/jtran/regen` makes
the copy again from the sources in `../jcon/tran`.

## Layout

| Directory | What it holds |
|-----------|---------------|
| `cmd/gocon` | the command |
| `internal/front` | gets the tree from the front end |
| `internal/jtran` | Jcon's translator, as gocon translates it (generated; Jcon's licence is beside it) |
| `bench` | the benchmarks |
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

## Speed

`bench/run` times the benchmark programs of `../jcon/bmark`, made larger,
as translated by gocon, as run by Icon 9's interpreter (`icont`), and as
compiled by Jcon.  CPU seconds on an Apple M1 Pro, with Go 1.27:

|         | gocon | icont | jcont |
|---------|------:|------:|------:|
| concord |  0.23 |  0.31 |  0.70 |
| deal    |  1.94 |  1.15 |  1.27 |
| ipxref  |  0.70 |  5.00 |  1.60 |
| queens  |  0.62 |  0.94 |  0.88 |
| rsg     |  0.50 |  0.96 |  0.90 |
| tgrlink |  0.75 |  1.42 |  7.22 |
| geddump |  0.67 |  1.15 |  7.17 |

A Go string cannot grow in place, so `s || t` would copy `s`, and a
loop that appends to a string would take time quadratic in its length.
Like Icon, the run-time system appends in place to a long string that
is the last thing in its buffer (`rt/cat.go`, which needs package
`unsafe` for it).  What is left is deal, whose shuffle assigns to
`s[i]`: that makes a new string each time.

Jcon's translator is the largest Icon program tried: 13,000 lines,
which become 32,000 lines of Go.  To write the tree of its own source
takes it 6.9 seconds under `icont` and 0.8 seconds as gocon translates
it, and the two trees are the same.

`GOCON_CPUPROFILE=file` makes a translated program write a CPU profile.
