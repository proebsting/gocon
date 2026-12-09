package rt

import (
	"fmt"
	"iter"
	"unsafe"
)

// What follows is for a program that is not Go text that gocon wrote: an
// interpreter (see internal/interp), which has the variables of the Icon
// program in slices of its own and its procedures as data.

// A V that is a variable points to a Var, but for a named variable it
// may point to the V itself: V.n says which.  That way to refer to a
// variable allocates nothing.
const (
	isVar   = iota // p is a *Var
	isRef          // p is the *V of a variable
	isLocal        // the same, of a variable that ends with a call
)

// Local is Ref for a local variable or parameter of a call of an Icon
// procedure.  Such a variable is no more when the call returns: see
// Returned.
func Local(p *V) V { return V{p: unsafe.Pointer(p), n: isLocal, k: kVar} }

// a local variable, as a Var
type local struct{ ref }

// Returned is what a procedure that returns or suspends v gives its
// caller: v, or its value if it is a local variable of the call, or part
// of one.
func Returned(v V) V {
	if v.k != kVar {
		return v
	}
	if v.n == isLocal {
		return *(*V)(v.p)
	}
	if v.n == isVar {
		if s, ok := v.variable().(*substr); ok {
			if _, ok := s.base.(local); ok {
				return s.Get()
			}
		}
	}
	return v
}

// IsVar reports whether v is a variable.
func IsVar(v V) bool { return v.k == kVar }

// IntOf returns the integer v as an int; it is an error if v is not an
// integer that fits one.
func IntOf(v V) int { return toInt(v) }

// NewProcOf is NewProc for a procedure that the caller has as impl.
func NewProcOf(name string, arity int, impl any, call func(args []V) iter.Seq[V]) V {
	v := NewProc(name, arity, call)
	v.proc().impl = impl
	return v
}

// Callee returns what a call of f with n arguments calls: a Proc, or
// (if that is nil) the integer that selects an argument.
func Callee(f V, n int) (*Proc, int) { return callable(f, n) }

// Impl returns what NewProcOf was given for p, or nil.
func (p *Proc) Impl() any { return p.impl }

// Name returns the name of p.
func (p *Proc) Name() string { return p.name }

// Results calls p.
func (p *Proc) Results(args []V) iter.Seq[V] { return p.call(p.fit(args)) }

// generators has the functions that can have more than one result.
var generators = map[string]bool{
	"find": true, "upto": true, "bal": true, "key": true, "seq": true, "function": true,
	"tab": true, "move": true,
}

// Single reports whether p is known to have one result at most.  It is
// so for a record constructor and for most functions.
func (p *Proc) Single() bool {
	return p.kind == "record constructor" || funcs[p.name] == p && !generators[p.name]
}

// Function returns the function called name, if there is one.
func Function(name string) (V, bool) {
	f, ok := funcs[name]
	return procV(f), ok
}

// Converted is for what a panic gave.  It reports whether that is a
// run-time error that &error makes a failure; it is then noted for
// &errornumber and the rest.
func Converted(r any) bool {
	e, ok := r.(*Error)
	if !ok || Errors.n == 0 {
		return false
	}
	Errors.n--
	lastError = e
	return true
}

// Die ends the program for the run-time error that a panic gave.
func Die(r any) { die(r) }

// A FrameVars gives the names and the variables of a call under way
// when they are asked for.
type FrameVars interface {
	Vars() (names []string, vars []*V)
}

// Begin makes f the frame of a call of proc, whose variables from has.
func (f *Frame) Begin(proc string, from FrameVars) { f.proc, f.from = proc, from }

// fill gets the variables of a frame that Begin made.
func (f *Frame) fill() {
	if f.from != nil {
		f.names, f.vars = f.from.Vars()
	}
}

// Elements returns the elements of the list l, or the fields of the
// record l, for "f ! l".
func Elements(l V) []V {
	switch l.k {
	case kList:
		return append([]V(nil), l.list().e...)
	case kRecord:
		return append([]V(nil), l.rec().f...)
	}
	fail(108, "list expected", l)
	return nil
}

// StringOf returns the string v as a Go string.
func StringOf(v V) string { return toStr(v) }

// AsInt returns v as an int, if it is an integer that fits one.
func AsInt(v V) (int, bool) { return v.n, v.k == kInt }

// refOf returns the variable x as a ref, if it is a named variable.
func refOf(x Var) (ref, bool) {
	switch x := x.(type) {
	case ref:
		return x, true
	case local:
		return x.ref, true
	}
	return ref{}, false
}

// RefOf returns the place of the value of the variable v, if v is a
// named variable that Ref or Local made.
func RefOf(v V) *V {
	if v.k == kVar && v.n != isVar {
		return (*V)(v.p)
	}
	return nil
}

// Forget drops what the run-time system has been told of a program: its
// procedures, record types and global variables.  An interpreter calls
// it before it loads a program, since the process may have Go text that
// gocon wrote, such as the translator, which told of its own.
func Forget() {
	clear(procs)
	clear(vars)
	clear(recordTypes)
	clear(globals)
	used = nil
}

// TraceImage returns v as Icon shows a value in a line of tracing or in
// the traceback of an error: as display does, and for a variable with
// its value, as in "&pos = 1" or "(variable = 3)".
func TraceImage(v V) string {
	if v.k != kVar {
		return report(v)
	}
	if v.n == isVar {
		switch x := v.variable().(type) {
		case posVar, subjectVar, randomVar, traceVar, errorsVar, dumpVar, prognameVar:
			return Name(v).str() + " = " + report(x.Get())
		case *substr:
			// what it is part of, which may itself be part of a variable
			i, base := x.i, x.base
			for {
				inner, ok := base.(*substr)
				if !ok {
					break
				}
				i, base = i+inner.i, inner.base
			}
			whole := report(base.Get())
			if _, ok := base.(subjectVar); ok {
				whole = "&subject"
			}
			if x.j-x.i == 1 {
				return fmt.Sprintf("%s[%d] = %s", whole, i+1, report(x.Get()))
			}
			return fmt.Sprintf("%s[%d+:%d] = %s", whole, i+1, x.j-x.i, report(x.Get()))
		}
	}
	return "(variable = " + report(Deref(v)) + ")"
}
