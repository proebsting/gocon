# Findings

What was measured or learned while gocon and its interpreter were made,
for those who study implementations of Icon.  The README says what
gocon is and how to use it; this says what was tried, what it showed,
and what was left alone and why.  Each finding has its date, and says
how it was measured, so that it can be measured again.

The programs are Jcon's benchmarks (`performance/programs` in icon-tests) and Jcon's
translator, 13,000 lines of Icon, run on its own source.  Times are CPU
seconds, user and system, on one machine; `icont` is Icon 9.5.25a.

Jcon's front end became a project of its own, icon-in-icon, in December
2026, and gocon takes its translator from there.  What is said here of
Jcon's translator and of its IR was measured before that; `jcont -fd -i`
is now `iconf -fd -i`, and the IR is the same.

## The translator (gocon)

### Where being read was given up for being fast (December 2026)

The generated Go favours being read over being fast, with these
exceptions.  The times are those of `bench/run`, which the README has.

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
- `s[i] :=: s[j]` makes one new string, where the two assignments it
  stands for would each make one, and the tables of the last few calls
  of `map` are kept.  Those two are most of what deal does.

Package `unsafe` is needed for the first two, in `rt/value.go` and
`rt/cat.go` and nowhere else.

What is left is the calling convention of generators
(`expt/callshape`), which costs a closure for each call of a procedure
that suspends, and what the translator does not know: it takes every
variable to be of any type.

### A call of a value is given variables (December 2026)

What a call such as `p(x, y)` calls may be an operator that needs its
operands as variables: `proc(":=", 2)` assigns to `x`, and
`proc("[]", 2)(L, 2) := 7` assigns to an element of `L`.  So when the
translator cannot tell what is called, each argument that is a
variable is passed as one, `rt.Ref(&x)`, and the run-time system
fetches the values for whatever is not such an operator.  This also
means the callee gets the values that the variables have when the call
is made, as in Icon.

The price is that a local passed that way lives on Go's heap, which
costs an allocation for each call of its procedure.  deal is 5% slower
(1.14 to 1.20 seconds), because its procedure `display` passes locals
to `write`, which the program assigns to and so is called as a value.
The other benchmarks are unchanged.

## The interpreter (goconx)

### Where its time goes (December 2026)

Profiles of `concord`, `queens` and `deal` under the first version
(`GOCON_CPUPROFILE=file gocon prog.icn`, then `go tool pprof`):

| What | Share of the time | Where |
|------|------------------:|-------|
| a slice made for the arguments a call of a function lacks | 12% | concord |
| `iter.Pull`: a coroutine made for a generator, and a switch for each result | 14 to 15% | concord (`upto`), deal (`!x`) |
| whether a function generates, looked up by name at each call | 3 to 4% | concord, deal |
| the variable made for `x[i]` | 23% | queens |
| the loop that carries out instructions, itself | 10 to 24% | all |
| `mark` and `unmark` | 4 to 6% | all |

The first three were removed without a change to how the machine
reads, with the two allocations of a call made one:

| Program | icont | before | after | after / icont |
|---------|------:|-------:|------:|--------------:|
| concord | 0.31 | 1.48 | 0.84 | 2.7 |
| deal | 1.14 | 2.68 | 2.11 | 1.9 |
| ipxref | 5.01 | 4.05 | 2.40 | 0.5 |
| queens | 0.95 | 1.85 | 1.83 | 1.9 |
| rsg | 0.97 | 2.37 | 2.20 | 2.3 |

The times of the README's table for the interpreter were got so: those
of icont and goconx are each of a single run, so their second digit is
not to be relied on.  That of goconx has in it the writing of the
ucode, which it does each time it runs a program: about 0.01 seconds
for these.  The times of gocon are of the program as translated,
without the translating and the compiling; those of tgrlink and geddump
are a tenth of the ten runs that `bench/run` makes.

`iter.Pull` is the simple way to resume a sequence of Go, and it is
what every generator of the run-time system but three still has.  It
costs enough that the three most used (`!x`, `find`, `upto`) were
worth a second form, a function that gives the next result.

### Variables whose value is all that is used (December 2026)

Ucode makes a variable of `x`, `x[i]` and `r.f` wherever they are, and
the operation that takes one as an operand finds its value; for `x[i]`
and `r.f` the variable is allocated.  A scan of each procedure as it is
linked (`internal/ucode/goconx/shortcut.go`) finds those whose value is all
that is used, as in `a[i] + 1` or `y := r.f`, and changes each to an
operation that gives the value.  It follows the code from the one
operation to the one that takes its result, counting what is put on the
stack above.

What it changed in Jcon's translator, of the operations that it
followed to the one that takes the result:

