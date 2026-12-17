# The runners of the IR

These read icon-in-icon's intermediate representation (IR), as `iconf
-fd -i` writes it in JSON.  This package reads it, for all three
(`ir.go`); `tran/ir.icn` in icon-in-icon describes it.

| Runner | What it is |
|---|---|
| [`seq`](seq/README.md) | an interpreter of the IR, in Jcon's design: every generator in the shape of Go's `iter.Seq` |
| [`irgo`](irgo/README.md) | seq's design compiled to Go, written to be read |
| [`fastirgo`](fastirgo/README.md) | a compiler of the IR to Go, made fast, as one would write goal-directed evaluation in Go by hand |

## The IR

The IR is lower than the tree and higher than ucode.  A procedure is
chunks of instructions with labels, over temporaries.  An invocation that
may be resumed is named by a *site*; a later `ResumeSite` resumes it,
and a `Cut` abandons it.  Where several ways come together with a value,
a *join* names the place.  With `-f d`, every operation that can fail
with an error says where failure goes, for `&error`.

The IR says what in the tree is left to each runner to work out: where
each result goes, and what is resumed when.  What waits to be resumed always
nests, which is a stated rule of the IR; that is what lets each
generator be a Go function that calls `yield`.
[`seq/DESIGN.md`](seq/DESIGN.md) is that note.

## The three

seq came first; irgo compiles exactly what seq does, without the
decoding; fastirgo starts again from the IR, with closures where irgo
calls back into a loop.  All three write the same output for the same
programs, and none is in the distribution.  "A second interpreter" and
"Two compilers of Jcon's intermediate code to Go" in
[`doc/FINDINGS.md`](../../doc/FINDINGS.md) have what they showed.

`gocon` needs nothing from here; the runners need an `iconf` for the IR,
since gocon's own copy of the translator leaves out what makes it.
