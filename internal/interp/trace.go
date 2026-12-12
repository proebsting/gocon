package interp

import (
	"fmt"
	"strings"

	"gocon/rt"
)

// What the machine says of the program: the lines of &trace, and the
// traceback of a run-time error.  Both are as Icon's interpreter writes
// them.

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

// trace writes a line for &trace: where the program is, a bar for each
// of the level calls under way, and what happened.
func (m *machine) trace(level int, what string) { traceAt(m.file, m.line, level, what) }

// traceAt writes a line for &trace, of the place file and line.
func traceAt(file string, line, level int, what string) {
	rt.Flush(rt.Output) // so that what the program wrote before is before
	if len(file) > 13 {
		file = file[len(file)-13:]
	}
	rt.Write(rt.Errout, rt.Str(fmt.Sprintf("%-13s: %4d  %s%s", file, line, strings.Repeat("| ", level), what)))
}

// A failure is where a co-expression failed, which it keeps (see
// rt.SetNote): Icon traces each later activation of it as a failure
// there, but at the &level of the activation.
type failure struct {
	file string
	line int
	proc string
}

// image returns the call as text: the procedure and the values of its
// parameters.
func (f *frame) image() string {
	args := make([]string, f.proc.nparams)
	for i := range args {
		args[i] = rt.TraceImage(f.vars[i])
	}
	return f.proc.name + "(" + strings.Join(args, ",") + ")"
}

// coName returns the name of the co-expression c, which is its image
// less the count of its results.
func coName(c rt.V) string {
	name, _, _ := strings.Cut(rt.Image(c), "(")
	return name
}

// where says where the program is, as the message of a run-time error
// does.
func (m *machine) where() string { return fmt.Sprintf("File %s; Line %d", m.file, m.line) }

// traceback returns the calls under way, the oldest first, and then, if
// operation is true, the operation that the machine was carrying out,
// which is the one that went wrong.
func (m *machine) traceback(operation bool) string {
	var lines []string
	for fr := m.fr; fr != nil && fr.proc.entry != 0; fr = fr.caller {
		line := fr.image()
		if fr.caller != nil && fr.caller.proc.entry != 0 {
			line += fmt.Sprintf(" from line %d in %s", fr.line, fr.file)
		}
		lines = append(lines, line)
	}
	for i, j := 0, len(lines)-1; i < j; i, j = i+1, j-1 {
		lines[i], lines[j] = lines[j], lines[i]
	}
	if op := m.operation(); operation && op != "" {
		lines = append(lines, fmt.Sprintf("%s from line %d in %s", op, m.line, m.file))
	}
	return "\nTraceback:\n" + strings.Join(lines, "\n")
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

// The operators as the program writes them.
var (
	binaryOps = map[op]string{
		opPlus: "+", opMinus: "-", opMult: "*", opDiv: "/", opMod: "%", opPower: "^", opCat: "||",
		opLconcat: "|||", opDiff: "--", opInter: "**", opUnions: "++", opNumlt: "<", opNumle: "<=",
		opNumgt: ">", opNumge: ">=", opNumeq: "=", opNumne: "~=", opLexlt: "<<", opLexle: "<<=",
		opLexgt: ">>", opLexge: ">>=", opLexeq: "==", opLexne: "~==", opEqv: "===", opNeqv: "~===",
		opAsgn: ":=", opSwap: ":=:", opRasgn: "<-", opRswap: "<->", opCoact: "@",
	}
	unaryOps = map[op]string{
		opNeg: "-", opNumber: "+", opSize: "*", opCompl: "~", opValue: ".", opRefresh: "^",
		opNonnull: `\`, opNull: "/", opRandom: "?", opBang: "!", opTabmat: "=",
	}
	// those that are given a variable as it is, and not its value
	takesVar = map[op]bool{
		opAsgn: true, opSwap: true, opRasgn: true, opRswap: true, opSubsc: true,
		opSubscValue: true, opSect: true, opRandom: true, opBang: true,
	}
)

// operation returns the operation that the machine was carrying out,
// with its operands, which are still on the stack.
func (m *machine) operation() string {
	in := m.p.code[m.pc-1]
	n := len(m.stack)
	operand := func(k int) string { // the k'th from the top
		if k > n {
			return "?"
		}
		v := m.stack[n-k]
		if !takesVar[in.op] {
			v = rt.Deref(v)
		}
		return rt.TraceImage(v)
	}
	switch in.op {
	case opInvoke:
		if in.n >= 0 {
			k := in.n
			if k+1 > n {
				return ""
			}
			return call(rt.Deref(m.stack[n-k-1]), m.stack[n-k:])
		}
		// f ! l: if its elements are on the stack, the call was under way
		a := m.applied
		if a.n < 0 {
			return rt.TraceImage(m.stack[n-2]) + " ! " + rt.TraceImage(m.stack[n-1])
		}
		return rt.TraceImage(rt.Deref(m.stack[n-a.n-1])) + " ! " + rt.TraceImage(a.list)
	case opCoact: // what is sent as it is, and the co-expression as a value
		return fmt.Sprintf("{%s @ %s}", rt.TraceImage(m.stack[n-2]), rt.TraceImage(rt.Deref(m.stack[n-1])))
	case opSubsc, opSubscValue:
		return fmt.Sprintf("{%s[%s]}", operand(2), operand(1))
	case opSect:
		return fmt.Sprintf("{%s[%s:%s]}", operand(3), operand(2), operand(1))
	case opToby:
		return fmt.Sprintf("{%s to %s by %s}", operand(3), operand(2), operand(1))
	case opField, opFieldValue:
		return fmt.Sprintf("{%s . field}", operand(1))
	case opBscan:
		return fmt.Sprintf("{%s ? ..}", operand(1))
	case opLimit:
		return fmt.Sprintf(`{.. \ %s}`, operand(1))
	}
	if s, ok := binaryOps[in.op]; ok {
		return fmt.Sprintf("{%s %s %s}", operand(2), s, operand(1))
	}
	if s, ok := unaryOps[in.op]; ok {
		return fmt.Sprintf("{%s%s}", s, operand(1))
	}
	return ""
}
