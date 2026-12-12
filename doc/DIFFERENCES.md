# How gocon differs from Icon 9

This is every difference between gocon and Icon 9 that is known.  Each
is put in one of three classes, and the language's definition is
quoted for each, to show why the difference is allowed or not:

- **Essential**: the language defines the behaviour and gocon departs
  from it.  These contradict the definition.  Each says why gocon has
  it, and whether it could be removed.
- **Optional**: the definition says an implementation may lack the
  feature, or makes it an option of the translator.
- **System defined**: the definition leaves the behaviour to the
  implementation or the platform.

gocon runs a program in two ways, and some differences concern only
one:

- **translated**: `goconc` translates the program to Go, which is then
  built;
- **goconx**: the interpreter, which the commands `gocon` and `goconx`
  use, runs the program's ucode.

The experimental runners of `internal` (seq, walk, fastwalk, irgo,
fastirgo) are not part of the distribution and are not covered here.

## The references

Icon has no formal standard.  Its definition here is two things: the
book of the language, and what the documents of the Icon 9.5
distribution add to it.  What the distribution says of the language
counts as part of it, unless it says that it depends on the platform.
Each difference says which of the two it rests on.

**The book**, which describes "the standard implementation", that of
the University of Arizona, and says in its own appendices what varies:

> Ralph E. Griswold and Madge T. Griswold, *The Icon Programming
> Language*, third edition, Peer-to-Peer Communications, 1996.  Public
> domain; https://www2.cs.arizona.edu/icon/books.htm.

Its parts cited most are Appendix C (Preprocessing), Appendix D
(Language Reference Manual), Appendix E (Command-Line Options),
Appendix F (Environment Variables) and Appendix H (Platform-Specific
Differences).  Page numbers are the book's printed ones.

**The distribution**: the documents in `doc` of Icon's sources
(github.com/gtownsend/icon, of which `_ipl` here is a copy), which say
what changed after the book and how the commands behave:

- *Cumulative Release Notes for Icon* (`relnotes.htm`, last updated
  November 19, 2024), which has "cumulative earlier amendments of the
  Icon language and graphics books" and the features added in 9.3 to
  9.5;
- the manual pages of `icont` and `icon` (`icont.txt`, `icon.txt`);
- *Loading C Functions in Icon* (`cfuncs.htm`), *Icon External Values*
  (`extlvals.htm`), *Porting the Icon Implementation* (`port.htm`) and
  the *Frequently Asked Questions* (`faq.htm`).

The behaviour of Icon 9 is that of `icont` 9.5.25a, which gives the
expected output of gocon's tests.

Appendix H says how far implementations are expected to agree (p. 323):

> All of these implementations are based on a generic implementation
> developed at The University of Arizona. Consequently, all
> implementations are the same in most respects, and most programs
> written on one platform run on other platforms with little or no
> change.

and that the details are each platform's (p. 323):

> Icon user manuals for specific platforms of Icon contain information
> about features that are not supported or that differ from the
> standard implementation, as well as information about
> platform-dependent extensions.

This document is that information for gocon.

## Summary

| Difference | Class | Source | Translated | goconx |
|---|---|---|:-:|:-:|
| No tracing | essential | book | yes | no |
| No file, line or traceback in the message of a run-time error | essential | book | yes | no |
| `name` called by way of a procedure value has no variable | essential | book | yes | no |
| No termination dump (`&dump`) | essential | book | yes | no |
| `&features` says `graphics` only if the program uses the graphics extension | essential | book | yes | no |
| No execution profiling (`-p`, `ICONPROFILE`) | essential | distribution | yes | no |
| No dynamic loading (`loadfunc`), external values or `cfuncs` | optional | book; distribution for the last two | yes | yes |
| Graphics only with the extension; without it, no graphics functions or `&window` | optional | book | yes | yes |
| String invocation calls any procedure, as `icont -f` | optional | book, distribution | yes | yes |
| The keyboard functions use `stty` | system defined | book | yes | yes |
| The order of the elements of tables and sets | system defined | book | yes | yes |
| `&allocated`, `&collections`, `&regions`, `&storage` report Go's heap | system defined | book | yes | yes |
| Co-expressions are goroutines, and are reclaimed later | system defined | book, distribution | yes | yes |
| `system` gives the exit status | system defined | book | yes | yes |
| `&version` and `&features` are gocon's | system defined | book | yes | yes |
| How deep calls may go, and what happens beyond | system defined | book, distribution | yes | yes |
| `&progname` is the name of the ucode file | system defined | book | no | yes |
| Some environment variables of Icon's are not read | system defined | book, distribution | yes | yes |
| No Icon program library of gocon's own to search after `IPATH` and `LPATH` | system defined | distribution | yes | yes |
| The profile's timer counts every millisecond, and not processor time | system defined | distribution | no profiling | yes |

