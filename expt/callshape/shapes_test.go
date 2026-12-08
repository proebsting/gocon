package callshape

import "testing"

const fibArg, fibWant = 25, 75025

func check(b *testing.B, got, want int) {
	if got != want {
		b.Fatalf("got %d, want %d", got, want)
	}
}

func BenchmarkFibA(b *testing.B) {
	for b.Loop() {
		r := -1
		for v := range fibA(fibArg) {
			r = v
			break
		}
		check(b, r, fibWant)
	}
}

func BenchmarkFibAd(b *testing.B) {
	for b.Loop() {
		r := -1
		for v := range fibAd(fibArg) {
			r = v
			break
		}
		check(b, r, fibWant)
	}
}

func BenchmarkFibB(b *testing.B) {
	for b.Loop() {
		r := -1
		fibB(func(v V) bool { r = v; return false }, fibArg)
		check(b, r, fibWant)
	}
}

func BenchmarkFibC(b *testing.B) {
	for b.Loop() {
		r, _ := fibC(fibArg)
		check(b, r, fibWant)
	}
}

func BenchmarkFibCd(b *testing.B) {
	for b.Loop() {
		r, _ := fibCd(fibArg)
		check(b, r, fibWant)
	}
}

func BenchmarkFibN(b *testing.B) {
	for b.Loop() {
		check(b, fibN(fibArg), fibWant)
	}
}

func BenchmarkQueensA(b *testing.B) {
	for b.Loop() {
		n := 0
		for range queensA(1) {
			n++
		}
		check(b, n, 92)
	}
}

func BenchmarkQueensAd(b *testing.B) {
	for b.Loop() {
		n := 0
		for range queensAd(1) {
			n++
		}
		check(b, n, 92)
	}
}

func BenchmarkQueensB(b *testing.B) {
	for b.Loop() {
		n := 0
		queensB(func(V) bool { n++; return true }, 1)
		check(b, n, 92)
	}
}

func BenchmarkQueensN(b *testing.B) {
	for b.Loop() {
		check(b, queensN(1), 92)
	}
}

func BenchmarkToA(b *testing.B) {
	for b.Loop() {
		s := 0
		for v := range toA(1, 1000) {
			s += v
		}
		check(b, s, 500500)
	}
}

func BenchmarkToAd(b *testing.B) {
	for b.Loop() {
		s := 0
		for v := range toAd(1, 1000) {
			s += v
		}
		check(b, s, 500500)
	}
}

func BenchmarkToN(b *testing.B) {
	for b.Loop() {
		s := 0
		for v := 1; v <= 1000; v++ {
			s += v
		}
		check(b, s, 500500)
	}
}
