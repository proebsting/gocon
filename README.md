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

There is also an interpreter, `goconx`, which runs an Icon program at
once, on the same run-time system: see "The interpreter, goconx".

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
- tracing: `&trace` can be assigned, but nothing is traced (the
  interpreter traces: see below)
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
- The value of an operand that is `x[i]` or `r.f` is found when the
  operand is evaluated, where Icon 9 finds it when the operation is
  done.  The two differ only if a generator between the operand and the
  operation is resumed after the element has been assigned to:
  `every write(a[2] + (1 to 2) + (a[2] +:= 100))` writes 105 and 206,
  and under Icon 9, and under the interpreter, 105 and 306.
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

## The interpreter, goconx

Beside the translator there is an interpreter, which is apart from it:
gocon does not need it, and it changes nothing of the Go that gocon
writes.

```sh
go build -o goconx ./cmd/goconx
./goconx test/hello.icn
```

    goconx [-c] file.icn [argument ...]

It runs the program at once, with no Go written or compiled.  With `-c`
it only reads and links the program.  `link` finds files as it does for
gocon.

It is Icon's own interpreter over again, in 2,000 lines of Go.  Jcon's
translator can write a program as ucode, the code of Icon's virtual
machine, as `icont -c` does; goconx has it do that, links the ucode,
and carries it out.  The values, operators, functions and
co-expressions are those of `rt`, so a program does under goconx what
its translation does, but for what follows.

It has what the translated programs lack, since ucode says where each
operation is in the source:

- tracing: `&trace` writes the lines Icon 9 writes for the calls,
  returns, suspensions, resumptions and failures of procedures, and for
  the activations of co-expressions
- the file, the line and the traceback in the message of a run-time
  error:

      Run-time error 102
      File e.icn; Line 10
      numeric expected
      offending value: &null
      Traceback:
      main()
      p(list_1 = [1,2],"abc") from line 4 in e.icn
      q(2,list_1 = [1,2]) from line 7 in e.icn
      {1 + &null} from line 10 in e.icn

- `name` called by way of a procedure value

The machine is in `internal/interp`, whose first comment describes it.
It has Icon's three kinds of frame, for a call, for a bounded
expression and for a generator, but it needs none of the recursion and
the copying of C stacks that Icon's interpreter has: a procedure that
suspends stays where it is, under a generator frame, and a function of
`rt` that generates, which is a sequence of Go, is resumed by way of
`iter.Pull`.  A co-expression is a machine of its own in the goroutine
that `rt` gives it.

The linker makes one change to the code, which
`internal/interp/shortcut.go` describes.  Ucode makes a variable of
`x`, `x[i]` and `r.f` wherever they are, and the operation that takes
one as an operand finds its value; for `x[i]` and `r.f` the variable is
allocated.  A scan of each procedure finds those whose value is all
that is used, as in `a[i] + 1` or `y := r.f`, and changes each to an
operation that gives the value.  It follows the code from the one
operation to the one that takes its result, and gives up at anything
between them that could assign to a variable or be resumed, since Icon
finds the value of an operand when the operation is done.  It does not
take a call to want only the values of its arguments, since `name(v)`
does not and what is called is not known until the program runs: so
`write(a[i])` still makes the variable.  Of the subscripts in Jcon's
translator, the scan changes one in six, and of the field references
two in five.

It is tested as gocon is:

- `go test ./...` also runs the programs of `test` under goconx; all
  22 give what Icon 9 gives.  So do those of
  `internal/interp/testdata`, which are of tracing, of the message of
  an error, and of the one thing found that the Go that gocon writes
  does otherwise (see the differences from Icon 9, above).
- Of the 60 programs of Jcon's suite, the same 59 give the expected
  output.
- Of the 89 programs of Icon's suite, 84 give the expected output
  (`test/suite -x dir`): the four that trace do, and `ilib` now differs
  only in the order of a set.
- The same 273 programs of the Icon program library are read and
  linked (`test/library -x dir`); they have not been run.
- Jcon's translator, run by goconx on its own source, writes the same
  syntax tree as it does under Icon 9.

It is slower than Icon 9's interpreter, which is written in C, and much
slower than the Go that gocon writes.  CPU seconds for the benchmarks
of the table under Speed, as made larger there, but one run of each:

| Program | icont | goconx | gocon | goconx / icont | goconx / gocon |
|---------|------:|-------:|------:|---------------:|---------------:|
| concord | 0.32 | 0.83 | 0.12 | 2.6 | 7 |
| deal | 1.14 | 2.12 | 1.18 | 1.9 | 1.8 |
| ipxref | 5.02 | 2.39 | 0.33 | 0.5 | 7 |
| queens | 0.95 | 1.46 | 0.45 | 1.5 | 3.2 |
| rsg | 0.98 | 2.15 | 0.52 | 2.2 | 4.1 |
| tgrlink | 0.13 | 0.20 | 0.05 | 1.5 | 4 |
| geddump | 0.11 | 0.19 | 0.06 | 1.7 | 3 |

The times of icont and goconx are each of a single run, so their second
digit is not to be relied on.  That of goconx has in it the writing of
the ucode, which it does each time it runs a program: about 0.01
seconds for these.  The times of gocon are of the program as
translated, without the translating and the compiling; those of
tgrlink and geddump are a tenth of the ten runs that the table under
Speed has.

Jcon's translator takes 3.5 seconds on its own source under goconx, and
0.7 as gocon translates it.

The run-time system has a few things for it, in `rt/interp.go`.  The
one that the translated programs also have is that a named variable as
a value (`rt.Ref`) is no longer allocated.

## Layout

| Directory | What it holds |
|-----------|---------------|
| `cmd/gocon` | the command |
| `cmd/goconx` | the interpreter's command |
| `internal/interp` | the interpreter: it reads ucode, links it and carries it out |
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
