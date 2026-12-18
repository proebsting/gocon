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
// singles; otherwise it returns e, noting in a binary operation or an
// assignment the operand that is single, if one is.
func singly(e expr) expr {
	switch e := e.(type) {
	case *unary:
		if x, ok := e.operand.(single); ok {
			return &singleUnary{e, x}
		}
	case *binary:
		x, ok1 := e.left.(single)
		y, ok2 := e.right.(single)
		if ok1 && ok2 {
			return &singleBinary{e, x, y}
		}
		if ok1 {
			e.x = x
		} else if ok2 {
			e.y = y
		}
	case *assignment:
		x, ok1 := e.target.(single)
		y, ok2 := e.value.(single)
		if ok1 && ok2 {
			return &singleAssignment{e, x, y}
		}
		if ok1 {
			e.x = x
		}
	case *operation:
		if xs, ok := singles(e.operands); ok {
			return &singleOperation{e, xs}
		}
	case *call:
		fn, ok := e.fn.(single)
		if args, ok2 := singles(e.args); ok && ok2 {
			if e.once {
				return &singleCall{&singleArgs{e, fn, args}}
			}
			return &singleArgs{e, fn, args}
		}
	}
	return e
}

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
// not itself a single: the procedure may suspend.
type singleArgs struct {
	*call
	fn   single
	args []single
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

// singleCall is a call whose arguments are singles, of a procedure or
// function that has one result at most (call.once).  Its result is had
// as a statement's is, with the frame's collector, and so with no
// closure.
type singleCall struct{ *singleArgs }

func (e *singleCall) eval(f *frame, yield func(rt.V) bool) bool {
	v, ok := e.value(f)
	return once(v, ok, yield)
}

func (e *singleCall) value(f *frame) (rt.V, bool) { return f.first(e.singleArgs) }
