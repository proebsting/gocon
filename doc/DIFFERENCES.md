# How gocon differs from Icon 9

This is every difference between gocon and Icon 9 that is known.  Each
is put in one of three classes, and for the last two the language's
definition is quoted, to show why the difference is allowed or not:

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

Icon has no formal standard.  The definition used here is the book of
the language, which describes "the standard implementation", that of
the University of Arizona, and which says in its own appendices what
varies:

> Ralph E. Griswold and Madge T. Griswold, *The Icon Programming
> Language*, third edition, Peer-to-Peer Communications, 1996.  Public
> domain; https://www2.cs.arizona.edu/icon/books.htm.

Its parts cited most are Appendix C (Preprocessing), Appendix D
(Language Reference Manual), Appendix E (Command-Line Options),
Appendix F (Environment Variables) and Appendix H (Platform-Specific
Differences).  Page numbers are the book's printed ones.

Two documents of the Icon 9.5 distribution are cited too, for what the
book does not cover: *Loading C Functions in Icon* (`doc/cfuncs.htm`)
and *Icon External Values* (`doc/extlvals.htm`).  The behaviour of
Icon 9 is that of `icont` 9.5.25a, which gives the expected output of
gocon's tests.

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

| Difference | Class | Translated | goconx |
|---|---|:-:|:-:|
| No tracing | essential | yes | no |
| No file, line or traceback in the message of a run-time error | essential | yes | no |
| `name` called by way of a procedure value has no variable | essential | yes | no |
| No termination dump (`&dump`) | essential | yes | yes |
| A co-expression activated after it has failed is not traced | essential | no tracing at all | yes |
| `&features` does not say `graphics` when the graphics extension is there | essential | yes | yes |
| No dynamic loading (`loadfunc`), external values or `cfuncs` | optional | yes | yes |
| Graphics only with the extension; without it, no graphics functions or `&window` | optional | yes | yes |
| String invocation calls any procedure, as `icont -f` | optional | yes | yes |
| `gocon` reports undeclared identifiers, as `icont -u` | optional | yes | yes |
| The keyboard functions use `stty` | system defined | yes | yes |
| The order of the elements of tables and sets | system defined | yes | yes |
| `&allocated`, `&collections`, `&regions`, `&storage` report Go's heap | system defined | yes | yes |
| Co-expressions are goroutines, and are reclaimed later | system defined | yes | yes |
| `system` gives the exit status | system defined | yes | yes |
| `&version` and `&features` are gocon's | system defined | yes | yes |
| How deep calls may go, and what happens beyond | system defined | yes | yes |
| `&progname` is the name of the ucode file | system defined | no | yes |
| `BLKSIZE`, `STRSIZE`, `COEXPSIZE`, `MSTKSIZE`, `NOERRBUF` are not read | system defined | yes | yes |

## Essential

### No tracing (translated)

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

### No termination dump (both)

Assigning to `&dump` is allowed, but nothing is written when the
program ends.

The book, Chapter 16, "Post-Mortem Dumps" (p. 196):

> If the keyword &dump has a nonzero value when program execution
> terminates, whether by normal termination or a run-time error, a
> listing of the values of variables in the style of display(1) is
> produced.

and Appendix D, `&dump` (p. 307).  This contradicts the definition.
goconx could write it, since it has what `display` uses; a translated
program has its locals as Go variables, and would need what tracing
needs.

### A co-expression activated after it has failed is not traced (goconx)

Activating a co-expression that has failed fails again.  Icon traces
the second failure as it traced the first (`main; co-expression_2
failed to co-expression_1`); goconx writes nothing for it.

The book, Chapter 16, "Tracing Co-Expressions" (p. 194):

> Co-expression activation and return also is traced if the value of
> &trace is non-zero.

