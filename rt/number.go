package rt

import (
	"math"
	"math/big"
	"strconv"
	"strings"
)

// Numbers.  An integer is an int, or a Big if it does not fit one, and a
// real is a float64.  Arithmetic on two integers is integer arithmetic;
// if either operand is real, so is the result.

// parseNum returns the number that the string s denotes.
func parseNum(s string) (V, bool) {
	s = strings.Trim(s, " \t")
	if n, err := strconv.Atoi(s); err == nil {
		return Int(n), true
	}
	// a radix literal, as 16rFF
	if i := strings.IndexAny(s, "rR"); i > 0 {
		digits := s[:i]
		neg := false
		if digits[0] == '+' || digits[0] == '-' {
			neg, digits = digits[0] == '-', digits[1:]
		}
		base, err := strconv.Atoi(digits)
		if err != nil || base < 2 || base > 36 {
			return Null, false
		}
		n, ok := parseInt(s[i+1:], base)
		if ok && neg {
			n = Neg(n)
		}
		return n, ok
	}
	if strings.Trim(strings.TrimLeft(s, "+-"), "0123456789") == "" && len(s) > 0 {
		if len(strings.TrimLeft(s, "+-")) < len(s)-1 {
			return Null, false // more than one sign
		}
		n, ok := parseInt(strings.TrimLeft(s, "+-"), 10)
		if ok && s[0] == '-' {
			n = Neg(n)
		}
		return n, ok
	}
	if s == "" || strings.Trim(s, "0123456789.eE+-") != "" {
		return Null, false
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return Real(f), true
	}
	return Null, false
}

// number returns v as an int or a float64; ok is false if it is not a
// number and cannot be converted to one.
func number(v V) (n V, ok bool) {
	switch v.k {
	case kInt, kReal, kBig:
		return v, true
	case kStr:
		return parseNum(v.str())
	case kCset:
		return parseNum(v.cset().members())
	}
	return Null, false
}

func toNum(v V) V {
	n, ok := number(v)
	if !ok {
		fail(102, "numeric expected", v)
	}
	return n
}

// truncate returns the integer part of f.
func truncate(f float64, v V) int {
	if f != f || f >= 1<<63 || f < -(1<<63) {
		fail(101, "integer expected or out of range", v)
	}
	return int(f)
}

// toInt returns v as an integer.  A real is truncated.
func toInt(v V) int {
	if v.k == kInt {
		return v.n
	}
	n, ok := number(v)
	if !ok {
		fail(101, "integer expected or out of range", v)
	}
	switch n.k {
	case kReal:
		return truncate(n.real(), v)
	case kInt:
		return n.n
	}
	fail(101, "integer expected or out of range", v)
	return 0
}

// toReal returns the number n as a real.
func toReal(n V) float64 {
	switch n.k {
	case kReal:
		return n.real()
	case kBig:
		f, _ := new(big.Float).SetInt(n.big().int()).Float64()
		if math.IsInf(f, 0) {
			fail(102, "numeric expected", n) // as Icon 9 has it
		}
		return f
	}
	return float64(n.n)
}

// checked returns the real result f of an operation, if it is a number.
func checked(f float64) V {
	if math.IsInf(f, 0) || math.IsNaN(f) {
		panic(&Error{Num: 204, Msg: "real overflow, underflow, or division by zero"})
	}
	return Real(f)
}

// formatReal is the string that Icon makes of a real: ten significant
// digits, and always something that shows it is not an integer.
func formatReal(f float64) string {
	if f == 0 {
		return "0.0"
	}
	s := strconv.FormatFloat(f, 'g', 10, 64)
	if !strings.ContainsAny(s, ".e") {
		s += ".0"
	}
	return s
}

// Num returns v as a number: the result of the unary + operator.
func Num(v V) V { return toNum(v) }

// The arithmetic operators do integers that fit an int themselves, and
// leave the rest to arith.

func Add(a, b V) V {
	if a.k == kInt && b.k == kInt {
		if z := a.n + b.n; (z > a.n) == (b.n > 0) {
			return Int(z)
		}
	}
	return arith(a, b,
		func(x, y int) (int, bool) { z := x + y; return z, (z > x) == (y > 0) },
		func(x, y float64) float64 { return x + y },
		func(x, y *big.Int) *big.Int { return x.Add(x, y) })
}

func Sub(a, b V) V {
	if a.k == kInt && b.k == kInt {
		if z := a.n - b.n; (z < a.n) == (b.n > 0) {
			return Int(z)
		}
	}
	return arith(a, b,
		func(x, y int) (int, bool) { z := x - y; return z, (z < x) == (y > 0) },
		func(x, y float64) float64 { return x - y },
		func(x, y *big.Int) *big.Int { return x.Sub(x, y) })
}

// mul multiplies two ints, and reports whether the product fits.
func mul(x, y int) (int, bool) {
	if x == 0 || y == 0 {
		return 0, true
	}
	z := x * y
	return z, z/y == x && !(x == -1 && y == math.MinInt) && !(y == -1 && x == math.MinInt)
}

func Mul(a, b V) V {
	if a.k == kInt && b.k == kInt {
		if z, ok := mul(a.n, b.n); ok {
			return Int(z)
		}
	}
	return arith(a, b, mul,
		func(x, y float64) float64 { return x * y },
		func(x, y *big.Int) *big.Int { return x.Mul(x, y) })
}

