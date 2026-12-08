// Package rt is the run-time system of Icon programs compiled by gocon.
//
// An Icon value is a V.  The null value is nil, an integer is an int and
// a string is a string, so that Go's own literals are Icon values.  An
// Icon string is a sequence of 8-bit characters: the bytes of the Go
// string, whatever they would mean as UTF-8.  A list, table, set or
// record is a pointer (*List, *Table, *Set, *Record), so that Go's == on
// two values is Icon's ===.
//
// A V can also hold a variable, a Var (var.go).  Only the result of an
// expression can be one: the Go variable of an Icon variable and the
// elements of structures hold values.
//
// An operation that can fail returns a bool, true for success.  One that
// cannot returns its value.  A generator is an iter.Seq[V].  A run-time
// error is a panic with an *Error, which Run reports.
package rt

import (
	"bufio"
	"fmt"
	"iter"
	"math"
	"os"
	"strconv"
	"strings"
)

type V = any

// Error is an Icon run-time error.
type Error struct {
	Num    int
	Msg    string
	Val    V
	HasVal bool
}

func (e *Error) Error() string {
	s := fmt.Sprintf("Run-time error %d\n%s", e.Num, e.Msg)
	if e.HasVal {
		s += "\noffending value: " + Image(e.Val)
	}
	return s
}

func fail(num int, msg string, v V) {
	panic(&Error{Num: num, Msg: msg, Val: v, HasVal: true})
}

var stdout = bufio.NewWriter(os.Stdout)

// Run runs the main procedure of a program and ends the process.
func Run(main func()) {
	defer func() {
		stdout.Flush()
		if r := recover(); r != nil {
			e, ok := r.(*Error)
			if !ok {
				panic(r)
			}
			fmt.Fprintf(os.Stderr, "\n%s\n", e)
			os.Exit(2)
		}
	}()
	main()
}

// Image returns what Icon's image(v) does.
func Image(v V) string {
	switch v := v.(type) {
	case nil:
		return "&null"
	case int:
		return strconv.Itoa(v)
	case *List:
		return fmt.Sprintf("list_%d(%d)", v.serial, len(v.e))
	case *Table:
		return fmt.Sprintf("table_%d(%d)", v.serial, v.m.live)
	case *Set:
		return fmt.Sprintf("set_%d(%d)", v.serial, v.m.live)
	case *Record:
		return fmt.Sprintf("record %s_%d(%d)", v.t.Name, v.serial, len(v.f))
	case Var:
		return Image(v.Get())
	case Cset:
		return imageCset(v)
	case string:
		var b strings.Builder
		b.WriteByte('"')
		for i := 0; i < len(v); i++ {
			imageChar(&b, v[i], '"')
		}
		b.WriteByte('"')
		return b.String()
	}
	return fmt.Sprintf("%T", v)
}

// imageChar writes the character c as image shows it inside the quotes
// that are the character quote.
func imageChar(b *strings.Builder, c, quote byte) {
	switch {
	case c == quote || c == '\\':
		b.WriteByte('\\')
		b.WriteByte(c)
	case c == '\n':
		b.WriteString(`\n`)
	case c == '\t':
		b.WriteString(`\t`)
	case c == '\b':
		b.WriteString(`\b`)
	case c == '\r':
		b.WriteString(`\r`)
	case c == '\v':
		b.WriteString(`\v`)
	case c == '\f':
		b.WriteString(`\f`)
	case c == 0x1b:
		b.WriteString(`\e`)
	case c == 0x7f:
		b.WriteString(`\d`)
	case c < ' ' || c > 0x7f:
		fmt.Fprintf(b, `\x%02x`, c)
	default:
		b.WriteByte(c)
	}
}

// ---- conversions

func toInt(v V) int {
	switch v := v.(type) {
	case int:
		return v
	case string:
		if n, err := strconv.Atoi(strings.Trim(v, " \t")); err == nil {
			return n
		}
	case Cset:
		if n, err := strconv.Atoi(strings.Trim(v.members(), " \t")); err == nil {
			return n
		}
	}
	fail(102, "numeric expected", v)
	return 0
}

func toStr(v V) string {
	switch v := v.(type) {
	case string:
		return v
	case int:
		return strconv.Itoa(v)
	case Cset:
		return v.members()
	}
	fail(103, "string expected", v)
	return ""
}

