package fastwalk

import (
	"fmt"
	"iter"

	"gocon/rt"
)

// The operators, which are those of the run-time system.  Each is given
// its operands as they are, which may be variables, and those that want
// values dereference them, when the operation is done, as Icon does.  A
// few give a variable: x[i], !x and ?x give the element, and /x and \x
// give x itself.

// unaryOps has the operators of one operand that have one result at
// most.
var unaryOps = map[string]func(x rt.V) (rt.V, bool){
	"-": value(rt.Neg),
	"+": value(rt.Num),
	"*": value(rt.Size),
	"~": value(rt.Compl),
	"^": value(rt.Refresh),
	".": value(func(x rt.V) rt.V { return x }),
	"/": func(x rt.V) (rt.V, bool) { return x, rt.Deref(x).IsNull() },
	`\`: func(x rt.V) (rt.V, bool) { return x, !rt.Deref(x).IsNull() },
	"?": rt.RandOf,
}

// unaryGens has the operators of one operand that are generators.
var unaryGens = map[string]func(x rt.V) iter.Seq[rt.V]{
	"!": rt.BangOf,
	"=": func(x rt.V) iter.Seq[rt.V] { return rt.TabMatchGen(rt.Deref(x)) },
}

// binaryOps has the operators of two operands that have one result at
// most.  The comparisons' result is the right operand, which a numeric
// comparison converts to a number.
var binaryOps = map[string]func(x, y rt.V) (rt.V, bool){
	"+":   value2(rt.Add),
	"-":   value2(rt.Sub),
	"*":   value2(rt.Mul),
	"/":   value2(rt.Div),
	"%":   value2(rt.Mod),
	"^":   value2(rt.Pow),
	"||":  value2(rt.Cat),
	"|||": value2(rt.LCat),
	"++":  value2(rt.Union),
	"--":  value2(rt.Diff),
	"**":  value2(rt.Inter),

	"<":    compare(rt.Lt, rt.Coerced),
	"<=":   compare(rt.Le, rt.Coerced),
	">":    compare(rt.Gt, rt.Coerced),
	">=":   compare(rt.Ge, rt.Coerced),
	"=":    compare(rt.Eq, rt.Coerced),
	"~=":   compare(rt.Ne, rt.Coerced),
	"<<":   compare(rt.SLt, strOf),
	"<<=":  compare(rt.SLe, strOf),
	">>":   compare(rt.SGt, strOf),
	">>=":  compare(rt.SGe, strOf),
	"==":   compare(rt.SEq, strOf),
	"~==":  compare(rt.SNe, strOf),
	"===":  compare(rt.Same, right),
	"~===": compare(rt.Differ, right),

	"[]":  func(x, i rt.V) (rt.V, bool) { return rt.IndexOf(x, rt.Deref(i)) },
	":=:": func(x, y rt.V) (rt.V, bool) { return x, rt.Swap(x, y) },
}

// binaryGens has the operators of two operands that are generators: the
// reversible assignment and exchange, which undo themselves if they are
// resumed, and f ! l, which calls f with the elements of l.
var binaryGens = map[string]func(x, y rt.V) iter.Seq[rt.V]{
	"<-":  func(x, y rt.V) iter.Seq[rt.V] { return rt.RevAssign(x, rt.Deref(y)) },
	"<->": rt.RevSwap,
	"!":   func(f, l rt.V) iter.Seq[rt.V] { return rt.Apply(rt.Deref(f), rt.Deref(l)) },
}

// sections has x[i:j], x[i+:n] and x[i-:n].
var sections = map[string]func(x, i, j rt.V) (rt.V, bool){
	"[:]":  rt.SectionOf,
	"[+:]": rt.SectionLenOf,
	"[-:]": func(x, i, n rt.V) (rt.V, bool) { return rt.SectionLenOf(x, i, rt.Neg(n)) },
}

// The operators that give a variable have forms that give its value,
// which are cheaper, for where only the value is wanted, and it is
// fetched at once (see builder.operands).
var (
	indexValue = func(x, i rt.V) (rt.V, bool) { return rt.Index(rt.Deref(x), rt.Deref(i)) }

	sectionValues = map[string]func(x, i, j rt.V) (rt.V, bool){
		"[:]":  func(x, i, j rt.V) (rt.V, bool) { return rt.Section(rt.Deref(x), i, j) },
		"[+:]": func(x, i, n rt.V) (rt.V, bool) { return rt.SectionLen(rt.Deref(x), i, n) },
		"[-:]": func(x, i, n rt.V) (rt.V, bool) { return rt.SectionLen(rt.Deref(x), i, rt.Neg(n)) },
	}
)

// value makes f, a function of a value that always has a result, an
// operator.
func value(f func(rt.V) rt.V) func(x rt.V) (rt.V, bool) {
	return func(x rt.V) (rt.V, bool) { return f(rt.Deref(x)), true }
}

func value2(f func(x, y rt.V) rt.V) func(x, y rt.V) (rt.V, bool) {
	return func(x, y rt.V) (rt.V, bool) { return f(rt.Deref(x), rt.Deref(y)), true }
}

// compare makes a comparison an operator, whose result is result(x, y).
func compare(test func(x, y rt.V) bool, result func(x, y rt.V) rt.V) func(x, y rt.V) (rt.V, bool) {
	return func(x, y rt.V) (rt.V, bool) {
		x, y = rt.Deref(x), rt.Deref(y)
		if !test(x, y) {
			return rt.Null, false
		}
		return result(x, y), true
	}
}

func strOf(x, y rt.V) rt.V { return rt.StrOf(y) }
func right(x, y rt.V) rt.V { return y }

// ---- showing an operation, for a traceback

// takesVar has the operators whose first operand is shown as it is, a
// variable if it is one, since the operator is given it so.
var takesVar = map[string]bool{
	":=": true, ":=:": true, "<-": true, "<->": true, "[]": true, "[:]": true,
	"[+:]": true, "[-:]": true, "?": true, "!": true, "@": true,
}

// showOp shows the operator name with its operands, as Icon's traceback
// shows the operation that a run-time error was in.
func showOp(name string, operands ...rt.V) string {
	show := func(i int) string {
		v := operands[i]
		if i > 0 || !takesVar[name] {
			v = rt.Deref(v)
		}
		return rt.TraceImage(v)
	}
	switch {
	case name == "[]":
		return fmt.Sprintf("{%s[%s]}", show(0), show(1))
	case len(operands) == 3 && name == "to":
		return fmt.Sprintf("{%s to %s by %s}", show(0), show(1), show(2))
	case len(operands) == 3: // a section
		return fmt.Sprintf("{%s[%s%s%s]}", show(0), show(1), name[1:len(name)-1], show(2))
	case name == "!" && len(operands) == 2: // f ! l
		if rt.StringOf(rt.Type(rt.Deref(operands[1]))) == "list" {
			return rt.TraceImage(rt.Deref(operands[0])) + " ! " + show(1)
		}
		return show(0) + " ! " + show(1)
	case len(operands) == 1:
		return fmt.Sprintf("{%s%s}", name, show(0))
	}
	return fmt.Sprintf("{%s %s %s}", show(0), name, show(1))
}

// shower returns a function that shows the operator name with its
// operands.
func shower(name string) func(operands ...rt.V) string {
	return func(operands ...rt.V) string { return showOp(name, operands...) }
}

// showCall shows the call of f with args, as the traceback does.  A
// function of Icon's that has a fixed number of parameters is shown with
// that many arguments, as Icon shows it: those it was not given are
// null, and those beyond them are not shown.
func showCall(f rt.V, args []rt.V) string {
	name := rt.TraceImage(f)
	if rt.StringOf(rt.Type(f)) == "procedure" {
		p, _ := rt.Callee(f, len(args))
		if _, ours := p.Impl().(*proc); !ours && p.Arity() >= 0 {
			fitted := make([]rt.V, p.Arity())
			copy(fitted, args)
			args = fitted
		}
		name = p.Name()
	}
	s := name + "("
	for i, a := range args {
		if i > 0 {
			s += ","
		}
		s += rt.TraceImage(a)
	}
	return s + ")"
}

// ---- keywords

// keyword returns the expression &name, at line in file.
func keyword(name, file string, line int) expr {
	now := func(f func() rt.V) expr {
		return &operation{op: func([]rt.V) (rt.V, bool) { return f(), true }}
	}
	gen := func(f func() iter.Seq[rt.V]) expr {
		return &generator{op: func([]rt.V) iter.Seq[rt.V] { return f() }}
	}
	if v, ok := constKeywords[name]; ok {
		return &constant{v}
	}
	if rt.HasKeyword(name) { // an extension's
		return &operation{op: func([]rt.V) (rt.V, bool) {
			v, ok, _ := rt.Keyword(name)
			return v, ok
		}}
	}
	switch name {
	case "pos":
		return &constant{rt.PosVar}
	case "subject":
		return &constant{rt.SubjectVar}
	case "random":
		return &constant{rt.RandomVar}
	case "trace":
		return &constant{rt.TraceVar}
	case "error":
		return &constant{rt.ErrorsVar}
	case "dump":
		return &constant{rt.DumpVar}
	case "progname":
		return &constant{rt.PrognameVar}
	case "line":
		return &constant{rt.Int(line)}
	case "file":
		return &constant{rt.Str(file)}
	case "current":
		return now(rt.Current)
	case "source":
		return now(rt.Source)
	case "level":
		return now(func() rt.V { return rt.Int(rt.Level) })
	case "time":
		return now(rt.Time)
	case "date":
		return now(rt.Date)
	case "clock":
		return now(rt.Clock)
	case "dateline":
		return now(rt.Dateline)
	case "host":
		return now(rt.Host)
	case "features":
		return gen(rt.Features)
	case "collections":
		return gen(rt.Collections)
	case "regions":
		return gen(rt.Regions)
	case "storage":
		return gen(rt.Storage)
	case "allocated":
		return gen(rt.Allocated)
	case "errornumber":
		return gen(rt.ErrorNumber)
	case "errortext":
		return gen(rt.ErrorText)
	case "errorvalue":
		return gen(rt.ErrorValue)
	}
	return failure{} // &fail, and those of graphics where there is no window
}

// constKeywords are the keywords whose value never changes.
var constKeywords = map[string]rt.V{
	"null": rt.Null, "digits": rt.Digits, "lcase": rt.Lcase, "ucase": rt.Ucase, "letters": rt.Letters,
	"ascii": rt.Ascii, "cset": rt.AllChars, "e": rt.E, "pi": rt.Pi, "phi": rt.Phi,
	"input": rt.Input, "output": rt.Output, "errout": rt.Errout, "main": rt.MainCo, "version": rt.Version,
	"lpress": rt.Int(-1), "mpress": rt.Int(-2), "rpress": rt.Int(-3), "lrelease": rt.Int(-4),
	"mrelease": rt.Int(-5), "rrelease": rt.Int(-6), "ldrag": rt.Int(-7), "mdrag": rt.Int(-8),
	"rdrag": rt.Int(-9), "resize": rt.Int(-10),
}
