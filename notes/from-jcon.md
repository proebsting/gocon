# What the Jcon work has to offer a Go runtime

A handoff note, written 2026-12-08 at the end of the session that
reworked Jcon's front end (`../jcon`, branch `agent-work`).  It is for
whoever starts designing gocon: read it first, then go to the sources it
points at.  It records facts and lessons, not decisions; the design of
gocon is open.  Todd's stated aim: learn from the Jcon experience, but
not adopt all of its conventions.

The measurements in section 5 are from that session and were not
re-run when this was written; the rest was checked against the Jcon
sources.


## 1. What already exists and can be used as it is

Jcon's translator is written in Icon and runs under `icont`.  Its front
end was reworked in 2026 so that another system can take its output.

| You want | Run | Described by |
|----------|-----|--------------|
| the syntax tree | `jcont -a f.icn` → `f.json` | `tran/jcon-ast.schema.json`, `tran/ast_json.icn` |
| the tree with semantic decoration | `jcont -A f.icn` → `f.json` | header of `tran/ast_sem.icn` |
| the intermediate representation, optimized | `jcont -i f.icn` → `f.json` | `tran/jcon-ir.schema.json`, `tran/ir.icn`, `tran/ir_json.icn` |
| the IR, not optimized | `jcont -P -i f.icn` | the same |

- `../jcon/README.md` is the reference for both forms.  Read its
  sections "The syntax tree" and "The intermediate representation: sites
  and joins" before anything else.
- Both JSON forms are at version 1, revision 0.  The rule for changing
  them is in `tran/ast.icn`.  They have not been changed since they were
  defined, and a consumer should check the version.
- The field names of the tree are the record field names in
  `tran/ast.icn` (`a_Binop`, `a_Call`, ...).  They match the published
  Jcon article and are not to be renamed.
- The preprocessor, lexer and parser handle the whole Icon program
  library: of 956 files (IPL plus the tests of the Icon distribution),
  949 parse and 7 are genuinely not valid Icon.

So gocon does not need a lexer, parser or semantic pass to begin.  It
needs a consumer of one of those JSON forms.  Whether it should later
have its own front end in Go is a separate question.


## 2. The two places to plug in

**The decorated syntax tree.**  Every expression carries: `used_as`
(may the context want a variable), `boundedness` (can the context resume
it), `needs` (nothing / success / value), `results` (none / one /
at_most_one / any_number), `yields` (can a result be a variable),
`reachable`, and `escapes` (break, fail, next, return, suspend that can
leave it).  Identifiers carry their scope; break and next carry their
target loop; creates carry the locals they copy; procedures carry the
names they use.  The rules are deliberately conservative and know
nothing of any run-time system: a call may produce any number of
results, and a keyword that is not classic Icon may do anything.

**The IR.**  Each procedure is a list of labeled chunks of instructions
over temporaries: `ir_Var`, `ir_Key`, literals, `ir_Move`, `ir_Deref`,
`ir_Assign`, `ir_MakeList`, `ir_Field`, `ir_OpFunction`, `ir_Call`,
`ir_ResumeSite`, `ir_Goto`, `ir_Succeed`, `ir_Fail`, `ir_Create`,
`ir_CoRet`, `ir_CoFail`, `ir_ScanSwap`, `ir_EnterInit`,
`ir_Unreachable`, and the join/flag/cut instructions below.  Control is
by labels; failure is a `failLabel` on the instructions that can fail.

What each choice costs and buys, as far as the Jcon work shows:

- From the IR, all of Icon's control (goal-directed evaluation,
  backtracking into expressions, loops with break/next, alternation,
  limitation, scanning) is already compiled away into gotos.  What is
  left for the back end is: values, variables, the operations, and
  suspension *of procedures and built-in generators*.  This is the route
  Jcon takes and it is fully exercised.