| Operation | Changed | Variable wanted | Gave up |
|-----------|--------:|----------------:|--------:|
| `x[i]` | 200 | 928 | 124 |
| `r.f` | 1,323 | 1,578 | 572 |
| a local | 3,238 | 4,096 | 1,973 |
| a global | 4,839 | 819 | 2,067 |
| a static | 0 | 688 | 57 |

"Variable wanted" is mostly arguments of calls.  The scan does not take
a call to want only values, since `name(v)` wants the variable and what
is called is known only when the program runs.  If it did, most of that
column would move to the first.

It gives up where something between the two operations could assign or
be resumed.  That is needed: Icon finds the value of an operand when
the operation is done, so `x + (x := 5)` is 10, and

    every write(a[2] + (1 to 2) + (a[2] +:= 100))

writes 105 and 306.  The test written for the scan showed that gocon's
translator had the second of these wrong (it wrote 206), which it had
had since it was written; it had the rule for a later operand that
assigns, and not for one that is resumed.

`queens`, which subscripts lists in its inner loop, went from 1.83
seconds to 1.46.  No other benchmark changed.

### Expression frames that are not needed (December 2026)

Could a scan find `mark ... unmark` pairs that bound nothing?  A pair
can be replaced by `pop` if what is between cannot fail, cannot leave a
generator and has no control in it.  Each `mark` was classed by what is
between it and its `unmark`:

- droppable: only what can neither fail nor generate
- fail-only: something that can fail (a comparison, a subscript, `\x`),
  but no call and no generator; the frame is there to catch the failure
- other: a call, a generator or control

Of the frames made as the programs ran:

| Program | Frames made | Droppable | Fail-only | Other |
|---------|------------:|----------:|----------:|------:|
| queens | 194,467 | 0.0% | 36.5% | 63.4% |
| concord | 393,874 | 1.4% | 1.3% | 97.2% |
| rsg | 1,010,897 | 0.0% | 17.3% | 82.7% |
| deal | 128,126 | 1.6% | 0.0% | 98.4% |
| ipxref | 370,004 | 7.9% | 16.6% | 75.5% |
| Jcon's translator | 41,829,466 | 4.5% | 3.0% | 92.5% |

In the text of Jcon's translator, 411 of 8,338 pairs are droppable and
1,104 are fail-only.

So it was not done.  Frames are 4 to 6% of the time, and at most 8% of
them could go.  Nearly every statement has a call in it.  The fail-only
frames are the conditions of `if` and `while`; one operation that
compares and branches could stand for such a frame and what is in it,
but that too is a few percent at most, and it is the kind of combined
instruction that makes a machine hard to read.

How it was counted: the benchmarks had the inputs that Jcon gives them,
not the larger ones of the timings.  A pair was counted droppable
without regard to `&error`, which makes a failure of an error and so
needs the frame; the scan would have to see that the program never
mentions it.  The code that counted is not in the repository.

### As WebAssembly (December 2026)

The translator and the interpreter build for `js/wasm` as they are
(`cmd/goconweb`): 8.1 MB, 2.0 MB compressed (with graphics, which
came later, 9.2 MB and 2.3 MB).  Under Node 26, on the
machine of the other timings:

| What | Time |
|------|-----:|
| translate and link a program of 5 to 40 lines | 4 to 18 ms |
| the first translation after loading | 45 ms |
| translate Jcon's front end, 5,500 lines | 0.97 s |
| eight queens, all 92 solutions | 49 ms |
| write 400,000 lines to the page, a message for each | 6.4 s |

So a program can be translated again at each keystroke.  What it took
of gocon was that the translator, which is an Icon program in Go, run
inside the process and more than once (`rt.Embedded`), that a program's
end or its error not end the process, and that what the run-time system
is told of a program can be put back (`rt.Forget`, `rt.Recall`).

Nothing interrupts the interpreter, and in a page nothing can: one
thread runs both it and the events that would tell it to stop.  The
page ends the worker that runs the program and starts another, with the
module already compiled.

### A machine without recursion (December 2026)

The machine has Icon's three kinds of frame, for a call, for a bounded
expression and for a generator.  Icon's interpreter resumes a function
written in C by calling itself and unwinding its C stack.  The machine
here does neither.  A
procedure that suspends stays where it is, under a generator frame; a
function that generates is a function that gives its next result (by
way of `iter.Pull`, or written so); and what must be undone when the
program backs up (`&pos` after `tab`, a reversible assignment, the
subject of a scan) is a generator frame that undoes it and fails.  The
copying of part of the stack above each generator frame is as in Icon.
Scanning kept Icon's rule, which the tests needed: a scan is left when
its frames are removed and when its procedure returns, fails or
suspends, and entered again when the procedure is resumed
(`internal/ucode/goconx/scan.go`).

