package run

import (
	"iter"

	"gocon/rt"
)

// What the code of an operation calls that the run-time system does not
// have in the form it wants.

// Deref is rt.Deref, but for a value it does not call it.
func Deref(v rt.V) rt.V {
	if rt.IsVar(v) {
		return rt.Deref(v)
	}
	return v
}

// The arithmetic of two small integers, done here, where Go can inline
// it, and otherwise by the run-time system.  The code may hold the
// operands in Go variables, so these put them in the frame first, where a
// traceback finds them.

func Add(f *Frame, a, b rt.V) rt.V {
	if x, ok := rt.AsInt(a); ok {
		if y, ok := rt.AsInt(b); ok {
			if z := x + y; (z > x) == (y > 0) {
				return rt.Int(z)
			}
		}
	}
	f.operands(a, b)
	return rt.Add(a, b)
}

func Sub(f *Frame, a, b rt.V) rt.V {
	if x, ok := rt.AsInt(a); ok {
		if y, ok := rt.AsInt(b); ok {
			if z := x - y; (z < x) == (y > 0) {
				return rt.Int(z)
			}
		}
	}
	f.operands(a, b)
	return rt.Sub(a, b)
}

func Mul(f *Frame, a, b rt.V) rt.V {
	const small = 1 << 31 // (whose product cannot overflow)
	if x, ok := rt.AsInt(a); ok && -small < x && x < small {
		if y, ok := rt.AsInt(b); ok && -small < y && y < small {
			return rt.Int(x * y)
		}
	}
	f.operands(a, b)
	return rt.Mul(a, b)
}

func Div(f *Frame, a, b rt.V) rt.V {
	if x, ok := rt.AsInt(a); ok {
		if y, ok := rt.AsInt(b); ok && y != 0 && y != -1 {
			return rt.Int(x / y)
		}
	}
	f.operands(a, b)
	return rt.Div(a, b)
}

func Mod(f *Frame, a, b rt.V) rt.V {
	if x, ok := rt.AsInt(a); ok {
		if y, ok := rt.AsInt(b); ok && y != 0 && y != -1 {
			return rt.Int(x % y)
		}
	}
	f.operands(a, b)
	return rt.Mod(a, b)
}

// operands puts the operands of the instruction being carried out in
// the frame, as the traceback of an error wants them.
func (f *Frame) operands(a, b rt.V) {
	in := &f.P.Insns[f.At]
	f.T[in.Args[0]], f.T[in.Args[1]] = a, b
}

// The Try functions are for a program that mentions &error: each makes
// an error in f that &error makes a failure a failure of f.  They are
// rt's, but for an error that is fatal, as 301 is.

// Try returns the value of f.
func Try(f func() rt.V) (v rt.V, ok bool) {
	defer func() {
		if r := recover(); r != nil {
			if !rt.Converted(r) {
				panic(r)
			}
			v, ok = rt.Null, false
		}
	}()
	return f(), true
}

// Try2 is Try for an f that can itself fail.
func Try2(f func() (rt.V, bool)) (v rt.V, ok bool) {
	defer func() {
		if r := recover(); r != nil {
			if !rt.Converted(r) {
				panic(r)
			}
			v, ok = rt.Null, false
		}
	}()
	return f()
}

// TryIs is Try for a condition.
func TryIs(f func() bool) (ok bool) {
	defer func() {
		if r := recover(); r != nil {
			if !rt.Converted(r) {
				panic(r)
			}
			ok = false
		}
	}()
	return f()
}

// TryDo is Try for an f that is called for what it does: an invocation
// whose results go to a closure, which makes failures of its own errors.
func TryDo(f func()) {
	defer func() {
		if r := recover(); r != nil && !rt.Converted(r) {
			panic(r)
		}
	}()
	f()
}

// Null is /x: x, if its value is null.
func Null(x rt.V) (rt.V, bool) { return x, Deref(x).IsNull() }

// NonNull is \x: x, if its value is not null.
func NonNull(x rt.V) (rt.V, bool) { return x, !Deref(x).IsNull() }

// Swap is x :=: y.
func Swap(x, y rt.V) (rt.V, bool) { return x, rt.Swap(x, y) }

// Limit is the limit of a limitation, e \ v, which must not be negative.
func Limit(v rt.V) (rt.V, bool) {
	if rt.IntOf(v) < 0 {
		rt.Runerr(rt.Int(205), v)
	}
	return v, true
}

// Scan is the beginning of a scan, s ? ...: &subject := s.
func Scan(s rt.V) (rt.V, bool) {
	rt.SetSubject(s)
	return rt.SubjectVar, true
}

// ScanSwap exchanges &subject and &pos with the temporaries that have
// those of a scan further out.
func ScanSwap(subject, pos *rt.V) {
	s, p := *subject, *pos
	*subject, *pos = rt.Str(rt.Subject), rt.Int(rt.Pos)
	rt.Subject, rt.Pos = rt.StringOf(s), rt.IntOf(p)
}

// Reversible is x <- v, done in place: it returns what x had, which is
// given back to it if the assignment is resumed.
func Reversible(x, v rt.V) (rt.V, bool) {
	old := rt.Deref(x)
	return old, rt.Assign(x, v)
}

// RevAssign is x <- v, which gives x its value back if it is resumed.
func RevAssign(x, v rt.V) iter.Seq[rt.V] {
	return func(yield func(rt.V) bool) {
		old := rt.Deref(x)
		if rt.Assign(x, v) && yield(x) {
			rt.Assign(x, old)
		}
	}
}

// Keyword is &name, a keyword of an extension.
func Keyword(name string) (rt.V, bool) {
	v, ok, _ := rt.Keyword(name)
	return v, ok
}

// Function is the built-in function called name.
func Function(name string) rt.V {
	f, _ := rt.Function(name)
	return f
}

// Real is the value of a literal real number.
func Real(literal string) rt.V {
	v, _ := rt.RealOf(rt.Str(literal))
	return v
}

// Number is the value of a literal number, such as 16r1F or 1e400, that
// Go does not write as Icon does.
func Number(literal string) rt.V {
	v, _ := rt.Numeric(rt.Str(literal))
	return v
}
