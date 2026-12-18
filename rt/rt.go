// Package rt is the run-time system of Icon programs compiled by gocon.
//
// An Icon value is a V (value.go): a small struct that says what kind of
// value it is and holds an integer or a real itself, a string as the
// address and length of its characters, and anything else as a pointer.
// Int, Real and Str make one of a Go value, and Null is the null value.
// An Icon string is a sequence of 8-bit characters: the bytes of the Go
// string, whatever they would mean as UTF-8.  Go's == on two values is
// not Icon's ===, which is Same.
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
	"fmt"
	"iter"
	"math"
	"math/big"
	"os"
	"runtime/debug"
	"runtime/pprof"
	"strconv"
	"strings"

	"gocon/ext"
)

// Error is an Icon run-time error.
type Error struct {
	Num    int
	Msg    string
	Val    V
	HasVal bool
	Where  string // "File f; Line n", if the program knows where it is
	Trace  string // the calls under way, if it knows that
	Fatal  bool   // &error does not make it a failure, as it does not 301

	// Startup is set for an error before the program begins, which
	// Icon reports "in startup code", with no file, line or traceback
	Startup bool

	// in a translated program (see translated.go): the calls it passed,
	// and those under way when it was raised, for the termination dump
	calls  []call
	frames []*Frame
}

func (e *Error) Error() string {
	s := fmt.Sprintf("Run-time error %d\n", e.Num)
	if e.Startup {
		s = fmt.Sprintf("Run-time error %d in startup code\n", e.Num)
	}
	if e.Where != "" {
		s += e.Where + "\n"
	}
	s += e.Msg
	if e.HasVal {
		s += "\noffending value: " + report(e.Val)
	}
	if e.Trace == "" && len(e.calls) > 0 {
		return s + e.traceback()
	}
	return s + e.Trace
}

func fail(num int, msg string, v V) {
	panic(&Error{Num: num, Msg: msg, Val: v, HasVal: true})
}

// MissingMain is what a program with no procedure main runs in its
// place: run-time error 117, which Icon raises when such a program
// starts.  The book counts it among the run-time errors (Appendix G),
// so the program is not refused when it is translated or linked.
func MissingMain() {
	panic(&Error{Num: 117, Msg: "missing main procedure", Fatal: true, Startup: true})
}

// Run runs the main procedure of a program, and what is to be done when
// a program ends.
func Run(main func()) {
	if embedded != nil {
		// inside a process that goes on after it: see Embedded
		defer func() {
			if r := recover(); r != nil {
				die(r)
			}
		}()
		main()
		return
	}
	// An Icon program makes many small strings that it soon drops, and
	// Go's usual heap goal, twice what is live, has it collect too often.
	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(400)
	}
	if Traces {
		startTrace() // (a translated program: goconx gives &trace its value itself)
	}
	// GOCON_CPUPROFILE names a file to write a CPU profile to.
	if name := os.Getenv("GOCON_CPUPROFILE"); name != "" {
		if f, err := os.Create(name); err == nil && pprof.StartCPUProfile(f) == nil {
			atExit = append(atExit, pprof.StopCPUProfile)
		}
	}
	defer func() {
		r := recover()
		if r != nil {
			die(r)
		}
		flushAll()
		termination()
		for _, f := range atExit {
			f()
		}
	}()
	main()
}

// die ends the program for the run-time error r, which a panic gave.
func die(r any) {
	e, ok := r.(*Error)
	if !ok {
		panic(r)
	}
	if embedded != nil {
		flushAll()
		fmt.Fprintf(errout.w, "\n%s\n", e)
		errout.w.Flush()
		embedded.Error = e
		leave(1)
	}
	flushAll()
	fmt.Fprintf(os.Stderr, "\n%s\n", e)
	if e.frames != nil {
		frames = e.frames // (as they were when it was raised)
	}
	termination()
	flushAll()
	for _, f := range atExit {
		f()
	}
	os.Exit(1) // as Icon does
}