### What a traceback costs a translated program (December 2026)

A translated program writes trace messages, the file and line of a
run-time error, its traceback and the termination dump, as icont does.
A procedure begins with `rt.Begin` and defers `Leave`, which add the
call to the traceback of an error that passes it, and each statement
sets `rt.Line`.  That costs about 25 ns a call: a recursive Fibonacci,
3.5 million calls, takes 0.12 seconds and not 0.03, about half for the
defer and half for `Begin`, `Return` and `Fail`, which Go does not put
in line: what they do for `&trace` and for the limit on calls is in
functions of their own, and a call of a function alone is most of what
Go lets a function cost and still be put in line.  `bench/run` was 0 to
9% slower (deal 1.09 to 1.14, ipxref 0.34 to 0.37, tgrlink 0.49 to
0.51).

Icon's traceback ends with the operation that raised the error, as
`{7 + &null} from line 9 in a.icn`.  In a translated program only the
function of `rt` that does the operation has its operands; the
conversion that finds the error (`toInt`, `toCset`) is below it and
knows neither.  So each such function would have to note itself on the
way out of an error, which in Go is a `defer`.  Measured:

- A deferred call costs about 5 ns where an error is not raised (6.3
  ns a call, against 1.2 without), and a function that defers cannot
  be put in line; an iterator that is not put in line makes the
  closures of the loops over it escape to the heap.
- With a defer in each function, `bench/run` was 17% to 75% slower
  (concord 0.12 to 0.21, deal 1.09 to 1.31, tgrlink 0.49 to 0.61).
- With each function split in three, a test of the operands that
  cannot raise an error, which goes straight to the body, and a
  function with the defer for the rest, about 40 functions, the
  benchmarks were still 4% to 16% slower.  The tests are a second
  statement of when each function raises an error, easy to get wrong
  (`Pow` of two integers is an error when the exponent is over 2^24),
  and a wrong one loses the line silently.  Many tests were too narrow:
  `center` and `right` of an integer, `++` of csets and a subscript of
  a variable took the slow way hundreds of thousands of times in
  ipxref.

It was left out: a translated program's traceback has the calls and
not the operation (doc/DIFFERENCES.md).  goconx has the operands on its
own stack, and writes the line at no cost to the operations.

The cost of each call was kept, for every program.  A program that
uses none of `&trace`, `&dump` and `&level` could do without
`rt.Begin` and `Leave`, and lose only the calls in the traceback of an
error, and so run as fast as before; that was decided against
(December 2026): every translated program has the same tracebacks.

## The run-time system

### What the interpreter needed of it (December 2026)

Little: `rt/interp.go` has it.  A named variable as a value points to
the variable itself and is not allocated (`rt.Ref`), which the
translated programs have too; a procedure can carry what an interpreter
has for it; a frame can give its variables when `display` asks, and not
at each call; and an error can say where it was.  The operators and
functions were already there in the form an interpreter wants, one
function for each that takes its arguments as a slice, since a program
can call any of them by its name as a string.

### Collecting a co-expression needs more than a cleanup (December 2026)

A co-expression that is dropped before its last result is a goroutine
that waits, which Go does not collect.  A cleanup on a handle
(`runtime.AddCleanup`) finds that it was dropped, and the program then
ends it.  That alone did not bound memory: Go collects when the heap
has grown, and 300,000 waiting goroutines are little heap and much
stack, so no collection came.  The run-time system asks for one when
the goroutines of co-expressions have doubled.  A program that makes
900,000 co-expressions and takes two results of each then used 71 MB,
where it had used 3 GB.

## A second interpreter: Jcon's intermediate code as sequences

### The design, and why it fits (December 2026)

Jcon's translator can write its intermediate code (IR) as JSON
(`jcont -fd -i`).  Its author, in
`internal/ir/seq/DESIGN.md`, proposed
running it with every generator in the shape of Go's `iter.Seq`: it is
given a function, yield, that it calls with each result, and it stops
when yield returns false.  The code that uses a result of an invocation
that may be resumed runs inside yield, so the interpreter calls itself
there; resuming is yield returning true, and abandoning is yield
returning false.  The IR says where each happens (`ResumeSite` and
`Cut`), and a check of 6,889 procedures found that what waits to be
resumed is always a stack, as this needs.

gocon's run-time system was already of that shape: a function that
generates is an `iter.Seq`, and the translated Go ranges over it.  So
`internal/ir/seq` needed no change to `rt`.  The interpreter of ucode
cannot nest so, and makes a coroutine of each sequence it resumes
(`iter.Pull`), or uses a second form of the function; this one calls
the sequence with its yield, and nothing more.  `rt.Create` takes a
co-expression in the same shape, so co-expressions came whole.