// Num returns v as a number: the result of the unary + operator.
func Num(v V) V { return toInt(v) }

// Str returns v as a string.
func Str(v V) V { return toStr(v) }

// ---- arithmetic

func overflow(v V) { fail(203, "integer overflow", v) }

func Add(a, b V) V {
	x, y := toInt(a), toInt(b)
	z := x + y
	if (z > x) != (y > 0) {
		overflow(a)
	}
	return z
}

func Sub(a, b V) V {
	x, y := toInt(a), toInt(b)
	z := x - y
	if (z < x) != (y > 0) {
		overflow(a)
	}
	return z
}

func Mul(a, b V) V {
	x, y := toInt(a), toInt(b)
	if x == 0 || y == 0 {
		return 0
	}
	z := x * y
	if z/y != x || (x == -1 && y == math.MinInt) || (y == -1 && x == math.MinInt) {
		overflow(a)
	}
	return z
}

func Div(a, b V) V {
	x, y := toInt(a), toInt(b)
	if y == 0 {
		fail(201, "division by zero", b)
	}
	if y == -1 && x == math.MinInt {
		overflow(a)
	}
	return x / y
}

func Mod(a, b V) V {
	x, y := toInt(a), toInt(b)
	if y == 0 {
		fail(202, "remaindering by zero", b)
	}
	if y == -1 {
		return 0
	}
	return x % y
}

func Neg(a V) V {
	x := toInt(a)
	if x == math.MinInt {
		overflow(a)
	}
	return -x
}

// ---- strings

// Cat is s1 || s2.
func Cat(a, b V) V { return toStr(a) + toStr(b) }

// Size is *x.
func Size(a V) V {
	switch a := a.(type) {
	case *List:
		return len(a.e)
	case *Table:
		return a.m.live
	case *Set:
		return a.m.live
	case *Record:
		return len(a.f)
	case Cset:
		return a.size()
	}
	return len(toStr(a))
}

// ---- comparison
//
// A comparison succeeds or fails.  Where the program uses its result,
// which is the right operand, the compiler takes it from that operand
// with Num or Str.

func Lt(a, b V) bool { return toInt(a) < toInt(b) }
func Le(a, b V) bool { return toInt(a) <= toInt(b) }
func Gt(a, b V) bool { return toInt(a) > toInt(b) }
func Ge(a, b V) bool { return toInt(a) >= toInt(b) }
func Eq(a, b V) bool { return toInt(a) == toInt(b) }
func Ne(a, b V) bool { return toInt(a) != toInt(b) }

func SLt(a, b V) bool { return toStr(a) < toStr(b) }
func SLe(a, b V) bool { return toStr(a) <= toStr(b) }
func SGt(a, b V) bool { return toStr(a) > toStr(b) }
func SGe(a, b V) bool { return toStr(a) >= toStr(b) }
func SEq(a, b V) bool { return toStr(a) == toStr(b) }
func SNe(a, b V) bool { return toStr(a) != toStr(b) }

// Same is a === b: the same type and the same value.
func Same(a, b V) bool { return a == b }

// ---- generators

// To is i to j.
func To(i, j V) iter.Seq[V] { return ToBy(i, j, 1) }

// ToBy is i to j by k.
func ToBy(i, j, k V) iter.Seq[V] {
	from, to, by := toInt(i), toInt(j), toInt(k)
	if by == 0 {
		fail(211, "by value equal to zero", k)
	}
	return func(yield func(V) bool) {
		for n := from; (by > 0 && n <= to) || (by < 0 && n >= to); {
			if !yield(n) {
				return
			}
			next := n + by
			if (next > n) != (by > 0) {
				return // the next value is not a machine integer
			}
			n = next
		}
	}
}

// ---- functions

func put(args []V) V {
	var last V = ""
	for _, a := range args {
		if a == nil {
			a = ""
		}
		switch a.(type) {
		case string, int, Cset:
			stdout.WriteString(toStr(a))
		default:
			fail(109, "file or string expected", a)
		}
		last = a
	}
	return last
}

// Write is write(x1, x2, ...) to standard output.
func Write(args ...V) V {
	last := put(args)
	stdout.WriteByte('\n')
	return last
}

// Writes is writes(x1, x2, ...) to standard output.
func Writes(args ...V) V { return put(args) }

// Differ is a ~=== b.
func Differ(a, b V) bool { return a != b }
