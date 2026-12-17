package rt

import (
	"iter"
	"maps"
	"math"
	"math/big"
	"slices"
)

// A Proc is a procedure, function or record constructor as a value.
//
// A program calls its procedures and the functions directly, by name.
// A Proc is what it has when it uses one as a value, and it is called
// with Call, which takes the arguments as a slice and gives the results
// as a sequence, whatever the procedure is.
type Proc struct {
	name  string
	kind  string // "procedure", "function" or "record constructor"
	arity int    // the number of parameters; -n if the n'th takes all the rest
	call  func(args []V) iter.Seq[V]
	impl  any // what an interpreter has for it: see NewProcOf

	// It is given its arguments as variables, as name(v) is.  Others
	// are given their values.
	variables bool

	// what Single and Stepper found
	classified, single bool
	stepper            func(args []V) func() (V, bool)
}

// procs has the procedures of the program that proc(s) and a call of a
// string can find.
var procs = map[string]*Proc{}

// NewProc makes the value of a procedure of the program.  call is given
// as many arguments as the procedure has parameters.
func NewProc(name string, arity int, call func(args []V) iter.Seq[V]) V {
	p := &Proc{name: name, kind: "procedure", arity: arity, call: call}
	procs[name] = p
	return procV(p)
}

// vars has the variables of the procedures that the program assigns to:
// the name then means whatever the variable has.
var vars = map[string]*V{}

// Reassigned says that the program assigns to the procedure called name,
// whose variable is p.
func Reassigned(name string, p *V) { vars[name] = p }

// current returns the procedure that name means now.
func current(name string) (*Proc, bool) {
	if v, ok := vars[name]; ok {
		return v.proc(), v.k == kProc
	}
	if p, ok := procs[name]; ok {
		return p, true
	}
	if t, ok := recordTypes[name]; ok {
		return Constructor(t).proc(), true
	}
	return nil, false
}

// Result is the result sequence of a procedure that does not suspend:
// the value it returned, or nothing if it failed.
func Result(v V, ok bool) iter.Seq[V] {
	return func(yield func(V) bool) {
		if ok {
			yield(v)
		}
	}
}

func one(v V) iter.Seq[V] { return Result(v, true) }

// Constructor is the record constructor of t as a value.
func Constructor(t *RecordType) V {
	if t.proc == nil {
		t.proc = &Proc{name: t.Name, kind: "record constructor", arity: len(t.Fields), call: func(a []V) iter.Seq[V] {
			return one(NewRecord(t, a...))
		}}
	}
	return procV(t.proc)
}

// Func is the function called name as a value.
func Func(name string) V {
	if f, ok := funcs[name]; ok {
		return procV(f)
	}
	panic("gocon: no function " + name)
}

// fit makes args the length that p takes.
func (p *Proc) fit(args []V) []V {
	if p.arity < 0 {
		return atLeast(args, -p.arity-1)
	}
	if len(args) == p.arity {
		return args
	}
	out := make([]V, p.arity)
	copy(out, args)
	return out
}

// callable returns what a call of f with n arguments calls: a Proc, or
// an integer for mutual evaluation.
func callable(f V, n int) (*Proc, int) {
	switch f.k {
	case kProc:
		return f.proc(), 0
	case kInt:
		return nil, f.n
	case kStr:
		if i, ok := number(f); ok && i.k == kInt {
			return nil, i.n
		}
		if p, ok := named(f.str(), n); ok {
			return p, 0
		}
	}
	fail(106, "procedure or integer expected", f)
	return nil, 0
}

// named finds the procedure, function or operator of n operands that
// the string s names.
func named(s string, n int) (*Proc, bool) {
	if p, ok := current(s); ok {
		return p, true
	}
	if p, ok := funcs[s]; ok {
		return p, true
	}
	if p, ok := operators[opKey{s, n}]; ok {
		return p, true
	}
	return nil, false
}

