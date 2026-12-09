# gocon

An implementation of the [Icon programming language](https://www2.cs.arizona.edu/icon/) in Go.

Gocon compiles an Icon program to Go source that is meant to be read:
a procedure is a Go function, a generator is a `for ... range` loop, and
Icon's `break`, `next` and `return` are Go's.  The Go is then built by
the Go compiler, with gocon's run-time system (`rt`).

```icon
procedure main()
   every write(fib(1 to 10))
end

procedure fib(n)
   return if n < 3 then 1 else fib(n - 1) + fib(n - 2)
end
```

becomes

```go
// procedure main()
func main_() (rt.V, bool) {
	// every write(fib(1 to 10))
	for t1 := 1; t1 <= 10; t1++ {
		if t2, ok := fib(rt.Int(t1)); ok {
			rt.Write(t2)
		}
	}
	return rt.Null, false
}

// procedure fib(n)
func fib(n rt.V) (rt.V, bool) {
	// return if n < 3 then 1 else fib(n - 1) + fib(n - 2)
	var t1 rt.V
	ok1 := false
	if rt.Lt(n, rt.Int(3)) {
		t1 = rt.Int(1)
		ok1 = true
	} else if t2, ok := fib(rt.Sub(n, rt.Int(1))); ok {
		if t3, ok := fib(rt.Sub(n, rt.Int(2))); ok {
			t1 = rt.Add(t2, t3)
			ok1 = true
		}
	}
	if ok1 {
		return t1, true
	}
	return rt.Null, false
}
```

Gocon has no parser of its own.  The program is parsed and analyzed by
the front end of [Jcon](http://www.cs.arizona.edu/icon/jcon/), an
implementation of Icon for the Java virtual machine.  That front end,
`jtran`, is itself an Icon program, and gocon carries it as gocon
translates it to Go (`internal/jtran`).  So gocon needs nothing but Go.

## Requirements

- Go 1.24 or later, to build gocon and the programs it translates.
- Nothing else to use it.
- To work on it: Icon 9 (`icont`), which is the reference that the
  expected output of the tests comes from; and a copy of Jcon beside
  this directory (`../jcon`), for the benchmarks, for Jcon's test suite
  and to make `internal/jtran` again.

## Use

```sh
go build -o gocon ./cmd/gocon
mkdir -p _hello
./gocon -o _hello/main.go test/hello.icn
go run ./_hello
```

    gocon [-o file.go] [-package name] file.icn

Gocon writes the Go source to `file.go`, or to standard output.  The
source is package `main`, and imports `gocon/rt`: for now it must be
built inside this module, in a directory of its own.  (A directory whose
name begins with `_` is ignored by Go's `./...` and by git here.)  With
`-package name` the source is a package of that name, whose function
`Main` runs the program.

`link name` in a program adds the declarations of `name.icn`, and of
what that links.  The file is looked for in the directory of the file
that links it, the directory of the main file, the current directory,
and the directories of `$IPATH` and `$LPATH` (separated by spaces or
colons).  A procedure or record that two of the files declare is an
error, as it is to Icon's linker: a file that has a `main` of its own
cannot be linked.

What cannot be translated stops the translation, with a message that
says what and where:

    prog.icn:12:8: not yet supported: &window

| Environment variable | What it does |
|----------------------|--------------|
| `IPATH`, `LPATH` | where `link` looks for files |
| `JCONT` | a `jcont` command of Jcon to run for the syntax tree, in place of gocon's own copy of the translator |
| `GOCON_CPUPROFILE` | for a translated program: a file to write a CPU profile to (`go tool pprof`) |
| `GOGC` | for a translated program: Go's garbage collection target; if it is not set, the run-time system uses 400 |

## What is there

All of Icon 9 but what the next section lists:

- integers of any size, reals, strings, csets and the null value
- lists, tables, sets and records
- all the operators, and assignment in all its forms (augmented,
  reversible, exchange), with Icon's rules for when a variable is
  dereferenced
- generators, goal-directed evaluation and all the control structures
- string scanning
- procedures, with `initial`, `suspend` and parameter lists that end in
  `name[]`; procedures, functions and record constructors as values;
  calls of a value, a string or an integer; `p ! L`; `p{e1, e2}`
- co-expressions, with transmission, `&current`, `&source` and `&main`
- files and pipes, `system`, `getenv`, `chdir`
- `link` and `invocable`
- error conversion (`&error`, `&errornumber`, `&errortext`,
  `&errorvalue`, `errorclear`, `runerr`)
- `display`, `variable`, `name`, `proc`, `args`, `function`
- random selection with the generator of Icon 9, so that a program gives
  the results it gives there
- every function of Icon 9 but `callout` and the graphics functions
- the keywords `&allocated`, `&ascii`, `&clock`, `&collections`,
  `&cset`, `&current`, `&date`, `&dateline`, `&digits`, `&dump`, `&e`, `&error`,
  `&errornumber`, `&errortext`, `&errorvalue`, `&errout`, `&fail`,
  `&features`, `&file`, `&host`, `&input`, `&lcase`, `&letters`,
  `&level`, `&line`, `&main`, `&null`, `&output`, `&phi`, `&pi`, `&pos`,
  `&progname`, `&random`, `&regions`, `&source`, `&storage`, `&subject`,
  `&time`, `&trace`, `&ucase`, `&version`

## What is not, and what differs from Icon 9

Not there:

- graphics
- tracing: `&trace` can be assigned, but nothing is traced
- the traceback, and the file and line, in the message of a run-time
  error that ends a program
- `loadfunc` and `callout`: a program that mentions `loadfunc` is
  translated, and a call of it is run-time error 216
- the dump at the end of a program: `&dump` can be assigned, but
  nothing is dumped
- `name`, called by way of a procedure value (`f := name; f(x)`), has no
  variable to name
- the graphics keywords: the events (`&lpress` and the like) have their
  values, and those that need a window (`&x`, `&interval`, ...) fail,
  as in an Icon built without graphics; `&window` is not there

Different:

- The elements of a table or set come in the order in which they were
  inserted, where Icon 9 has them in an order that follows from its
  hashing.  So `!t`, `key(t)` and `?t` give the same elements in another
  order; `sort` is not affected.
- `&allocated`, `&collections`, `&regions` and `&storage` report Go's
  heap, as the block region; the static and string regions are empty.
- `&subject` and `&pos` are shared by all co-expressions.
- A co-expression is a goroutine from the time it is first activated.
  One that the program drops before its last result is ended when Go's
  collector finds that nothing refers to it, which is some time after;
  the expression is then left as `break` leaves a loop.  Two kinds are
  not ended, and stay until the program ends: co-expressions whose
  variables refer to one another in a circle, and one that is dropped
  while it waits for a co-expression that it activated and that never
  gives it a result.

  The ending is done when the program next creates or activates a
  co-expression, and not before.  So those that were dropped after the
  last time it did either stay until the program ends.  That is a fixed
  number, which does not grow: a program that makes no co-expressions
  drops no more of them.  A program that wants them gone can call
  `collect()` and then evaluate `create 1`; since Go reports what it
  collected a moment after the collection, that may still miss some.
- `system` returns the exit status of the command (Icon 9 on some
  systems returns the wait status, which is 256 times that).
- `&version` and `&features` are gocon's.  The preprocessor's
  predefined symbols are those of Jcon, as they were on the machine
  where `internal/jtran` was made.
- The keyboard functions (`getch`, `getche`, `kbhit`) use the `stty`
  command to read the terminal a character at a time.

## How well it is tested

- `go test ./...` translates the programs of `test`, builds and vets
  the Go, runs it, and compares what it writes with what Icon 9 wrote
  (`name.std`).
- All 60 programs of Jcon's test suite that need no graphics translate.
  59 give the expected output; `substring` gives Icon 9's output where
  Jcon's expected output differs from it (`s[3+:-8]`).  Of Jcon's other
  test programs, the 21 that translate and that Icon 9 runs give the
  output Icon 9 gives, but for what depends on the machine and for
  `tracing`.
- Of the 89 programs of the test suite of Icon 9 (`tests/general` of
  the distribution), 80 give the expected output; `test/suite dir` runs
  them, for a copy of the distribution in `dir`.  Of the other nine,
  four differ only in the lines that tracing writes (`coexpr`, `large`,
  `tracer`, `transmit`), two need functions written in C (`cfuncs`,
  `extlvals`), `kwds` differs in `&regions`, `prepro` in a symbol that
  Jcon's preprocessor does not predefine (`_KEYBOARD_FUNCTIONS`), and
  `ilib` calls `name` through a procedure value, which then gets a
  value and not a variable.
- Jcon's translator is the largest Icon program tried: 13,000 lines,
  which become 32,000 lines of Go.  As gocon translates it, it writes
  the same syntax tree of its own source as it does when Icon 9 runs
  it.
- Of the 275 programs of the Icon program library that use no graphics
  (`ipl/progs`), 273 translate, with the library procedures they link,
  to Go that compiles and that `go vet` passes; the other two link a
  file that the build of Icon makes from C.  `test/library dir` does
  this for a copy of the Icon distribution in `dir`.  These programs
  have not been run.

`test/newstd name` makes `test/name.std` by running `test/name.icn`
under `icont`.

## The design, in brief

A procedure with no `suspend` is a Go function that returns
`(rt.V, bool)`; the bool is false if the call fails.  A procedure that
suspends returns an `iter.Seq[rt.V]`, and its callers range over it.
Inside a procedure, an expression that may fail is an `if` around the
code that uses its result, and a generator is a `for ... range` around
it: so backtracking is the nesting of loops, and failure is never a
jump.

A value is an `rt.V`: a small struct that says what kind of value it
is, and holds an integer or a real itself, a string as the address and
length of its characters, and anything else as a pointer.  So arithmetic
allocates nothing.  `rt.Int(1)`, `rt.Real(1.5)` and `rt.Str("x")` are
the values of Go's, and `rt.Null` is the null value.  An integer that
does not fit an `int` is an `rt.Big`.  A named variable is a Go variable
of type `rt.V`.  Any other variable (`l[i]`, `r.f`, the result of a
procedure) is an `rt.Var`, made only where an expression is used as a
variable.

`rt.V` is one type of Go, not an interface, and the kinds of value have
no interface in common: a list is a `*rt.List`, a table a `*rt.Table`,
and so on, each a type of its own, and an integer, a real and the null
value are no object at all.  An operation finds out what it was given
by a `switch` on the kind, and not by a call of a method.  That is what
lets an integer or a real be held without being allocated, which a
value in an interface cannot be.  The price is that a new kind of value
would have a case added to each such `switch`, and not a set of methods
written for it.  There are two uses of an interface: `rt.Var`, which
each kind of variable implements (`Get` and `Set`), and, inside the
run-time system, a way to have a value as Go's `any` where a type
switch reads better and speed does not matter, as in `image` and
`sort`.

`i to j` is a counting loop of Go where the translator can see that the
bounds are integers (literals, and sizes as in `1 to *x`); otherwise it
is a loop over `rt.To`, which finds out as the program runs.

A procedure is called directly, by its name.  Where a program uses one
as a value it gets an `*rt.Proc`, which wraps the Go function so that it
takes a slice of arguments and returns a sequence; `rt.Call` calls one.

A co-expression is a goroutine, and only one of them runs: the one that
runs hands control to another and waits to be handed it back.

Some things cost a program nothing unless it uses them.  A program that
mentions `&error` has each operation that can raise a run-time error
written so that it can fail instead (`internal/gen/guard.go`).  A
program that calls `display` or `variable` keeps the names and addresses
of the variables of each call (`rt/display.go`).  A program that uses
`&level` counts its calls.

The package comment of `internal/gen` gives the rules of the
translation, and that of `rt` the representation of values.

## Speed

`bench/run` times the benchmark programs of Jcon (`../jcon/bmark`, which
are those of Icon), made larger, as translated by gocon, as run by the
interpreter of Icon 9 (`icont`), and as compiled by Jcon.  CPU seconds
on an Apple M1 Pro, with Go 1.27:

|         | gocon | icont | jcont |
|---------|------:|------:|------:|
| concord |  0.12 |  0.31 |  0.70 |
| deal    |  1.19 |  1.15 |  1.29 |
| ipxref  |  0.33 |  5.01 |  1.64 |
| queens  |  0.45 |  0.95 |  0.87 |
| rsg     |  0.53 |  0.97 |  0.91 |
| tgrlink |  0.54 |  1.41 |  7.18 |
| geddump |  0.56 |  1.15 |  7.23 |

Jcon's translator takes 6.9 seconds under `icont` to write the tree of
its own source, and 0.8 seconds as gocon translates it.

The generated Go favours being read over being fast, with these
exceptions:

- A value is a struct and not Go's `any`, in which every integer and
  real that an operation made would be allocated.  The price is that
  the Go says `rt.Int(1)` where it could have said `1`.  `expt/valrep`
  is the measurement that decided it; with `any`, concord and ipxref
  took twice as long as they do.
- A Go string cannot grow in place, so `s || t` would copy `s`, and a
  loop that appends to a string would take time quadratic in its
  length.  Like Icon, the run-time system appends in place to a long
  string that is the last thing in its buffer (`rt/cat.go`).
- Go's garbage collector is told to wait longer than it would, since an
  Icon program makes many small strings that it soon drops.

Package `unsafe` is needed for the first two, in `rt/value.go` and
`rt/cat.go` and nowhere else.

- `s[i] :=: s[j]` makes one new string, where the two assignments it
  stands for would each make one, and the tables of the last few calls
  of `map` are kept.  Those two are most of what deal does.

What is left is the calling convention of generators
(`expt/callshape`), which costs a closure for each call of a procedure
that suspends, and what the translator does not know: it takes every
variable to be of any type.

## Future work: types written in Go

None of this is done.  It is a design for letting a Go package give an
Icon program values of new types, with one more kind of value and no
change to the translator but a flag.

A value of the new kind, an object, holds a Go interface, as a value
that is a variable holds an `rt.Var`:

```go
type Object interface {
	Type() string                   // what type(x) gives
	Image() string                  // what image(x) gives
	Field(name string) (V, bool)    // x.name; false if there is no such field
	SetField(name string, v V) bool // x.name := v
}
```

A program can pass an object around, compare it with `===`, use it as
the key of a table, and refer to its fields.  A method is a field whose
value is a procedure that has the object: Icon reads `x.m(a, b)` as the
field `m` of `x`, called, so methods need no syntax of their own, and
the translator need not know of them.  The price is a procedure value
made for each such call.

What else Icon does with a value, an object would do only if its type
also implements a small interface for it, which the run-time system
would look for:

| Operation | Without the interface for it |
|-----------|------------------------------|
| `*x` | run-time error 112 |
| `!x` | run-time error 116 |
| `copy(x)` | `x` itself |
| `sort` | after the records, in the order in which they were made |

An Icon program would get its first object from `loadfunc(library,
name)`, which Icon has for functions that are not its own, and which is
now a run-time error here.  It would look the name up among those that
Go packages have given:

```go
rt.Register("sqlite", "open", 1, func(args []rt.V) iter.Seq[rt.V] { ... })
rt.Unregister("sqlite", "open")
```

A package would do that as it is initialized, as a database driver of
Go does, and `gocon -import path` would have the translated program
import the package for that alone.

What is known of the cost:

- about 100 to 150 lines of `rt`, and the flag
- a field is found by its name each time, as a record's is
- only one goroutine runs Icon code at a time, so an object that has
  goroutines of its own must not call the Icon program from them
- Icon 9 has nothing to compare this with, so its tests would be tests
  of Go and not programs with expected output

## Layout

| Directory | What it holds |
|-----------|---------------|
| `cmd/gocon` | the command |
| `internal/front` | gets the syntax tree of a program, and of what it links |
| `internal/jtran` | Jcon's translator, as gocon translates it (generated; Jcon's licence is beside it) |
| `internal/ast` | reads the tree |
| `internal/gen` | the translator |
| `rt` | the run-time system of the translated programs |
| `test` | Icon programs and the output Icon 9 gives for them |
| `bench` | the benchmarks |
| `expt` | experiments that the design rests on |

`internal/jtran/regen` makes `internal/jtran/jtran.go` again from the
sources in `../jcon/tran`.

## Release notes

`RELEASE-NOTES.md` says what each version has and lacks.

## Licence

Gocon is under the MIT licence (`LICENSE`).  `internal/jtran` is Jcon's
translator in another form, and is under Jcon's licence
(`internal/jtran/COPYRIGHT`).

## Credits

Icon is the work of Ralph Griswold and many others at the University of
Arizona.  Jcon is by Gregg Townsend and Todd Proebsting; its translator
is here in translated form.  Denise Todd contributed to that translator,
and Bob Alexander wrote its preprocessor.