## Essential

### No tracing (translated)

*Source: the book.*

Assigning to `&trace` is allowed, but a translated program writes no
trace messages.  goconx writes Icon's.

The book, Chapter 16, "Tracing" (p. 192):

> If the value of &trace is nonzero, a diagnostic message is written to
> standard error output each time a procedure is called, returns,
> suspends, or is resumed.

and Appendix D, `&trace` (p. 311):

> If the value of &trace is nonzero, a trace message is produced when a
> co-expression is activated or a procedure is called, returns,
> suspends, or is resumed.

This contradicts the definition.  The translation writes a procedure
as a Go function, and a generator as a loop, for the Go to be read
(see the README); a trace message for each call, return, suspension and
resumption would need code at each.  It could be added; it has not
been.  Of Icon's test suite, `coexpr`, `large`, `tracer` and `transmit`
differ only in their trace messages when translated, and give the
expected output under goconx.

### No file, line or traceback in the message of a run-time error (translated)

*Source: the book.*

A translated program that a run-time error ends writes the error's
number, its text and the offending value, but not the file and line,
nor the traceback.  goconx writes all of it, as Icon does.

The book, Chapter 16, "Run-Time Errors" (p. 188):

> When a run-time error occurs, a diagnostic message is produced with
> an error number, a brief explanation, where in the program the error
> occurred, and, when possible, the offending value. Next, a traceback
> of procedure calls is given, followed by the offending expression.

This contradicts the definition.  The translated Go does not record
where in the source each operation is, nor the calls under way.

### `name` called by way of a procedure value has no variable (translated)

*Source: the book.*

`name(x)` works in a translated program when it is called by name.
Called by way of a value (`f := name; f(x)`), it is given the value of
`x` and not the variable, and fails with run-time error 111.  goconx
gives the name.

The book, Appendix D, `name(v)` (p. 286):

> name(v) produces the name of the variable v.

This contradicts the definition.  A translated program passes values to
a procedure called by way of a value, since what is called is known
only as the program runs.  Icon's test `ilib` does this (in the
library's `movecorr`) and ends with error 111 when translated.

### No termination dump (translated)

*Source: the book.*

Assigning to `&dump` is allowed, but a translated program writes
nothing when it ends.

The book, Chapter 16, "Post-Mortem Dumps" (p. 196):

> If the keyword &dump has a nonzero value when program execution
> terminates, whether by normal termination or a run-time error, a
> listing of the values of variables in the style of display(1) is
> produced.

and Appendix D, `&dump` (p. 307).  This contradicts the definition.
goconx writes the dump, as `icont` does, on a normal ending, on `exit`
and `stop`, and after the message of a run-time error; a translated
program has its locals as Go variables, and would need what tracing
needs.

### `&features` says `graphics` only if the program uses the graphics extension (translated)

*Source: the book.*

An extension adds its features to `&features`, and the graphics
extension (`doc/GRAPHICS.md`) adds `graphics`; the translator defines
`_GRAPHICS` when the extension is installed.  goconx gives every
program the installed extensions, so its `&features` says `graphics`.
A translated program has an extension only if it uses a function or a
keyword of it, and otherwise its `&features` does not say `graphics`.

Appendix H, "Determining Features" (p. 326):

> The presence or absence of features of a particular implementation of
> Icon can be checked during program execution. The keyword &features
> generates strings listing the features available in an
> implementation.

Such a program cannot call the graphics functions but by string
invocation, so little depends on it; still, it contradicts the
definition.  It could be removed by giving every translated program the
features of the installed extensions.

### No execution profiling (translated)

*Source: the distribution.*

