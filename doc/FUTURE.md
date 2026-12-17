# Possible future work

Ideas that have been looked at but not begun.  Each says what it would
be for, what already fits, and what stands in the way.

## Mixing interpreted ucode and translated Go in one program

**What it would be for.**  A library, such as the IPL, could be
translated to Go once and built into `goconx`, so that `link` reaches
compiled code while the program itself stays ucode.  It would also give
gocon a portable counterpart of `loadfunc`, without C.

**What already fits.**

- Both sides use the same values (`rt.V`): tables, csets, records and
  co-expressions are the same Go objects either way.
- Procedures on both sides are `*rt.Proc`.  The interpreter's own carry
  an `impl` (`rt/proc.go`); any other `rt.Proc` it calls as it calls a
  built-in function (`internal/ucode/goconx/call.go`).  So ucode could call a
  translated procedure given to it as an `rt.Proc`.
- Translated code calls a procedure value it does not know through
  `rt.Call`, so it could call an interpreted procedure given to it as a
  value.
- `&subject`, `&pos`, `&trace`, `&level`, files and run-time errors live
  in `rt`, and so would be shared.
- `rt.Proc` already turns one way of producing results into the other
  (`Single`, `Stepper`), so generators should work across the boundary,
  at some cost when the interpreter's are driven from Go.

**What stands in the way.**

1. *Globals and linking.*  A translated program's globals are Go
   variables (`var g rt.V`), and a call of a known procedure is a direct
   Go call (`f(x)`, giving `(rt.V, bool)`).  The interpreter's globals
   are in its own table (`p.globals`, `internal/ucode/goconx/link.go`).  The
   translated side would have to export its globals as `*rt.V` and its
   procedures as `rt.Proc` values, and the interpreter's linker would
   resolve against that table the names ucode does not define.  Where
   ucode can assign to a global procedure, translated code would have to
   call through the variable, as it already does for procedures the
   program assigns to (`rt.Reassigned`).
2. *Loading.*  Go cannot reasonably load compiled code into a running
   program: the `plugin` package is Unix-only and needs exactly the same
   toolchain and dependencies.  So the translated modules would be built
   into a `goconx` binary, which then loads ucode, as `rt/embed.go`
   already does for whole programs.
3. *Tracebacks and tracing.*  Translated code keeps its record of calls
   with `rt.Begin` and `rt.Leave`; the interpreter keeps its own frame
   stack.  The two would have to be joined so that a traceback and
   `&trace` read correctly across the boundary.

**A first step.**  Item 1 in one direction: a `goconx` built with some
translated modules in it, whose linker satisfies `link` from them.
