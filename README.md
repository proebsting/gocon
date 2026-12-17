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
icon-in-icon, a front end for Icon compilers that began as that of
[Jcon](http://www.cs.arizona.edu/icon/jcon/), an implementation of Icon
for the Java virtual machine.  It is itself an Icon program, and gocon
carries it as gocon translates it to Go (`internal/frontend/itran`).  So gocon
needs nothing but Go.  It carries only what it uses: the 5,500 lines
that parse and analyze a program and write it as a tree or as ucode, and
not what makes an intermediate representation.

The translator runs inside the process of the command that wants a file
translated: the source file is handed to it, and the tree or the ucode
taken from it, in memory, with no file written and no other process.
(It can still be a process of its own, which is how it is made again:
see `ITRAN` below.)

There is also an interpreter, `goconx`, which runs an Icon program at
once, on the same run-time system: see "The interpreter, goconx".

## Requirements

- Go 1.24 or later, to build gocon and the programs it translates.
- Nothing else to use it.
- To work on it: Icon 9 (`icont`), which is the reference that the
  expected output of the tests comes from; icon-tests beside this
  directory (`../icon-tests`), for the tests and the benchmarks; and
  icon-in-icon beside it too (`../icon-in-icon`, with `make` run in it),
  to make `internal/frontend/itran` again and for the IR of `bench/seq`.

## Use

The commands are named as Icon's are, and take their options:

| Command | Icon's | What it does |
|---------|--------|--------------|
| `gocon` | `icon` | runs a source file |
| `gocont` | `icont` | translates and links a program, to a file that can be executed |
| `goconx` | `iconx` | runs what `gocont` made |
| `goconc` | `iconc` | translates a program to Go |

```sh
for c in gocon gocont goconx goconc; do go build -o bin/$c ./cmd/$c; done

bin/gocon test/hello.icn          # run it

bin/gocont test/hello.icn         # or make the file hello,
./hello                           # which runs when goconx is beside gocont

mkdir -p _hello                   # or translate it to Go
bin/goconc -o _hello/main.go test/hello.icn
go run ./_hello
```

The first two interpret the program; the third is the translation that
the top of this page shows, which runs several times as fast (see
Speed).

    gocon sourcefile [arg ...]
    gocon -P 'program' [arg ...]

Gocon runs the program with the arguments.  The name of the file is
given as it is; `-` is standard input, and with `-P` the program is the
argument itself.  A file that begins `#!/usr/bin/env gocon` is so a
command.  Identifiers that are declared nowhere are reported.

    gocont [-cstuENV] [-o file] [-v i] file ... [-x arg ...]

Gocont makes one program of the files and of what they link, and writes
it to a file named as the first one is, without the `.icn`, or to the
file that `-o` names.  The `.icn` of a name may be left off; `-` is
standard input; a name that ends in `.u`, `.u1` or `.u2` is a pair of
ucode files.  After `-x` the program is also run, with the arguments
that follow.

| Option | |
|--------|--|
| `-c` | stop when the files are translated, and leave their ucode (`name.u1`, `name.u2`), which `icont` can link as well |
| `-o file` | write the program to `file` |
| `-s` | say nothing of the translating and linking (`-v 0`) |
| `-t` | have `&trace` be -1 when the program begins |
| `-u` | report identifiers that are declared nowhere |
| `-E` | write what the preprocessor leaves to standard output, and do no more |
| `-N` | do not put the place of goconx in the program |
| `-V` | say what version this is |

| `-p` | have `$ICONPROFILE`, when the program runs, name a file for its profile; this is so if `$ICONPROFILE` is set when gocont links |

`-f s` is accepted, and all procedures are always kept.

    goconx file [arg ...]

The file that gocont writes begins with a shell script, as Icon's
does, that runs goconx on the file: the goconx that `$GOCONX` names, or
the one in the directory of the file, or the one that was beside
gocont, or the one in `$PATH`.  The rest of the file is the program's
ucode, which goconx links each time it loads it.  Goconx also runs a
`name.u1`, with the ucode files that it links.  It has no translator in
it.

    goconc [-psuEV] [-o file.go] [-package name] file ...

Goconc writes the Go source to `file.go`, or to standard output.  The
source is package `main`, and imports `gocon/rt`: for now it must be
built inside this module, in a directory of its own.  (A directory whose
name begins with `_` is ignored by Go's `./...` and by git here.)  With
`-package name` the source is a package of that name, whose function
`Main` runs the program.  `-p`, `-u` and `-E` are as for gocont: with
`-p`, or if `$ICONPROFILE` is set when goconc translates, the program
writes a profile when `$ICONPROFILE` is set as it runs.  There is no
`-t`; `$TRACE` gives `&trace` its first value.

`link name` in a program adds the declarations of `name.icn`, and of
what that links.  The file is looked for in the directory of the file
that links it, the directory of the main file, the current directory,
and the directories of `$IPATH` and `$LPATH` (separated by spaces or
colons).  Gocont and gocon take `name.u1` and `name.u2` first, if they
are in the directory of the file that links them, the current directory
or `$IPATH`, as Icon's linker does.  A procedure or record that two of
the files declare is an error, as it is to Icon's linker: a file that
has a `main` of its own cannot be linked.

What cannot be translated to Go stops goconc, with a message that says
what and where:

    prog.icn:12:8: not yet supported: assignment to &null with :=

| Environment variable | What it does |
|----------------------|--------------|
| `IPATH`, `LPATH` | where `link` looks for files |
| `ICONF` | the `bin/iconf` of icon-in-icon, to run for the syntax tree, in place of gocon's own copy of the translator |
| `ITRAN` | a command to run as the translator, as a process of its own, in place of the copy inside the command: as `/dir/goconx /dir/itran.u1` (see `internal/frontend/itran/regen`) |
| `TRACE` | what `&trace` is when a program begins |
| `ICONPROFILE` | the file for a program's profile (see `gocont -p` and `goconc -p`; `gocon` profiles when it is set) |
| `GOCONX` | the goconx that a program made by gocont is to run |
| `GOCONEXT` | directories, which colons separate, of extensions that every program has (see [doc/EXTENSIONS.md](doc/EXTENSIONS.md)), before the directory `ext` beside the commands |
| `GOCON_GRAPHICS_DUMP` | a directory in which the helper for graphics writes each window, as a PNG file, when it is closed |
| `ICON` | for `web/build`: where the Icon distribution is, whose program library the page is given (otherwise `_ipl`) |
| `GOCON_CPUPROFILE` | a file to write a CPU profile of the program to (`go tool pprof`) |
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
- every function of Icon 9 but `loadfunc` and the graphics functions
- the keywords `&allocated`, `&ascii`, `&clock`, `&collections`,
  `&cset`, `&current`, `&date`, `&dateline`, `&digits`, `&dump`, `&e`, `&error`,
  `&errornumber`, `&errortext`, `&errorvalue`, `&errout`, `&fail`,
  `&features`, `&file`, `&host`, `&input`, `&lcase`, `&letters`,
  `&level`, `&line`, `&main`, `&null`, `&output`, `&phi`, `&pi`, `&pos`,
  `&progname`, `&random`, `&regions`, `&source`, `&storage`, `&subject`,
  `&time`, `&trace`, `&ucase`, `&version`

## What is not, and what differs from Icon 9

[doc/DIFFERENCES.md](doc/DIFFERENCES.md) has every known difference, of
the translated programs and of the interpreter, with what the
definition of the language (the book of Icon, and the documents of the
Icon 9.5 distribution) says of each: whether it departs from the
language, or the language leaves it optional or to the implementation.
In brief:

Not there:

- graphics, unless the extension for it is there: see
  [doc/GRAPHICS.md](doc/GRAPHICS.md)
- dynamic loading: `loadfunc` is not defined, as in an Icon built
  without it, so that a call of it is run-time error 106; there are no
  external values
- the graphics keywords, without the extension for graphics: the
  events (`&lpress` and the like) have their values, and those that
  need a window (`&window`, `&x`, `&interval`, ...) fail, as in an
  Icon built without graphics

Different:

- The elements of a table or set come in the order in which they were
  inserted, where Icon 9 has them in an order that follows from its
  hashing.  So `!t`, `key(t)` and `?t` give the same elements in another
  order; `sort` is not affected.
- `&allocated`, `&collections`, `&regions` and `&storage` report Go's
  heap, as the block region; the static and string regions are empty.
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
- `&version` and `&features` are gocon's, and the preprocessor's
  predefined symbols are made from `&features`, as Icon's are.  An
  extension adds its features: with the graphics extension installed,
  `_GRAPHICS` is defined and `&features` says `graphics` (in a
  translated program, if the extension was installed when it was
  translated).
- gocon has no Icon program library of its own: `link` finds the
  library only where `IPATH` or `LPATH` names it.
- The keyboard functions (`getch`, `getche`, `kbhit`) use the `stty`
  command to read the terminal a character at a time.
- String invocation (`"p"(x)`) calls any procedure, function or
  operator, whether or not the program declares it `invocable`.  Icon
  9.5 calls a procedure that way only if it is, and is otherwise
  run-time error 106.
- A call that begins a line of an expression that goes on over several
  lines is traced with its own line; Icon gives it the line of the
  operation that uses its result.
- The traceback of a run-time error in a translated program has the
  calls under way, but not the last line that Icon and goconx write,
  the operation that raised the error, as `{7 + &null} from line 9 in
  a.icn`: keeping each operation's operands in case of an error would
  slow every program.

## How well it is tested

- The tests that any implementation of Icon could be given are a
  repository of their own, icon-tests, which gocon's tests need beside
  this directory (`../icon-tests`, or where `$ICON_TESTS` says).  It
  compares whole programs with what `icont` gives, checks conformance to
  the book, and times programs.
- `go test ./...` translates its 192 programs (the groups `language`,
  `jcon` and `messages` of `correctness`), builds and vets the Go, runs
  it, and compares what it writes with what Icon 9 wrote.  The same
  programs are run under goconx.  187 are right translated, but for the
  last line of tracebacks, and 191 under goconx; the tests name the
  others and say why (see [doc/DIFFERENCES.md](doc/DIFFERENCES.md)).
  Most of the group `jcon` is Jcon's test suite.
- `test` has what is gocon's own: an Icon without graphics, and with an
  extension that adds the feature `graphics` (`test/graphics`).  The
  profiling of `internal/ucode/goconx/testdata/profile` is compared with
  icont's visits to each line.
- Of the 192 conformance checks that are required of any Icon and that
  `icont` passes, gocon passes all, both ways; `icont` and gocon fail the
  same other two, of sections that run past the end of a value.
- Of the 89 programs of the test suite of Icon 9 (`tests/general` of
  the distribution), 85 give the expected output; `test/suite dir` runs
  them, for a copy of the distribution in `dir`.  Of the other four,
  two need functions written in C, loaded by `loadfunc` (`cfuncs`,
  `extlvals`), `kwds` differs in `&regions` and `&progname`, and `ilib`
  differs only in the order of a set.
- icon-in-icon's translator is the largest Icon program tried: 13,000 lines,
  which become 33,000 lines of Go.  As gocon translates it, it writes
  the same syntax tree of its own source as it does when Icon 9 runs
  it.
- Of the 275 programs of the Icon program library that use no graphics
  (`ipl/progs`), 273 translate, with the library procedures they link,
  to Go that compiles and that `go vet` passes; the other two link a
  file that the build of Icon makes from C.  `test/library dir` does
  this for a copy of the Icon distribution in `dir`.  These programs
  have not been run.

To add a test of the language, add the program to icon-tests: its
`correctness/README.md` says how.

## The design, in brief

A procedure with no `suspend` is a Go function that returns
`(rt.V, bool)`; the bool is false if the call fails.  A procedure that
suspends returns an `iter.Seq[rt.V]`, and its callers range over it.
Inside a procedure, an expression that may fail is an `if` around the
code that uses its result, and a generator is a `for ... range` around
it: so backtracking is the nesting of loops, and failure is never a
jump.

A procedure begins with `call_ := rt.Begin(file, name, params...)`,
which traces the call and counts `&level`, and a deferred
`call_.Leave`, which gives a run-time error the procedure's part of the
traceback; its returns are `call_.Return(v)` and `call_.Fail()`, which
trace them.  A statement on one line begins with `rt.Line = n`; in one
that spans lines, each operation sets it.  So what tracing and error
messages need costs a store for each statement, and a defer and some
bookkeeping for each call: about 25 ns a call, which makes a program
that does little but call, as a recursive Fibonacci, about four times
slower, and the benchmarks up to 9% slower.  The operations of `rt`
do not record themselves for the traceback (see
doc/DIFFERENCES.md).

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
written so that it can fail instead (`internal/tree/goconc/guard.go`).  A
program that calls `display` or `variable` keeps the names and addresses
of the variables of each call (`rt/display.go`).  A program that uses
`&level` counts its calls.

The package comment of `internal/tree/goconc` gives the rules of the
translation, and that of `rt` the representation of values.

## Speed

`bench/run` times the programs of the performance suite of icon-tests,
which are Jcon's benchmarks (most are those of Icon), made larger, and
some small ones, as translated by gocon and as run by
the interpreter of Icon 9 (`icont`).  CPU seconds on an Apple M1 Pro,
with Go 1.27 (`tgrlink` and `geddump` are each run 10 times):

|         | gocon | icont |
|---------|------:|------:|
| concord |  0.12 |  0.30 |
| deal    |  1.19 |  1.07 |
| ipxref  |  0.37 |  4.66 |
| queens  |  0.42 |  0.89 |
| rsg     |  0.50 |  0.91 |
| tgrlink |  0.50 |  1.28 |
| geddump |  0.61 |  1.05 |

icon-in-icon's translator takes 6.9 seconds under `icont` to write the tree of
its own source, and 0.8 seconds as gocon translates it.

The generated Go favours being read over being fast.  `doc/FINDINGS.md`
says where that was given up, what each exception bought, and what is
left to gain.

`doc/TIMINGS.md` has the latest times of every runner, the experimental
ones too, on the same programs, in seconds and as multiples of icont's.  `bench/seq -md
doc/TIMINGS.md` takes them again and writes it.

## Extensions: functions and types written in Go

A Go package can give Icon programs functions, keywords and values of
new types.  A program asks for one with `link name`, or has it with no
asking if the extension is part of the Icon system:

```icon
link counter
procedure main()
   c := Counter(5)
   write(type(c), " ", image(c))
end
```

The extension runs as a helper process, which is started when the
program first uses it, so nothing is built or linked again: the
interpreter and the programs that `goconc` translates use the same
helper.  A Go program that has the Icon system in it, such as the page
in a browser, has its extensions in the process.

[doc/EXTENSIONS.md](doc/EXTENSIONS.md) says how one is written, what
the rules are (values are copied; an extension does not call the
program), and what is not there yet.

Icon's graphics is such an extension, in the module `graphics`:
[doc/GRAPHICS.md](doc/GRAPHICS.md).  It draws for itself, so a program
can draw and write an image with nothing to show a window, and the page
in the browser shows windows as canvases.

## The interpreter, goconx

Beside the translator to Go there is an interpreter, which is apart
from it: goconc does not need it, and it changes nothing of the Go that
goconc writes.  The commands gocon, gocont and goconx are its, as Use
says above.

It is Icon's own interpreter over again, in 2,000 lines of Go.  icon-in-icon's
translator can write a program as ucode, the code of Icon's virtual
machine, as `icont -c` does; gocont has it do that, and goconx links
the ucode and carries it out.  The values, operators, functions and
co-expressions are those of `rt`, so a program does under goconx what
its translation does, but for what follows.

It has what the translated programs have, since ucode says where each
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

- the termination dump: if `&dump` is not zero when the program ends,
  the variables are written as `display(1)` writes them
- execution profiling: a program that `gocont -p` linked (or `goconc -p`
  translated), or that `gocon` runs, writes to the file `$ICONPROFILE`
  names, for each line that was reached, how many times it was and how
  many ticks of a millisecond timer it took, as Icon 9.5 does

The traceback is what Icon 9 writes, but for this: a program may have
10,000 calls of procedures under way, in the main co-expression and in
each other one, where Icon has room for about 500 (more if
`$MSTKSIZE` makes its stack larger, and fewer if a call has much on the
stack).  The call that is one too many is run-time error 301, as in
Icon, which `&error` does not make a failure; its traceback has every
call, and so is longer than Icon's.  In a co-expression Icon has no
such check, and a recursion without end may crash it.

The machine is in `internal/ucode/goconx`, whose first comment describes it.
A co-expression is a machine of its own in the goroutine that `rt`
gives it.  `doc/FINDINGS.md` has how the machine differs from Icon's,
where its time goes, and what its linker changes in the code.

It is tested as gocon is:

- `go test ./...` runs the 192 programs of icon-tests under goconx too,
  and 191 give what Icon 9 gives, those of tracing and of the messages of
  errors among them.  Error 301 is tested apart.
- Of the 89 programs of Icon's suite, 85 give the expected output
  (`test/suite -x dir`): the four that trace do, and `ilib` differs
  only in the order of a set.
- The same 273 programs of the Icon program library are read and
  linked (`test/library -x dir`); they have not been run.
- icon-in-icon's translator, run by goconx on its own source, writes the same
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

The times of icont and goconx are each of a single run, and that of
goconx has in it the writing of the ucode, about 0.01 seconds for
these; `doc/FINDINGS.md` says how each was measured.  icon-in-icon's translator
takes 3.5 seconds on its own source under goconx, and 0.7 as gocon
translates it.

## In the browser

`web` is a page that has gocon in it: a program is edited in one pane,
what it writes is in another, and what is wrong with it in a third.
Nothing is sent anywhere: the translator and the interpreter are in the
page, as WebAssembly.

```sh
web/build                           # makes web/gocon.wasm and web/wasm_exec.js
python3 -m http.server -d web       # or any server of files
```

The directory `web` is then all there is to it, and can be put wherever
files are served.  (It cannot be opened as a file, since a page that is
a file may not start a worker.)  `.github/workflows/pages.yml` builds it
and puts it on GitHub Pages whenever `main` changes, once Pages is set
to take its pages from GitHub Actions.

- The program is translated as it is typed, so the problems are always
  those of the text that is there, and Run has only to link and run.  A
  program of a page or two takes some 5 to 20 milliseconds to translate
  there.
- Stop ends a program that runs.  It does so by ending the worker the
  program is in and starting another, since nothing interrupts the
  interpreter.
- `read()` reads what is put in a box before the program is run.  A
  program can write files and read them back, and they are gone when it
  ends; there are no other files, and no `system`.
- `link` links the Icon program library, if `web/build` found one (it
  looks for the Icon distribution in `_ipl`, or where `$ICON` says, and
  the workflow fetches it).  Each file of the library is translated
  when the page is built, and is a file of its own in `web/lib`, so
  that a program costs what it links and no more: `link graphics` is 25
  files, 150 kB as a server compresses them, fetched once; the whole
  library is 391 files and 1 MB.  A program cannot link a file of the
  user's, or `$include` one.
- The message of a run-time error has the line and the traceback, and
  the line is marked.  `&trace` works.
- `&time` is the time since the program began, not CPU time, which
  WebAssembly cannot give.

`cmd/goconweb` is the command that is built for it, and
`internal/sandbox` what it rests on: Icon programs translated and run
from text in memory, any number of them in one process.  `web/gocon.wasm`
is 9 MB with graphics, and 2.3 MB as a server compresses it.

`node web/test/page.js` tries the page's script with the page imitated
and real workers.  That is how it has been tried: not yet in a browser.

## Layout

| Directory | What it holds |
|-----------|---------------|
| `cmd/gocon`, `cmd/gocont`, `cmd/goconx`, `cmd/goconc` | the commands |
| `cmd/goconweb`, `web` | gocon as WebAssembly, and the page that has it |
| `cmd/goconlib` | translates a library of Icon for the page, a file to a name |
| `internal/sandbox` | translates and runs programs that are text in memory, many in one process |
| `internal/ucode` | the files that hold ucode, and the program that gocont writes |
| `internal/getopt` | the options of the commands, read as Icon's are |
| `internal/ucode/goconx` | the interpreter: it reads ucode, links it and carries it out |
| `internal/tree/walk` | an experiment, not in the distribution: an interpreter that evaluates the syntax tree, written to be read as a reference for what Icon's expressions mean |
| `internal/tree/fastwalk` | an experiment, not in the distribution: walk made fast, to compare with the other interpreters |
| `internal/ir/irgo` | an experiment, not in the distribution: a compiler of icon-in-icon's IR to Go, written to be read as a reference |
| `internal/ir/fastirgo` | an experiment, not in the distribution: irgo made fast, to compare with the other ways of running a program |
| `internal/ir/seq` | an experiment, not in the distribution: an interpreter of icon-in-icon's intermediate code, whose generators are sequences in the shape of Go's `iter.Seq` |
| `internal/frontend/front` | gets the syntax tree of a program, or its ucode, and of what it links |
| `internal/frontend/itran` | icon-in-icon's translator, as gocon translates it (generated; its licence, which is Jcon's, is beside it) |
| `internal/frontend/ast` | reads the tree |
| `internal/tree/goconc` | the translator |
| `rt` | the run-time system, of the translated programs and of the interpreter |
| `graphics` | Icon's graphics, an extension, which is a module of its own |
| `graphics/desktop` | its windows on the screen, with GLFW: a module of its own again, which needs cgo |
| `ext` | what an extension is written with, and how an Icon system reaches one; `ext/extest` is one for the tests |
| `test` | the tests of translated programs, and scripts that try Icon's own test suite and program library |
| `internal/icontests` | gives the tests the programs of icon-tests |
| `bench` | scripts that run the performance suite of icon-tests: `bench/run` for the translated Go, `bench/seq` for every runner (and `doc/TIMINGS.md`) |
| `doc` | how gocon differs from Icon 9; findings: what was measured, and what was left alone; the latest timings; extensions; graphics |
| `expt` | experiments that the design rests on |

`internal/frontend/itran/regen` makes `internal/frontend/itran/itran.go` again from the
sources in `../icon-in-icon/tran`, and says which of them it takes.  It needs a
translator to do so, which is the `itran.go` there is.  The translator
is also there as ucode (`itran.u1`, `itran.u2`), which regen makes too,
so that goconx can be the translator if `itran.go` is lost or wrong:
regen says how.

## Findings

`doc/FINDINGS.md` has what was measured while gocon was made, and what
was tried or considered and left alone, for those who study
implementations of Icon: where the generated Go gives up being read for
being fast, where the interpreter's time goes, what its scan for
unneeded variables changes, whether its expression frames could be
fewer, and how a second interpreter, of icon-in-icon's intermediate code and
built on Go's sequences, compares with it.

## Release notes

`RELEASE-NOTES.md` says what each version has and lacks.

## Licence

Gocon is under the MIT licence (`LICENSE`).  `internal/frontend/itran` is
icon-in-icon's translator, which was Jcon's, in another form, and is
under Jcon's licence (`internal/frontend/itran/COPYRIGHT`), as are
`internal/ir/seq/DESIGN.md` and two files of `internal/ir/seq/testdata`
(`joins.json` and `cxtrace.json`).  The fonts of
graphics are X's: Adobe's, under Adobe's notice, and others in the
public domain (`graphics/fonts/README.md`).

## Credits

Icon is the work of Ralph Griswold and many others at the University of
Arizona.  Jcon is by Gregg Townsend and Todd Proebsting; its translator,
now icon-in-icon's, is here in translated form.  Denise Todd contributed to that translator,
and Bob Alexander wrote its preprocessor.
