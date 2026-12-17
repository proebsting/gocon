# Requests to icon-in-icon's IR generator, from gocon's seq interpreter

gocon has an interpreter of icon-in-icon's IR (`gocon/internal/ir/seq`), built on
the design in `DESIGN.md`, which is Jcon's.  It reads the JSON that
`iconf -fd -i` writes, and it runs the tests and benchmarks of icon-tests on
gocon's run-time system.  This file asked for changes to the IR that
would help it.  Revision 1 of the IR's JSON form (December 2026) made
most of them, and seq now requires that revision.

(The IR was Jcon's, and these requests were made of Jcon, whose front
end is now icon-in-icon.)

## Done in revision 1

- **`rval` on `ir_Var`**, set where the variable's value may be fetched
  at once.  seq fetches the value where it is set; it had worked this out
  for itself with a liveness analysis of the temporaries, which is gone.
  On two of Jcon's benchmarks `rval` marks every Var the analysis did, and a
  seventh more.  The interpreter of the syntax tree (`internal/tree/fastwalk`)
  applies the same rule to the tree.
- **`suspends` on `ir_Function`.**  A call to a procedure that cannot
  suspend needs no nested run of the interpreter, even at a resumable
  site.  seq had found this by looking for a `Succeed` with a
  `resumeLabel`.
- **The nesting rule** is stated in `tran/ir.icn`.
- **Which operands each operation dereferences**, what a missing
  `failLabel` means, and that IR for a back end that supports `&error`
  must be made with error conversion (`-fd`), are stated in
  `tran/ir.icn`.

## Left

- **`x @ c`.**  `ir.icn` says that `@` dereferences both its operands,
  and the IR generator sets `rval` on an identifier `x` on its left.  The
  value transmitted is the same either way, but icont's traceback shows
  the variable, `{(variable = 5) @ &null}`, and a back end that fetched
  the value can show only `{5 @ &null}`.  seq ignores `rval` there
  (`keepVariable`).  It would be simpler if `rval` were not set for the
  left operand of `@`.

## Not needed

- **Threading Gotos, or laying chunks out to remove them.**  The
  interpreter does this when it loads the IR, and it made no measurable
  difference.