`goconc` writes no profile.  Icon writes, for each line that is carried
out, how often it was and how many ticks of the timer it took.  goconx
does this as Icon does (`gocont -p`, or `ICONPROFILE` set when `gocont`
links or when `gocon` runs), with the same lines, the same visits and
the same message to `&errout`; its ticks are another matter (see the
timer, below).

*Cumulative Release Notes*, "Execution profiling (new with version
9.5.1 of Icon)":

> An execution profile can be produced by setting the environment
> variable ICONPROFILE at execution time to specify an output file. For
> a separately built program, profiling must also be enabled during
> linking.

and the manual page of `icont`:

> -p  Enable execution-time profiling; implied if ICONPROFILE is set
> and not empty.

The distribution does not say that this depends on the platform, so
its absence departs from Icon 9.5.  A translated program would need
what its tracebacks need.  (Both can write a profile of Go's, with
`GOCON_CPUPROFILE`, which is of the Go functions and not of the Icon
lines.)

## Optional

### No dynamic loading: `loadfunc`, external values, `cfuncs` (both)

*Source: the book for dynamic loading; the distribution for external values and `cfuncs`.*

gocon has no dynamic loading.  `loadfunc` is not defined: it is an
undeclared identifier, whose value is `&null`, and calling it is
run-time error 106, as in an Icon built without dynamic loading.
`&features` does not generate `dynamic loading` or `external values`,
and the preprocessor does not define `_DYNAMIC_LOADING` or
`_EXTERNAL_VALUES`.

Appendix H, "Dynamic Loading" (p. 326):

> Dynamic loading requires an operating system facility that is not
> available on all platforms. If dynamic loading is not supported,
> loadfunc() is not defined.

and Chapter 13, "Dynamic Loading" (p. 166):

> Dynamic loading is not supported on all platforms, and the C
> functions must be specifically tailored for use with Icon.

Arizona's own build makes it an option, in *Porting the Icon
Implementation* (`port.htm`):

> Icon's optional dynamic loading facility allows Icon programs to call
> specially written user C code via the built-in loadfunc procedure.

External values are new with Icon 9.5.0, and are made only by C
functions that `loadfunc` loads, so they go with it.  *Cumulative
Release Notes*, "External values":

> External code incorporated by loadfunc() can now create and return
> to Icon code opaque values that can be stored and passed on
> subsequent calls.

and *Icon External Values* (`extlvals.htm`):

> External values provide a way for dynamically loaded C functions to
> create and return opaque data structures to an Icon program.

`cfuncs` is not part of the language: it is a directory of the Icon
program library, of C functions for `loadfunc`.  *Loading C Functions in
Icon* (`cfuncs.htm`):

> These functions are available automatically to an Icon program that
> includes link cfunc.

This does not contradict the definition.  Icon's tests `cfuncs` and
`extlvals` link `cfunc`, and so are not made.  A Go package can give a
program new functions and types instead (see Extensions in the README).

### Graphics only with the extension (both)

*Source: the book.*

Without the graphics extension there are no graphics functions and no
`&window`; the keywords of events (`&lpress` and the like) have their
values, and those that need a window (`&x`, `&interval`, ...) fail.
With it, a program has Icon's graphics, with the differences that
`doc/GRAPHICS.md` gives.

Appendix H, "Graphics Facilities" (p. 326):

> Not all platforms support Icon's graphic facilities. For platforms
> that do, there may be minor differences and a few features that are
> not supported.

This does not contradict the definition.

### String invocation calls any procedure (both)

*Source: the book and the distribution.*

`"p"(x)` calls the procedure `p` whether or not the program declares it
`invocable`.  Icon 9 removes the procedures that nothing names, and
calling one by its string name is then run-time error 106.

The book, Chapter 13, "String Invocation" (p. 165):

> However, the Icon compiler removes declarations in a program that are
> not explicitly referenced. ... If an attempt is made to call alert()
> by its string name ... a run-time error results because the procedure
> declaration for alert() has been deleted.

but Appendix E gives `icont` an option that keeps them (p. 315):

> -f Enable full string invocation.

and the manual page of `icont` says what the option does:

> -f s  Enable full string invocation by preserving unreferenced
> procedures during linking.

The distribution's *Frequently Asked Questions*, D2, says why the
procedures are removed at all:

> (Why does the linker remove unreferenced procedures? Because that
> greatly reduces the memory requirements of programs that use the
> library. There was a time when this mattered.)

gocon behaves as `icont -f` always does.  This does not contradict the
definition: it is a documented option of the translator, and a program
that is right under Icon 9 does the same under gocon.  Only a program
that depends on the error behaves differently.

## System defined

### The keyboard functions use `stty` (both)

*Source: the book.*

`getch`, `getche` and `kbhit` are there, and read the terminal a
character at a time by way of the `stty` command.

Appendix H, "Keyboard Functions" (p. 325):

> Not all platforms support these keyboard functions.

This does not contradict the definition.  `&features` generates
`keyboard functions`, and the preprocessor defines
`_KEYBOARD_FUNCTIONS`.

### The order of the elements of tables and sets (both)

*Source: the book.*

The elements of a table or a set come in the order in which they were
inserted.  Icon 9 has them in an order that follows from its hashing.
So `!t`, `key(t)` and `?t` give the same elements in another order;
`sort` is not affected.

Chapter 5, "Sets" (p. 81):

> The operation !S generates the members of S but in no predictable
> order.

Chapter 5, "Tables" (p. 82):

> The operation !T generates the values of elements in T, while key(T)
> generates the keys in T. The order of generation is not predictable.

and Appendix D, `!x` (p. 297):

> If x1 is a set, !x1 generates the members of x1 in no predictable
> order. If x1 is a table, !x1 generates the elements of x1 as
> variables in no predictable order.

This does not contradict the definition.  Icon's test `ilib` differs
under goconx only in the order of a set's image (`simage`).

### `&allocated`, `&collections`, `&regions`, `&storage` (both)

*Source: the book.*

These report Go's heap, as the block region; the static and string
regions are empty.

The book, Chapter 13, "Storage Regions" (p. 167):

> The default initial sizes of Icon's storage regions vary somewhat
> from implementation to implementation.

and of the static region:

> The value for the static region is not meaningful for most
> implementations of Icon.

The book describes the three regions as Icon's way of keeping storage,
and the keywords as measures of them; it does not say what an
implementation that keeps storage otherwise is to report.  So this
does not contradict the definition, though the numbers are not
comparable with Icon's.  Icon's test `kwds` differs only in the values
of `&regions`.

### Co-expressions are goroutines (both)

*Source: the book and the distribution.*

A co-expression is a goroutine from the time it is first activated.
One that the program drops before its last result is ended when Go's
collector finds that nothing refers to it, which is some time after.
Two kinds are not ended and stay until the program ends: co-expressions
whose variables refer to one another in a circle, and one that is
dropped while it waits for a co-expression that it activated and that
never gives it a result.  (The README, under "What differs", says more.)

What a program can see of this is only how much storage it uses.  The
book leaves when storage is reclaimed to the implementation: Chapter
13, "Storage Management" (p. 166):

> Storage is allocated automatically during program execution as
> strings and other objects are created.

and "Forcing Garbage Collection" (p. 168):

> garbage collection occurs automatically when there is not enough
> space available to satisfy an allocation request.

The distribution lists, among Icon 9's "Limitations, bugs, and
problems" (*Cumulative Release Notes*), a case that gocon does reclaim:

> If an expression such as x := create expr is used in a loop, and x
> is not a global variable, uncollectable co-expressions accumulate
> with each iteration.

This does not contradict the definition.

### `system` gives the exit status (both)

*Source: the book.*

`system(s)` gives the exit status of the command: 3 for `exit 3`.
`icont` 9.5.25a on macOS gives the wait status, 256 times that (768).

Appendix D, `system(s)` (p. 293):

> system(s) calls the C library function system to execute s and
> produces the resulting integer exit status.

and Appendix H, "Executing Commands" (p. 325):

> In any event, the use of system() is highly specific to the platform
> on which Icon runs.

gocon gives what the book says; Icon 9 on some platforms does not.

### `&version` and `&features` are gocon's (both)

*Source: the book.*

`&version` names gocon, and `&features` generates gocon's features: the
system, `ASCII`, `co-expressions`, `environment variables`, `keyboard
functions`, `large integers`, `pipes` and `system function`.  The
preprocessor's predefined symbols are made from `&features`.

