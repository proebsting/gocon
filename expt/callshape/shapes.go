// Package callshape times candidate calling conventions for Icon
// procedures compiled to Go.  Each program is translated by hand, the way
// a compiler would, in several shapes:
//
//	A   func(args) iter.Seq[V]              called through a variable
//	Ad  the same, called directly
//	B   func(yield, args) bool              called through a variable;
//	    false means the consumer stopped
//	C   func(args) (V, bool)                through a variable; only for
//	    a procedure with no suspend
//	Cd  the same, called directly
//	N   what one would write in Go          the floor
//
// "Through a variable" is how Icon calls a procedure: its name is a global
// that may be reassigned.  V is int here so that the cost of values does
// not hide the cost of calls.
package callshape

import "iter"

type V = int

// ---- fib: a recursive procedure that does not suspend
//
//	procedure fib(n)
//	   if n < 2 then return n
//	   return fib(n - 1) + fib(n - 2)
//	end

var (
	fibA func(n V) iter.Seq[V]
	fibB func(yield func(V) bool, n V) bool
	fibC func(n V) (V, bool)
)

func init() {
	fibA, fibB, fibC = fibAimpl, fibBimpl, fibCimpl
	queensA, queensB = queensAimpl, queensBimpl
	toA = toAd
}

func fibAimpl(n V) iter.Seq[V] {
	return func(yield func(V) bool) {
		if n < 2 {
			yield(n)
			return
		}
		var a, b V
		ok := false
		for v := range fibA(n - 1) {
			a, ok = v, true
			break
		}
		if !ok {
			return
		}
		ok = false
		for v := range fibA(n - 2) {
			b, ok = v, true
			break
		}
		if !ok {
			return
		}
		yield(a + b)
	}
}

func fibAd(n V) iter.Seq[V] {
	return func(yield func(V) bool) {
		if n < 2 {
			yield(n)
			return
		}
		var a, b V
		ok := false
		for v := range fibAd(n - 1) {
			a, ok = v, true
			break
		}
		if !ok {
			return
		}
		ok = false
		for v := range fibAd(n - 2) {
			b, ok = v, true
			break
		}
		if !ok {
			return
		}
		yield(a + b)
	}
}

func fibBimpl(yield func(V) bool, n V) bool {
	if n < 2 {
		return yield(n)
	}
	var a, b V
	ok := false
	fibB(func(v V) bool { a, ok = v, true; return false }, n-1)
	if !ok {
		return true
	}
	ok = false
	fibB(func(v V) bool { b, ok = v, true; return false }, n-2)
	if !ok {
		return true
	}
	return yield(a + b)
}

func fibCimpl(n V) (V, bool) {
	if n < 2 {
		return n, true
	}
	a, ok := fibC(n - 1)
	if !ok {
		return 0, false
	}
	b, ok := fibC(n - 2)
	if !ok {
		return 0, false
	}
	return a + b, true
}

func fibCd(n V) (V, bool) {
	if n < 2 {
		return n, true
	}
	a, ok := fibCd(n - 1)
	if !ok {
		return 0, false
	}
	b, ok := fibCd(n - 2)
	if !ok {
		return 0, false
	}
	return a + b, true
}

func fibN(n int) int {
	if n < 2 {
		return n
	}
	return fibN(n-1) + fibN(n-2)
}

// ---- queens: a recursive generator; every solution is a result
//
//	procedure queens(c)
//	   local r
//	   if c > N then suspend 1
//	   else every r := 1 to N do
//	      if /row[r] & /up[r + c] & /down[r - c + N] then {
//	         row[r] := up[r + c] := down[r - c + N] := 1
//	         suspend queens(c + 1)
//	         row[r] := up[r + c] := down[r - c + N] := &null
//	         }
//	end

const N = 8

var row, up, down [3 * N]bool

var (
	queensA func(c V) iter.Seq[V]
	queensB func(yield func(V) bool, c V) bool
)

func queensAimpl(c V) iter.Seq[V] {
	return func(yield func(V) bool) {
		if c > N {
			yield(1)
			return
		}
		for r := 1; r <= N; r++ {
			if !row[r] && !up[r+c] && !down[r-c+N] {
				row[r], up[r+c], down[r-c+N] = true, true, true
				for v := range queensA(c + 1) {
					if !yield(v) {
						return
					}
				}
				row[r], up[r+c], down[r-c+N] = false, false, false
			}
		}
	}
}

func queensAd(c V) iter.Seq[V] {
	return func(yield func(V) bool) {
		if c > N {
			yield(1)
			return
		}
		for r := 1; r <= N; r++ {
			if !row[r] && !up[r+c] && !down[r-c+N] {
				row[r], up[r+c], down[r-c+N] = true, true, true
				for v := range queensAd(c + 1) {
					if !yield(v) {
						return
					}
				}
				row[r], up[r+c], down[r-c+N] = false, false, false
			}
		}
	}
}

// In shape B, "suspend p()" with nothing after it per result hands the
// caller's yield straight to p: no closure is made.
func queensBimpl(yield func(V) bool, c V) bool {
	if c > N {
		return yield(1)
	}
	for r := 1; r <= N; r++ {
		if !row[r] && !up[r+c] && !down[r-c+N] {
			row[r], up[r+c], down[r-c+N] = true, true, true
			if !queensB(yield, c+1) {
				return false
			}
			row[r], up[r+c], down[r-c+N] = false, false, false
		}
	}
	return true
}

func queensN(c int) int {
	if c > N {
		return 1
	}
	n := 0
	for r := 1; r <= N; r++ {
		if !row[r] && !up[r+c] && !down[r-c+N] {
			row[r], up[r+c], down[r-c+N] = true, true, true
			n += queensN(c + 1)
			row[r], up[r+c], down[r-c+N] = false, false, false
		}
	}
	return n
}

// ---- to: a built-in generator driven by every
//
//	every s +:= 1 to n

var toA func(i, j V) iter.Seq[V]

func toAd(i, j V) iter.Seq[V] {
	return func(yield func(V) bool) {
		for ; i <= j; i++ {
			if !yield(i) {
				return
			}
		}
	}
}
