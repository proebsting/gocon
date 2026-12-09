package rt

import (
	"math"
	"math/big"
	"strings"
)

// A Big is an integer that does not fit an int.
//
// It is a value that Go compares with ==, as it does the other numbers,
// so that === and the keys of tables need nothing special: the sign and
// the magnitude as bytes.  Arithmetic on one goes by way of math/big,
// and a result that fits an int is an int again, so a number has one
// representation.
type Big struct {
	neg bool
	mag string // big-endian, with no leading zero byte
}

func (b Big) int() *big.Int {
	z := new(big.Int).SetBytes([]byte(b.mag))
	if b.neg {
		z.Neg(z)
	}
	return z
}

func (b Big) String() string { return b.int().String() }

// norm returns the integer z as a value: an int if it fits.
func norm(z *big.Int) V {
	if z.IsInt64() {
		return int(z.Int64())
	}
	return Big{z.Sign() < 0, string(z.Bytes())}
}

// toBig returns the number n, which is not real, as a big.Int.
func toBig(n V) *big.Int {
	if b, ok := n.(Big); ok {
		return b.int()
	}
	return big.NewInt(int64(n.(int)))
}

// BigInt is the value of an integer literal that does not fit an int.
func BigInt(decimal string) V {
	z, ok := new(big.Int).SetString(decimal, 10)
	if !ok {
		panic("gocon: bad integer literal " + decimal)
	}
	return norm(z)
}

// parseInt returns the integer that digits denote in the given base.
func parseInt(digits string, base int) (V, bool) {
	if digits == "" || strings.ContainsAny(digits, "+-_") {
		return nil, false
	}
	z, ok := new(big.Int).SetString(digits, base)
	if !ok {
		return nil, false
	}
	return norm(z), true
}

// fromReal returns the integer part of f as an integer of any size.
func fromReal(f float64) (V, bool) {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return nil, false
	}
	z, _ := big.NewFloat(f).Int(nil)
	return norm(z), true
}

func isReal(n V) bool { _, ok := n.(float64); return ok }

// arith is an arithmetic operation on a and b.  small does it on ints,
// and reports whether the result fits; real does it on reals; large
// does it on integers of any size.
func arith(a, b V, small func(x, y int) (int, bool), real func(x, y float64) float64,
	large func(x, y *big.Int) *big.Int) V {
	m, n := toNum(a), toNum(b)
	if isReal(m) || isReal(n) {
		return checked(real(toReal(m), toReal(n)))
	}
	x, ok1 := m.(int)
	y, ok2 := n.(int)
	if ok1 && ok2 {
		if z, ok := small(x, y); ok {
			return z
		}
	}
	return norm(large(toBig(m), toBig(n)))
}

// bits is a function on the bits of two integers.
func bits(a, b V, small func(x, y int) int, large func(z, x, y *big.Int) *big.Int) V {
	m, n := toInteger(a), toInteger(b)
	x, ok1 := m.(int)
	y, ok2 := n.(int)
	if ok1 && ok2 {
		return small(x, y)
	}
	return norm(large(new(big.Int), toBig(m), toBig(n)))
}

// toInteger returns v as an integer of any size.
func toInteger(v V) V {
	n, ok := Integer(v)
	if !ok {
		fail(101, "integer expected or out of range", v)
	}
	return n
}
