package seq

import (
	"fmt"
	"iter"

	"gocon/rt"
)

// The operators.  The operands are as the IR has them, so that some may
// be variables; an operator that wants values dereferences them.  rval
// says that only the value of the result is wanted, so that an operator
// that could give a variable need not.
//
// One that has a result at most is simple; one that may have more is a
// sequence.
func operator(in *insn, name string, arity int, rval bool) error {
	in.op = opSimple
	key := fmt.Sprint(name, arity)
	in.values = dereferences[key] || rval && dereferencesRval[key]
	d := rt.Deref
	switch arity {
	case 1:
		switch name {
		case "-":
			in.simple = value1(rt.Neg)
		case "+":
			in.simple = value1(rt.Num)
		case "*":
			in.simple = value1(rt.Size)
		case "~":
			in.simple = value1(rt.Compl)
		case "^":
			in.simple = value1(rt.Refresh)
		case ".":
			in.simple = value1(func(v rt.V) rt.V { return v })
		case "/": // /x is x, a variable if x is one
			in.simple = func(a []rt.V) (rt.V, bool) { return a[0], d(a[0]).IsNull() }
		case `\`:
			in.simple = func(a []rt.V) (rt.V, bool) { return a[0], !d(a[0]).IsNull() }
		case "?":
			if rval {
				in.simple = func(a []rt.V) (rt.V, bool) { return rt.Rand(d(a[0])) }
			} else {
				in.simple = func(a []rt.V) (rt.V, bool) { return rt.RandOf(a[0]) }
			}
		case "@":
			in.simple = func(a []rt.V) (rt.V, bool) { return rt.Activate(d(a[0])) }
		case "#": // the limit of a limitation
			in.simple = func(a []rt.V) (rt.V, bool) {
				v := d(a[0])
				if rt.IntOf(v) < 0 {
					rt.Runerr(rt.Int(205), v)
				}
				return v, true
			}
		case "!":
			in.op = opGen
			if rval {
				in.gen = func(a []rt.V) iter.Seq[rt.V] { return rt.Bang(d(a[0])) }
			} else {
				in.gen = func(a []rt.V) iter.Seq[rt.V] { return rt.BangOf(a[0]) }
			}
		case "=":
			in.op = opGen
			in.gen = func(a []rt.V) iter.Seq[rt.V] { return rt.TabMatchGen(d(a[0])) }
		default:
			return fmt.Errorf("no operator %s of one operand", name)
		}
	case 2:
		if f, ok := values2[name]; ok {
			in.op, in.binary = opBinary, f
			break
		}
		if t, ok := tests[name]; ok {
			in.op, in.compare = opCompare, t
			break
		}
		switch name {
		case "&": // (where &error is not to make errors failures)
			in.simple = func(a []rt.V) (rt.V, bool) { return a[1], true }
		case ":=":
			in.op = opAssignOp
		case ":=:":
			in.simple = func(a []rt.V) (rt.V, bool) { return a[0], rt.Swap(a[0], a[1]) }
		case "<-":
			in.op = opGen
			in.gen = func(a []rt.V) iter.Seq[rt.V] { return revAssign(a[0], d(a[1])) }
		case "<->":
			in.op = opGen
			in.gen = func(a []rt.V) iter.Seq[rt.V] { return rt.RevSwap(a[0], a[1]) }
		case "[]":
			if rval {
				in.simple = func(a []rt.V) (rt.V, bool) { return rt.Index(d(a[0]), d(a[1])) }
			} else {
				in.simple = func(a []rt.V) (rt.V, bool) { return rt.IndexOf(a[0], d(a[1])) }
			}
		case ":?": // the beginning of a scan: &subject := s
			in.simple = func(a []rt.V) (rt.V, bool) { rt.SetSubject(d(a[1])); return rt.SubjectVar, true }
		case "@":
			in.simple = func(a []rt.V) (rt.V, bool) { return rt.Transmit(d(a[1]), d(a[0])) } // (c, v): v @ c
		case "!":
			in.op = opGen
			in.gen = func(a []rt.V) iter.Seq[rt.V] { return rt.Apply(d(a[0]), d(a[1])) }
		default:
			return fmt.Errorf("no operator %s of two operands", name)
		}
	case 3:
		switch name {
		case "...":
			in.op = opGen
			in.gen = func(a []rt.V) iter.Seq[rt.V] { return rt.ToBy(d(a[0]), d(a[1]), d(a[2])) }
		case "[:]":
			if rval {
				in.simple = func(a []rt.V) (rt.V, bool) { return rt.Section(d(a[0]), d(a[1]), d(a[2])) }
			} else {
				in.simple = func(a []rt.V) (rt.V, bool) { return rt.SectionOf(a[0], d(a[1]), d(a[2])) }
			}
		case "[+:]":
			if rval {
				in.simple = func(a []rt.V) (rt.V, bool) { return rt.SectionLen(d(a[0]), d(a[1]), d(a[2])) }
			} else {
				in.simple = func(a []rt.V) (rt.V, bool) { return rt.SectionLenOf(a[0], d(a[1]), d(a[2])) }
			}
		case "[-:]":
			if rval {
				in.simple = func(a []rt.V) (rt.V, bool) { return rt.SectionLen(d(a[0]), d(a[1]), rt.Neg(d(a[2]))) }
			} else {
				in.simple = func(a []rt.V) (rt.V, bool) { return rt.SectionLenOf(a[0], d(a[1]), rt.Neg(d(a[2]))) }
			}
		default:
			return fmt.Errorf("no operator %s of three operands", name)
		}
	default:
		return fmt.Errorf("no operator %s of %d operands", name, arity)
	}
	return nil
}

// the operators that dereference all their operands, and those that do
// if rval is set
var (
	dereferences = map[string]bool{"-1": true, "+1": true, "*1": true, "~1": true, "^1": true,
		".1": true, "@1": true, "#1": true, "=1": true, "...3": true, "@2": true, "!2": true}
	dereferencesRval = map[string]bool{"?1": true, "!1": true, "[]2": true, "[:]3": true,
		"[+:]3": true, "[-:]3": true}
)

func value1(f func(rt.V) rt.V) func([]rt.V) (rt.V, bool) {
	return func(a []rt.V) (rt.V, bool) { return f(rt.Deref(a[0])), true }
}

// the operators of two values that always have a result
var values2 = map[string]func(a, b rt.V) rt.V{
	"+": rt.Add, "-": rt.Sub, "*": rt.Mul, "/": rt.Div, "%": rt.Mod, "^": rt.Pow,
	"||": rt.Cat, "|||": rt.LCat, "++": rt.Union, "--": rt.Diff, "**": rt.Inter,
}

// the comparisons, whose result is the right operand, perhaps converted
type comparison struct {
	test   func(a, b rt.V) bool
	result func(a, b rt.V) rt.V
}

var tests = func() map[string]comparison {
	str := func(a, b rt.V) rt.V { return rt.StrOf(b) }
	same := func(a, b rt.V) rt.V { return b }
	return map[string]comparison{
		"<": {rt.Lt, rt.Coerced}, "<=": {rt.Le, rt.Coerced}, ">": {rt.Gt, rt.Coerced},
		">=": {rt.Ge, rt.Coerced}, "=": {rt.Eq, rt.Coerced}, "~=": {rt.Ne, rt.Coerced},
		"<<": {rt.SLt, str}, "<<=": {rt.SLe, str}, ">>": {rt.SGt, str}, ">>=": {rt.SGe, str},
		"==": {rt.SEq, str}, "~==": {rt.SNe, str},
		"===": {rt.Same, same}, "~===": {rt.Differ, same},
	}
}()

// revAssign is x <- v, which gives x its value back if it is resumed.
func revAssign(x, v rt.V) iter.Seq[rt.V] {
	return func(yield func(rt.V) bool) {
		old := rt.Deref(x)
		if rt.Assign(x, v) && yield(x) {
			rt.Assign(x, old)
		}
	}
}

// keyword makes in the keyword &name: a constant, or an operation of no
// operands.
func (p *Program) keyword(in *insn, name string) {
	in.op = opSimple
	is := func(v rt.V) { in.simple = func([]rt.V) (rt.V, bool) { return v, true } }
	now := func(f func() rt.V) { in.simple = func([]rt.V) (rt.V, bool) { return f(), true } }
	gen := func(f func() iter.Seq[rt.V]) {
		in.op, in.gen = opGen, func([]rt.V) iter.Seq[rt.V] { return f() }
	}
	if rt.HasKeyword(name) {
		in.simple = func([]rt.V) (rt.V, bool) {
			v, ok, _ := rt.Keyword(name)
			return v, ok
		}
		return
	}
	if v, ok := constKeywords[name]; ok {
		in.op, in.val = opConst, v
		return
	}
	switch name {
	case "pos":
		is(rt.PosVar)
	case "subject":
		is(rt.SubjectVar)
	case "random":
		is(rt.RandomVar)
	case "trace":
		is(rt.TraceVar)
	case "error":
		is(rt.ErrorsVar)
	case "dump":
		is(rt.DumpVar)
	case "progname":
		is(rt.PrognameVar)
	case "line":
		in.op, in.val = opConst, rt.Int(in.line)
	case "file":
		in.op, in.val = opConst, rt.Str(in.file)
	case "current":
		now(rt.Current)
	case "source":
		now(rt.Source)
	case "level":
		now(func() rt.V { return rt.Int(rt.Level) })
	case "time":
		now(rt.Time)
	case "date":
		now(rt.Date)
	case "clock":
		now(rt.Clock)
	case "dateline":
		now(rt.Dateline)
	case "host":
		now(rt.Host)
	case "features":
		gen(rt.Features)
	case "collections":
		gen(rt.Collections)
	case "regions":
		gen(rt.Regions)
	case "storage":
		gen(rt.Storage)
	case "allocated":
		gen(rt.Allocated)
	case "errornumber":
		gen(rt.ErrorNumber)
	case "errortext":
		gen(rt.ErrorText)
	case "errorvalue":
		gen(rt.ErrorValue)
	case "fail":
		in.simple = func([]rt.V) (rt.V, bool) { return rt.Null, false }
	default: // (&interval, &x and the rest, for want of a window)
		in.simple = func([]rt.V) (rt.V, bool) { return rt.Null, false }
	}
}

// constKeywords are the keywords that are the same value all through.
var constKeywords = map[string]rt.V{
	"null": rt.Null, "digits": rt.Digits, "lcase": rt.Lcase, "ucase": rt.Ucase, "letters": rt.Letters,
	"ascii": rt.Ascii, "cset": rt.AllChars, "e": rt.E, "pi": rt.Pi, "phi": rt.Phi,
	"input": rt.Input, "output": rt.Output, "errout": rt.Errout, "main": rt.MainCo, "version": rt.Version,
	"lpress": rt.Int(-1), "mpress": rt.Int(-2), "rpress": rt.Int(-3), "lrelease": rt.Int(-4),
	"mrelease": rt.Int(-5), "rrelease": rt.Int(-6), "ldrag": rt.Int(-7), "mdrag": rt.Int(-8),
	"rdrag": rt.Int(-9), "resize": rt.Int(-10),
}
