// Package valrep times two representations of an Icon value on integer
// arithmetic, written the way gocon's generated code calls the run-time
// system:
//
//	A  any: an integer is an int in an interface (what rt did at first)
//	S  a struct with a tag, an int64 and a pointer for everything else
//	   (what rt does now: rt/value.go)
//	N  Go's int, the floor
//
// fib is call-heavy with small numbers; sum adds numbers too large for
// Go's table of preallocated small integers.
package valrep

import (
	"testing"
	"unsafe"
)

// ---- A

type A = any

func toIntA(v A) int {
	if n, ok := v.(int); ok {
		return n
	}
	panic("numeric expected")
}

//go:noinline
func addA(a, b A) A { return toIntA(a) + toIntA(b) }

//go:noinline
func subA(a, b A) A { return toIntA(a) - toIntA(b) }

//go:noinline
func ltA(a, b A) bool { return toIntA(a) < toIntA(b) }

func fibA(n A) (A, bool) {
	if ltA(n, 2) {
		return n, true
	}
	if t1, ok := fibA(subA(n, 1)); ok {
		if t2, ok := fibA(subA(n, 2)); ok {
			return addA(t1, t2), true
		}
	}
	return nil, false
}

// ---- S

type S struct {
	k uintptr // 0 null, 1 integer, ...
	n int64
	p unsafe.Pointer
}

func intS(n int64) S { return S{k: 1, n: n} }

func toIntS(v S) int64 {
	if v.k == 1 {
		return v.n
	}
	panic("numeric expected")
}

//go:noinline
func addS(a, b S) S { return intS(toIntS(a) + toIntS(b)) }

//go:noinline
func subS(a, b S) S { return intS(toIntS(a) - toIntS(b)) }

//go:noinline
func ltS(a, b S) bool { return toIntS(a) < toIntS(b) }

func fibS(n S) (S, bool) {
	if ltS(n, intS(2)) {
		return n, true
	}
	if t1, ok := fibS(subS(n, intS(1))); ok {
		if t2, ok := fibS(subS(n, intS(2))); ok {
			return addS(t1, t2), true
		}
	}
	return S{}, false
}

// ---- N

func fibN(n int) int {
	if n < 2 {
		return n
	}
	return fibN(n-1) + fibN(n-2)
}

const fibArg, fibWant = 25, 75025

func BenchmarkFibA(b *testing.B) {
	for b.Loop() {
		if r, _ := fibA(fibArg); r != fibWant {
			b.Fatal(r)
		}
	}
}

func BenchmarkFibS(b *testing.B) {
	for b.Loop() {
		if r, _ := fibS(intS(fibArg)); r.n != fibWant {
			b.Fatal(r)
		}
	}
}

func BenchmarkFibN(b *testing.B) {
	for b.Loop() {
		if r := fibN(fibArg); r != fibWant {
			b.Fatal(r)
		}
	}
}

// s := 1000000; every i := 1 to 1000 do s +:= i

func BenchmarkSumA(b *testing.B) {
	for b.Loop() {
		var s A = 1000000
		for i := 1; i <= 1000; i++ {
			s = addA(s, i)
		}
		if s != 1500500 {
			b.Fatal(s)
		}
	}
}

func BenchmarkSumS(b *testing.B) {
	for b.Loop() {
		s := intS(1000000)
		for i := 1; i <= 1000; i++ {
			s = addS(s, intS(int64(i)))
		}
		if s.n != 1500500 {
			b.Fatal(s)
		}
	}
}

func BenchmarkSumN(b *testing.B) {
	for b.Loop() {
		s := 1000000
		for i := 1; i <= 1000; i++ {
			s += i
		}
		if s != 1500500 {
			b.Fatal(s)
		}
	}
}
