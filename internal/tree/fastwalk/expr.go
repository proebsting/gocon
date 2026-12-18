package fastwalk

import (
	"iter"

	"gocon/internal/frontend/ast"
	"gocon/rt"
)

// An expr is an expression of the program.  Its method eval calls yield
// with each result of the expression in turn: yield returns true to ask
// for the next result, which is to resume the expression, and false to
// have no more.  eval returns true when the expression has no more
// results, and false when it stopped because yield returned false or an
// exit began (see exit).
//
// So an expression that fails calls yield not at all and returns true;
// an expression with one result returns what yield does.
type expr interface {
	eval(f *frame, yield func(rt.V) bool) bool
}

// ---- values and variables

// A constant is a literal, a keyword whose value never changes, or a
// global or static variable, which is the same variable in every call.
type constant struct{ v rt.V }

func (e *constant) eval(f *frame, yield func(rt.V) bool) bool { return yield(e.v) }

// A local is a parameter or local variable of the procedure: the i'th
// variable of the frame.
type local struct{ i int }

func (e *local) eval(f *frame, yield func(rt.V) bool) bool {
	return yield(rt.Local(&f.vars[e.i]))
}

// failure is &fail, and an expression that can have no result.
type failure struct{}

func (failure) eval(f *frame, yield func(rt.V) bool) bool { return true }

// ---- operations

// A unary is an operation on one operand that has one result at most,
// such as -x.  The operation is given the operand as it is, which may be
// a variable: most dereference it, but some (/x, \x, ?x) need the
// variable.
//
// Each operation has show, which shows it with its operands, as the
// traceback of a run-time error in it does.
type unary struct {
	at      *ast.Coord
	operand expr
	op      func(x rt.V) (rt.V, bool)
	show    func(operands ...rt.V) string
	x       direct // how the operand may be had directly (see singly)
}

func (e *unary) eval(f *frame, yield func(rt.V) bool) bool {
	if x, ok, isOne := e.x.one(f); isOne {
		if ok {
			x, ok = e.apply(f, x)
		}
		return !ok || yield(x)
	}
	return e.operand.eval(f, func(x rt.V) bool {
		v, ok := e.apply(f, x)
		return !ok || yield(v)
	})
}

// apply applies the operation to x.
func (e *unary) apply(f *frame, x rt.V) (rt.V, bool) {
	show := func() string { return e.show(x) }
	return f.try(e.at, show, func() (rt.V, bool) { return e.op(x) })
}

// A binary is an operation on two operands that has one result at most,
// such as x + y.  The operands are evaluated left to right, and the
// operation is applied to each pair of their results; the right operand
// is resumed first, as goal-directed evaluation requires.
type binary struct {
	at          *ast.Coord
	left, right expr
	op          func(x, y rt.V) (rt.V, bool)
	show        func(operands ...rt.V) string
	x, y        direct // how the operands may be had directly (see singly)
}

// An operand that has one result at most, as most have, is evaluated
// directly; only one that may have more is given a closure.
func (e *binary) eval(f *frame, yield func(rt.V) bool) bool {
	if x, ok, isOne := e.x.one(f); isOne {
		return !ok || e.withLeft(f, x, yield)
	}
	if e.y.s != nil { // the left generates, and the right is single
		return e.left.eval(f, func(x rt.V) bool {
			y, ok := e.y.s.value(f)
			if ok {
				y, ok = e.apply(f, x, y)
			}
			return !ok || yield(y)
		})
	}
	return e.left.eval(f, func(x rt.V) bool { return e.withLeft(f, x, yield) })
}

// withLeft is the operation with the left operand x.
func (e *binary) withLeft(f *frame, x rt.V, yield func(rt.V) bool) bool {
	if e.y.s != nil { // as it usually is (and the one case that is had with no further call)
		y, ok := e.y.s.value(f)
		if ok {
			y, ok = e.apply(f, x, y)
		}
		return !ok || yield(y)
	}
	if y, ok, isOne := e.y.one(f); isOne {
		if ok {
			y, ok = e.apply(f, x, y)
		}
		return !ok || yield(y)
	}
	return e.right.eval(f, func(y rt.V) bool {
		v, ok := e.apply(f, x, y)
		return !ok || yield(v)
	})
}

