package rt

import (
	"math"
	"strconv"
	"strings"
)

// Numbers.  An integer is an int and a real is a float64.  Arithmetic on
// two integers is integer arithmetic; if either operand is real, so is
// the result.

// parseNum returns the number that the string s denotes.
func parseNum(s string) (V, bool) {
	s = strings.Trim(s, " \t")
	if n, err := strconv.Atoi(s); err == nil {
		return n, true
	}
	// a radix literal, as 16rFF
	if i := strings.IndexAny(s, "rR"); i > 0 {
		digits := s[:i]
		neg := false
		if digits[0] == '+' || digits[0] == '-' {
			neg, digits = digits[0] == '-', digits[1:]
		}
		base, err := strconv.Atoi(digits)
		if err != nil || base < 2 || base > 36 || strings.ContainsAny(s[i+1:], "+-_") {
			return nil, false
		}
		n, err := strconv.ParseInt(s[i+1:], base, 64)
		if err != nil {
			return nil, false
		}
		if neg {
			n = -n
		}
		return int(n), true
	}
	if s == "" || strings.Trim(s, "0123456789.eE+-") != "" {
		return nil, false
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return f, true
	}
	return nil, false
}

// number returns v as an int or a float64; ok is false if it is not a
// number and cannot be converted to one.
func number(v V) (n V, ok bool) {
	switch v := v.(type) {
	case int, float64:
		return v, true
	case string:
		return parseNum(v)
	case Cset:
		return parseNum(v.members())
	}
	return nil, false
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
	if n, ok := v.(int); ok {
		return n
	}
	n, ok := number(v)
	if !ok {
		fail(101, "integer expected or out of range", v)
	}
	if f, isReal := n.(float64); isReal {
		return truncate(f, v)
	}
	return n.(int)
}

func toReal(n V) float64 {
	if f, ok := n.(float64); ok {
		return f
	}
	return float64(n.(int))
}

// checked returns the real result f of an operation, if it is a number.
func checked(f float64) V {
	if math.IsInf(f, 0) || math.IsNaN(f) {
		panic(&Error{Num: 204, Msg: "real overflow, underflow, or division by zero"})
	}
	return f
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

// operands returns the two operands of an arithmetic operation as
// integers, or as reals if either is real.
func operands(a, b V) (x, y int, fx, fy float64, real bool) {
	m, n := toNum(a), toNum(b)
	x, ok1 := m.(int)
	y, ok2 := n.(int)
	if ok1 && ok2 {
		return x, y, 0, 0, false
	}
	return 0, 0, toReal(m), toReal(n), true
}

func overflow(v V) { fail(203, "integer overflow", v) }

// Num returns v as a number: the result of the unary + operator.
func Num(v V) V { return toNum(v) }

func Add(a, b V) V {
	x, y, fx, fy, real := operands(a, b)
	if real {
		return checked(fx + fy)
	}
	z := x + y
	if (z > x) != (y > 0) {
		overflow(a)
	}
	return z
}

func Sub(a, b V) V {
	x, y, fx, fy, real := operands(a, b)
	if real {
		return checked(fx - fy)
	}
	z := x - y
	if (z < x) != (y > 0) {
		overflow(a)
	}
	return z
}

func mul(x, y int, v V) int {
	if x == 0 || y == 0 {
		return 0
	}
	z := x * y
	if z/y != x || (x == -1 && y == math.MinInt) || (y == -1 && x == math.MinInt) {
		overflow(v)
	}
	return z
}

func Mul(a, b V) V {
	x, y, fx, fy, real := operands(a, b)
	if real {
		return checked(fx * fy)
	}
	return mul(x, y, a)
}

func Div(a, b V) V {
	x, y, fx, fy, real := operands(a, b)
	if real {
		return checked(fx / fy)
	}
	if y == 0 {
		fail(201, "division by zero", b)
	}
	if y == -1 && x == math.MinInt {
		overflow(a)
	}
	return x / y
}

func Mod(a, b V) V {
	x, y, fx, fy, real := operands(a, b)
	if real {
		return checked(math.Mod(fx, fy))
	}
	if y == 0 {
		fail(202, "remaindering by zero", b)
	}
	if y == -1 {
		return 0
	}
	return x % y
}

// Pow is a ^ b.
func Pow(a, b V) V {
	x, y, fx, fy, real := operands(a, b)
	if real {
		return checked(math.Pow(fx, fy))
	}
	if y < 0 {
		switch x {
		case 0:
			panic(&Error{Num: 204, Msg: "real overflow, underflow, or division by zero"})
		case 1:
			return 1
		case -1:
			if y%2 == 0 {
				return 1
			}
			return -1
		}
		return 0
	}
	z := 1
	for ; y > 0; y >>= 1 {
		if y&1 == 1 {
			z = mul(z, x, a)
		}
		if y > 1 {
			x = mul(x, x, a)
		}
	}
	return z
}

func Neg(a V) V {
	switch x := toNum(a).(type) {
	case float64:
		return -x
	case int:
		if x == math.MinInt {
			overflow(a)
		}
		return -x
	}
	return nil
}

// Abs is abs(x).
func Abs(a V) V {
	switch x := toNum(a).(type) {
	case float64:
		return math.Abs(x)
	case int:
		if x < 0 {
			return Neg(x)
		}
		return x
	}
	return nil
}

// ---- comparison
//
// A comparison succeeds or fails.  Where the program uses its result,
// which is the right operand, the compiler takes it from that operand
// with Num or Str.

func compareNum(a, b V) int {
	x, y, fx, fy, real := operands(a, b)
	if !real {
		fx, fy = float64(x), float64(y)
		if x < y {
			return -1
		} else if x > y {
			return 1
		}
		return 0
	}
	if fx < fy {
		return -1
	} else if fx > fy {
		return 1
	}
	return 0
}

func Lt(a, b V) bool { return compareNum(a, b) < 0 }
func Le(a, b V) bool { return compareNum(a, b) <= 0 }
func Gt(a, b V) bool { return compareNum(a, b) > 0 }
func Ge(a, b V) bool { return compareNum(a, b) >= 0 }
func Eq(a, b V) bool { return compareNum(a, b) == 0 }
func Ne(a, b V) bool { return compareNum(a, b) != 0 }

// ---- conversion functions

// Integer is integer(x).
func Integer(x V) (V, bool) {
	n, ok := number(x)
	if !ok {
		return nil, false
	}
	if f, isReal := n.(float64); isReal {
		if f != f || f >= 1<<63 || f < -(1<<63) {
			return nil, false
		}
		return int(f), true
	}
	return n, true
}

// Numeric is numeric(x).
func Numeric(x V) (V, bool) { return number(x) }

// Real is real(x).
func Real(x V) (V, bool) {
	n, ok := number(x)
	if !ok {
		return nil, false
	}
	return toReal(n), true
}

// Coerced returns b as a numeric comparison of a with b leaves it, for
// the result of the comparison: a number, and a real if a is real.
func Coerced(a, b V) V {
	x, y, _, fy, real := operands(a, b)
	_ = x
	if real {
		return fy
	}
	return y
}
