// Package seq is an interpreter of icon-in-icon's intermediate representation
// (IR), in which every operation that can have more than one result is
// a sequence in the shape of Go's iter.Seq: it is given a function,
// yield, that it calls with each result, and it stops when yield returns
// false.  The design is Jcon's: see proto/seq/DESIGN.md in Jcon's
// repository.
//
// The IR is what "iconf -fd -i" writes, as JSON (-fd, so that it has the
// failure labels that &error needs).  A procedure is a set of
// chunks of instructions, and an invocation that may be resumed is
// named by a site, which a later ResumeSite resumes.  Here the code that
// uses a result of such an invocation runs inside its yield: the
// interpreter calls itself (run) for it, and that run ends when the
// code comes to the ResumeSite of its site, when yield returns true and
// the invocation goes on, or to a Cut that names its site, when yield
// returns false and the invocation is abandoned.  So what is waiting to
// be resumed is always on Go's stack, and nothing else keeps it.
//
// The values, the operators and the functions are those of gocon's
// run-time system (package rt), as they are for gocon's other
// interpreter (package interp) and for the Go that gocon translates a
// program to.
//
// The traceback of a run-time error, and what &trace writes, are Icon's
// (trace.go), but that for "f ! l" they give the line of the "!", where
// Icon gives the line of what came before it.
//
// This is an experiment, to see how fast such an interpreter is; it is
// not part of gocon's distribution.  It has no extensions (such as
// graphics), and there is no command to translate a program to the IR
// but icon-in-icon's: seqrun runs what iconf writes.  doc/FINDINGS.md has what
// it showed, and FRONTEND.md what it would like of icon-in-icon's IR.
package seq
