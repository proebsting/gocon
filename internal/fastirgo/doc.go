// Package fastirgo compiles a program from icon-in-icon's intermediate
// representation (IR) to Go, as package irgo does, but made fast: to
// compare with gocon's other ways of running a program.
//
// Where irgo calls a procedure's code again, nested, for each result of
// an invocation that may be resumed, fastirgo writes the Go that Icon's
// goal-directed evaluation would be written in by hand: a generator
// takes a function to call with each result (a yield), and what uses a
// result is the body of that function, a closure.
//
//   - A procedure is a Go function, code_X(f, yield), where yield is
//     the consumer of its results, which its caller gave.  Every result
//     goes through yield: suspend is a call of yield, and return is a
//     call of yield after which the call is over.  The function returns
//     nothing.  Its instructions are labeled, and a jump is a goto.
//   - An invocation that may be resumed is given a closure, the consumer
//     of its results, that holds the code from it on: to its
//     ResumeSite, which returns true to ask for the next result, or to
//     a Cut, which returns false to stop the generator, and then goes
//     on where the Cut goes.  Every result arrives at the closure's
//     beginning, since in the IR every result of a site goes to the
//     same temporary and the same code.
//   - A call of a procedure of the program, named by a global that is
//     never changed, calls it directly (proc_X.Each), not through what
//     the variable holds.  Which code a
//     closure holds is found from the IR's Cuts and joins
//     (functions.go): a Cut ends a site, and since what waits to be
//     resumed nests, each instruction is in exactly one function.
//   - A join is a local function, named as the IR names it (join1),
//     which each Deliver calls, the mirror of a generator's consumer:
//     it is given the value delivered, which every way to each Deliver
//     sets last in the same temporary, and its ResumeJoin returns true,
//     for the Deliver to go on where it resumes.
//   - A co-expression's code is a function given to run.Create, with
//     copies of the variables it sees.
//   - Icon's locals and the IR's temporaries are Go variables, declared
//     in the function that uses them or, if more than one does, in the
//     procedure's, where the closures share them.  The locals stay in
//     the frame in a program that may call display, variable or name,
//     or use &dump; the parameters always do, for a traceback.
//   - A site that has one result at most, or little state, is resumed in
//     place, with no closure, and goes on in the same function: a call
//     of a procedure that cannot suspend, of a record constructor or of
//     a function of one result (each named by a global that is never
//     changed); an operator of one result; tab, move and =s, which put
//     &pos back; x <- v, which puts x's value back; and find and upto,
//     which keep their stepper.
//   - Operations that may fail with an error are written so that they
//     can fail only in a program that mentions &error.
//   - The operands of a call, and of an instruction that may fail with
//     an error, are put in the frame first, where a traceback finds
//     them; the arithmetic does that itself, on its slow path.
//
// It writes what irgo writes.  It is not part of gocon's distribution;
// the command fastirgo writes the Go of a program.
package fastirgo
