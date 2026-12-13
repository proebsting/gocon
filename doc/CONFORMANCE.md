# Determining whether an implementation conforms to Icon

Icon has no formal standard.  This is a short guide to judging an
implementation against what does define it: which documents to use,
how to settle conflicts between them, and how to sort each difference
as required, optional or system defined.  gocon's own judgement, made
this way, is in [DIFFERENCES.md](DIFFERENCES.md); Jcon's, from what has
been published about it, is in [JCON-CONFORMANCE.md](JCON-CONFORMANCE.md).

## The documents

**The book defines the language.**  Ralph E. Griswold and Madge T.
Griswold, *The Icon Programming Language*, third edition,
Peer-to-Peer Communications, 1996 (public domain:
[PDF](https://www2.cs.arizona.edu/icon/ftp/doc/lb1up.pdf), from
[Books About Icon](https://www2.cs.arizona.edu/icon/books.htm)).  Arizona's own
[Icon Documentation Guide](https://www2.cs.arizona.edu/icon/uguide/index.htm)
says the language is defined by this book.  Its Appendix D, the
"Language Reference Manual", is the most precise part.  Its Appendix
H, "Platform-Specific Differences" (pp. 323–327), says what may vary.
Page numbers here are the book's printed ones.

**The graphics book defines the graphics facilities.**  Ralph E.
Griswold, Clinton L. Jeffery and Gregg M. Townsend, *Graphics
Programming in Icon*, Peer-to-Peer Communications, 1998
([page and PDF](https://www2.cs.arizona.edu/icon/gb/)).  Its appendix
on platform dependencies plays the part for graphics that Appendix H
plays for the language.  [Jcon's graphics notes](https://www2.cs.arizona.edu/icon/jcon/doc/graphics.htm)
cite it as Appendix N, "Platform Dependencies".  I have not checked
that against the book.

**The Version 9.5 documents amend the books and describe the reference
implementation.**  They are in the `doc` directory of Icon's sources
([github.com/gtownsend/icon](https://github.com/gtownsend/icon)):

- [*Cumulative Release Notes for Icon*](https://github.com/gtownsend/icon/blob/master/doc/relnotes.htm)
  (last updated November 19, 2024).  This is the one that matters most.
  It says that it contains "cumulative earlier amendments of the Icon
  language and graphics books": the features added after the books (9.3.1
  to 9.5.1), a "Clarification" of comparison, and a list of
  "Limitations, bugs, and problems".
- The manual pages of the commands,
  [`icont`](https://github.com/gtownsend/icon/blob/master/doc/icont.txt) and
  [`icon`](https://github.com/gtownsend/icon/blob/master/doc/icon.txt).
- Notes on the optional facilities:
  [*Loading C Functions in Icon*](https://github.com/gtownsend/icon/blob/master/doc/cfuncs.htm),
  [*Icon External Values*](https://github.com/gtownsend/icon/blob/master/doc/extlvals.htm)
  and [*Porting the Icon Implementation*](https://github.com/gtownsend/icon/blob/master/doc/port.htm).

**The reference implementation is evidence, not definition.**  `icont`
9.5 (gocon uses 9.5.25a) shows what Arizona's implementation actually
does.  Use it to settle what the documents leave unclear, and as the
source of expected output for tests.

## When they disagree

1. **The book governs**, as amended by the release notes.
2. **An amendment in the release notes is part of the definition.**
   This covers the 9.3.1–9.5 features and the comparison
   "Clarification".  An implementation that claims Version 9.5 should
   have the features.  One that claims only the book's Icon (Version
   9.3) need not, but should say so.
3. **The release notes' "Limitations, bugs, and problems" are allowed,
   not required.**  They include: no Unicode, large integers not usable
   in `i to j`, and an undetected stack overflow.  An implementation may
   share them and still conform.  It also conforms if it does better.
4. **Where `icont` contradicts the documents, the documents govern,
   and the conflict should be recorded.**  An implementation may follow
   `icont` for compatibility, but should say that it is departing from
   the book.  Example: Appendix D (p. 304) says that `x1[i1+:i2]`
   "fails if a subscript is out of range".  Yet Version 9 lets the
   section wrap around in some cases, as in `s[-3+:5]` (see
   [Jcon's notes](https://www2.cs.arizona.edu/icon/jcon/doc/diffs.htm),
   "Subscripting").
5. **Where every document is silent, `icont` is the best guide.**  A
   difference there is a difference from the reference implementation,
   not from the language.  Record it, but don't call it nonconforming.

## Sorting a difference

For each way an implementation differs, find the text that defines the
behaviour and put the difference in one of three classes.

### Required

The book, or an amendment, defines the behaviour without
qualification.  A difference here is a nonconformance, however small,
and the implementation's documents should say so.  This is the default:
a feature is required unless some text makes it optional or system
defined.

Diagnostic features are part of the definition too.  The book defines
`&trace`, `&error`, `&dump`, `display`, `variable` and the run-time
error message with its traceback (Chapter 16 and Appendix D).  An
implementation that has them only under an option is conforming only
under that option, and should say so.

### Optional

The documents say that a feature may be absent.  The book's list is
in Appendix H, "Language Features" (pp. 325–326), which begins "The
following features are not supported on all platforms":

| Feature | What the book says happens without it |
|---|---|
| Co-expressions | "features related to them are not available, but the rest of Icon is unaffected" |
| Large-integer arithmetic | "integer overflow results in error termination" |
| `system()` | "supported on most, but not all, implementations" |
| Pipes (`open(s, "p")`) | "generally are supported only on UNIX platforms" |
| Keyboard functions (`kbhit`, `getch`, `getche`) | "Not all platforms support these keyboard functions." |
| Environment variables | "If environment variables are not supported, getenv( ) fails." |
| Dynamic loading (`loadfunc`) | "If dynamic loading is not supported, loadfunc() is not defined." |
| Graphics | "Not all platforms support Icon's graphic facilities." |

The release notes add external values, which go with dynamic loading.

There are three rules for an optional feature:

- **If it is absent, it is absent in the documented way.**  For example,
  `loadfunc` is not defined at all, and `getenv` fails.  A function that
  exists but does nothing is not the documented absence.
- **`&features` must tell the truth** (Appendix H, "Determining
  Features", p. 326; Appendix D, `&features`).  A program is entitled to
  test `&features` and rely on the answer.  The preprocessor's
  predefined symbols must agree with it (Appendix C, p. 271).
- **If it is present, it follows the definition.**  A feature that is
  present but different, such as a `loadfunc` that loads something other
  than C functions, is a different feature under the same name.  Count
  it as the optional feature being absent, plus an extension.

### System defined

The documents leave the behaviour to the implementation or the
platform.  Any reasonable choice conforms, but it should be
documented.  The main ones:

- **Appendix H, "Other Issues"** (pp. 326–327):
  - the precision, range and string form of reals;
  - whether a `chdir` lasts after the program ends;
  - random access on text files in translated mode;
  - special file names;
  - exit codes.
- **Appendix H, "Character Sets"** (p. 324): the character set's
  codes, though every implementation in practice is ASCII.
- **Chapter 5:** the order in which `!S`, `!T` and `key(T)` generate,
  which is "not predictable" (pp. 81–82).
- **Chapter 13:**
  - storage region sizes, which "vary somewhat from implementation to
    implementation" (p. 167);
  - stack sizes (p. 168).
- **Appendix D:**
  - the strings of `&host`, `&version` and `&features`;
  - the exit status from `system()`.
- **The commands and their options.**  Appendix E describes `icont`'s
  options, Appendix F describes the environment variables, and the
  manual pages describe `icont` and `icon`.  These describe Arizona's
  implementation, not the language.  Appendix F says "See user manuals
  for information about platform-specific environment variables"
  (p. 318).
- **The layout of trace and error messages.**  The book says what they
  contain (Chapter 16) and shows them by example, but doesn't require
  their exact form.  An implementation need not match `icont`'s
  layout, though one that does lets output be compared directly.

Extensions are allowed.  Appendix H says "Some implementations of Icon
also contain additional platform-dependent features" (p. 323).  An
extension must not change the meaning of a program that doesn't use
it, and it may add to `&features`.

## A procedure

[`conform/`](../conform/README.md) automates the parts of this that
can be automated: checks of presence and of known edge cases, each
with its class and citations, whose results are JSON Lines.

1. **List the features.**  The list is Appendix D, the release notes'
   features, and the graphics book if graphics is claimed.
2. **Find the defining text for each feature and classify it** as
   above.  Quote the text in the record of any difference.  Say whether
   the difference rests on the book or on the 9.5 documents.
3. **Test against `icont` 9.5.**  The best source of tests is Icon's own
   test suite ([`tests`](https://github.com/gtownsend/icon/tree/master/tests)
   in the Icon sources).  Run each program under
   both implementations and compare all the output: standard output,
   standard error and the exit status.  Every mismatch is a difference
   to classify, or a bug.
4. **Check `&features` and the predefined symbols** against what is
   actually present.
5. **Publish the differences.**  The book expects this: "Icon user
   manuals for specific platforms of Icon contain information about
   features that are not supported or that differ from the standard
   implementation" (p. 323).  An implementation conforms if every
   difference it has is optional or system defined, and all of them are
   documented.  It is "essentially complete" if the required differences
   that remain are few and documented.