It passes the same tests of Jcon's suite as goconx, and gives Icon's
tracebacks and `&trace`, but for one line (below).

### What made it fast (December 2026)

The first version, which followed the design and nothing more, was up
to 1.8 times as slow as goconx.  The changes, the largest first, with
what profiles showed (`GOCON_CPUPROFILE`, and seqrun's `SEQMEMPROF`):

- A procedure that has no `suspend` has a result at most, and a call of
  it needs no nested run of the interpreter, even at a site that the IR
  marks as resumable: fib(30) went from 0.77 to 0.25 seconds.  The IR
  cannot know this at the call, since a global can be assigned a
  different procedure; the interpreter knows it of the procedure called.
- Frames are used again: the variables of a call that is over are
  referred to by nothing, since a co-expression has a copy of them.
  Each frame has a record for each site, with its yield made once,
  which is enough because a site does not begin again while it waits.
- The common operators (arithmetic, comparison, `:=`) have instructions
  of their own, with no closure and no slice of operands, and skip
  `rt.Deref`, which Go does not inline, for an operand that is a value.
- What a run of the interpreter ends with is two words, not twelve.
- A `Var` whose value is all that is wanted fetches the value, where
  only instructions that change nothing come before its use and nothing
  reads its temporary later.  Icon dereferences when an operation is
  carried out, so in `x + f()` the Var must give the variable.  This
  made the backtracking test 8% faster.  seq first found such Vars with
  a liveness analysis of the temporaries; at seq's request
  (`internal/ir/seq/FRONTEND.md`) Jcon's IR generator now marks them
  (`rval`), from the tree, and marks a seventh more of them on two of the
  benchmarks.
- For scanning, allocation was the cost: 3.2 GB for one test.  A
  function's arguments are padded to its arity in the frame, so that
  `rt` does not make a slice; the first result of a sequence is taken
  by a collector each frame makes once; the arguments of a generator
  are kept in its site's record; and `tab`, `move` and `=s` are done in
  place, as goconx does them.  Then 0.56 GB, and the test took 0.58 of
  goconx's time, where it had taken 1.29.  Most of what is left is the
  closures that `rt`'s functions make, which a change to `rt` would be
  needed to remove.
- Threading jumps through `Goto` made no difference that could be
  measured, and is kept only because it costs nothing.

### Where it stands (December 2026)

`bench/seq` (CPU seconds, the least of three runs; the IR and ucode
made beforehand):

| Program | seq | goconx | Go | icont | seq / goconx |
|---------|----:|-------:|---:|------:|-------------:|
| concord | 0.61 | 0.82 | 0.12 | 0.31 | 0.74 |
| deal | 1.81 | 2.00 | 1.14 | 1.11 | 0.91 |
| ipxref | 1.15 | 2.24 | 0.34 | 4.77 | 0.51 |
| queens | 1.28 | 1.39 | 0.43 | 0.92 | 0.92 |
| rsg | 1.24 | 1.99 | 0.53 | 0.97 | 0.62 |
| tgrlink (10 runs) | 1.43 | 1.85 | 0.54 | 1.38 | 0.77 |
| geddump (10 runs) | 1.43 | 1.92 | 0.57 | 1.14 | 0.74 |

and small programs, each of one kind of work (fib, the procedure that
suspends and the recursive generators are in `performance/programs` in
icon-tests):

| Program | seq | goconx | Go | icont | seq / goconx |
|---------|----:|-------:|---:|------:|-------------:|
| calls (fib(30)) | 0.21 | 0.45 | 0.01 | 0.18 | 0.47 |
| `every 1 to n`, 20 million | 0.85 | 1.46 | 0.18 | 0.97 | 0.58 |
| a procedure that suspends, 3 million | 0.19 | 0.40 | 0.03 | 0.25 | 0.47 |
| nested generators, 171 million tries | 9.78 | 16.88 | 1.59 | 14.18 | 0.58 |
| scanning | 1.09 | 1.85 | 0.16 | 0.69 | 0.59 |
| recursive generators | 0.17 | 0.28 | 0.04 | 0.16 | 0.61 |

It is faster than goconx on all of them, and than icont on some.  It
is not in the distribution: the IR needs the part of the translator
that makes it, which `internal/frontend/itran` leaves out.

Where it differs from Icon: for `f ! l` the traceback and `&trace` give
the line of the `!`, where icont gives the line of what came before it
(icont records no line for that expression, and goconx copies it).
Activating a co-expression that has failed fails again, and Icon traces
that as it traced the first failure, with the file, line and procedure
of that failure and the level of the activation; the seq interpreter does too, and so does goconx since
December 2026, from what the co-expression keeps of its failure
(`rt.SetNote`).

## Two interpreters of the syntax tree

### What they are (December 2026)

Both read the tree that Jcon's translator decorates (`front.Tree`) and
evaluate it in the shape of the seq design: each expression has
`eval(f, yield)`, which calls `yield` with each result, so that
backtracking is the nesting of Go calls.  `internal/tree/walk` is written to
be read, as a reference for what Icon's expressions mean;
`internal/tree/fastwalk` began as a copy of it and is made fast.  Both use
`rt` unchanged, and they write the same things, tracebacks and `&trace`
included, as seq does, with the same exceptions.

One thing the reference must not do: fetch the value of a variable
where Jcon's analysis says only the value is used (`used_as`).  In
`a[1] + (a[1] := 10)` the left operand must be dereferenced after the
right is evaluated, so the result is 20.  fastwalk fetches values early
only by the rule by which Jcon's IR generator sets `rval`: when nothing
but literals, identifiers and keywords is evaluated between.

### What made the fast one fast (December 2026)

Nearly all of the reference's time is allocation: each closure given to
`eval` is on the heap.  The changes, from profiles:

- An operation whose operands have one result at most is itself such
  an expression, and gives its value without `yield` (`single.go`).
  Where one operand of two generates, only it is given a closure.
- A procedure that has no `suspend` is called directly, its result
  given to the caller's `yield` after the call, as in seq.  Frames are
  reused; each has a collector for first results, so that a statement
  makes no closure, and a stack for the arguments of calls.
- `find` and `upto` are stepped through (`rt.Stepper`), and `tab`,
  `move` and `=s` are done in place.
- `x[i]`, sections, `r.f`, `!x` and `?x` give values where the `rval`
  rule allows.

Scanning went from 5.48 to 2.05 seconds; fib(30) from 1.40 to 0.45.

### Calls of one result as singles (December 2026)

Against the Go that goconc makes, fastwalk takes 9.5 times as long on
concord, where 5 is usual.  concord is nearly all calls of small
functions in scanning: `tabulate` goes round
`while new ||:= tab(upto(&digits))` 1.8 million times on the
benchmark's input.  Each time round, fastwalk allocated 9 objects, and
the Go none.  The allocations were closures: what to do with each
result of an argument (`call.withArgs`, `frame.eachFrom`) or of the
value of an assignment, `rt.Result`'s sequence of the one result of a
function, and `upto`'s stepper.  fastwalk made a closure for any
argument that was a call, as a call could have several results.  The
Go calls `rt.Many` directly, as it knows that `many` has one.

So the expression around such a call now finds out, as it evaluates
it, whether the call has one result at most, and if so has it directly,
with no closure (`oneOf`, `single.go`).  A call can: if its arguments
have one result at most, and what it calls is a procedure with no
`suspend`, or a function, operator or record constructor that the
run-time system says does not generate.  Each such `rt.Proc` now has its
call as a `(V, bool)` function too (`Proc.Once`), so that its result is
had without the sequence that `Results` makes; goconx, seq and fastirgo
use it as well.  What is called is found from the value of the
function's expression before the arguments are evaluated, so the
expression must be a variable or a constant, which can be had again with
nothing changed; it nearly always is.

This was first done by looking at the program instead: a call was made
a single when it was built, if the name it called could never be given
another value.  That needs every way of assigning to a name to be found.
goconc's version of that rule looked only for an assignment to the name
itself, and so called `t` directly after `every (t | u) := gen` or
`variable("t") := gen` (`language/callees` and `language/byname`).
goconc, which must know when it writes the Go, now counts a name as
assigned to wherever it is but where only its value is had (what a
call calls, an argument, the left of `!`, an element of a list), and
every name if the program calls `variable`; none of the benchmarks
changes.  Finding out as the call is made needs no such rule, and is as fast
on concord and faster on calls of one result.

Concord went from 1.05 to 0.95 seconds, and its allocations from 16.2
to 10.6 million.  Of single constructs, in nanoseconds each, the least
of five runs of 2 million: first with nothing changed, then with calls
made singles by looking at the program, then as now.

| Construct | goconc | before | by the program | as called |
|---|--:|--:|--:|--:|
| `abs(i)` | 6 | 86 | 92 | 60 |
| `x := abs(i)` | 6 | 121 | 110 | 86 |
| `x := many(&digits)` | 15 | 140 | 128 | 108 |
| `tab(many(&digits)) & (&pos := 1)` | 20 | 258 | 210 | 194 |
| `tab(upto(&digits))` | 12 | 200 | 197 | 208 |

On the performance suite (`performance/run -n 5 icont impl/fastwalk`,
CPU seconds):

| Program | before | after |
|---|--:|--:|
| concord | 1.07 | 0.97 |
| deal | 2.55 | 2.42 |
| ipxref | 1.85 | 1.81 |
| queens | 2.26 | 2.32 |
| rsg | 2.44 | 2.13 |
| tgrlink | 2.83 | 2.64 |
| geddump | 2.60 | 2.38 |
| scan | 2.12 | 1.86 |

and fib, loop, susp and recgen as they were.  queens is 3% slower.  At
first it was 6%: a binary operation and the operands of an operation
had each result through a further call or two, to find whether the
operand could be had directly.  Single operands are now had as they
were before, with no such call, which made the small programs of
queens's shapes as fast as before; what is left of the 3% was not
found.

`tab(upto(...))` is no faster: `upto` generates, and so does `tab`,
which puts `&pos` back if it is resumed.  What is left of the
allocations in concord is for those two: the closures for the value of
`new ||:= tab(upto(...))` and of `number := tab(many(...))` (2 a time
round), for the argument of `tab` (2), and `upto`'s stepper (1.5).

The time that is not allocation is that of a call of a function: the
callee found again (`rt.Callee`), and a `defer` and `recover` for each
of finding it and calling it.  `tab(1)` allocates nothing and still
takes 55 nanoseconds, where the Go takes under 5.

### Where they stand (December 2026)

`bench/seq`, with each time a multiple of icont's, which is given in CPU
seconds (the least of three runs).  goconx is gocon's interpreter of
ucode, and Go is the program as gocon translates it.  The interpreters
of the tree include translating the program, which they do as they
begin; seq and goconx are given the IR and ucode made beforehand.

| Program | icont (s) | walk | fastwalk | seq | goconx (ucode) | Go |
|---------|----------:|-----:|---------:|----:|---------------:|---:|
| concord | 0.30 | 8.57 | 3.57 | 1.83 | 2.53 | 0.40 |
| deal | 1.08 | 4.20 | 2.35 | 1.53 | 1.81 | 1.00 |
| ipxref | 4.68 | 1.08 | 0.40 | 0.23 | 0.47 | 0.08 |
| queens | 0.91 | 5.13 | 2.48 | 1.34 | 1.48 | 0.48 |
| rsg | 0.93 | 6.26 | 2.65 | 1.34 | 2.12 | 0.53 |
| tgrlink (10 runs) | 1.30 | 4.89 | 2.12 | 1.00 | 1.31 | 0.38 |
| geddump (10 runs) | 1.06 | 6.28 | 2.42 | 1.25 | 1.68 | 0.50 |

and the small programs:

| Program | icont (s) | walk | fastwalk | seq | goconx (ucode) | Go |
|---------|----------:|-----:|---------:|----:|---------------:|---:|
| calls (fib(30)) | 0.18 | 7.78 | 2.50 | 1.17 | 2.50 | 0.06 |
| `every 1 to n`, 20 million | 0.97 | 3.00 | 1.28 | 0.88 | 1.51 | 0.19 |
| a procedure that suspends | 0.25 | 3.12 | 1.36 | 0.76 | 1.60 | 0.12 |
| scanning | 0.69 | 7.94 | 2.97 | 1.58 | 2.68 | 0.23 |
| recursive generators | 0.16 | 1.56 | 1.38 | 1.06 | 1.75 | 0.25 |

Against icont, on the real programs: the reference takes 4 to 9 times
as long (but for ipxref, on which icont is slow), fastwalk 2 to 3.6
times, goconx 1.3 to 2.5 times, and seq 1 to 1.8 times.  fastwalk
takes 0.8 to 1.7 times goconx's time.  seq, with the same calling
convention, takes half to two thirds of fastwalk's: its instructions
are flat, where the tree's nesting costs a Go call, and often a
closure, at each level.

## Two compilers of Jcon's intermediate code to Go

### What they are (December 2026)

Both read the IR that `jcont -fd -i` writes: the IR with sites, joins
and flags, before Jcon lowers it for its own back end.  `internal/ir/irgo`
is written to be read, as a reference.  It compiles a procedure as seq
interprets it: the Go is seq's loop with the decoding gone, a case for
each instruction that falls through to the next, and an invocation that
may be resumed runs the code that uses its results by calling the
procedure's code again, nested.  What seq does besides decoding is a
small package (`internal/ir/irgo/run`) that the Go imports.
`internal/ir/fastirgo` began as a copy, and is made fast.  Both use `rt`
unchanged, and write what seq writes on its tests, Jcon's suite and the
error programs.

### What made the fast one fast (December 2026)

- Seq's tuning, in its support package: frames used again, a record
  for each site, arguments padded in place, procedures that cannot
  suspend called directly, `tab`, `move` and `=s` done in place.  This
  alone made it faster than seq on every small program.
- What only a compiler can do.  A site whose generator has little state
  is resumed without nesting: `i to j by k` of small integers keeps a
  counter, `find` and `upto` their stepper, and `tab`, `move` and `=s`
  the `&pos` to put back, and the site's `ResumeSite` gives the next
  result or fails, by a jump.  This is right because sites nest: when
  one is resumed, whatever was invoked after it is over.  The loop of
  20 million went from 0.55 to 0.46 seconds.
- The compiler knows, within a chunk, which temporaries hold a value
  and which a named variable, and reads and assigns such a variable
  directly, with no dereference and no `rt.Assign`; with arithmetic on
  small integers where Go can inline it, the loop went to 0.28.  A
  chunk is entered only at its beginning or after one of its
  instructions that was carried out, and the IR does not change a
  temporary still to be read, so what is known holds.
- A call's arguments are put in place by the code; a reused frame keeps
  its temporaries (fib(30), 0.16 to 0.12).

What is left is mostly `rt`'s: a function of one result is had through
its sequence, a closure, and the stepper of `upto` is another.

### Gotos, and temporaries in Go variables (December 2026)

Two changes that bring the Go closer to what a hand would write did
little on real programs.

- A jump whose target is known became a `goto`; the switch on `pc` is
  kept only for the instructions gone to by number as the code runs
  (where a call, a run for a result or a co-expression begins, where a
  join goes on, where a nested invocation leaves the code, and where an
  error that `&error` makes a failure goes).  The loop of 20 million
  went from 0.28 to 0.23 seconds; the real programs from 0 to 6%
  (ipxref 0.87 to 0.82, queens 0.70 to 0.66).
- A temporary is held in a Go variable, not the frame, when it is set,
  in the present run of the code, wherever it is read (an analysis of
  the flow from the entries, where a run begins with only the frame).
  The support code reads a call's operands, and a traceback the
  operands of an instruction that fails with an error, from the frame,
  so those are put there first; the arithmetic does that itself, on its
  slow path only.  Hand-written, a `defer` that puts the variables in
  the frame on a panic cost all of what they gained, since Go must
  then keep them in memory.  The loop went from 0.23 to 0.19 seconds;
  the real programs moved by 0 to 5% (queens 0.66 to 0.63).

So the dispatch and the frame's temporaries were not where the time
was.  On real programs it is in calls, nested runs and `rt`.

### Closures for the code that uses a generator's results (December 2026)

fastirgo was then rewritten in the shape that
`internal/ir/seq/DESIGN.md` describes, which is how one would write Icon's
goal-directed evaluation in Go by hand.  A procedure is a Go function.
An invocation that may be resumed is given a closure, its yield, that
holds the code that uses each result; its ResumeSite returns true for
the next result, and a Cut naming it returns false.  A join is a local
function that each Deliver calls.  Icon's locals and the IR's
temporaries are Go variables, which the closures share, kept in the
frame only in a program that may call `display`, `variable` or `name`
(the parameters stay there, since a traceback shows their present
values).

- Which code each closure holds comes from the IR's Cuts and joins.  A
  Cut ends a site, and over all the IR we have (Jcon's tests, the
  error programs, the benchmarks: 770 procedures) what waits to be
  resumed nests, every instruction falls in exactly one function, and
  no function is active twice at once; the deepest nesting is 38.
  Copying instead the code that each stack of waiting sites reaches
  would not do: one procedure's code would be copied 463 times.
- A closure for every resumable site made calls slow: `fib(n-1) +
  fib(n-2)` resumes both calls, and fib(30) went from 0.11 to 0.24
  seconds.  So a site is given a closure only if it may have more than
  one result and more state than a variable.  A call of a procedure
  that cannot suspend, of a record constructor or of a function of one
  result is resumed by failing, if the global that names it is never
  changed and used only to be called (fib(30) 0.08).  `tab`, `move`
  and `=s` put `&pos` back, `x <- v` puts x's value back, and `find`
  and `upto` keep their stepper, all in place (scanning 1.04 to 0.85;
  queens 0.77 to 0.63).

Against the version before (with gotos and temporaries in Go
variables), the small programs gained 15 to 40% but for scanning, which
lost 10%: fib(30) 0.11 to 0.08 seconds, the loop 0.19 to 0.16, a
procedure that suspends 0.08 to 0.05, recursive generators 0.11 to
0.08, scanning 0.77 to 0.85.  The real programs are much as they were:
ipxref 0.81 to 0.73, deal 1.40 to 1.34, tgrlink 0.91 to 0.88, queens
and rsg the same, concord 0.37 to 0.41, and geddump 7% slower (on 20
copies of its input; the benchmark's ten short runs show 1.00 to 1.21).
The closures cost what the frame's re-entry did; what is left is in
calls and in `rt`.

The code that uses a generator's results is its consumer, the yield
function, and the IR makes that so: in all of it, every result of a
site goes to the same temporary and on to the same code, whether it
comes after the invocation or after a ResumeSite, and every ResumeSite
of a site fails to the same place.  So each result arrives at the
closure's beginning, and a procedure takes its caller's consumer as a
parameter, `code_X(f, yield)`, and `suspend` is a call of `yield`
(what a suspension does besides, for `&trace`, `&level` and the place
of an error, is in a function made once for each frame, around the
consumer).  A call of a procedure of the program that a global never
changed names goes to it directly.  fib(30) went from 0.08 to 0.06
seconds, queens from 0.63 to 0.60, the rest by a hundredth or so.

A Deliver is the mirror of a generator giving a result to its
consumer, and the join is the consumer.  In all the IR, of 1,875
joins, 1,844 are given one temporary by every way to every Deliver
(the one set last), and the other 31 read none of what their Delivers
set; so a join is a function of the value delivered, `join1(tmp1)`, and
a temporary that each function sets before reading is a variable of
each, not shared.

At first a returned value came back as the Go function's result,
`(rt.V, bool)`, and the caller gave it to the consumer, so a procedure
had two ways to give a result, and a `return` in a closure had to keep
its value in the frame for the procedure to return.  Now every result
goes through `yield`, `return e` being `yield(e)` and the end of the
call, and the procedure's function returns nothing; a call that wants
one result gives a consumer that keeps the first.  It is much easier
to read, and fib(30) went from 0.06 to 0.08 seconds, the rest the same.

The copies of operands into the frame, for the last line of a
traceback (the operation that went wrong, with its operands), are not
free: without them the loop of 20 million takes 0.12 seconds, not
0.14, queens 0.46 to 0.50 and deal 1.25 to 1.30, some 4 to 8%.  They
were left as they are.  Taking the operands lazily, by a closure in the
frame that reads the temporaries, would make Go keep the temporaries in
memory, which is what a `defer` that copied them on a panic cost before
(all that the Go variables gained); and the temporaries are spread
over the closures and joins, which would each have to put up their own.

### Where they stand (December 2026)

`bench/seq`, each time a multiple of icont's (given in CPU seconds, the
least of three runs).  The compilers' times are of the program built;
the IR is made beforehand.

| Program | icont (s) | irgo | fastirgo | seq | goconx (ucode) | Go (gocon) |
|---------|----------:|-----:|---------:|----:|---------------:|-----------:|
| concord | 0.30 | 3.10 | 1.33 | 1.90 | 2.53 | 0.37 |
| deal | 1.07 | 2.07 | 1.24 | 1.53 | 1.79 | 1.01 |
| ipxref | 4.65 | 0.35 | 0.15 | 0.23 | 0.47 | 0.07 |
| queens | 0.89 | 1.21 | 0.67 | 1.36 | 1.52 | 0.45 |
| rsg | 0.91 | 1.53 | 0.88 | 1.30 | 2.15 | 0.54 |
| tgrlink (10 runs) | 1.28 | 1.33 | 0.70 | 1.00 | 1.32 | 0.38 |
| geddump (10 runs) | 1.05 | 2.37 | 1.12 | 1.25 | 1.69 | 0.50 |

and the small programs:

| Program | icont (s) | irgo | fastirgo | seq |
|---------|----------:|-----:|---------:|----:|
| calls (fib(30)) | 0.18 | 3.50 | 0.33 | 1.17 |
| `every 1 to n`, 20 million | 0.97 | 0.59 | 0.16 | 0.88 |
| a procedure that suspends | 0.25 | 0.48 | 0.20 | 0.76 |
| scanning | 0.69 | 3.35 | 1.23 | 1.58 |
| recursive generators | 0.16 | 1.00 | 0.50 | 1.06 |

fastirgo is the fastest of gocon's ways of running a program but for
gocon's own translation to Go: 0.7 to 1.3 times icont on the real
programs (ipxref aside, where icont is slow), where seq is 1.0 to 1.9
and goconx 1.3 to 2.5.  gocon's translation, which compiles Icon's
expressions to Go's control flow and not to an IR's jumps, remains 1.2
to 3.7 times as fast as it.
