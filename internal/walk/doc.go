// Package walk is an interpreter of Icon that evaluates a program's
// syntax tree directly.  It is written to be read: a reference for what
// each expression of Icon means, as gocon carries it out.  Where being
// plain and being fast differ, it is plain.
//
// # The tree
//
// The tree is icon-in-icon's, as package front gets it from the source (icon-in-icon's
// translator runs in this process; nothing outside Go is needed).  Load
// makes an expression (expr) of each node: a literal becomes its value,
// an identifier its variable, an operator the function of the run-time
// system that does it.  The run-time system (package rt) is gocon's,
// which its compiler and its other interpreters use too, unchanged.
//
// # Results
//
// An expression of Icon has any number of results, and the code that
// uses one of them can ask for the next: that is backtracking, or
// goal-directed evaluation.  Here every expression is evaluated by
//
//	eval(f *frame, yield func(rt.V) bool) bool
//
// which calls yield with each result in turn, as an iter.Seq of Go does.
// What uses the result is in yield, and asks for the next by returning
// true.  So x + y is
//
//	left.eval(f, func(x rt.V) bool {
//		return right.eval(f, func(y rt.V) bool {
//			return yield(x + y)
//		})
//	})
//
// and if what follows fails, y is resumed, and then x: the nesting of
// the calls is the order of backtracking.  An alternation, e1 | e2, is
// e1's results and then e2's; a generator of the run-time system, such
// as i to j, is an iter.Seq, whose results are passed on.
//
// eval returns false to say "stop": the yield it was given returned
// false, or an exit is under way (below).  An expression whose results
// are all used returns true.
//
// A bounded expression (a statement, or the condition of an if) is
// evaluated for its first result only: its yield takes the result and
// returns false.
//
// # Exits
//
// break, next, return, fail and suspend leave the expressions they are
// in.  Each notes what it does in the frame (frame.exit) and returns
// false; every eval passes the false on, without evaluating more, until
// the loop or the call that the exit is for takes it.  "break e" is so
// evaluated by the loop it leaves, whose results are then e's.
//
// suspend gives its result to the call's caller by calling the yield
// that the call was given.  The caller's code runs inside that call,
// with the procedure waiting on Go's stack, and returns true if it
// wants the next result.
//
// # Variables
//
// An identifier's result is its variable, not its value: an operator
// fetches the values of its operands when it is applied, which is when
// Icon fetches them (x + (x := 5) is 10).  A local variable is in the
// frame of its call, and a global or static one is the same variable
// for every call.
//
// # The rest
//
// A scan, s ? e, puts &subject and &pos aside and back as control
// leaves it and comes back (expr.go).  A co-expression has a frame of
// its own, with copies of the variables, and the run-time system runs
// it in a goroutine (coexp.go).  A run-time error is noted where it
// arose, with a traceback, as Icon writes it, or made a failure if
// &error says so (call.go and trace.go); &trace is as Icon's.
//
// It differs from Icon in this: for "f ! l" a traceback and &trace give
// the line of the "!", where Icon gives the line of what came before it.
// It has no extensions (such as graphics).
//
// It is not part of gocon's distribution: walkrun runs a program with
// it.
package walk