// Call is f(args...) where f is not the name of a procedure or function:
// it is a value, which may also be an integer, selecting an argument, or
// a string that names a procedure.
//
// The arguments may be variables, since what is called may be name or
// an assignment: see Proc.variables.
func Call(f V, args ...V) iter.Seq[V] {
	p, i := callable(f, len(args))
	return called(p, i, args)
}

// CallNamed is Call where the first argument is a variable that the
// program calls name: if what is called is name(v), that is its result.
func CallNamed(f V, name string, args ...V) iter.Seq[V] {
	p, i := callable(f, len(args))
	if p != nil && p == funcs["name"] {
		return one(Str(name))
	}
	return called(p, i, args)
}

// called is the call of p, or if p is nil the i'th argument, with args.
func called(p *Proc, i int, args []V) iter.Seq[V] {
	if p == nil || !p.variables {
		for k, a := range args {
			if a.k == kVar {
				args[k] = Deref(a)
			}
		}
	}
	if p != nil {
		return p.call(p.fit(args))
	}
	// i(e1, e2, ...) is the i'th argument
	return func(yield func(V) bool) {
		if i < 0 {
			i += len(args) + 1
		}
		if i >= 1 && i <= len(args) {
			yield(args[i-1])
		}
	}
}

// Apply is "f ! l": f called with the elements of the list l, or the
// fields of the record l.
func Apply(f, l V) iter.Seq[V] { return Call(f, Elements(l)...) }

// ProcOf is proc(x, i).
func ProcOf(x, i V) (V, bool) {
	if x.k == kProc {
		return x, true
	}
	if x.k != kStr {
		return Null, false
	}
	s := x.str()
	n := 1
	if !i.IsNull() {
		n = toInt(i)
	}
	if p, ok := current(s); ok && n != 0 {
		return procV(p), true // proc(s, 0) is the function, whatever the program declares
	}
	if p, ok := operators[opKey{s, n}]; ok {
		return procV(p), true
	}
	if p, ok := funcs[s]; ok {
		return procV(p), true
	}
	return Null, false
}

// ArgsOf is args(p).
func ArgsOf(p V) V {
	if p.k != kProc {
		fail(106, "procedure or integer expected", p)
	}
	return Int(p.proc().arity)
}

// ---- the functions and operators as values

var funcs = map[string]*Proc{}

type opKey struct {
	name string
	n    int
}

var operators = map[opKey]*Proc{}

func function(name string, arity int, call func(a []V) iter.Seq[V]) {
	funcs[name] = &Proc{name: name, kind: "function", arity: arity, call: call}
}

// atLeast makes a at least n long.
func atLeast(a []V, n int) []V {
	for len(a) < n {
		a = append(a, Null)
	}
	return a
}

func v1(f func(V) V) func([]V) iter.Seq[V] { return func(a []V) iter.Seq[V] { return one(f(a[0])) } }
func v2(f func(V, V) V) func([]V) iter.Seq[V] {
	return func(a []V) iter.Seq[V] { return one(f(a[0], a[1])) }
}
func v3(f func(V, V, V) V) func([]V) iter.Seq[V] {
	return func(a []V) iter.Seq[V] { return one(f(a[0], a[1], a[2])) }
}
func vn(f func(...V) V) func([]V) iter.Seq[V] { return func(a []V) iter.Seq[V] { return one(f(a...)) } }
func v1n(f func(V, ...V) V) func([]V) iter.Seq[V] {
	return func(a []V) iter.Seq[V] { a = atLeast(a, 1); return one(f(a[0], a[1:]...)) }
}
func m1(f func(V) (V, bool)) func([]V) iter.Seq[V] {
	return func(a []V) iter.Seq[V] { return Result(f(a[0])) }
}
func m2(f func(V, V) (V, bool)) func([]V) iter.Seq[V] {
	return func(a []V) iter.Seq[V] { return Result(f(a[0], a[1])) }
}
func m1n(f func(V, ...V) (V, bool)) func([]V) iter.Seq[V] {
	return func(a []V) iter.Seq[V] { a = atLeast(a, 1); return Result(f(a[0], a[1:]...)) }
}
func g1(f func(V) iter.Seq[V]) func([]V) iter.Seq[V] {
	return func(a []V) iter.Seq[V] { return f(a[0]) }
}
func g2(f func(V, V) iter.Seq[V]) func([]V) iter.Seq[V] {
	return func(a []V) iter.Seq[V] { return f(a[0], a[1]) }
}
func g1n(f func(V, ...V) iter.Seq[V]) func([]V) iter.Seq[V] {
	return func(a []V) iter.Seq[V] { a = atLeast(a, 1); return f(a[0], a[1:]...) }
}

