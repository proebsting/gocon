// Package irgo compiles a program from icon-in-icon's intermediate
// representation (IR) to Go.  It is written to be read, as a reference
// for compiling the IR; package fastirgo is the one made fast.
//
// The IR is what "iconf -fd -i" writes, as JSON: the IR with
// sites, joins and flags, which icon-in-icon's own back end lowers first (see
// tran/ir.icn in icon-in-icon's repository).  irgo compiles it as package seq
// interprets it, and the Go it writes is, for each procedure, seq's
// interpreter loop with the decoding gone:
//
//	func code_fib(f *run.Frame, pc, level int) run.Sig {
//		...
//		for {
//			switch pc {
//			case 9: // operator <(tmp1, tmp2), else a_Ident_8_start
//				f.At = 9
//				if a, b := run.Deref(t[1]), run.Deref(t[2]); !rt.Lt(a, b) {
//					pc = 13
//					continue
//				}
//				fallthrough
//			case 10: // tmp1 := n
//				...
//
// Each instruction is a case, numbered as the instructions of the
// procedure are, one after another, which goes on with the next by
// falling through and elsewhere by setting pc.  The temporaries are
// t[1], t[2] and so on, as the IR numbers them; the locals are v, the
// statics s and the globals g.  An operator is its function in package
// rt; f.At is set first, so that an error can say where it was.
//
// An invocation that may be resumed is given to the frame (f.Invoke,
// f.Call), which runs the code that uses each result by calling the
// procedure's code again, at the instruction after the invocation; that
// run ends at the site's ResumeSite, or a Cut, or the end of the call.
// This, and the rest of what seq's interpreter does besides decoding
// (frames, co-expressions, tracebacks and &trace), is package run, which
// the Go imports.
//
// The Go is package main, and imports gocon/rt and
// gocon/internal/ir/irgo/run, so it must be built inside gocon's module.
// irgo is not part of gocon's distribution; the command irgo writes the
// Go of a program.
package irgo
