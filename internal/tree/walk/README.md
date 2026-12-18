# walk: an interpreter of the syntax tree, to be read

walk evaluates a program's syntax tree directly.  It is a reference: it
says, as plainly as Go can, what each expression of Icon means, as
gocon carries it out.  It is not in the distribution.

## Goals

- **Plain before fast.**  Where being plain and being fast differ, it is
  plain.  [`fastwalk`](../fastwalk/README.md) is the same design made
  fast.
- **The meaning of each expression in one place.**  One method per kind
  of node says what the expression does with its operands and results.

## The design

Every expression has one method:

    eval(f *frame, yield func(rt.V) bool) bool

which calls `yield` with each result in turn, as Go's `iter.Seq` does.
What uses a result is inside `yield`, and asks for the next by returning
true.  So the nesting of Go calls is the order of backtracking: in
`x + y`, if what follows fails, `y` is resumed, then `x`.  `break`,
`next`, `return`, `fail` and `suspend` note in the frame where they go,
and return false until the loop or call that they are for takes them.
A procedure that suspends waits on Go's stack, inside its caller's
`yield`.

The package comment (`doc.go`) has the whole of it.

## What it is like

- The slowest runner, about 5 times icont's time (`doc/TIMINGS.md`):
  nearly all of that is the closures given to `eval`, which Go allocates.
- It starts at once: there is nothing to translate but the tree.
- It has no extensions, such as graphics.

## Where it differs

As its tests name them (`walk_test.go`): `name(s[i])` is not the name
of a part of `s`; no termination dump; for `f ! l` a traceback gives the
line of the `!`; and a call that begins a line of a longer expression is
traced with its own line.

Like every runner of gocon, it also differs from `icont` in two programs
whose output is Arizona's Icon's own: `icon/arizona/ilib` writes a set
in another order, and `icon/arizona/kwds` another `&regions` and
`&progname`.

And in `jcon/emptyexp`, which expects `icont`'s reading of `{}` and
`()`, where gocon's front end follows the book's (see
[`doc/DIFFERENCES.md`](../../../doc/DIFFERENCES.md)).

## Running it

    go run ./internal/tree/walk/walkrun prog.icn [args ...]

`go test ./internal/tree/walk` runs the programs of icon-tests with it.