- From the tree, the back end must implement that control itself, but it
  is free to map it onto whatever Go offers.  The interpreter in
  `../jcon/interp` (a proof of concept, not to be extended) does this in
  about 1,100 lines of Icon, leaning on the host's own generators.  Go
  has none, so the same shape in Go needs an explicit mechanism.
- The IR is a control-flow graph with arbitrary gotos between chunks.
  Go has `goto` only within a function and no computed goto, so
  generated Go would be a loop around a `switch` on a state variable,
  or one function per chunk, or a tree-walking interpreter of the IR.
  That is the first real design question (section 7).


## 3. What the IR was freed from, and what is still Jcon-shaped

The 2026 work removed the places where the IR assumed Jcon's run-time
system.  Know which is which before treating the IR as neutral.

**Freed.**

- *Sites.*  The IR used to resume "a value": Jcon's calls return a
  closure object that is both the result and the thing to resume.  Now
  an invocation that may be resumed carries an `ir_Site`, and
  `ir_ResumeSite` names the site.  A site is not a value.  How a
  suspended invocation is represented is the back end's business.
  After optimization about half of all sites are never resumed, and an
  invocation with no site never is; a back end can use a cheaper call
  for those.
- *Joins.*  Where several branches of a construct can each produce its
  result (alternation, if, case, a loop left by break), the IR used to
  store a label in a temporary and jump through it.  Now each branch
  does `ir_Deliver(join, resumeLabel)` and the construct is resumed by
  `ir_ResumeJoin(join)`: in effect a call and a return.  The code
  between a join's successLabel and its ResumeJoin is single-entry, so a
  back end may treat it as a nested function, keep a stack of resume
  labels, or hold one label per join as Jcon does.
- *Flags.*  Repeated alternation `|e` uses `ir_Flag` with
  `ir_ClearFlag` / `ir_SetFlag` / `ir_GotoIf`, not a label variable.
- *Cuts.*  `ir_Cut(joinList, siteList)` marks where control leaves an
  expression that will not be resumed, so a back end that holds state
  for a join or a suspended invocation can release it.  Jcon ignores
  Cuts.  They are generated where a bounded expression succeeds, at
  break and next, where a case clause is selected, and where a
  limitation reaches its limit; not where an expression fails.
- *Keywords.*  A keyword is resumed only if it might be a generator.
  Of classic Icon's keywords only `&allocated`, `&collections`,
  `&features`, `&regions` and `&storage` are; any keyword that is not
  classic Icon is treated as a generator.  Which keywords are *valid* is
  left entirely to the back end.

**Still shaped by Jcon, or at least untested by any other consumer.**

- `tran/lower.icn` turns the neutral IR back into what Jcon's code
  generator always compiled (`ir_ResumeValue`, `ir_MoveLabel`,
  `ir_IndirectGoto`, `ir_TmpLabel`).  Those four exist only below
  lowering and are not in the JSON.  Reading `lower.icn` is the quickest
  way to see one concrete meaning for sites, joins, flags and cuts.
- Every site, join and flag has a `tmp` reserved for the back end.  That
  is a convenience for a Jcon-like back end; another may ignore it.
- Temporaries are untyped names, and whether one holds a value or a
  variable is not stated per temporary.  Dereferencing is explicit
  (`ir_Deref`), but a typed back end may want more than the IR says.
- `ir_Succeed(expr, resumeLabel)` is how a procedure suspends or
  returns: a null resumeLabel means return.  `ir_Create` /
  `ir_CoRet` / `ir_CoFail`, `ir_ScanSwap` and `ir_EnterInit` each
  encode one Jcon-era decision about co-expressions, scanning and
  `initial`.  They work, but nobody has asked whether they are the right
  primitives for a different runtime.
- The optimizer (`tran/optimize.icn`, the `-O` stage) was written for
  the JVM back end.  The unoptimized IR (`-P`) is larger but is the more
  direct translation.
- `TODO` in `../jcon` records one known waste: joins are generated even
  where every branch produces at most one result and nothing could be
  resumed.  `results` from ast_sem would let the generator skip them.