// apply applies the operation to x and y.
func (e *binary) apply(f *frame, x, y rt.V) (rt.V, bool) {
	show := func() string { return e.show(x, y) }
	return f.try(e.at, show, func() (rt.V, bool) { return e.op(x, y) })
}

// An operation is one of any number of operands that has one result at
// most, such as x[i:j] or [x, y, z].
type operation struct {
	at       *ast.Coord
	operands []expr
	op       func(args []rt.V) (rt.V, bool)
	show     func(operands ...rt.V) string
}

func (e *operation) eval(f *frame, yield func(rt.V) bool) bool {
	return f.each(e.operands, func(args []rt.V) bool {
		v, ok := e.apply(f, args)
		return !ok || yield(v)
	})
}

// apply applies the operation to args.
func (e *operation) apply(f *frame, args []rt.V) (rt.V, bool) {
	show := func() string { return e.show(args...) }
	return f.try(e.at, show, func() (rt.V, bool) { return e.op(args) })
}

// A generator is an operation that can have any number of results, such
// as !x or i to j.
type generator struct {
	at       *ast.Coord
	operands []expr
	op       func(args []rt.V) iter.Seq[rt.V]
	show     func(operands ...rt.V) string
}

func (e *generator) eval(f *frame, yield func(rt.V) bool) bool {
	return f.each(e.operands, func(args []rt.V) bool {
		show := func() string { return e.show(args...) }
		return f.results(e.at, show, func() iter.Seq[rt.V] { return e.op(args) }, yield)
	})
}

// each evaluates the expressions es from left to right, and calls yield
// with each combination of their results, as Icon's goal-directed
// evaluation finds them: the last expression is resumed first.  The
// slice that yield is given is the same each time, and only for the
// time of the call.  A single is evaluated directly: only an expression
// that may be resumed needs a closure.
func (f *frame) each(es []expr, yield func(results []rt.V) bool) bool {
	results := f.push(len(es))
	defer f.pop(len(es))
	return f.eachFrom(0, es, results, yield)
}

// eachFrom is each, from the i'th expression on, the results of those
// before being in results.
func (f *frame) eachFrom(i int, es []expr, results []rt.V, yield func(results []rt.V) bool) bool {
direct:
	for ; i < len(es); i++ {
		var v rt.V
		var ok bool
		switch e := es[i].(type) {
		case single: // as most are
			v, ok = e.value(f)
		case *singleArgs:
			var isOne bool
			if v, ok, isOne = e.one(f); !isOne { // it turned out to generate
				break direct
			}
		default:
			break direct
		}
		if !ok {
			return true
		}
		results[i] = v
	}
	switch {
	case i == len(es):
		return yield(results)
	case i == len(es)-1: // the last, as it often is
		return es[i].eval(f, func(v rt.V) bool {
			results[i] = v
			return yield(results)
		})
	}
	return es[i].eval(f, func(v rt.V) bool {
		results[i] = v
		return f.eachFrom(i+1, es, results, yield)
	})
}

// derefs returns the values of vs, which may be variables, in a new
// slice.
func derefs(vs []rt.V) []rt.V {
	out := make([]rt.V, len(vs))
	for i, v := range vs {
		out[i] = rt.Deref(v)
	}
	return out
}

// An assignment is x := y, or an augmented assignment such as x +:= y,
// which is x := x + y.  Its result is the variable x.
type assignment struct {
	at            *ast.Coord
	target, value expr
	op            func(x, y rt.V) (rt.V, bool) // the + of +:=, or nil
	show          func(operands ...rt.V) string
	x, y          direct // how the target and value may be had directly (see singly)
}

// The target and the value are evaluated directly if they have one
// result at most, as they usually have, and with a closure if not.
func (e *assignment) eval(f *frame, yield func(rt.V) bool) bool {
	if x, ok, isOne := e.x.one(f); isOne {
		return !ok || e.withTarget(f, x, yield)
	}
	return e.target.eval(f, func(x rt.V) bool { return e.withTarget(f, x, yield) })
}

// withTarget is the assignment to the variable x.
func (e *assignment) withTarget(f *frame, x rt.V, yield func(rt.V) bool) bool {
	if y, ok, isOne := e.y.one(f); isOne {
		if ok {
			y, ok = e.apply(f, x, y)
		}
		return !ok || yield(y)
	}
	return e.value.eval(f, func(y rt.V) bool {
		v, ok := e.apply(f, x, y)
		return !ok || yield(v)
	})
}

