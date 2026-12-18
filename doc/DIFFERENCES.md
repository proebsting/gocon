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
| No dynamic loading (`loadfunc`), external values or `cfuncs` | optional | book; distribution for the last two | yes | yes |
| Graphics only with the extension; without it, no graphics functions, and `&window` fails | optional | book | yes | yes |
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
| The profile's timer counts every millisecond, and not processor time | system defined | distribution | yes | yes |
| The line of a call that begins a line of a longer expression, when it is traced | system defined | book | yes | yes |
| The traceback of a run-time error does not end with the operation, and the line of `f ! l`; less of it in a co-expression | system defined | book | yes | no |

## Essential

None is known.  The four that a translated program had, that it wrote
no trace messages, no file, line or traceback with a run-time error, no
termination dump and no profile, were removed: it does all of these as
goconx does, and as Icon does (the programs of `correctness/messages` in
icon-tests, which gocon's tests run both ways), but for the last line of a
traceback (see "The operation in a traceback").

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

Without the graphics extension there are no graphics functions; the
keywords of events (`&lpress` and the like) have their values, and
those that need a window (`&window`, `&x`, `&interval`, ...) fail, as
in an Icon built without graphics.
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

This does not contradict the definition.  Icon's test `ilib` differs,
translated and under goconx, only in the order of a set's image
(`simage`).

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
functions`, `large integers`, `pipes` and `system function`; and those
that the installed extensions add, as `graphics` (a translated program
has those of the extensions that were installed when it was
translated).  The preprocessor's predefined symbols are made from
`&features`, so `_GRAPHICS` is defined when the graphics extension is
installed.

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

This does not contradict the definition.

### How deep calls may go (both)

*Source: the book and the distribution.*

gocon has room for 10,000 calls of procedures under way, in the main
co-expression and in each other one, translated and under goconx.  The call that is one too many is
run-time error 301, `evaluation stack overflow`, as in Icon, and its
traceback has every call.  Icon has room for about 500, more or fewer
as `MSTKSIZE` and the calls make it, and may crash on a recursion
without end in a co-expression.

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

How deep calls may go is the implementation's, and the overflow is
Icon's error.  This does not contradict the definition.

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

A program reads `TRACE`, for the first value of `&trace`, and `gocon`,
`goconc` and `gocont` read `IPATH` and `LPATH`, separated by blanks or
colons, as Icon 9.4 and later do.  These are not read:

- `BLKSIZE`, `STRSIZE`, `QLSIZE`, `COEXPSIZE` and `MSTKSIZE`, which set
  the sizes of Icon's regions and stacks, which gocon does not have;
- `NOERRBUF`, which makes `&errout` unbuffered;
- `ICONCORE`, which asks for a core dump when a run-time error ends a
  program;
- `ICONX`, the place of Icon's interpreter (gocont's programs look for
  goconx by `GOCONX`, as the README says);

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

### The profile's timer (both)

*Source: the distribution.*

gocon's profile counts a tick each millisecond of the time the program
runs, and gives it to the line last reached.  Icon's timer counts the
processor's time (`setitimer` with `ITIMER_VIRTUAL`, as its source
`src/runtime/profile.r` has it), so a program that waits gets ticks
under gocon and not under Icon, and the number of ticks for a line
depends on the machine and the speed of each implementation.

The release notes, of execution profiling:

> For each line of the program that is executed, the profiler reports
> the number of visits and also the number of timer ticks attributed to
> the line.

and the manual page of `icont` says that it "reports timer ticks and
visit counts for each line executed", saying nothing of what the timer
measures or its rate.  Ticks are a measure of time on one machine;
they do not contradict the definition.

### The line of a traced call that begins a line (both)

*Source: the book.*

Where an expression goes on over several lines, and a call begins one
of the later lines, as in

    x := h(3) +
         h(4)

Icon traces the call of `h(4)` with the line of the `+`, line 1, and
gocon with the line of the call, line 2.  Icon's trace of a call takes
the line of the instruction that follows the call (`ctrace` in
`src/runtime/rdebug.r` is given the `ipc` after the `invoke`), which
is the line of the operation that uses the result, where that has a
line of its own.  Its traceback, its other trace messages and `&line`
give the line of the call, as gocon does.

The book, Chapter 16, "Tracing" (p. 192), says that a message is
written "each time a procedure is called", and shows it with "the name
of the file and the line number"; which line a call has that spans
lines, or that is part of an expression that does, is not said.

### The operation in a traceback (translated)

*Source: the book.*

The traceback of a run-time error in a translated program has the
calls under way, as Icon's has, but does not end with the operation
that raised the error.  Where Icon and goconx write

    Traceback:
       main()
       k(7) from line 14 in a.icn
       {7 + &null} from line 9 in a.icn

a translated program writes the first two of these lines.  The number
of the error, its message, the offending value, the file and the line
are as Icon gives them.

Only the operation knows its operands, and in a translated program the
operation is a call of the run-time system, with nothing above it that
knows them; goconx has them on its stack.  For the run-time system to
keep them in case of an error costs every operation of every program:
a translated program was 17% to 75% slower, or, with each function of
the run-time system split so that only a call that might raise an
error keeps them, 4% to 16% slower, in code much harder to read
(doc/FINDINGS.md).

And where the error is in `f ! l` itself (as `write ! 3`), a translated
program gives the line of the expression, where Icon gives the line
noted last before it, which may be that of the procedure's heading;
goconx does as Icon does.

The book's description of the traceback (Chapter 16, "Run-Time
Errors", p. 188) has "the offending expression"; its example is Icon's.

In a co-expression a translated program leaves out more.  The traceback
of an error in a procedure that a co-expression called has that call but
not `main()` before it (`messages/errt06` in icon-tests); and if the error
is in the co-expression's own expression, activating a null value for
one, the message has no file, line or traceback (`messages/errt18`).

## Where gocon follows the book and `icont` does not

gocon's front end, icon-in-icon's translator, reads a program as the
book says in three places where `icont` does not.  These are not
differences from the language, but a program can see them.

- **`{}` and `()`** are expressions that produce the null value.
  `icont` takes them for an expression that was left out, so that they
  vanish where leaving one out means something.  In gocon,
  `if e1 then e2 else {}` has an else clause, and produces `&null` when
  `e1` fails; `[{}]` is a list of one element; `f({})` passes one
  argument; and `{}(a, b)` calls the null value, which is run-time error
  106, after `a` and `b` are evaluated.  The book's grammar (Appendix
  A, Syntax, p. 250) has "parenthesized-expression: ( expressionopt )"
  and "compound-expression: { expression-sequence }", and gives neither
  a special meaning.  icon-tests checks the book's reading in its
  conformance checks `empty-expressions` and `empty-invoked`, and
  `icont`'s in `jcon/emptyexp`, which gocon's tests skip for this.
- **Escapes in literals** are those of the book's list (Appendix A,
  "Escape Sequences", pp. 254-255): lower-case letters, and octal digits
  0 to 7, with a backslash before any other character ignored.  So
  `"\N"` is `"N"` and `"\8"` is `"8"`, in strings and csets.  `icont`
  takes the capitals for the lower-case escapes (`"\N"` is a newline)
  and 8 and 9 for octal digits (`"\8"` is a backspace).  icon-tests
  checks the book's reading in `escape.capitals`, `escape.eight-nine`
  and `escape.cset`.
- **A procedure's body** is an expression sequence, as in the book's
  grammar, so `end` may follow its last expression on the same line:
  `procedure f(); write(3) end`.  `icont` refuses that ("missing
  semicolon or operator").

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
Icon's suite, 85 of the 89 programs give the expected output, translated
and under goconx; the others are explained above (`cfuncs`, `extlvals`,
`kwds`, `ilib`).  The book's text was read from the public PDF.