Two tools check the IR's rules over the whole library and would check
any change gocon asks for: `tools/sitecheck.py` and `tools/joincheck.py`
(see `../jcon/tools/README.md`).


## 4. Jcon's run-time conventions (to weigh, not to copy)

From `../jcon/doc/dynload.md` and the source in `../jcon/jcon`.

- One class hierarchy: `vDescriptor` is the root, `vValue` under it for
  values, with other descriptors for variables and for things like a
  subscripted string.  Operations are methods on `vDescriptor` (`Add`,
  `Bang`, `Negate`, ...), so every operation is a virtual call that
  dereferences as it goes.
- A procedure is an object with `Call(args...)`.  There are classes for
  0 to 9 arguments and one for an array.
- **Failure is a null return.**  Icon's null value is a distinct object.
- **Suspension is a returned closure**: an object holding the suspended
  value (`retval`) and a `Resume()` method.  This is the "value that is
  also resumable" that the IR's sites were introduced to stop assuming.
- **The callee dereferences its arguments**, not the caller.
- Tracing, error conversion (`&error`) and full tracebacks cost enough
  that they are compiled in only with `-f d`.
- Strings are 8-bit, Icon's own type, not Java's `String` and not
  Unicode.
- Large integers are supported.  Random selection from sets and tables
  does not match Icon 9's sequence.
- Very large procedures can exceed the JVM's method size limit.  Two
  procedures in the library are also too large for the IR checkers'
  path analysis.
- A co-expression is a Java thread (`vCoexp.java`), with control
  handed back and forth between threads.

`../jcon/doc/diffs.md` lists where Jcon departs from Icon 9.  Each item
there is a decision gocon will also have to make.


## 5. What the interpreter showed

`../jcon/interp/ieval.icn` interprets the decorated tree.  Its header
explains the design.  It is not a model for gocon's architecture, since
it borrows Icon's generators, scanning and co-expressions from its host,
but three things it showed should carry over.

**Variables are references, and one kind does not fit all.**  It needed
five: a cell for a named variable (the cell *is* the variable, shared by
every use of the name), an element of a list, table or record, a
substring of a variable, a keyword variable (`&pos`, `&subject`,
`&random`, ...), and a host global.  Icon's substring variables are
live: assigning through one resizes it in place, which reversible
assignment and swap depend on.

**Dereferencing is late, and it is not uniform.**  The operands of an
operation and the arguments of a call are dereferenced only after all of
them have been evaluated.  A procedure's result is dereferenced only if
it is a local (or a substring of one): `return x` with `x` static or
global, `return t[k]`, and `suspend &pos` all hand back variables.

**Most of a program has no non-local control.**  `escapes` says, per
node, whether a break, next, return, fail or suspend can leave it.  On
the programs measured, about 97% of evaluated nodes had none (80–100%
across the tests).  The interpreter uses that to run most nodes through
a plain evaluator that never looks for a control signal.  A compiler
could use the same fact to choose a cheap translation for most
expressions and an expensive general one for the rest.

For scale: the interpreter ran a benchmark about 45 times slower than
`icont` (icont 0.12 s, interpreter 5.3 s), roughly 0.4 µs per node and
11 µs per procedure call.  That is Icon interpreting Icon, so it says
little about what Go could do.


## 6. Semantic traps found along the way

Each of these was either a bug found in Jcon or a place where the first
attempt in the interpreter was wrong.  All were confirmed against
`icont` 9.5.25a.

- **A suspended variable stays a variable.**  With `suspend t[k]` in
  `p`, `every p() := 0` assigns to the table.  Jcon dereferenced these
  for 25 years (`test/suspvar.icn` now covers it).
- **`next` in the control expression** of `every` or `suspend` fails
  that expression (`test/nextctl.icn`).
- **`break`/`next` inside `create`** aimed at a loop outside the create
  is a compile-time error.