// Image returns what Icon's image(v) does.
func Image(v V) string {
	switch v := v.val().(type) {
	case nil:
		return "&null"
	case int:
		return strconv.Itoa(v)
	case float64:
		return formatReal(v)
	case Big:
		// Icon shows only the size of a very long one: the power of ten
		// that is nearest to it.
		if x := v.int(); x.BitLen() >= 99 {
			mant := new(big.Float)
			exp := new(big.Float).SetInt(x).MantExp(mant)
			m, _ := mant.Abs(mant).Float64()
			return fmt.Sprintf("integer(~10^%d)", int(math.Floor(math.Log10(m)+float64(exp)*math.Log10(2)+0.5)))
		}
		return v.String()
	case *List:
		return fmt.Sprintf("list_%d(%d)", v.serial, len(v.e))
	case *Table:
		return fmt.Sprintf("table_%d(%d)", v.serial, v.m.live)
	case *Set:
		return fmt.Sprintf("set_%d(%d)", v.serial, v.m.live)
	case *Record:
		return fmt.Sprintf("record %s_%d(%d)", v.t.Name, v.serial, len(v.f))
	case *Proc:
		return v.kind + " " + v.name
	case *Coexp:
		return v.image()
	case *File:
		return v.image()
	case ext.Object:
		return v.Image()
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

func toStr(v V) string {
	switch v.k {
	case kStr:
		return v.str()
	case kInt:
		return strconv.Itoa(v.n)
	case kReal:
		return formatReal(v.real())
	case kBig:
		return v.big().String()
	case kCset:
		return v.cset().members()
	}
	fail(103, "string expected", v)
	return ""
}

// isStr reports whether v is a string or can be made one.
func isStr(v V) bool {
	switch v.k {
	case kStr, kInt, kReal, kBig, kCset:
		return true
	}
	return false
}

// strOr is toStr, but with the error num if v cannot be a string.
func strOr(v V, num int, msg string) string {
	if !isStr(v) {
		fail(num, msg, v)
	}
	return toStr(v)
}

// StrOf returns v as a string.
func StrOf(v V) V {
	if v.k == kStr {
		return v
	}
	return Str(toStr(v))
}

// ---- strings

// Cat is s1 || s2.
func Cat(a, b V) V { return Str(cat(toStr(a), toStr(b))) }

// Size is *x.
func Size(a V) V {
	return Int(Len(a))
}

// Len is *x as an int of Go.
func Len(a V) int {
	switch a.k {
	case kStr:
		return a.n
	case kList:
		return len(a.list().e)
	case kTable:
		return a.table().m.live
	case kSet:
		return a.set().m.live
	case kRecord:
		return len(a.rec().f)
	case kCset:
		return a.cset().size()
	case kCoexp:
		return a.coexp().count
	}
	return len(strOr(a, 112, "invalid type to size operation"))
}

func SLt(a, b V) bool { return toStr(a) < toStr(b) }
func SLe(a, b V) bool { return toStr(a) <= toStr(b) }
func SGt(a, b V) bool { return toStr(a) > toStr(b) }
func SGe(a, b V) bool { return toStr(a) >= toStr(b) }
func SEq(a, b V) bool { return toStr(a) == toStr(b) }
func SNe(a, b V) bool { return toStr(a) != toStr(b) }

// ---- generators

// To is i to j.
func To(i, j V) iter.Seq[V] { return ToBy(i, j, Int(1)) }

// ToBy is i to j by k.
func ToBy(i, j, k V) iter.Seq[V] {
	from, to, by := toInt(i), toInt(j), toInt(k)
	if by == 0 {
		fail(211, "by value equal to zero", k)
	}
	return func(yield func(V) bool) {
		for n := from; (by > 0 && n <= to) || (by < 0 && n >= to); {
			if !yield(Int(n)) {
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

// atExit has what is done when the program ends.
var atExit []func()

// failBare is fail for an error that has no offending value.
func failBare(num int, msg string) {
	panic(&Error{Num: num, Msg: msg})
}
