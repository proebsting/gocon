# fastwalk: walk, made fast

fastwalk interprets the syntax tree as [`walk`](../walk/README.md) does,
but made fast, to see how fast an interpreter of the tree can be, beside
goconx (which interprets ucode) and seq (which interprets the IR).  It is
not in the distribution.

## Goals

- **The same design as walk**, every expression calling `yield` with
  each result, with what is added only for speed.
- **To find out where an interpreter of the tree spends its time**,
  which was nearly all in allocating the closures given to `eval`.

## What makes it fast

Almost all of it is allocating less (the package comment, `doc.go`,
has the details):

- **Singles.**  Most expressions have at most one result: a literal, a
  variable, `x + 1`.  These give their result directly, with no `yield`
  and no closure.  So does a call such as `many(c)`, when what it calls
  turns out, as it is called, to have one result at most.
- **Calls.**  A procedure that cannot suspend gives its result when the
  call is over; frames are used again; arguments go on a stack in the
  frame, not in slices made for them.
- **Functions.**  `find` and `upto` are stepped through; `tab`, `move`
  and `=s` are done in place.
- **Values.**  Where only a value is wanted, and it is fetched at once,
  no variable is made for it.

## What it is like

- About 2.4 times icont's time (`doc/TIMINGS.md`), twice as fast as
  walk; slower than goconx on most programs.
- It writes what walk writes, tracing and errors included.
- "Two interpreters of the syntax tree" in
  [`doc/FINDINGS.md`](../../../doc/FINDINGS.md) has what each change
  bought.

## Where it differs

As walk, and also: the error of `messages/errupto` has no file and line
(`fastwalk_test.go`).

## Running it

    go run ./internal/tree/fastwalk/fastwalkrun prog.icn [args ...]

`go test ./internal/tree/fastwalk` runs the programs of icon-tests with
it.
