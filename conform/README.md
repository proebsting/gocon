# Icon conformance checks

A suite of small Icon programs that check whether an implementation
of Icon has the language's features and gets its known edge cases
right.  It writes its results as JSON Lines: one line per check per
implementation.  Each line is self-describing: it says which test
program produced it, what the check is, whether the feature is
required or optional, and where the language's definition says so,
with page and quotation.  Results from several implementations can be
gathered and compared without anyone interpreting them.

What "conform" means, and which documents define Icon, is in
[../doc/CONFORMANCE.md](../doc/CONFORMANCE.md).  In short, the
definition is the book, *The Icon Programming Language*, third
edition, as amended by Icon 9.5's release notes.  The expected results
come from those documents, not from any implementation.  So `icont`
fails a check where it departs from the book.

## Running it

    conform/run [-t secs] [-o results.jsonl] impl [check.icn ...]
    conform/report results.jsonl ... > report.md

`impl` is an adapter in `conform/impl`:

| Adapter | Runs | Environment |
|---|---|---|
| `icont` | Icon 9's `icont` | `ICONT`, if not `icont` on the path |
| `jcon` | Jcon's `jcont`, default options | `JCONT`, if not `jcont` on the path |
| `jcon-fd` | Jcon's `jcont -f d` (tracing and error conversion) | `JCONT` |
| `goconx` | gocon's ucode interpreter, via `gocont` | `GOCONT` |
| `goconc` | gocon's translation to Go, via `goconc` and `go build` | `GOCONC`, `GOCON` |

With no checks named, it runs every `.icn` file under
`conform/checks`.  Each program runs in an empty directory of its own,
with standard input from `/dev/null`, and is stopped after 30 seconds
(`-t`).  The harness needs a POSIX shell, `awk` and `perl` (for the
time limit), so it runs on Linux and macOS.

## What is checked

| Directory or file | Checks |
|---|---|
| `functions.icn` | each built-in function of the book's Appendix D exists (`proc(s, 0)`) |
| `graphics.icn` | each built-in graphics function exists (looked for, not called) |
| `keywords/` | each keyword of Appendix D, and of graphics, exists: one program each, since an unknown keyword stops the program from being built |
| `sections.icn` | sections and subscripts in and out of range |
| `comparison.icn` | what comparisons produce, with the release notes' "Clarification" |
| `invocation.icn` | string invocation, and the operators that `proc` gives |
| `variables.icn` | `variable`, `display` and `name` with local variables |
| `progname.icn`, `error-conversion.icn`, `trace.icn` | assigning `&progname`; `&error`; `&trace` counting down |
| `cputime.icn` | `&time` starts near zero, grows while the program computes, and does not grow while it waits in `delay` |
| `link/` | `link` with a relative path and with a complete path, to a module in `files/` |
| `features.icn` | `&features` tells the truth about the features that are functions; `&features`, `&version` and how reals print, as information |
| `optional/` | co-expressions, large integers, pipes, `system`, environment variables |
| `amendments/` | the features that the 9.5 release notes add to the book: reading a directory (9.3.2), and CR and CR+LF line ends (9.3.1) |
| `errors/` | 31 run-time errors of Appendix G, each caused by a simple expression (`icont` 9.5 gives each the expected number) |

Not checked yet:
- `IPATH` and `LPATH`;
- tables and sets, whose order the book leaves unpredictable;
- graphics beyond the existence of its functions and keywords;
- the remaining run-time errors.

Not checked, by design: the layout of trace messages and error
messages.  The book says what they contain, not how they are laid out
(see [../doc/CONFORMANCE.md](../doc/CONFORMANCE.md)), so a run-time
error check looks only for the error's number.

## The results

Each line is one JSON object; `result.schema.json` is its schema.

```json
{"suite":"icon-conformance","schema":1,"impl":"icont","config":"default",
 "test":"checks/sections.icn","class":"required",
 "description":"\"abc\"[-3+:5] fails: the section runs past the end",
 "citations":[{"document":"Ralph E. Griswold and Madge T. Griswold, The Icon Programming Language, third edition, Peer-to-Peer Communications, 1996",
   "url":"https://www2.cs.arizona.edu/icon/ftp/doc/lb1up.pdf",
   "section":"Appendix D, Other Operations, x1[i1+:i2]","page":"304",
   "quote":"In either case, the subscripting operation fails if a subscript is out of range."}],
 "id":"section.string.plus-past-end","status":"fail","got":"\"a\"","expected":"fails"}
```

