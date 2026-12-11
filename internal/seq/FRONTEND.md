# Requests to Jcon's IR generator, from gocon's seq interpreter

gocon now has an interpreter of Jcon's IR (`gocon/internal/seq`), built on
the design in Jcon's `proto/seq/DESIGN.md`.  It reads the JSON that
`jcont -fd -i` writes, and it runs Jcon's test suite and benchmarks on
gocon's run-time system.  These are the changes to the IR that would help
it, most useful first.  None is needed for correctness.

## 1. Say when a Var's value is all that is wanted

**Request.** Add a field `rval` to `ir_Var`, as `ir_operator` has one.  Set
it when both of these hold:

- the variable is used only for its value: the instruction that reads
  the temporary dereferences it; and
- nothing evaluated after the `Var` and before that instruction can
  change the variable.

**Why.** Icon dereferences an operand when the operation is carried out,
not when the operand is evaluated: in `x + f()`, `f` may change `x`.  So
`Var` must give a reference, and the operation must dereference it.  In
`x + 1` and `i * i`, though, nothing can intervene, and `Var` could give
the value.  In the interpreter that saves making a reference and a
dereference (a call that cannot be inlined) for most operands, and it
made a backtracking benchmark about 8% faster.

The interpreter now works this out for itself, with a liveness analysis
of the temporaries: the temporary must not be read again later, because
temporaries are reused.  The generator knows all this from the tree,
without that analysis:

- `ir_a_Ident` is already passed `rval`, and ignores it;
- the parent knows the order of evaluation.  For a binary operator, the
  right operand is evaluated last, so it can always be fetched as a
  value; the left can if the right is a literal, an identifier, or a
  keyword whose value is constant.  The same goes for the operands of a
  call or a list, and for subscripts.

The flag would help any back end: Jcon's own could skip making a
variable object.

## 2. Keep the failure labels that &error needs

**Request.** In IR written by `-i`, always keep the `failLabel` of an
operation, even without `-fd`; or, if that costs too much, say in
`ir_json.icn` that IR for a back end that supports `&error` should be
made with `-fd`.

**Why.** Without `-fd`, `ir_opfn` drops the failure labels of the
operators in `neverfail` (`+`, `*`, `||` and so on).  A run-time error
that `&error` makes a failure then has nowhere to go.  With `-fd` some
labels are still missing, where failure would go where success goes, as
in `((1 := y) & &fail) | ...`.  There the interpreter does what Jcon
does, and goes on to the next instruction.  It would help if `ir.icn` said
that this is what a missing label means when an error becomes a
failure.

## 3. State the nesting rule in ir.icn

**Request.** Add to the rules for sites and joins in `tran/ir.icn` the
property that `tools/nestcheck.py` checks, which the seq design relies
on.  What is waiting to be resumed is always a stack:

- a `ResumeSite` concerns the site invoked most recently of those
  waiting;
- the waiting sites that a `Cut` names are all at the top; and
- an invocation does not begin again while its site is waiting.

**Why.** The interpreter keeps what is waiting on Go's stack, and it
panics if the rule is broken.  `DESIGN.md` notes that the IR generator
obeys the rule but `ir.icn` does not state it, so a change to the
generator or the optimizer could break it unnoticed.

## 4. Smaller things, for convenience

- **One definition per temporary**, or a note on which temporaries are
  reused, would spare a back end the liveness analysis behind request 1.
- **A flag on `ir_Function` saying it may suspend** (it has a `Succeed`
  with a `resumeLabel`).  A call to a procedure that cannot suspend needs
  no nested run of the interpreter even at a resumable site, which made
  a recursive benchmark three times faster.  The interpreter finds this
  when it loads the procedure, so this is a convenience only.
- **Which operands each operator dereferences**: a table in `ir.icn`, so
  that back ends need not each restate it.  For example, `:=`
  dereferences only its right operand, `\` and `/` neither, `[]` both
  when `rval` is set, and `!` its operand when `rval` is set.

## Not needed

- **Threading Gotos, or laying chunks out to remove them.**  The
  interpreter does this when it loads the IR, and it made no measurable
  difference.
