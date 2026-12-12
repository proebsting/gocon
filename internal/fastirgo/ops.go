package fastirgo

import (
	"fmt"
	"strconv"
)

// What each operator is in Go.  The operands are temporaries, which may
// hold variables: an operator that wants a value dereferences its
// operand when it is carried out, as Icon does.  rval says that only the
// value of the result is wanted, so that an operator that could give a
// variable (x[i], !x and the like) need not.
//
// An operator is one of these kinds:
//
//	value   an expression that always has a result
//	maybe   an expression that has a result and whether there is one
//	test    a test, expr (or its negation, if not), whose result is
//	        result: a comparison of a and b (ab gives them), or a test of
//	        a variable, whose result is it
//	do      a statement, expr, after which the result is result
//	gen     an expression that is a sequence of results (iter.Seq)
//	assign  x := v
//	match   =s, whose operand is expr
//	toby    i to j by k, whose operands are expr
type operator struct {
	kind   string
	expr   string
	ab     string  // of a comparison: the operands, which the test and the result name a and b
	not    bool    // of a test: it succeeds if expr is false
	result string  // of a test or a do
	first  firstIs // of a test or a do: whether the result is the first operand

	value  bool // its result is a value, never a variable
	spills bool // it puts its operands in the frame itself, if it fails with an error
	pure   bool // it only gives a value: it cannot raise an error
}

// op returns the operator name of arity operands, args being the
// temporaries, for the instruction k; tmp gives the Go of a temporary,
// and valueOf the Go of its value (see procedure.t and procedure.value).
func op(name string, arity int, rval bool, args []int, k int, tmp, valueOf func(t int) string) (operator, error) {
	r := func(i int) string { return tmp(args[i]) }     // as it is
	d := func(i int) string { return valueOf(args[i]) } // its value
	value := func(f string, operands ...string) operator {
		return operator{kind: "value", expr: call(f, operands...), value: true}
	}
	maybe := func(f string, operands ...string) operator {
		return operator{kind: "maybe", expr: call(f, operands...)}
	}
	gen := func(f string, operands ...string) operator { return operator{kind: "gen", expr: call(f, operands...)} }

	switch fmt.Sprint(name, arity) {
	case "-1":
		return value("rt.Neg", d(0)), nil
	case "+1":
		return value("rt.Num", d(0)), nil
	case "*1":
		return value("rt.Size", d(0)), nil
	case "~1":
		return value("rt.Compl", d(0)), nil
	case "^1":
		return value("rt.Refresh", d(0)), nil
	case ".1":
		return value("run.Deref", r(0)), nil
	case "/1":
		return operator{kind: "test", expr: call("run.IsNull", r(0)), result: r(0), first: asIs}, nil
	case `\1`:
		return operator{kind: "test", expr: call("run.IsNull", r(0)), not: true, result: r(0), first: asIs}, nil
	case "?1":
		if rval {
			return maybe("rt.Rand", d(0)), nil
		}
		return maybe("rt.RandOf", r(0)), nil
	case "@1":
		return maybe("f.Activate", d(0)), nil
	case "#1": // the limit of a limitation
		return operator{kind: "do", expr: call("run.CheckLimit", d(0)), result: d(0), first: itsValue}, nil
	case "!1":
		if rval {
			return gen("rt.Bang", d(0)), nil
		}
		return gen("rt.BangOf", r(0)), nil
	case "=1": // done in place, as tab and move are (see run.Frame.Match)
		return operator{kind: "match", expr: d(0)}, nil

	case "&2": // (where &error is not to make errors failures)
		return operator{kind: "value", expr: r(1), pure: true}, nil
	case ":=2":
		return operator{kind: "assign"}, nil
	case ":=:2":
		return operator{kind: "test", expr: call("rt.Swap", r(0), r(1)), result: r(0), first: asIs}, nil
	case "<-2":
		return gen("run.RevAssign", r(0), d(1)), nil
	case "<->2":
		return gen("rt.RevSwap", r(0), r(1)), nil
	case "[]2":
		if rval {
			return maybe("rt.Index", d(0), d(1)), nil
		}
		return maybe("rt.IndexOf", r(0), d(1)), nil
	case ":?2": // the beginning of a scan
		return operator{kind: "do", expr: call("rt.SetSubject", d(1)), result: "rt.SubjectVar"}, nil
	case "@2": // v @ c, which is (c, v) in the IR
		return maybe("f.Coact", strconv.Itoa(k), r(0), r(1)), nil
	case "!2":
		return gen("rt.Apply", d(0), d(1)), nil

	case "...3":
		return operator{kind: "toby", expr: d(0) + ", " + d(1) + ", " + d(2)}, nil
	case "[:]3":
		if rval {
			return maybe("rt.Section", d(0), d(1), d(2)), nil
		}
		return maybe("rt.SectionOf", r(0), d(1), d(2)), nil
	case "[+:]3":
		if rval {
			return maybe("rt.SectionLen", d(0), d(1), d(2)), nil
		}
		return maybe("rt.SectionLenOf", r(0), d(1), d(2)), nil
	case "[-:]3":
		if rval {
			return maybe("rt.SectionLen", d(0), d(1), call("rt.Neg", d(2))), nil
		}
		return maybe("rt.SectionLenOf", r(0), d(1), call("rt.Neg", d(2))), nil
	}
	if arity == 2 {
		if v, ok := values2[name]; ok {
			if v.frame {
				return operator{kind: "value", expr: call(v.f, "f", d(0), d(1)), value: true, spills: true}, nil
			}
			return value(v.f, d(0), d(1)), nil
		}
		if c, ok := comparisons[name]; ok {
			return operator{kind: "test", expr: call(c.test, "a", "b"), ab: d(0) + ", " + d(1), result: c.result, value: true}, nil
		}
	}
	return operator{}, fmt.Errorf("no operator %s of %d operands", name, arity)
}

