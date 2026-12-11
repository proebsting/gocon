package run

import (
	"fmt"
	"slices"
	"strings"

	"gocon/rt"
)

// The traceback of a run-time error, as Icon's interpreter writes it:
// the calls under way, the oldest first, each with the values its
// parameters have now and the line it was called from, and then the
// operation that went wrong, with its operands.  (This is package seq's.)

// calledFrom is the instruction that is calling into the run-time
// system, and its frame, in case the run-time system calls a procedure
// of the program, as "p ! l" does: the procedure's caller.
var calledFrom struct {
	f  *Frame
	in *Insn
}

// traceback returns the traceback of an error in f, at the instruction
// in; operation says whether the operation is shown.
func (f *Frame) traceback(in *Insn, operation bool) string {
	var lines []string
	for g := f; g != nil; g = g.caller {
		line := g.image()
		if g.caller != nil {
			line += fmt.Sprintf(" from line %d in %s", g.from.Line, g.from.File)
		}
		lines = append(lines, line)
	}
	slices.Reverse(lines)
	if op := f.operation(in); operation && op != "" {
		lines = append(lines, fmt.Sprintf("%s from line %d in %s", op, in.Line, in.File))
	}
	return "\nTraceback:\n" + strings.Join(lines, "\n")
}

// image returns the call as text: the procedure and the values of its
// parameters.
func (f *Frame) image() string {
	args := make([]string, f.P.Params)
	for i := range args {
		args[i] = rt.TraceImage(f.Vars[i])
	}
	return f.P.Name + "(" + strings.Join(args, ",") + ")"
}

// takesVar has the operators that are given a variable as it is, and
// not its value, which the traceback shows so.
var takesVar = map[string]bool{
	":=2": true, ":=:2": true, "<-2": true, "<->2": true, "[]2": true, "[:]3": true,
	"[+:]3": true, "[-:]3": true, "?1": true, "!1": true,
}

// operation returns the operation of the instruction in, with its
// operands, which are still in the temporaries.
func (f *Frame) operation(in *Insn) string {
	operand := func(k int, raw bool) string {
		v := f.T[in.Args[k]]
		if !raw {
			v = rt.Deref(v)
		}
		return rt.TraceImage(v)
	}
	switch in.Op {
	case "":
		return ""
	case "call":
		args := make([]rt.V, len(in.Args)-1)
		for i, a := range in.Args[1:] {
			args[i] = rt.Deref(f.T[a])
		}
		return call(rt.Deref(f.T[in.Args[0]]), args)
	case "field":
		return fmt.Sprintf("{%s . field}", operand(0, false))
	}
	key := fmt.Sprint(in.Op, len(in.Args))
	raw := takesVar[key]
	switch key {
	case "[]2":
		return fmt.Sprintf("{%s[%s]}", operand(0, true), operand(1, false))
	case "[:]3", "[+:]3", "[-:]3":
		return fmt.Sprintf("{%s[%s%s%s]}", operand(0, true), operand(1, false), in.Op[1:len(in.Op)-1], operand(2, false))
	case "...3":
		return fmt.Sprintf("{%s to %s by %s}", operand(0, false), operand(1, false), operand(2, false))
	case "@2": // (c, v) in the IR: what is sent as it is, and the co-expression as a value
		return fmt.Sprintf("{%s @ %s}", operand(1, true), operand(0, false))
	case "!2": // f ! l: the function as it is, if l has no elements to give
		if rt.StringOf(rt.Type(rt.Deref(f.T[in.Args[1]]))) == "list" {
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
	switch len(in.Args) {
	case 1:
		return fmt.Sprintf("{%s%s}", in.Op, operand(0, raw))
	case 2:
		return fmt.Sprintf("{%s %s %s}", operand(0, raw), in.Op, operand(1, false))
	}
	return ""
}

// call returns the call of f with the arguments, as the traceback shows
// it.  A function of Icon's that has a fixed number of parameters is
// shown with that many arguments, as Icon shows it: those it was not
// given are null, and those beyond them are not shown.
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
// the caller then writes a line with trace.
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
func trace(level int, at *Insn, what string) {
	rt.Flush(rt.Output) // so that what the program wrote before is before
	file, line := "", 0
	if at != nil {
		file, line = at.File, at.Line
	}
	if len(file) > 13 {
		file = file[len(file)-13:]
	}
	rt.Write(rt.Errout, rt.Str(fmt.Sprintf("%-13s: %4d  %s%s", file, line, strings.Repeat("| ", level), what)))
}

// resumedAt is the ResumeSite that last resumed an invocation, where
// "p resumed" is traced.
var resumedAt *Insn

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
	in   *Insn
	proc string
}

// serial returns the serial number of the co-expression c.
func serial(c rt.V) int {
	n, _ := rt.Serial(c)
	i, _ := rt.AsInt(n)
	return i
}