func Div(a, b V) V {
	return arith(a, b,
		func(x, y int) (int, bool) {
			if y == 0 {
				failBare(201, "division by zero")
			}
			if y == -1 {
				return -x, x != math.MinInt
			}
			return x / y, true
		},
		func(x, y float64) float64 { return x / y },
		func(x, y *big.Int) *big.Int {
			if y.Sign() == 0 {
				failBare(201, "division by zero")
			}
			return x.Quo(x, y)
		})
}

func Mod(a, b V) V {
	return arith(a, b,
		func(x, y int) (int, bool) {
			if y == 0 {
				failBare(202, "remaindering by zero")
			}
			if y == -1 {
				return 0, true
			}
			return x % y, true
		},
		math.Mod,
		func(x, y *big.Int) *big.Int {
			if y.Sign() == 0 {
				failBare(202, "remaindering by zero")
			}
			return x.Rem(x, y)
		})
}

// Pow is a ^ b.
func Pow(a, b V) V {
	if base := toNum(a); toNum(b).k == kReal {
		// a power that is real is not taken of a negative number
		if base.k == kInt && base.n < 0 || base.k == kReal && base.real() < 0 || base.k == kBig && base.big().neg {
			failBare(206, "negative first argument to real exponentiation")
		}
	}
	return arith(a, b,
		func(x, y int) (int, bool) {
			if y < 0 {
				switch x {
				case 0:
					panic(&Error{Num: 204, Msg: "real overflow, underflow, or division by zero"})
				case 1:
					return 1, true
				case -1:
					if y%2 == 0 {
						return 1, true
					}
					return -1, true
				}
				return 0, true
			}
			z, ok := 1, true
			for ; y > 0 && ok; y >>= 1 {
				if y&1 == 1 {
					z, ok = mul(z, x)
				}
				if y > 1 && ok {
					x, ok = mul(x, x)
				}
			}
			return z, ok
		},
		math.Pow,
		func(x, y *big.Int) *big.Int {
			if y.Sign() < 0 {
				return x.SetInt64(0) // x is not 0, 1 or -1
			}
			if !y.IsInt64() || y.Int64() > 1<<24 {
				failBare(203, "integer overflow")
			}
			return x.Exp(x, y, nil)
		})
}

func Neg(a V) V {
	x := toNum(a)
	switch x.k {
	case kReal:
		return Real(-x.real())
	case kInt:
		if x.n != math.MinInt {
			return Int(-x.n)
		}
	}
	return norm(new(big.Int).Neg(toBig(x)))
}

// Abs is abs(x).
func Abs(a V) V {
	if Lt(a, Int(0)) {
		return Neg(a)
	}
	return toNum(a)
}

// ---- comparison
//
// A comparison succeeds or fails.  Where the program uses its result,
// which is the right operand, the compiler takes it from that operand
// with Num or Str.

func compareNum(a, b V) int {
	m, n := toNum(a), toNum(b)
	if isReal(m) || isReal(n) {
		fx, fy := toReal(m), toReal(n)
		if fx < fy {
			return -1
		} else if fx > fy {
			return 1
		}
		return 0
	}
	if m.k != kInt || n.k != kInt {
		return toBig(m).Cmp(toBig(n))
	}
	x, y := m.n, n.n
	if x < y {
		return -1
	} else if x > y {
		return 1
	}
	return 0
}

func ints(a, b V) bool { return a.k == kInt && b.k == kInt }

func Lt(a, b V) bool { return ints(a, b) && a.n < b.n || !ints(a, b) && compareNum(a, b) < 0 }
func Le(a, b V) bool { return ints(a, b) && a.n <= b.n || !ints(a, b) && compareNum(a, b) <= 0 }
func Gt(a, b V) bool { return ints(a, b) && a.n > b.n || !ints(a, b) && compareNum(a, b) > 0 }
func Ge(a, b V) bool { return ints(a, b) && a.n >= b.n || !ints(a, b) && compareNum(a, b) >= 0 }
func Eq(a, b V) bool { return ints(a, b) && a.n == b.n || !ints(a, b) && compareNum(a, b) == 0 }
func Ne(a, b V) bool { return ints(a, b) && a.n != b.n || !ints(a, b) && compareNum(a, b) != 0 }

// ---- conversion functions

// Integer is integer(x).
func Integer(x V) (V, bool) {
	n, ok := number(x)
	if !ok {
		return Null, false
	}
	if n.k == kReal {
		return fromReal(n.real())
	}
	return n, true
}

// Numeric is numeric(x).
func Numeric(x V) (V, bool) { return number(x) }

// RealOf is real(x).
func RealOf(x V) (V, bool) {
	n, ok := number(x)
	if !ok {
		return Null, false
	}
	if n.k == kBig {
		// one that is too large for a real is not converted
		f, _ := new(big.Float).SetInt(n.big().int()).Float64()
		return Real(f), !math.IsInf(f, 0)
	}
	return Real(toReal(n)), true
}

// Coerced returns b as a numeric comparison of a with b leaves it, for
// the result of the comparison: a number, and a real if a is real.
func Coerced(a, b V) V {
	m, n := toNum(a), toNum(b)
	if isReal(m) {
		return Real(toReal(n))
	}
	return n
}