(The line is broken here to be read; in the results it is one line.)

| Field | Meaning |
|---|---|
| `suite`, `schema` | always `"icon-conformance"` and `1` |
| `impl`, `config` | the implementation and how it was used, from the adapter |
| `test` | the check program that produced the result, relative to `conform/` |
| `id` | the check, unique in the suite |
| `class` | `required`, `optional` or `sysdef` (left to the implementation) |
| `description` | what the check checks |
| `citations` | where the definition says so: document, URL, section, printed page, and the document's own words |
| `status` | `pass`, `fail`, `absent` (an optional feature is not there), `info` (a value left to the implementation, in `got`), or `error` (the check could not be made) |
| `got`, `expected` | what the implementation gave, and what the definition says |
| `note` | why the harness, not the program, decided the status: the program could not be built, stopped, or ran out of time |

A required check that is not `pass` is a departure from the language.
An optional check that is `absent` is allowed.  `sysdef` checks are
`info`: they record a value the language leaves to the implementation.

## Writing a check

A check program is plain Icon.  The harness appends `lib/conform.icn`
to it before building it, so it needs no `link`.  It calls:

| Procedure | Writes |
|---|---|
| `conform_eq(id, got, expected)` | `pass` if the strings are equal, else `fail` |
| `conform_present(id, name)` | `pass` if `name` is a built-in function, else `absent` |
| `conform_info(id, value)` | `info`, with the value |
| `conform_pass(id)`, `conform_result(id, status, got, expected)` | as named |

Write an expression that may fail as `image(e) | "fails"`.  A check
should use only what it tests and the plainest Icon: no co-expressions,
large integers or error conversion unless those are what it checks.

Comment lines that begin a line declare the checks.  The harness reads
these, and the program cannot change them:

    #@ id class description...
    #^ id document page section...
    #" id quoted words of the citation before...
    #= runerr id number
    #= compile-fail status
    #= no-result status
    #= library SRC DEST

- `#@` declares a check: its id, its class, and what it checks.
- `#^` cites a document: a key of `lib/documents.txt` (`book`,
  `gbook`, `relnotes`, `icont`), the printed page or `-`, and the
  section.  A check may have several.
- `#"` gives the document's own words, for the citation before it.
  Copy the words exactly; check page numbers against the document.
- `#= runerr` makes the check pass if the program stops with that
  run-time error.  The harness reads the number from standard error,
  so the check does not depend on error conversion.  Each such program
  has one error check.
- `#= compile-fail` gives the status of each check if the program
  cannot be built (default `error`).  Use `absent` for an optional
  feature, and `fail` for a required one.
- `#= no-result` gives the status of a check that the program never
  reported (default `error`).  For example, a check whose feature
  makes the program stop.
- `#= library` puts a module that the program links where it can be
  found: it copies `SRC`, a file under `conform/` (by custom in
  `files/`), to `DEST` under the program's directory, and has the
  adapter prepare it for linking.  If that fails, the program could
  not be built.
- `@DIR@` anywhere in the check becomes the absolute path of the
  directory where the program is built, for a check that needs a
  complete path.

Every check the program reports must be declared, and every declared
check gets a line: if the program does not report it, the harness
writes one with a `note`.

To use another implementation, write an adapter like those in `impl`:
it sets `IMPL` and `CONFIG` and defines `build SRC EXE`.  If the
implementation links modules that are translated in advance, as
`icont` and Jcon do, it also defines `library SRC`, which prepares the
module `SRC` in the current directory, as `icont -c` does.

## For other platforms

The check programs, `lib/conform.icn`, `lib/documents.txt` and the
result format don't depend on the shell.  Another harness, for
Windows say, needs to:

1. append `lib/conform.icn` to each check, put in place the modules of
   its `#= library` lines, and replace `@DIR@`;
2. build and run it;
3. read the declarations;
4. write the lines as above.

`lib/emit.awk` shows exactly how step 4 is done.
