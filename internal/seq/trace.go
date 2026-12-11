package seq

import (
	"fmt"
	"slices"
	"strings"

	"gocon/rt"
)

// The traceback of a run-time error, as Icon's interpreter writes it:
// the calls under way, the oldest first, each with the values its
// parameters have now and the line it was called from, and then the
// operation that went wrong, with its operands.

// calledFrom is the instruction that is calling into the run-time
// system, and its frame, in case the run-time system calls a procedure
// of the program, as "p ! l" does: the procedure's caller.
var calledFrom struct {
	f  *frame
	in *insn
}

// traceback returns the traceback of an error in f, at the instruction
// in; operation says whether the operation is shown.
func (f *frame) traceback(in *insn, operation bool) string {
	var lines []string
	for g := f; g != nil; g = g.caller {
		line := g.image()
		if g.caller != nil {
			line += fmt.Sprintf(" from line %d in %s", g.from.line, g.from.file)
		}
		lines = append(lines, line)
	}
	slices.Reverse(lines)
	if op := f.operation(in); operation && op != "" {
		lines = append(lines, fmt.Sprintf("%s from line %d in %s", op, in.line, in.file))
	}
	return "\nTraceback:\n" + strings.Join(lines, "\n")
}

// image returns the call as text: the procedure and the values of its
// parameters.
func (f *frame) image() string {
	args := make([]string, f.p.nparams)
	for i := range args {
		args[i] = rt.TraceImage(f.vars[i])
	}
	return f.p.name + "(" + strings.Join(args, ",") + ")"
}

// takesVar has the operators that are given a variable as it is, and
// not its value, which the traceback shows so.
var takesVar = map[string]bool{
	":=2": true, ":=:2": true, "<-2": true, "<->2": true, "[]2": true, "[:]3": true,
	"[+:]3": true, "[-:]3": true, "?1": true, "!1": true,
}

// operation returns the operation of the instruction in, with its
// operands, which are still in the temporaries.
func (f *frame) operation(in *insn) string {
	operand := func(k int, raw bool) string {
		v := f.t[in.args[k]]
		if !raw {
			v = rt.Deref(v)
		}
		return rt.TraceImage(v)
	}
	switch in.op {
	case opCall:
		args := make([]rt.V, len(in.args)-1)
		for i, a := range in.args[1:] {
			args[i] = rt.Deref(f.t[a])
		}
		return call(rt.Deref(f.t[in.args[0]]), args)
	case opField:
		return fmt.Sprintf("{%s . field}", operand(0, false))
	case opMatch:
		return fmt.Sprintf("{=%s}", operand(0, false))
	}
	if in.name == "" || in.op == opField {
		return "" // not an operator
	}
	key := fmt.Sprint(in.name, len(in.args))
	raw := takesVar[key]
	switch key {
	case "[]2":
		return fmt.Sprintf("{%s[%s]}", operand(0, true), operand(1, false))
	case "[:]3", "[+:]3", "[-:]3":
		return fmt.Sprintf("{%s[%s%s%s]}", operand(0, true), operand(1, false), in.name[1:len(in.name)-1], operand(2, false))
	case "...3":
		return fmt.Sprintf("{%s to %s by %s}", operand(0, false), operand(1, false), operand(2, false))
	case "@2": // (c, v) in the IR: what is sent as it is, and the co-expression as a value
		return fmt.Sprintf("{%s @ %s}", operand(1, true), operand(0, false))
	case "!2": // f ! l: the function as it is, if l has no elements to give
		if rt.StringOf(rt.Type(rt.Deref(f.t[in.args[1]]))) == "list" {
			return operand(0, false) + " ! " + operand(1, false)
		}
		return operand(0, true) + " ! " + operand(1, false)
	case ":?2":
		return fmt.Sprintf("{%s ? ..}", operand(1, false))
	case "#1":
		return fmt.Sprintf(`{.. \ %s}`, operand(0, false))
	case "&2":
		return ""
	}
	switch len(in.args) {
	case 1:
		return fmt.Sprintf("{%s%s}", in.name, operand(0, raw))
	case 2:
		return fmt.Sprintf("{%s %s %s}", operand(0, raw), in.name, operand(1, false))
	}
	return ""
}

// call returns the call of f with the arguments, as the traceback shows
// it.  A function of Icon's that has a fixed number of parameters is
// shown with that many arguments, as Icon shows it: those it was not
// given are null, and those beyond them are not shown.  (This is as
// package interp does it.)
func call(f rt.V, args []rt.V) string {
	name := rt.TraceImage(f)
	if rt.StringOf(rt.Type(f)) == "procedure" {
		if p, _ := rt.Callee(f, len(args)); strings.HasPrefix(name, "function ") && p.Arity() >= 0 {
			fitted := make([]rt.V, p.Arity())
			for i := range fitted {
				fitted[i] = rt.Null
			}
			copy(fitted, args)
			args = fitted
		}
		name = strings.Fields(name)[1] // its image is "function tab" or "procedure p"
	}
	shown := make([]string, len(args))
	for i, a := range args {
		shown[i] = rt.TraceImage(a)
	}
	return name + "(" + strings.Join(shown, ",") + ")"
}

// ---- &trace

// tracing reports whether &trace is not zero, and if so counts it down:
// the caller then writes a line with trace.  (This is as package interp
// does it.)
func tracing() bool {
	n, _ := rt.AsInt(rt.Trace)
	if n == 0 {
		return false
	}
	rt.Trace = rt.Int(n - 1)
	return true
}

// trace writes a line for &trace: where the program is, which is the
// instruction at, a bar for each of the level calls under way, and what
// happened.
func trace(level int, at *insn, what string) {
	rt.Flush(rt.Output) // so that what the program wrote before is before
	file, line := "", 0
	if at != nil {
		file, line = at.file, at.line
	}
	if len(file) > 13 {
		file = file[len(file)-13:]
	}
	rt.Write(rt.Errout, rt.Str(fmt.Sprintf("%-13s: %4d  %s%s", file, line, strings.Repeat("| ", level), what)))
}

// resumedAt is the ResumeSite that last resumed an invocation, where
// "p resumed" is traced.
var resumedAt *insn

// coName returns the name of the co-expression c, which is its image
// less the count of its results.
func coName(c rt.V) string {
	name, _, _ := strings.Cut(rt.Image(c), "(")
	return name
}

// failedAt has where each co-expression failed for the last time, if
// &trace was on then: one that is activated after that fails without
// running, and that failure is traced as the last was, as in Icon.
var failedAt = map[int]failure{}

type failure struct {
	in   *insn
	proc string
}

// serial returns the serial number of the co-expression c.
func serial(c rt.V) int {
	n, _ := rt.Serial(c)
	i, _ := rt.AsInt(n)
	return i
}