// apply assigns y to x, and returns x.
func (e *assignment) apply(f *frame, x, y rt.V) (rt.V, bool) {
	show := func() string { return e.show(x, y) }
	return f.try(e.at, show, func() (rt.V, bool) {
		v := rt.Deref(y)
		if e.op != nil {
			var ok bool
			if v, ok = e.op(rt.Deref(x), v); !ok {
				return rt.Null, false
			}
		}
		return x, rt.Assign(x, v)
	})
}

// ---- control

// conjunction is e1 & e2, and (e1, e2, ..., en): each expression is
// evaluated for every result of the one before it, and the results are
// those of the last.
type conjunction struct{ exprs []expr }

func (e *conjunction) eval(f *frame, yield func(rt.V) bool) bool {
	var from func(i int) bool
	from = func(i int) bool {
		if i == len(e.exprs)-1 {
			return e.exprs[i].eval(f, yield)
		}
		return e.exprs[i].eval(f, func(rt.V) bool { return from(i + 1) })
	}
	return from(0)
}

// A compound is { e1; e2; ...; en }: each expression but the last is a
// statement, evaluated for its first result only, and the results are
// those of the last.
type compound struct {
	stmts []expr // all but the last
	last  expr
}

func (e *compound) eval(f *frame, yield func(rt.V) bool) bool {
	for _, s := range e.stmts {
		if !f.stmt(s) {
			return false
		}
	}
	return e.last.eval(f, yield)
}

// alternation is e1 | e2 | ...: the results of each in turn.
type alternation struct{ alts []expr }

func (e *alternation) eval(f *frame, yield func(rt.V) bool) bool {
	for _, a := range e.alts {
		if !a.eval(f, yield) {
			return false
		}
	}
	return true
}

// repeated is |e: the results of e, again and again, until e has none
// at all.
type repeated struct{ expr expr }

func (e *repeated) eval(f *frame, yield func(rt.V) bool) bool {
	for {
		any := false
		more := e.expr.eval(f, func(v rt.V) bool {
			any = true
			return yield(v)
		})
		if !more || !any {
			return more
		}
	}
}

// A limitation is e \ n: the first n results of e at most.  n is
// evaluated first, and may itself have several results.
type limitation struct {
	at          *ast.Coord
	expr, limit expr
}

func (e *limitation) eval(f *frame, yield func(rt.V) bool) bool {
	return e.limit.eval(f, func(n rt.V) bool {
		left := 0
		show := func() string { return `{.. \ ` + rt.TraceImage(rt.Deref(n)) + "}" }
		if _, ok := f.try(e.at, show, func() (rt.V, bool) {
			left = rt.Limit(rt.Deref(n))
			return rt.Null, true
		}); !ok || left == 0 {
			return true
		}
		reached := false
		more := e.expr.eval(f, func(v rt.V) bool {
			if !yield(v) {
				return false
			}
			left--
			reached = left == 0
			return !reached
		})
		return more || reached
	})
}

// ifThen is if e1 then e2 else e3.  e1 is evaluated for its first
// result only.
type ifThen struct {
	cond, then, els expr // els may be nil
}

func (e *ifThen) eval(f *frame, yield func(rt.V) bool) bool {
	_, ok := f.first(e.cond)
	switch {
	case f.exiting():
		return false
	case ok:
		return e.then.eval(f, yield)
	case e.els != nil:
		return e.els.eval(f, yield)
	}
	return true
}

// not is "not e": &null if e has no result, and no result if it has one.
type not struct{ expr expr }

func (e *not) eval(f *frame, yield func(rt.V) bool) bool {
	_, ok := f.first(e.expr)
	switch {
	case f.exiting():
		return false
	case ok:
		return true
	}
	return yield(rt.Null)
}

// A caseOf is "case e of { ... }".  The value of e is compared with the
// results of each clause's selector in turn, and the first clause with a
// result that is the same (as ===) is chosen.
type caseOf struct {
	expr    expr
	clauses []clause
	dflt    expr // may be nil
}

type clause struct{ selector, body expr }

func (e *caseOf) eval(f *frame, yield func(rt.V) bool) bool {
	x, ok := f.first(e.expr)
	if f.exiting() {
		return false
	}
	if !ok {
		return true
	}
	x = rt.Deref(x)
	for _, c := range e.clauses {
		chosen := false
		c.selector.eval(f, func(v rt.V) bool {
			chosen = rt.Same(x, rt.Deref(v))
			return !chosen
		})
		if f.exiting() {
			return false
		}
		if chosen {
			return c.body.eval(f, yield)
		}
	}
	if e.dflt != nil {
		return e.dflt.eval(f, yield)
	}
	return true
}

