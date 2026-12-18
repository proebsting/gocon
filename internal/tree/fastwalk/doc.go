// Package fastwalk is an interpreter of Icon that evaluates a program's
// syntax tree, as package walk does, but made fast: to compare with
// gocon's other interpreters, and with other ways to interpret Icon.
//
// It began as a copy of walk, whose package comment describes the
// design: every expression has eval(f, yield), which calls yield with
// each result, so that backtracking is the nesting of Go calls, and
// break, next, return, fail and suspend are exits noted in the frame.
// That holds here.  What is added is for speed, and nearly all of it is
// to allocate less: a closure that is given to eval is allocated on the
// heap, and so was most of walk's time.
//
//   - Singles (single.go).  Most expressions have one result at most: a
//     literal, a variable, x + 1, a[i] := 0.  The builder makes an
//     operation whose operands are singles a single itself, whose method
//     value gives its result with no yield and no closure.  An
//     operation, assignment or call with some single operands evaluates
//     those directly, and makes closures only for the others.  A call
//     whose arguments are singles is evaluated directly too, if what it
//     calls turns out, when it is called, to have one result at most:
//     a procedure with no suspend, or a function, operator or record
//     constructor that rt.Proc.Single says has one (oneOf, in single.go).
//   - Calls.  A procedure that has no suspend has one result at most;
//     its call gives that to the caller's yield when the call is over,
//     and the procedure never has the yield.  Frames are used again, and
//     a frame has a collector for the first result of an expression
//     (first), so that a statement makes no closure.  The arguments of a
//     call, and the operands of an operation, are on a stack in the
//     frame, padded to the arity of a function of the run-time system,
//     not in slices made for them (call.go, push).
//   - Functions.  A function that has one result at most is given the
//     collector, not a loop over its results; find and upto are stepped
//     through (rt.Stepper); tab, move and =s are done in place, putting
//     &pos back if they are resumed (match).
//   - Values.  x[i], x[i:j], r.f, !x and ?x give a variable, which the
//     run-time system allocates.  Where only the value is wanted, and
//     it is fetched at once (nothing that could change it is evaluated
//     before the operation that uses it), the value is had instead (see
//     builder.operands).  The rule is that by which icon-in-icon's IR generator
//     sets "rval" on a Var.
//
// What it writes, tracing and errors included, is what walk writes.  It
// is not part of gocon's distribution: fastwalkrun runs a program with
// it.
package fastwalk
