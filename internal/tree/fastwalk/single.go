package fastwalk

import "gocon/rt"

// Most expressions have one result at most: a literal, a variable, and
// an operation such as x + 1 whose operands have one result at most.  For
// such an expression, a single, value gives the result directly, with no
// yield and none of the closures that eval makes, and an operation of
// singles is made a single too (see singly).

// A single is an expression that has one result at most.  value returns
// it, and false if there is none.  A single never begins an exit.
type single interface {
	expr
	value(f *frame) (rt.V, bool)
}

func (e *constant) value(f *frame) (rt.V, bool) { return e.v, true }
func (e *local) value(f *frame) (rt.V, bool)    { return rt.Local(&f.vars[e.i]), true }
func (failure) value(f *frame) (rt.V, bool)     { return rt.Null, false }

// singly returns e as a single, if it is an operation whose operands are
// singles; otherwise it returns e, or a call of singles as a singleArgs.
func singly(e expr) expr {
	switch e := e.(type) {
	case *unary:
		if x, ok := e.operand.(single); ok {
			return &singleUnary{e, x}
		}
		e.x = directOf(e.operand)
	case *binary:
		x, ok1 := e.left.(single)
		y, ok2 := e.right.(single)
		if ok1 && ok2 {
			return &singleBinary{e, x, y}
		}
		e.x, e.y = directOf(e.left), directOf(e.right)
	case *assignment:
		x, ok1 := e.target.(single)
		y, ok2 := e.value.(single)
		if ok1 && ok2 {
			return &singleAssignment{e, x, y}
		}
		e.x, e.y = directOf(e.target), directOf(e.value)
	case *operation:
		if xs, ok := singles(e.operands); ok {
			return &singleOperation{e, xs}
		}
	case *call:
		fn, ok := e.fn.(single)
		if args, ok2 := singles(e.args); ok && ok2 {
			_, constant := fn.(*constant)
			_, local := fn.(*local)
			return &singleArgs{e, fn, args, constant || local}
		}
	}
	return e
}

// A direct is what is known, when an expression is built, of how its
// result may be had directly: s, if it is a single, which always has one
// result at most; c, if it is a call of singles, which has if what it
// calls turns out, when it is called, to be so (singleArgs.one).
type direct struct {
	s single
	c *singleArgs
}

func directOf(e expr) direct {
	switch e := e.(type) {
	case single:
		return direct{s: e}
	case *singleArgs:
		return direct{c: e}
	}
	return direct{}
}

// one gives the result of the expression directly, if it has one result
// at most.  isOne is false, and nothing has been evaluated, if not: the
// expression is then to be evaluated with eval.
func (d direct) one(f *frame) (v rt.V, ok, isOne bool) {
	switch {
	case d.s != nil:
		v, ok = d.s.value(f)
		return v, ok, true
	case d.c != nil:
		return d.c.one(f)
	}
	return rt.Null, false, false
}

// oneOf is direct.one for an expression that is not known when it is
// built.
func oneOf(f *frame, e expr) (v rt.V, ok, isOne bool) { return directOf(e).one(f) }

// singles returns es as singles, if they all are.
func singles(es []expr) ([]single, bool) {
	out := make([]single, len(es))
	for i, e := range es {
		s, ok := e.(single)
		if !ok {
			return nil, false
		}
		out[i] = s
	}
	return out, true
}

// once gives the result of a single to yield: what eval is for it.
func once(v rt.V, ok bool, yield func(rt.V) bool) bool { return !ok || yield(v) }

type singleUnary struct {
	*unary
	x single
}

func (e *singleUnary) eval(f *frame, yield func(rt.V) bool) bool {
	v, ok := e.value(f)
	return once(v, ok, yield)
}

func (e *singleUnary) value(f *frame) (rt.V, bool) {
	x, ok := e.x.value(f)
	if !ok {
		return rt.Null, false
	}
	return e.apply(f, x)
}

type singleBinary struct {
	*binary
	x, y single
}

func (e *singleBinary) eval(f *frame, yield func(rt.V) bool) bool {
	v, ok := e.value(f)
	return once(v, ok, yield)
}

func (e *singleBinary) value(f *frame) (rt.V, bool) {
	x, ok := e.x.value(f)
	if !ok {
		return rt.Null, false
	}
	y, ok := e.y.value(f)
	if !ok {
		return rt.Null, false
	}
	return e.apply(f, x, y)
}

type singleAssignment struct {
	*assignment
	x, y single
}

func (e *singleAssignment) eval(f *frame, yield func(rt.V) bool) bool {
	v, ok := e.value(f)
	return once(v, ok, yield)
}

func (e *singleAssignment) value(f *frame) (rt.V, bool) {
	x, ok := e.x.value(f)
	if !ok {
		return rt.Null, false
	}
	y, ok := e.y.value(f)
	if !ok {
		return rt.Null, false
	}
	return e.apply(f, x, y)
}

type singleOperation struct {
	*operation
	xs []single
}

func (e *singleOperation) eval(f *frame, yield func(rt.V) bool) bool {
	v, ok := e.value(f)
	return once(v, ok, yield)
}

func (e *singleOperation) value(f *frame) (rt.V, bool) {
	n := len(e.xs)
	args := f.push(n)
	defer f.pop(n)
	for i, x := range e.xs {
		var ok bool
		if args[i], ok = x.value(f); !ok {
			return rt.Null, false
		}
	}
	return e.apply(f, args)
}

// singleArgs is a call whose function and arguments are singles.  It is
// not itself a single: what it calls may be a generator.
type singleArgs struct {
	*call
	fn    single
	args  []single
	fixed bool // fn is a variable or a constant, which can be had again with no effect
}

// one is the call, if what it calls has one result at most: a procedure
// with no suspend, or a function, operator or record constructor that
// does not generate (rt.Proc.Single).  Only then are the arguments
// evaluated.  Which it is is found from the value of fn, which is
// therefore to be had twice with nothing changed: so it is a variable or
// a constant.
func (e *singleArgs) one(f *frame) (v rt.V, ok, isOne bool) {
	if !e.fixed {
		return rt.Null, false, false
	}
	fn, _ := e.fn.value(f)
	p, isProc := rt.AsProc(rt.Deref(fn))
	if !isProc {
		return rt.Null, false, false
	}
	if q, ours := p.Impl().(*proc); ours && q.suspends || !ours && !p.Single() {
		return rt.Null, false, false
	}
	v, ok = f.first(e)
	return v, ok, true
}

func (e *singleArgs) eval(f *frame, yield func(rt.V) bool) bool {
	fn, ok := e.fn.value(f)
	if !ok {
		return true
	}
	n := len(e.args)
	args := f.push(n)
	defer f.pop(n)
	for i, x := range e.args {
		if args[i], ok = x.value(f); !ok {
			return true
		}
	}
	return f.invoke(e.call, rt.Deref(fn), args, yield)
}