// firstIs says whether an operator's result is its first operand: as it
// is, or its value.
type firstIs int

const (
	notFirst firstIs = iota
	asIs
	itsValue
)

// call returns the Go of a call of f with the operands.
func call(f string, operands ...string) string {
	s := f + "("
	for i, o := range operands {
		if i > 0 {
			s += ", "
		}
		s += o
	}
	return s + ")"
}

// the operators of two values that always have a result: the function,
// and whether it is given the frame, to put its operands in for a
// traceback (as the arithmetic, which is done in place, does)
var values2 = map[string]struct {
	f     string
	frame bool
}{
	"+": {"run.Add", true}, "-": {"run.Sub", true}, "*": {"run.Mul", true}, "/": {"run.Div", true},
	"%": {"run.Mod", true}, "^": {"rt.Pow", false},
	"||": {"rt.Cat", false}, "|||": {"rt.LCat", false}, "++": {"rt.Union", false},
	"--": {"rt.Diff", false}, "**": {"rt.Inter", false},
}

// the comparisons: the test, and the result, which is the right operand
// b, perhaps converted
var comparisons = map[string]struct{ test, result string }{
	"<": {"rt.Lt", "rt.Coerced(a, b)"}, "<=": {"rt.Le", "rt.Coerced(a, b)"},
	">": {"rt.Gt", "rt.Coerced(a, b)"}, ">=": {"rt.Ge", "rt.Coerced(a, b)"},
	"=": {"rt.Eq", "rt.Coerced(a, b)"}, "~=": {"rt.Ne", "rt.Coerced(a, b)"},
	"<<": {"rt.SLt", "rt.StrOf(b)"}, "<<=": {"rt.SLe", "rt.StrOf(b)"},
	">>": {"rt.SGt", "rt.StrOf(b)"}, ">>=": {"rt.SGe", "rt.StrOf(b)"},
	"==": {"rt.SEq", "rt.StrOf(b)"}, "~==": {"rt.SNe", "rt.StrOf(b)"},
	"===": {"rt.Same", "b"}, "~===": {"rt.Differ", "b"},
}

// keyword returns the keyword &name, at line of file, as an operator: a
// value, one that may fail, a sequence, or "fail", which always fails.
func keyword(name, file string, line int, extension bool) operator {
	value := func(expr string) operator { return operator{kind: "value", expr: expr, pure: true} }
	if extension {
		return operator{kind: "maybe", expr: call("run.Keyword", strconv.Quote(name))}
	}
	switch name {
	case "line":
		return value(fmt.Sprintf("rt.Int(%d)", line))
	case "file":
		return value(call("rt.Str", strconv.Quote(file)))
	case "level":
		return value("rt.Int(rt.Level)")
	}
	if expr, ok := keywords[name]; ok {
		return value(expr)
	}
	if expr, ok := generators[name]; ok {
		return operator{kind: "gen", expr: expr}
	}
	return operator{kind: "fail"} // &fail, and &interval, &x and the rest, for want of a window
}

// the keywords that have one value, a variable or not
var keywords = map[string]string{
	"null": "rt.Null", "digits": "rt.Digits", "lcase": "rt.Lcase", "ucase": "rt.Ucase",
	"letters": "rt.Letters", "ascii": "rt.Ascii", "cset": "rt.AllChars",
	"e": "rt.E", "pi": "rt.Pi", "phi": "rt.Phi",
	"input": "rt.Input", "output": "rt.Output", "errout": "rt.Errout",
	"main": "rt.MainCo", "version": "rt.Version",
	"lpress": "rt.Int(-1)", "mpress": "rt.Int(-2)", "rpress": "rt.Int(-3)", "lrelease": "rt.Int(-4)",
	"mrelease": "rt.Int(-5)", "rrelease": "rt.Int(-6)", "ldrag": "rt.Int(-7)", "mdrag": "rt.Int(-8)",
	"rdrag": "rt.Int(-9)", "resize": "rt.Int(-10)",

	"pos": "rt.PosVar", "subject": "rt.SubjectVar", "random": "rt.RandomVar", "trace": "rt.TraceVar",
	"error": "rt.ErrorsVar", "dump": "rt.DumpVar", "progname": "rt.PrognameVar",

	"current": "rt.Current()", "source": "rt.Source()", "time": "rt.Time()", "date": "rt.Date()",
	"clock": "rt.Clock()", "dateline": "rt.Dateline()", "host": "rt.Host()",
}

// the keywords that generate
var generators = map[string]string{
	"features": "rt.Features()", "collections": "rt.Collections()", "regions": "rt.Regions()",
	"storage": "rt.Storage()", "allocated": "rt.Allocated()", "errornumber": "rt.ErrorNumber()",
	"errortext": "rt.ErrorText()", "errorvalue": "rt.ErrorValue()",
}
