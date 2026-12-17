package walk

import (
	"iter"

	"gocon/internal/frontend/ast"
	"gocon/rt"
)

// A create is "create e": a co-expression, whose evaluation of e has a
// frame of its own, with copies of the variables of the call.  The
// run-time system runs it in a goroutine of its own.
type create struct {
	at   *ast.Coord
	expr expr
}

func (e *create) eval(f *frame, yield func(rt.V) bool) bool {
	p := f.p
	c := rt.Create(f.vars, func(vars []rt.V) iter.Seq[rt.V] {
		return func(yield func(rt.V) bool) {
			co := &frame{p: p, vars: vars}
			co.rf.Begin(p.name, co)
			co.rf.In()
			e.expr.eval(co, func(v rt.V) bool {
				if tracing() {
					trace(rt.Level, e.at, p.name+"; "+coName(rt.Current())+" returned "+
						rt.TraceImage(rt.Deref(v))+" to "+coName(rt.Source()))
				}
				return yield(v)
			})
			if tracing() {
				trace(rt.Level, e.at, p.name+"; "+coName(rt.Current())+" failed to "+coName(rt.Source()))
				failedAt[serial(rt.Current())] = coFailure{e.at, p.name}
			}
		}
	})
	return yield(c)
}

// An activation is "v @ c", and "@c", which is "&null @ c": v goes to
// the co-expression c, and the result is what comes back.
type activation struct {
	at           *ast.Coord
	value, coexp expr // value is nil for @c
}

func (e *activation) eval(f *frame, yield func(rt.V) bool) bool {
	value := e.value
	if value == nil {
		value = &constant{rt.Null}
	}
	return value.eval(f, func(v rt.V) bool {
		return e.coexp.eval(f, func(c rt.V) bool {
			c = rt.Deref(c)
			if tracing() {
				trace(rt.Level, e.at, f.p.name+"; "+coName(rt.Current())+" : "+rt.TraceImage(rt.Deref(v))+
					" @ "+coName(c))
			}
			var was coFailure // where c failed, if it has failed and that was traced
			over := false
			if len(failedAt) > 0 {
				was, over = failedAt[serial(c)]
			}
			show := func() string { return showOp("@", v, c) }
			r, ok := f.try(e.at, show, func() (rt.V, bool) { return rt.Transmit(rt.Deref(v), c) })
			if !ok {
				if over && tracing() {
					// It had failed, and fails again without running.
					trace(rt.Level, was.at, was.proc+"; "+coName(c)+" failed to "+coName(rt.Current()))
				}
				return true
			}
			return yield(r)
		})
	})
}

// A coexpList is the argument of p{e1, e2, ...}: a list of the
// co-expressions of e1, e2, and the rest.
type coexpList struct{ creates []*create }

func (e *coexpList) eval(f *frame, yield func(rt.V) bool) bool {
	list := make([]rt.V, len(e.creates))
	for i, c := range e.creates {
		c.eval(f, func(v rt.V) bool {
			list[i] = v
			return true
		})
	}
	return yield(rt.NewList(list...))
}