// ---- loops

// every is "every e1 do e2": e2 is evaluated for each result of e1.  It
// has no results of its own, but those of a break out of it.
type every struct{ control, body expr }

func (e *every) eval(f *frame, yield func(rt.V) bool) bool {
	e.control.eval(f, func(rt.V) bool {
		if e.body != nil && !f.stmt(e.body) {
			return f.next(e) // next goes on to the next result of e1
		}
		return true
	})
	return f.endLoop(e, yield)
}

// while is "while e1 do e2", and "until e1 do e2", which goes on while
// e1 has no result.
type while struct {
	control, body expr
	until         bool
}

func (e *while) eval(f *frame, yield func(rt.V) bool) bool {
	for {
		_, ok := f.first(e.control)
		if f.exiting() {
			if f.next(e) {
				continue
			}
			break
		}
		if ok == e.until {
			break
		}
		if e.body != nil && !f.stmt(e.body) && !f.next(e) {
			break
		}
	}
	return f.endLoop(e, yield)
}

// repeat is "repeat e", which goes on until a break, return or the like.
type repeat struct{ body expr }

func (e *repeat) eval(f *frame, yield func(rt.V) bool) bool {
	for f.stmt(e.body) || f.next(e) {
	}
	return f.endLoop(e, yield)
}

// brk is "break e", out of the loop: the results of e (or &null if it
// is omitted) are those of the loop, and e is evaluated where the loop
// is, after the loop has been left.
type brk struct {
	loop  expr
	value expr // may be nil
}

func (e *brk) eval(f *frame, yield func(rt.V) bool) bool {
	f.exit = exit{kind: breaking, loop: e.loop, value: e.value}
	return false
}

// next is "next", which goes on to the next iteration of the loop.
type next struct{ loop expr }

func (e *next) eval(f *frame, yield func(rt.V) bool) bool {
	f.exit = exit{kind: nexting, loop: e.loop}
	return false
}

// ---- string scanning

// A scan is "s ? e": e is evaluated with s as &subject and with &pos 1.
// Each result of e is passed on with the subject and position put back
// as they were outside, and if the scan is resumed, they are those of
// the scan again.  The result is that of e.
//
// "x ?:= e" (assign set) is x := (x ? e).
type scan struct {
	at            *ast.Coord
	subject, body expr
	assign        bool
}

func (e *scan) eval(f *frame, yield func(rt.V) bool) bool {
	return e.subject.eval(f, func(s rt.V) bool {
		var env *rt.ScanEnv
		show := func() string { return "{" + rt.TraceImage(rt.Deref(s)) + " ? ..}" }
		if _, ok := f.try(e.at, show, func() (rt.V, bool) {
			env = rt.Scan(rt.Deref(s))
			return rt.Null, true
		}); !ok {
			return true
		}
		f.scans = append(f.scans, env)
		more := e.body.eval(f, func(v rt.V) bool {
			// outside the scan, while what follows it runs
			f.scans = f.scans[:len(f.scans)-1]
			env.Swap()
			more := e.pass(f, s, v, yield)
			env.Swap()
			f.scans = append(f.scans, env)
			return more
		})
		f.scans = f.scans[:len(f.scans)-1]
		env.End()
		return more
	})
}

// pass passes on v, a result of the scan whose subject was s.
func (e *scan) pass(f *frame, s, v rt.V, yield func(rt.V) bool) bool {
	if !e.assign {
		return yield(v)
	}
	show := func() string { return showOp(":=", s, v) }
	_, ok := f.try(e.at, show, func() (rt.V, bool) { return s, rt.Assign(s, rt.Deref(v)) })
	return !ok || yield(s)
}

// A tabMatch is =s, which match does.
type tabMatch struct {
	at      *ast.Coord
	operand expr
}

func (e *tabMatch) eval(f *frame, yield func(rt.V) bool) bool {
	return e.operand.eval(f, func(x rt.V) bool {
		x = rt.Deref(x)
		show := func() string { return showOp("=", x) }
		return f.match(e.at, show, nil, x, yield)
	})
}
