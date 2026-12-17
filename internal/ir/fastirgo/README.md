# fastirgo: the IR compiled to Go, made fast

fastirgo compiles a program from icon-in-icon's IR to Go, as
[`irgo`](../irgo/README.md) does, but made fast: the Go is what one
would write for Icon's goal-directed evaluation by hand.  It is not in
the distribution.

## Goals

- **To see how fast the IR can be in Go**, beside goconc, which
  translates the tree.
- **The design of [`../seq/DESIGN.md`](../seq/DESIGN.md) as Go code**,
  not as an interpreter.

## The design

Where irgo calls a procedure's code again for each result, fastirgo
gives a generator a closure:

- A procedure is a Go function that is given `yield`, the consumer of
  its results.  `suspend` calls `yield`; `return` calls it and ends the
  call.  Instructions are labeled, and a jump is a `goto`.
- An invocation that may be resumed is given a closure that holds the
  code from it on, to its `ResumeSite` (return true: the next result,
  please) or to a `Cut` (return false: stop).  Which code each closure
  holds is found from the IR's cuts and joins (`functions.go`).
- A join is a local function that each `Deliver` calls.
- What has one result at most is done in place, with no closure: a call
  of a procedure that cannot suspend, an operator, `tab` and `move`.
- Icon's locals and the IR's temporaries are Go variables, which the
  closures share.

The package comment (`doc.go`) has the rest.

## What it is like

- About 0.6 times icont's time (`doc/TIMINGS.md`): the fastest of the
  experiments, and on loops and suspending procedures as fast as goconc.
- The Go is harder to read than goconc's or irgo's.
- It writes what irgo writes.  "Two compilers of Jcon's intermediate
  code to Go" in [`doc/FINDINGS.md`](../../../doc/FINDINGS.md) has what
  each step bought.

## Running it

    iconf -fd -i prog.icn
    go run ./internal/ir/fastirgo/fastirgo -o main.go prog.json

`go test ./internal/ir/fastirgo` compiles, builds and runs the IR of
seq's tests.
