// Package fastirgo compiles a program from Jcon's intermediate
// representation (IR) to Go, as package irgo does, but made fast: to
// compare with gocon's other ways of running a program.
//
// It began as a copy of irgo, whose package comment describes the Go it
// writes.  What is added is for speed:
//
//   - A procedure's code is a run of labeled instructions, and a jump
//     whose target is known is a goto.  A switch on pc, at the top, is
//     only for going to an instruction found as the code runs: where a
//     call, a run for a result, or a co-expression begins, where a join
//     goes on, where a nested invocation leaves the code to go on, and
//     where an error that &error makes a failure goes.
//   - A temporary is held in a Go variable when it is surely set, in
//     the present run of the code, wherever it is read.  The operands of
//     a call, and of an instruction that may fail with an error, are put
//     in the frame first, where the support code and a traceback find
//     them; the arithmetic does that itself, on its slow path.
//   - The run-time support (package run) is tuned as package seq is:
//     frames are used again, each with a record for each site; the
//     arguments of a function are padded in place to its arity; a
//     procedure that cannot suspend is called directly; and tab, move
//     and =s are done in place.
//   - A site whose generator has little state is resumed without
//     nesting (run.ResumeSite): i to j by k of small integers keeps a
//     counter, find and upto their stepper, and tab, move and =s the
//     &pos to put back, and ResumeSite gives the next result, or fails,
//     and goes on in the same run of the code.  Since sites nest, when
//     one is resumed whatever was invoked after it is over.
//   - The compiler knows, within a chunk, which temporaries hold a value
//     and which hold a named variable (procedure.known), and so reads
//     and assigns such a variable directly, with no dereference.
//   - A call's function and arguments are put where Call takes them by
//     the code, which knows which need no dereference.
//   - Arithmetic on small integers is done where Go can inline it.
//   - A frame that is used again keeps its old temporaries, since the
//     code writes each before it reads it.
//
// It writes what irgo writes.  It is not part of gocon's distribution;
// the command fastirgo writes the Go of a program.
package fastirgo