// test makes a comparison an operator: its result is the right operand.
func test(f func(V, V) bool, conv func(V, V) V) func([]V) iter.Seq[V] {
	return func(a []V) iter.Seq[V] { return Result(conv(a[0], a[1]), f(a[0], a[1])) }
}

func init() {
	function("write", -1, vn(Write))
	function("writes", -1, vn(Writes))
	function("stop", -1, vn(Stop))
	function("read", 1, m1(Read))
	function("reads", 2, m2(Reads))
	function("open", 2, m1n(Open)) // -3 with an extension's mode: see openArity
	function("close", 1, v1(Close))
	function("flush", 1, v1(Flush))
	function("seek", 2, m2(Seek))
	function("where", 1, m1(Where))
	function("remove", 1, m1(Remove))
	function("rename", 2, m2(Rename))
	function("getenv", 1, m1(Getenv))
	function("chdir", 1, m1(Chdir))
	function("getch", 0, func(a []V) iter.Seq[V] { return Result(Getch()) })
	function("getche", 0, func(a []V) iter.Seq[V] { return Result(Getche()) })
	function("kbhit", 0, func(a []V) iter.Seq[V] { return Result(Kbhit()) })
	function("exit", 1, v1(Exit))
	function("image", 1, v1(ImageOf))
	function("type", 1, v1(Type))
	function("integer", 1, m1(Integer))
	function("numeric", 1, m1(Numeric))
	function("string", 1, m1(String))
	function("real", 1, m1(RealOf))
	function("cset", 1, m1(CsetOf))
	function("list", 2, v2(ListOf))
	function("put", -2, v1n(Put))
	function("push", -2, v1n(Push))
	function("get", 1, m1(Get))
	function("pop", 1, m1(Get))
	function("pull", 1, m1(Pull))
	function("table", 1, v1(TableOf))
	function("set", 1, v1(SetOf))
	function("insert", 3, v3(Insert))
	function("delete", 2, v2(Delete))
	function("member", 2, m2(Member))
	function("key", 1, g1(Key))
	function("seq", 2, g2(Seq))
	function("left", 3, v3(Left))
	function("right", 3, v3(Right))
	function("center", 3, v3(Center))
	function("trim", 2, v2(Trim))
	function("map", 3, v3(Map))
	function("repl", 2, v2(Repl))
	function("reverse", 1, v1(Reverse))
	function("char", 1, v1(Char))
	function("ord", 1, v1(Ord))
	function("find", 4, g1n(Find))
	function("upto", 4, g1n(Upto))
	function("many", 4, m1n(Many))
	function("any", 4, m1n(Any))
	function("match", 4, m1n(Match))
	function("tab", 1, g1(TabGen))
	function("move", 1, g1(MoveGen))
	function("pos", 1, m1(PosIs))
	function("sort", 2, v2(Sort))
	function("abs", 1, v1(Abs))
	function("copy", 1, v1(Copy))
	function("bal", 6, func(a []V) iter.Seq[V] { return Bal(a...) })
	function("entab", -2, v1n(Entab))
	function("detab", -2, v1n(Detab))
	function("system", 1, v1(System))
	function("sortf", 2, v2(Sortf))
	function("serial", 1, m1(Serial))
	function("collect", 2, v2(Collect))
	function("proc", 2, m2(ProcOf))
	function("display", 2, v2(Display))
	function("delay", 1, v1(Delay))
	function("function", 0, func(a []V) iter.Seq[V] { return Functions() })
	function("errorclear", 0, func(a []V) iter.Seq[V] { return one(ErrorClear()) })
	function("variable", 1, m1(Variable))
	function("name", 1, v1(Name))
	funcs["name"].variables = true
	function("runerr", -2, func(a []V) iter.Seq[V] { a = append(a, Null, Null); return one(Runerr(a[0], a[1])) })
	function("args", 1, v1(ArgsOf))
	function("iand", 2, v2(Iand))
	function("ior", 2, v2(Ior))
	function("ixor", 2, v2(Ixor))
	function("icom", 1, v1(Icom))
	function("ishift", 2, v2(Ishift))
	function("sqrt", 1, v1(Sqrt))
	function("exp", 1, v1(Exp))
	function("log", 2, v2(Log))
	function("sin", 1, v1(Sin))
	function("cos", 1, v1(Cos))
	function("tan", 1, v1(Tan))
	function("asin", 1, v1(Asin))
	function("acos", 1, v1(Acos))
	function("atan", 2, v2(Atan))
	function("dtor", 1, v1(Dtor))
	function("rtod", 1, v1(Rtod))

	op := func(name string, n int, call func(a []V) iter.Seq[V]) {
		operators[opKey{name, n}] = &Proc{name: name, kind: "function", arity: n, call: call}
	}
	op("+", 2, v2(Add))
	op("-", 2, v2(Sub))
	op("*", 2, v2(Mul))
	op("/", 2, v2(Div))
	op("%", 2, v2(Mod))
	op("^", 2, v2(Pow))
	op("||", 2, v2(Cat))
	op("|||", 2, v2(LCat))
	op("++", 2, v2(Union))
	op("--", 2, v2(Diff))
	op("**", 2, v2(Inter))
	op("<", 2, test(Lt, Coerced))
	op("<=", 2, test(Le, Coerced))
	op(">", 2, test(Gt, Coerced))
	op(">=", 2, test(Ge, Coerced))
	op("=", 2, test(Eq, Coerced))
	op("~=", 2, test(Ne, Coerced))
	str := func(a, b V) V { return StrOf(b) }
	op("<<", 2, test(SLt, str))
	op("<<=", 2, test(SLe, str))
	op(">>", 2, test(SGt, str))
	op(">>=", 2, test(SGe, str))
	op("==", 2, test(SEq, str))
	op("~==", 2, test(SNe, str))
	same := func(a, b V) V { return b }
	op("===", 2, test(Same, same))
	op("~===", 2, test(Differ, same))
	op("...", 3, func(a []V) iter.Seq[V] {
		if a[2].IsNull() {
			return To(a[0], a[1])
		}
		return ToBy(a[0], a[1], a[2])
	})
	// The assignments, and the operations whose results are variables,
	// are given their arguments as variables.  (As in Icon 9, "[+:]",
	// "[-:]", "@" and "!" of two operands are not among the operators.)
	vop := func(name string, n int, call func(a []V) iter.Seq[V]) {
		op(name, n, call)
		operators[opKey{name, n}].variables = true
	}
	vop(":=", 2, func(a []V) iter.Seq[V] { return Result(a[0], Assign(a[0], Deref(a[1]))) })
	vop(":=:", 2, func(a []V) iter.Seq[V] { return Result(a[0], Swap(a[0], a[1])) })
	vop("<-", 2, func(a []V) iter.Seq[V] { return RevAssign(a[0], Deref(a[1])) })
	vop("<->", 2, func(a []V) iter.Seq[V] { return RevSwap(a[0], a[1]) })
	vop("[]", 2, func(a []V) iter.Seq[V] { return Result(IndexOf(a[0], Deref(a[1]))) })
	vop("[:]", 3, func(a []V) iter.Seq[V] { return Result(SectionOf(a[0], Deref(a[1]), Deref(a[2]))) })
	vop("!", 1, func(a []V) iter.Seq[V] { return BangOf(a[0]) })
	vop("?", 1, func(a []V) iter.Seq[V] { return Result(RandOf(a[0])) })
	vop("/", 1, func(a []V) iter.Seq[V] { return Result(a[0], Deref(a[0]).IsNull()) })
	vop(`\`, 1, func(a []V) iter.Seq[V] { return Result(a[0], !Deref(a[0]).IsNull()) })
	op("^", 1, v1(Refresh))
	op(".", 1, v1(func(x V) V { return x }))
	op("-", 1, v1(Neg))
	op("+", 1, v1(Num))
	op("*", 1, v1(Size))
	op("~", 1, v1(Compl))
	op("=", 1, g1(TabMatchGen))
}

// ---- the functions on bits, and of mathematics

func Iand(a, b V) V {
	return bits(a, b, func(x, y int) int { return x & y }, (*big.Int).And)
}
func Ior(a, b V) V {
	return bits(a, b, func(x, y int) int { return x | y }, (*big.Int).Or)
}
func Ixor(a, b V) V {
	return bits(a, b, func(x, y int) int { return x ^ y }, (*big.Int).Xor)
}
func Icom(a V) V { return norm(new(big.Int).Not(toBig(toInteger(a)))) }

// Ishift is ishift(i, j): i shifted left by j places, or right if j is
// negative.
func Ishift(a, b V) V {
	i, j := toBig(toInteger(a)), toInt(b)
	switch {
	case j > 1<<24:
		failBare(203, "integer overflow")
	case j >= 0:
		return norm(i.Lsh(i, uint(j)))
	case j < -(1 << 24):
		j = -(1 << 24)
	}
	return norm(i.Rsh(i, uint(-j)))
}

// real1 makes a function of mathematics one of Icon; ok says whether
// the argument is one that the function has a value for.
func real1(f func(float64) float64, ok func(float64) bool) func(V) V {
	return func(a V) V {
		x := toReal(toNum(a))
		if ok != nil && !ok(x) {
			fail(205, "invalid value", a)
		}
		return checked(f(x))
	}
}

var (
	Sqrt = real1(math.Sqrt, func(x float64) bool { return x >= 0 })
	Exp  = real1(math.Exp, nil)
	Sin  = real1(math.Sin, nil)
	Cos  = real1(math.Cos, nil)
	Tan  = real1(math.Tan, nil)
	Asin = real1(math.Asin, func(x float64) bool { return x >= -1 && x <= 1 })
	Acos = real1(math.Acos, func(x float64) bool { return x >= -1 && x <= 1 })
	Dtor = real1(func(x float64) float64 { return x * math.Pi / 180 }, nil)
	Rtod = real1(func(x float64) float64 { return x * 180 / math.Pi }, nil)
)

// Log is log(r1, r2): the logarithm of r1 to the base r2, which is e
// if it is not given.
func Log(a, b V) V {
	x := toReal(toNum(a))
	if x <= 0 {
		fail(205, "invalid value", a)
	}
	if b.IsNull() {
		return Real(math.Log(x))
	}
	base := toReal(toNum(b))
	if base <= 1 {
		fail(205, "invalid value", b)
	}
	return Real(math.Log(x) / math.Log(base))
}

// Atan is atan(r1, r2): the arc tangent of r1 / r2, and r2 is 1 if it is
// not given.
func Atan(a, b V) V {
	if b.IsNull() {
		return Real(math.Atan(toReal(toNum(a))))
	}
	return Real(math.Atan2(toReal(toNum(a)), toReal(toNum(b))))
}

// Functions is function(): the names of the functions, in order.
func Functions() iter.Seq[V] {
	return func(yield func(V) bool) {
		for _, name := range slices.Sorted(maps.Keys(funcs)) {
			if !yield(Str(name)) {
				return
			}
		}
	}
}