Appendix D, `&version` (p. 311):

> The value of &version is a string identifying the version of Icon.

Appendix D, `&features` (p. 308):

> The value of &features generates strings identifying the features of
> the executing version of Icon.

Appendix C, "Predefined Symbols" (p. 271):

> At the start of each source file, several symbols are automatically
> defined to indicate the Icon system configuration. If a feature is
> present, the symbol is defined with a value of 1. If a feature is
> absent, the symbol is not defined.

This does not contradict the definition (but see `graphics`, above).

### How deep calls may go (both)

*Source: the book and the distribution.*

goconx has room for 10,000 calls of procedures under way, in the main
co-expression and in each other one.  The call that is one too many is
run-time error 301, `evaluation stack overflow`, as in Icon, and its
traceback has every call.  Icon has room for about 500, more or fewer
as `MSTKSIZE` and the calls make it, and may crash on a recursion
without end in a co-expression.

A translated program's calls are Go's, which may go until Go's stack
reaches its limit (a gigabyte).  Then Go ends the program with its own
message (`fatal error: stack overflow`) and exit status 2, and not with
error 301.

The book, Chapter 13, "Stacks" (p. 168):

> The default size for the main evaluation stack usually is 10,000
> words, which is ample for most programs.

> The size of the system stack depends on the implementation.

> Unfortunately, system stack overflow may not be detected. If this
> happens, adjacent memory may be overwritten, resulting in program or
> system malfunction.

and Chapter 16, "Error Conversion" (p. 189):

> There are a few errors that cannot be converted to failure:
> arithmetic overflow and underflow, stack overflow, and errors during
> program initialization.

The distribution's *Cumulative Release Notes*, under "Limitations,
bugs, and problems":

> Stack overflow checking uses a heuristic that is not always
> effective. Stack overflow in a co-expression is especially likely to
> escape detection and cause a mysterious program malfunction.

How deep calls may go is the implementation's.  Under goconx the
overflow is Icon's error.  In a translated program it ends the program
as Icon's does, and as in Icon the program cannot catch it, but its
message is not Icon's.  This does not contradict the definition.

### `&progname` under goconx

*Source: the book.*

Under goconx, `&progname` is the name of the ucode file as it was given
(`prog.ux`, or `./prog.ux`); `gocon prog.icn` gives `prog`.  A
translated program's is the name it was run by, as Icon's is.

Appendix D, `&progname` (p. 310):

> The value of &progname is the file name of the executing program.

Under goconx the file that is run is the ucode, so this does not
contradict the definition.  Icon's test `kwds` writes `&progname`, which
differs under goconx in this way when the test is run by the path of
its file.

### Some environment variables of Icon's are not read (both)

*Source: the book and the distribution.*

goconx reads `TRACE`, for the first value of `&trace`, and `gocon`,
`goconc` and `gocont` read `IPATH` and `LPATH`, separated by blanks or
colons, as Icon 9.4 and later do.  These are not read:

- `BLKSIZE`, `STRSIZE`, `QLSIZE`, `COEXPSIZE` and `MSTKSIZE`, which set
  the sizes of Icon's regions and stacks, which gocon does not have;
- `NOERRBUF`, which makes `&errout` unbuffered;
- `ICONCORE`, which asks for a core dump when a run-time error ends a
  program;
- `ICONX`, the place of Icon's interpreter (gocont's programs look for
  goconx by `GOCONX`, as the README says);
- `ICONPROFILE`, by a translated program (see profiling, above).

Appendix F of the book (p. 317):

> Since environment variables are used by Icon primarily to set
> run-time parameters such as storage region sizes, the absence of
> environment variables usually does not, in itself, directly affect
> Icon programs.

and (p. 318):

> See user manuals for information about platform-specific environment
> variables.

The manual page of `icont` lists them all under "Execution
environment", with `ICONCORE` ("If set, a core dump is produced for
error termination"), `ICONX` and `QLSIZE`, which the book does not
have.  Apart from `ICONPROFILE`, which goconx reads, they set the
sizes of Icon's storage or concern Icon's interpreter and the system's
core dumps, which are the implementation's.  This does not contradict the definition.