This contradicts the definition, and could be removed.  (`doc/FINDINGS.md`
records it among the interpreter's findings.)

### `&features` does not say `graphics` (both)

With the graphics extension (`doc/GRAPHICS.md`), a program has Icon's
graphics, but `&features` does not generate `graphics`, and so the
preprocessor does not define `_GRAPHICS`.

Appendix H, "Determining Features" (p. 326):

> The presence or absence of features of a particular implementation of
> Icon can be checked during program execution. The keyword &features
> generates strings listing the features available in an
> implementation.

Graphics itself is optional (see below); saying that it is absent when
it is there contradicts this.  It could be removed: `&features` is a
fixed list in `rt`, which an extension does not add to.

## Optional

### No dynamic loading: `loadfunc`, external values, `cfuncs` (both)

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

External values are made only by C functions that `loadfunc` loads, so
they go with it.  *Icon External Values* (`doc/extlvals.htm`):

> External values provide a way for dynamically loaded C functions to
> create and return opaque data structures to an Icon program.

`cfuncs` is not part of the language: it is a directory of the Icon
program library, of C functions for `loadfunc`.  *Loading C Functions in
Icon* (`doc/cfuncs.htm`):

> These functions are available automatically to an Icon program that
> includes link cfunc.

This does not contradict the definition.  Icon's tests `cfuncs` and
`extlvals` link `cfunc`, and so are not made.  A Go package can give a
program new functions and types instead (see Extensions in the README).

### Graphics only with the extension (both)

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

gocon behaves as `icont -f` always does.  This does not contradict the
definition: it is a documented option of the translator, and a program
that is right under Icon 9 does the same under gocon.  Only a program
that depends on the error behaves differently.

### `gocon` reports undeclared identifiers (both)

The command `gocon`, which runs a program at once, writes a warning for
each identifier that is not declared, as `icont -u` does, though no
option asks for it; the program is run all the same.  `goconc` and
`gocont` write them only when given `-u`, as `icont` does.

Appendix E (p. 315):

> -u Issue warning messages for undeclared identifiers.

This does not contradict the definition: it is a documented option of
the translator, and it does not change what the program does.

## System defined

### The keyboard functions use `stty` (both)

`getch`, `getche` and `kbhit` are there, and read the terminal a
character at a time by way of the `stty` command.

Appendix H, "Keyboard Functions" (p. 325):

> Not all platforms support these keyboard functions.

This does not contradict the definition.  `&features` generates
`keyboard functions`, and the preprocessor defines
`_KEYBOARD_FUNCTIONS`.

### The order of the elements of tables and sets (both)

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

This does not contradict the definition.

### `system` gives the exit status (both)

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

How deep calls may go is the implementation's.  Under goconx the
overflow is Icon's error.  In a translated program it ends the program
as Icon's does, and as in Icon the program cannot catch it, but its
message is not Icon's.  This does not contradict the definition.

### `&progname` under goconx

Under goconx, `&progname` is the name of the ucode file as it was given
(`prog.ux`, or `./prog.ux`); `gocon prog.icn` gives `prog`.  A
translated program's is the name it was run by, as Icon's is.

Appendix D, `&progname` (p. 310):

> The value of &progname is the file name of the executing program.

Under goconx the file that is run is the ucode, so this does not
contradict the definition.  Icon's test `kwds` writes `&progname`, which
differs under goconx in this way when the test is run by the path of
its file.

### Environment variables (both)

goconx reads `TRACE`, for the first value of `&trace`, and `gocon`,
`goconc` and `gocont` read `IPATH` and `LPATH`, as Appendix F has
them.  `BLKSIZE`, `STRSIZE`, `COEXPSIZE`, `MSTKSIZE` and `NOERRBUF` are
not read: the sizes they set are of Icon's regions and stacks, which
gocon does not have.

Appendix F (p. 317):

> Since environment variables are used by Icon primarily to set
> run-time parameters such as storage region sizes, the absence of
> environment variables usually does not, in itself, directly affect
> Icon programs.

This does not contradict the definition.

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

## How this was found

Each difference was seen in Icon's test suite (`test/suite`), in Jcon's,
or in programs run under `icont` 9.5.25a and gocon side by side.  Of
Icon's suite, 81 of the 89 programs give the expected output when
translated, and 85 under goconx; the others are explained above
(`cfuncs`, `extlvals`, `kwds`, `ilib`, and, translated, the four that
trace).  The book's text was read from the public PDF.