- **`initial`** behaves as the first expression of the body and counts
  as done once entered, even if a return, fail or suspend leaves it
  early.
- **Running off the end of a procedure** is an implicit `fail`.
- **Reversible swap `<->`** undoes in order and stops at the first
  failure.
- **`!t` and `key(t)`** generate in the same order.  **`?t`** does not
  follow that order; it walks the hash chains.
- **`to`** at the limits of machine integers misbehaves in Icon itself
  (`test/toby`), so "matches icont" is not always the right goal.
- **Real literals** must keep every digit, and a literal continued
  across lines must be reassembled correctly.
- **Keyword results** differ in kind: some are constants, some
  variables, some fail, some generate.  ast_sem knows the classic ones;
  a back end must supply the rest.
- **An invocation with omitted arguments** still needs variables for the
  missing parameters, and a record constructor accepts fewer arguments
  than fields.


## 7. Questions a design discussion should start with

These are the ones the Jcon work makes unavoidable.  They are listed in
the order in which an answer constrains the others.

1. **Compile to Go source, or interpret?**  And from the tree or from
   the IR?  Jcon compiles from the IR to class files.  Generated Go has
   to be compiled by `go build`, which changes what "running an Icon
   program" means compared with `jcont`.
2. **How is a suspended generator represented?**  The candidates are a
   closure that returns the next result, an explicit state machine (the
   IR is already one), Go 1.23 range-over-func iterators, or a
   goroutine per generator with channels.  Sites and Cuts were designed
   so that any of these could fit: a site is where the state lives and a
   Cut is where it can be dropped.  Goroutines are the easy answer and
   very likely the slow one; that should be measured, not assumed.
3. **How is failure represented?**  Jcon uses null.  Go offers a second
   return value, a sentinel, or a nil interface.  It is on the hottest
   path there is.
4. **How is a value represented?**  One interface with a concrete type
   per Icon type (as Jcon's class hierarchy), or a tagged struct that
   keeps small integers unboxed.  This fixes the cost of arithmetic.
5. **How is a variable represented**, given the five kinds in section 5
   and the late, non-uniform dereferencing?
6. **Co-expressions.**  Goroutines are the natural fit, and here they
   are probably right, but `create` copies locals and refresh (`^`)
   needs the original values, which is why the interpreter left refresh
   out.
7. **Strings and csets.**  Icon strings are 8-bit and immutable with
   cheap substrings; Go strings are byte sequences with the same
   property, which is a better fit than Java gave Jcon.  A cset is 256
   bits.
8. **Integers.**  Machine integers that overflow into `math/big`.
9. **What is the test of correctness?**  See below.


## 8. How Jcon was verified, and what gocon can reuse

- `../jcon/test` has about 100 programs with expected output (`.std`),
  some with input (`.dat`).  A few outputs are Jcon's, not Icon's (the
  test README says so), so `icont` is the arbiter when they differ.
  These programs are the obvious first target: `../jcon/interp/test/runtest`
  lists the 60 that an implementation with no linking, graphics or
  error conversion can pass.
- The Icon program library (<https://github.com/gtownsend/icon>, not
  included) gives 956 files for checking a translator without running
  anything.  Treat it as untrusted data: translate and read it, do not
  execute it.
- Every change to the translator in 2026 was held to: the test suite in
  three modes, identical generated code over the library where the
  change was not meant to alter code, and the two IR checkers reporting
  no rule broken.  That discipline found real bugs each time and is
  worth keeping.

If gocon needs the IR or the tree to say something they do not, the
change is made in `../jcon/tran`, behind that same verification, and the
format's revision is raised.


## 9. Practical notes

- To run `bin/jtran` directly (not through `bin/jcont`), export
  `BLKSIZE`, `STRSIZE` and `COEXPSIZE` first, as `jcont` does.
- The tool chain used: Icon 9.5.25a (`icont`), Java 27, macOS.
- Both repositories follow the same git rules: work on `agent-work`,
  no history rewriting, no pushing.
