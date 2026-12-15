# How well Jcon conforms to Icon: an appraisal from its published record

This appraises Jcon, the Java-based implementation of Icon, against
the language as [CONFORMANCE.md](../../icon-tests/doc/CONFORMANCE.md) defines it: the book,
as amended by the Version 9.5 documents.  It uses only what has been
published about Jcon.  No program was run for it, and Jcon's sources
were not read.  Where the published record is silent, this says so
rather than guessing.

A later section, [What the conformance suite found](#what-the-conformance-suite-found-december-2026),
gives the results of running the conformance checks of icon-tests
([`conformance/`](../../icon-tests/conformance/README.md)) against Jcon.  It tests some of
what the record says, and answers some of what the record leaves open.

## What was read

- **Jcon's documentation**, on the web at
  [www2.cs.arizona.edu/icon/jcon/doc/](https://www2.cs.arizona.edu/icon/jcon/doc/index.htm):
  - [Introduction](https://www2.cs.arizona.edu/icon/jcon/doc/intro.htm)
  - [Language Differences](https://www2.cs.arizona.edu/icon/jcon/doc/diffs.htm)
  - [Graphics](https://www2.cs.arizona.edu/icon/jcon/doc/graphics.htm)
  - [Dynamic Loading](https://www2.cs.arizona.edu/icon/jcon/doc/dynload.htm)
  - [Usage](https://www2.cs.arizona.edu/icon/jcon/doc/usage.htm)
  - [Release Notes](https://www2.cs.arizona.edu/icon/jcon/doc/relnotes.htm)

  These pages are the files of the `html` directory of Jcon's
  repository as of 2019.  The Language Differences page on the web has
  the same eight sections as those files.
- **The [Jcon home page](https://www2.cs.arizona.edu/icon/jcon/)**.  It
  says that Jcon 2.1 was released in September 1999, that "there have
  been few changes since", and that Jcon "requires Icon 9.3".
- **The papers:**
  - Todd A. Proebsting and Gregg M. Townsend, *A New Implementation of
    the Icon Language*, University of Arizona Technical Report 99-13,
    October 4, 1999 ([PDF](https://www2.cs.arizona.edu/icon/jcon/impl.pdf));
  - its journal version, *Software—Practice and Experience* 30:925–972,
    2000 ([preprint](https://www2.cs.arizona.edu/~gmt/pdf/spejcon.pdf)).

  Both have a section "Implementation Status".
- **The repository, [github.com/proebsting/jcon](https://github.com/proebsting/jcon).**
  Its README says that the work of December 2026 was "tested with Icon
  9.5.25a".  Its [`doc/diffs.md`](https://github.com/proebsting/jcon/blob/master/doc/diffs.md)
  adds one section to the web page, "Empty Braces and Parentheses".

The papers compare Jcon with "Version 9.3 of Icon for Unix" and call
that "the reference implementation".  So Jcon's published claims are
claims about the book's Icon, not about 9.5.

## What Jcon claims

The papers say "Jcon is a mostly complete implementation of Icon,
omitting only a few features that cannot be written in Java".  They
also say it follows the book "closely, implementing all the operators
and all the predefined procedures except `chdir()`, `getch()`,
`getche()`, and `kbhit()`".  The introduction calls it "an essentially
complete implementation".  Jcon publishes a list of its differences,
as the book asks of every implementation (Appendix H, p. 323).  That
list is the main evidence below.

## The published differences, classified

The classes are those of [CONFORMANCE.md](../../icon-tests/doc/CONFORMANCE.md).  "Book"
references are to *The Icon Programming Language*, third edition
([PDF](https://www2.cs.arizona.edu/icon/ftp/doc/lb1up.pdf)).

### Required features: departures from the language

These are where Jcon's own list shows it doing something other than
what the book defines without qualification.

| Difference (from Jcon's documents) | What the book says |
|---|---|
| With default options, programs "cannot be traced, cannot use error conversion (`&error`), and produce an abridged traceback"; these need `-f d`. | `&trace` and `&error` are defined keywords (Appendix D, pp. 307, 311; Chapter 16).  The run-time error message has "a traceback of procedure calls … followed by the offending expression" (Chapter 16, p. 188). |
| "Only global variables are available to `variable()`, `display()`, and `&dump`." | `variable(s)`: "Local identifiers override global identifiers."  `display` writes "the values of the local variables in the current procedure call" (Appendix D). |
| `chdir()` is not implemented. | `chdir` is a function of Appendix D.  Appendix H makes only its persistence after the program system defined, not its presence. |
| `&progname` is not assignable. | "A string value can be assigned to &progname to replace its initial value" (Appendix D, p. 310). |
| `&allocated`, `&collections`, `&storage` and `&regions` "produce only zero values". | Region sizes may vary, and the static region's figure "is not meaningful" (Chapter 13, p. 167).  But `&allocated` is "the total amount of space … allocated", and `&collections` counts collections (Appendix D).  Always zero is not a value the book allows. |
| `proc(s, i)` gives operators that always dereference their arguments, so `proc(":=", 2)` cannot assign. | `proc(s, i)` "produces the procedure, function, or operator corresponding to s" (Appendix D). |
| `link` must give a simple name, not a path. | `link "/usr/icon/ipl/gprocs/graphics"` is the book's own example (Chapter 15, p. 177).  The grammar allows a string literal (Appendix A). |
| `&time` gave wall-clock time where the Java host lacks `getCurrentThreadCpuTime()`.  (Jcon's release notes say it now "properly reports CPU time".) | "the number of milliseconds of CPU time" (Appendix D, p. 311). |

On the first row: the papers say that the default "does not otherwise
affect program semantics".  That is true of tracing, but not of
`&error`.  A program that sets `&error` to survive errors behaves
differently under Jcon's default.  So with its default options, Jcon
does not conform there; with `-f d` it does, as far as the record shows.

### Optional features

| Feature | Jcon | Assessment |
|---|---|---|
| Co-expressions, large integers, pipes, `system`, environment variables | Present | Conforming, with the caveats under "System defined" below. |
| Keyboard functions (`getch`, `getche`, `kbhit`) | Absent | Conforming, provided they are absent in the documented way.  Its documents don't say whether they are undefined or defined but failing. |
| Dynamic loading | `loadfunc` loads Java or Icon procedures from a Zip archive, not C functions | Under [CONFORMANCE.md](../../icon-tests/doc/CONFORMANCE.md)'s rules, the book's feature (C functions) is absent and Jcon has an extension of the same name.  That is allowed.  The documents don't say what Jcon's `&features` reports for "dynamic loading". |
| External values (9.5.0) | Not mentioned | They go with C loading.  Presumably absent. |
| Graphics | "nearly complete": no textured drawing, no mutable colors; `Couple` always fails; several attributes cannot be changed | Graphics is optional, and its book lets platforms vary.  The gaps are documented.  `Pattern()` and `NewColor()` always fail rather than being absent, which matches the graphics book's allowance for unsupported features, not the absence of graphics. |

### System defined: documented choices

These are conforming, and Jcon documents them, as the book asks.

- **More digits when converting a real to a string.**  Appendix H: "the
  string representation for real numbers may vary".
- **`&errout` is always unbuffered.**  The book does not define
  buffering.
- **Random selection from sets and tables differs from Version 9**, even
  with the same seed.  Their order is "not predictable" (Chapter 5).
- **`&features` includes `"Java"`, and `_JAVA` is predefined.**
  Appendix H allows additional features.
- **Any referenced procedure can be called by string invocation.**  The
  book says that unreferenced procedures are removed (Chapter 13,
  p. 165), which is consistent with this.  `jcont` has no option for
  full string invocation, which `icont` has as `-f s`.  But command
  options are the implementation's own.
- **`jcont`'s options and environment variables** differ from `icont`'s.

### Conforming, though Version 9 differs

**Wrap-around sections.**  Jcon makes `s[-3+:5]` fail, where Version 9
wraps.  The book says the section "fails if a subscript is out of
range" (Appendix D, p. 304).  Here Jcon follows the book and Version 9
does not.

### Gray areas

- **Standard files cannot be accessed randomly with `seek` and
  `where`.**  The book lets random access misbehave on text files with
  multi-character line ends, and says "seek(f, i) fails if an error
  occurs".  Version 9 can seek in a redirected standard input.  This is
  defensible as system defined, but a program that seeks in `&input`
  will behave differently.
- **Processes run by `system` and `open(s, "p")` don't inherit the
  standard files.**  Their `&input` is empty, and their output is
  copied after they finish.  `system` is "highly specific to the
  platform" (Appendix H), so this is allowed for `system`.  For pipes it
  goes further: a pipe whose output is read before the process ends, or
  one that never ends, cannot work as the book describes it (Chapter
  11).  The papers attribute this to Java's limits at the time.
- **Large integers "in unsupported contexts such as subscripting".**
  Jcon "is not always consistent with Version 9" there.  The 9.5
  release notes list similar uses as limitations of Version 9 itself,
  so the book does not settle it.

## What the record does not cover

Jcon's published claims are measured against Version 9.3.  Of what
Version 9.5's release notes add to the books, the published documents
don't say whether Jcon has:

- reading a directory's names (9.3.2);
- reading CR and CR+LF line ends (9.3.1);
- colons in `IPATH` and `LPATH`, and automatic search of the Icon
  program library (9.4.0);
- the release notes' comparison "Clarification".

Jcon's release notes do say that `reads()` "no longer translates line
terminators", for consistency with Version 9.

Execution profiling (9.5.1) is a facility of the reference
implementation, set up by environment variable at link and run time,
and is system defined.  Jcon's documents don't mention it.

No published source gives a measure of conformance, such as how much
of Icon's own test suite Jcon passes.  The introduction says that
Jcon's own suite has "8,000 lines of Icon programs", "drawn from the
standard Icon test suite, other existing Icon programs, and 3,000
lines of new tests".  The repository's README says the 2026 work was
tested with Icon 9.5.25a "using the automated test suite".  Neither
says what fraction of the standard suite is included or passes.

## What the conformance suite found (December 2026)

The checks of icon-tests
([`conformance/`](../../icon-tests/conformance/README.md)), which were then gocon's, were run against Jcon
as built from [github.com/proebsting/jcon](https://github.com/proebsting/jcon)
at commit `ef8cd16` (December 11, 2026), whose `&version` is "Jcon
Version 2.2.git, September 4, 2014".  They were run twice: with
`jcont`'s default options (`impl/jcon`), and with `-f d`
(`impl/jcon-fd`).  `icont` 9.5.25a was run beside it.  Each
check cites the text of the book or the release notes that it tests;
the results are JSON Lines, one per check.

| Checks (272 in all) | icont | Jcon, default | Jcon, `-f d` |
|---|---:|---:|---:|
| Required, passed | 187 | 179 | 183 |
| Required, failed or absent | 2 | 10 | 6 |
| Optional, present | 31 | 75 | 75 |
| Optional, absent | 48 | 4 | 4 |
| System defined, reported | 4 | 4 | 4 |

### Required checks that Jcon fails

| Check | Default | `-f d` | What happened | In Jcon's documents? |
|---|---|---|---|---|
| `error.converts`, `error.decrements`, `error.number` | fail | pass | With `&error` set, a run-time error is not converted to failure: the program ends, writing "Attempted error conversion not possible". | Yes |
| `trace.counts-down` | fail | pass | `&trace := 2` is not decremented by calls: it is still 2 afterwards. | Yes |
| `variable.local` | fail | fail | `variable("x")` for a local `x` gives `&null`, not the local. | Yes |
| `display.local` | fail | fail | `display` does not show the local variables. | Yes |
| `function.chdir` | absent | absent | There is no function `chdir`. | Yes |
| `keyword.progname-assign` | fail | fail | Assigning a string to `&progname` is run-time error 111. | Yes |
| `error.109` | fail | fail | `write([])` is run-time error 103 ("string expected"), not 109 ("string or file expected", Appendix G, p. 321). | No |
| `error.301` | fail | fail | Recursion without end does not give run-time error 301 (Appendix G, p. 322).  The program writes "Runtime malfunction: Java exception" and exits with status 1. | No |

The first eight rows confirm what Jcon's documents say.  The last two
are new.  The error 109 difference is small: the error is caught, with
the number of a neighbouring error.  The error 301 difference matters
more: deep recursion is not a run-time error that the program can see,
or that `&error` can convert, and its message is a malfunction, not
Icon's.

### What Jcon does that its documents say it doesn't

`proc.assignment` passes, with either option: `proc(":=", 2)(x, 2)`
assigns 2 to `x`.  Jcon's own list of differences
([`doc/diffs.md`](https://github.com/proebsting/jcon/blob/master/doc/diffs.md))
still says that "Procedures returned by `proc(s,i)` always dereference
their arguments", so that `proc(":=", 2)` cannot alter its argument.
That is no longer so in the build tested; the documents are behind the
code.  The row of the table above that lists it describes the
documents, not the behaviour.

### What Jcon passes that icont fails

Both of icont's failures are wrap-around sections
(`section.string.plus-past-end`, `section.string.minus-before-start`).
Jcon makes those sections fail, as the book says.  This confirms
"Conforming, though Version 9 differs" above.

### Optional features

- **Graphics.**  47 of the 48 graphics functions exist, and all 19
  graphics keywords; `QueryPointer` is absent.  (The checks test only
  that they exist, not what they draw.)
- **Keyboard functions.**  `getch`, `getche` and `kbhit` are not
  defined at all, rather than defined but failing, and `&features` does
  not claim them.  This settles the question left open above: they are
  absent in the documented way.
- **Dynamic loading.**  `loadfunc` exists, and `&features` reports
  "dynamic loading".  It does not report "external values".
- Co-expressions, large integers, pipes, `system` and environment
  variables are present, and work in the simple cases checked.
- Every feature that `&features` claims is present, and none that is
  present goes unclaimed: `&features` tells the truth.

### The Version 9.5 amendments

Jcon passes the checks of reading a directory's names (9.3.2), of
reading CR and CR+LF line ends (9.3.1), and of the comparison
"Clarification" of the release notes.  So of the four points listed
under "What the record does not cover", three hold for Jcon.  The
fourth, `IPATH` and `LPATH`, is not checked.

### System defined values

| | icont | Jcon |
|---|---|---|
| `&version` | Icon Version 9.5.25a, September 7, 2025 | Jcon Version 2.2.git, September 4, 2014 |
| `string(1.0 / 3)` | `0.3333333333` | `0.3333333333333333` |
| `system("exit 3")` | 768 (the raw status from `wait`) | 3 |
| `&features` | ... `external values`, `keyboard functions` ... | ... `Java`, `graphics` ... |

### Later checks: `link` with a path, and `&time`

Five checks were added after the run above, and run against the same
builds (`conformance/checks/link/` and `conformance/checks/cputime.icn`).

| Check | icont | Jcon, either option |
|---|---|---|
| `link.relative-path`: `link "modules/linked"` | pass | fail: it builds, but the program stops with `java.lang.NoClassDefFoundError: l$modules/linked` |
| `link.absolute-path`: `link` with the module's complete path (Chapter 15, p. 177) | pass | fail: `jcont` reports `cannot find "…/modules/linked" for linking` |
| `time.from-start`, `time.advances`, `time.cpu` | pass | pass |

The first two confirm item 4 of the appraisal below.  The module was
prepared with `jcont -c`, as Jcon prepares a library.  The last three
show that `&time` is CPU time on this host: it did not grow while the
program waited in `delay(1000)`.  That confirms Jcon's release note
that it now "properly reports CPU time".

### What the suite did not test

Several points of the appraisal are not covered by a check:

- the storage keywords: the checks ask only that each gives an
  integer, which zero is, and `icont` gives zero for `&allocated` too;
- the layout of the traceback, which is system defined (see
  [CONFORMANCE.md](../../icon-tests/doc/CONFORMANCE.md)), so "abridged" is not tested;
- `seek` on the standard files, and processes' standard files.

## Appraisal

Jcon's own description, "essentially complete", is fair for the
language as most programs use it.  The documents claim every operator,
all but four functions, co-expressions, large integers, pipes, string
invocation and a preprocessor.  The papers describe the design, not
the testing, but nothing in the record contradicts the claim for
ordinary programs.  Its record is also unusually honest: it lists its
differences, says which it regards as limits of Java, and in one
place, sections, departs from Version 9 to follow the book.

It is not fully conforming.  By the rules of
[CONFORMANCE.md](../../icon-tests/doc/CONFORMANCE.md), these are departures from required
behaviour, in rough order of how likely a program is to notice:

1. Error conversion (`&error`) and tracing are off unless the program
   is translated with `-f d`, and the default traceback is abridged.
2. `variable`, `display` and `&dump` don't see local variables, under
   any option.
3. `chdir` is missing.
4. `link` takes no paths.
5. The storage keywords give zeros.
6. `&progname` cannot be assigned.
7. Operators from `proc` don't assign.  (The documents say so, but the
   build tested assigns: see the test results above.)

Each is documented, and most are small.  The first two touch the
diagnostic facilities that Chapter 16 defines as part of the language.
The first changes what a program does, not just what it reports.

The conformance suite confirms items 1, 2, 3, 4 and 6, contradicts
item 7, and adds two the record does not mention: deep recursion is a
Java exception rather than run-time error 301, and `write` of a list
is error 103 rather than 109.  It cannot tell item 5 from `icont`,
which also gives zero for `&allocated`.  It also shows that the
`&time` difference of the record is gone.

Beyond that, the record is fifteen to twenty years older than Icon
9.5's amendments, and silent on most of them.  The suite fills part of
that gap: Jcon passes the three amendments it checks (directories,
line ends, the comparison clarification).  A fuller claim that Jcon
conforms to Icon 9.5, rather than to the book, would still need a run
of Icon's own test suite against `icont` 9.5, with each difference
classified as above.