### No Icon program library of gocon's own (both)

*Source: the distribution.*

`link name` finds `name` in the directory of the file that links it,
that of the main file, the current directory, and the directories of
`IPATH` and `LPATH`.  gocon is installed with no library, so there is
nothing to look in after them, and a program that links the Icon
program library needs `IPATH` or `LPATH` to name a copy of it.

*Cumulative Release Notes*, "Path searching (new with version 9.4.0 of
Icon)":

> The Icon program library is now searched automatically, but LPATH and
> IPATH can still be set to control the search order.

and the manual page of `icont`, of `IPATH` and `LPATH`:

> These variables contain blank- or colon-separated lists of
> directories to be searched after the current directory and before the
> standard library.

The search is as Icon's, but for its last place: where the standard
library is, and whether there is one, is the installation's, and
gocon's has none.  The program library is a collection of programs in
Icon, not part of the language that the book defines.  This does not
contradict the definition.
(The page in the browser, `web`, does carry the library.)

### The profile's timer (goconx)

*Source: the distribution.*

goconx's profile counts a tick each millisecond of the time the program
runs, and gives it to the line last reached.  Icon's timer counts the
processor's time (`setitimer` with `ITIMER_VIRTUAL`, as its source
`src/runtime/profile.r` has it), so a program that waits gets ticks
under goconx and not under Icon, and the number of ticks for a line
depends on the machine and the speed of each implementation.

The release notes, of execution profiling:

> For each line of the program that is executed, the profiler reports
> the number of visits and also the number of timer ticks attributed to
> the line.

and the manual page of `icont` says that it "reports timer ticks and
visit counts for each line executed", saying nothing of what the timer
measures or its rate.  Ticks are a measure of time on one machine;
they do not contradict the definition.

## Checked, and not different

These were thought, or written in earlier documents, to be differences;
compared with `icont` 9.5.25a, they are not:

- `&subject` and `&pos` are shared by all co-expressions in Icon 9 too:
  a co-expression sees and changes the scanning environment of the one
  that activated it, under `icont`, goconx and a translated program
  alike.
- What a program has written comes before the message of a run-time
  error that ends it, under `icont` as under gocon, when both go to one
  file or pipe, even after 3,000 lines.
- `callout` is not a function of Icon 9.5: `icont` and gocon both take it
  for an undeclared identifier.
- A program that a run-time error ends exits with status 1 under
  `icont`, goconx and a translated program.
- The command `gocon` reports undeclared identifiers, as Icon's command
  `icon` does: its manual page says "undeclared identifiers are
  diagnosed. This mirrors the behavior of the icont command when run
  with -s and -u options."  `goconc` and `gocont` report them only with
  `-u`, as `icont` does.

These features of Icon 9.3 to 9.5, which the distribution adds to the
book, are in gocon and do what `icont` does:

- Reading a directory (9.3.2): opening a directory as a file and
  reading the names of its files, `.` and `..` among them.
- Reading foreign text files (9.3.1): `read` takes CR+LF, CR and LF
  each as the end of a line.
- Scriptable source files (9.4.1): a first line `#!/usr/bin/env icon`
  is a comment; `gocon` is a command such as `icon`, with `-P` for a
  program given as an argument, and a file that begins
  `#!/usr/bin/env gocon` is a command.
- Path searching (9.4.0): `IPATH` and `LPATH` may be separated by
  colons (but see the library, above).
- The release notes' "Clarification": a comparison that converts its
  right operand gives the converted value (`2.5 < 3` gives `3.0`).
- The release notes' limitations of the language, which gocon has too:
  characters are 8 bits, with no Unicode (`*"é"` is 2 in a UTF-8
  source); and large integers cannot be used with `i to j`, with `seq`
  or as integer-valued keywords (each is run-time error 101).

## How this was found

Each difference was seen in Icon's test suite (`test/suite`), in Jcon's,
or in programs run under `icont` 9.5.25a and gocon side by side; and
each feature that the distribution's release notes add to the book was
tried so.  Of
Icon's suite, 81 of the 89 programs give the expected output when
translated, and 85 under goconx; the others are explained above
(`cfuncs`, `extlvals`, `kwds`, `ilib`, and, translated, the four that
trace).  The book's text was read from the public PDF.
