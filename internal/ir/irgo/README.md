# irgo: the IR compiled to Go, to be read

irgo compiles a program from icon-in-icon's IR to Go.  It does exactly
what [`seq`](../seq/README.md) does, without the decoding of
instructions, and is written to be read, as a reference for compiling
the IR.  It is not in the distribution.

## Goals

- **A reference**: the plainest Go that carries out the IR, one
  instruction at a time, so that it is clear what each instruction does.
- **To measure what interpreting costs**: irgo is seq with the
  interpreter's decoding taken away, and nothing else.

## The design

Each procedure is one Go function holding a loop over a `switch`, with a
case for each instruction, numbered as the IR's are:

    case 9: // operator <(tmp1, tmp2), else a_Ident_8_start
        f.At = 9
        if a, b := run.Deref(t[1]), run.Deref(t[2]); !rt.Lt(a, b) {
            pc = 13
            continue
        }
        fallthrough

The temporaries are `t[1]`, `t[2]` and so on.  An invocation that may
be resumed runs the code that uses each result by calling the
procedure's function again, nested, from the instruction after the
invocation, as seq calls `run`.  What seq does besides decoding (frames,
co-expressions, tracebacks and `&trace`) is package `run`, which the Go
imports.  The package comment (`doc.go`) has the rest.

## What it is like

- About 1.4 times icont's time (`doc/TIMINGS.md`): no faster than seq
  overall, faster on loops and slower on calls.  Decoding was not where
  seq's time went; it is in calls, nested runs and `rt`.
- The Go must be built inside gocon's module, since it imports
  `gocon/rt` and `gocon/internal/ir/irgo/run`.
- It writes what seq writes.

## Running it

    iconf -fd -i prog.icn
    go run ./internal/ir/irgo/irgo -o main.go prog.json

`go test ./internal/ir/irgo` compiles, builds and runs the IR of seq's
tests.
