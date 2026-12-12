package rt

import (
	"fmt"
	"iter"
	"os"
	"runtime"
	"slices"
	"strconv"
	"time"
)

// Level is &level: the number of procedure calls under way.  A program
// that uses &level counts them in each of its procedures.
var Level int

var started = time.Now()

// Version is &version.
var Version = Str("Gocon Version 0.1")

// Progname is &progname.
var Progname = Str(os.Args[0])

type prognameVar struct{}

var PrognameVar = varV(prognameVar{})

func (prognameVar) Get() V       { return Progname }
func (prognameVar) Set(v V) bool { SetProgname(v); return true }

func SetProgname(v V) { Progname = Str(strOr(v, 103, "string expected")) }

// Dump is &dump.  It is kept, but nothing is dumped when the program
// ends.
var Dump = Int(0)

type dumpVar struct{}

var DumpVar = varV(dumpVar{})

func (dumpVar) Get() V       { return Dump }
func (dumpVar) Set(v V) bool { SetDump(v); return true }

func SetDump(v V) { Dump = Int(toInt(v)) }

// Host is &host.
func Host() V {
	name, err := os.Hostname()
	if err != nil {
		return Str("localhost")
	}
	return Str(name)
}

// Date is &date, Clock is &clock and Dateline is &dateline.
func Date() V     { return Str(time.Now().Format("2006/01/02")) }
func Clock() V    { return Str(time.Now().Format("15:04:05")) }
func Dateline() V { return Str(time.Now().Format("Monday, January 2, 2006  3:04 pm")) }

// Time is &time: the milliseconds since the program started.
func Time() V { return Int(int(time.Since(started).Milliseconds())) }

// Features is &features.
func Features() iter.Seq[V] {
	return func(yield func(V) bool) {
		system := "UNIX"
		if runtime.GOOS == "windows" {
			system = "MS Windows"
		}
		fs := []string{system}
		if runtime.GOOS == "darwin" {
			fs = append(fs, "Macintosh")
		}
		fs = append(fs, "ASCII", "co-expressions", "environment variables", "keyboard functions",
			"large integers", "pipes", "system function")
		for _, f := range append(fs, added...) {
			if !yield(Str(f)) {
				return
			}
		}
	}
}

// added has the features that extensions add (see Feature).
var added []string

// Feature adds f to &features, after Icon's own, if it is not there.
// An extension adds its features as the program is given it; the
// translator adds those of the extensions of the Icon system, so that
// the preprocessor defines their symbols.
func Feature(f string) {
	if !slices.Contains(added, f) {
		added = append(added, f)
	}
}

// Limit is the n of "e \ n", as a count of results.
func Limit(n V) int {
	k := toInt(n)
	if k < 0 {
		fail(205, "invalid value", n)
	}
	return k
}

// Collections, Regions and Storage are &collections, &regions and
// &storage.  Go manages storage as one heap: that is reported as the
// block region, and the static and string regions as empty.
func Collections() iter.Seq[V] {
	return func(yield func(V) bool) {
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		_ = yield(Int(collects+int(m.NumGC)-forced)) && yield(Int(0)) && yield(Int(0)) && yield(Int(int(m.NumGC)-forced))
	}
}

func Regions() iter.Seq[V] {
	return func(yield func(V) bool) {
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		_ = yield(Int(0)) && yield(Int(0)) && yield(Int(int(m.HeapSys)))
	}
}

func Storage() iter.Seq[V] {
	return func(yield func(V) bool) {
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		_ = yield(Int(0)) && yield(Int(0)) && yield(Int(int(m.HeapAlloc)))
	}
}

// Trace is &trace.  The run-time system writes no trace: a program that
// gocon translated has none, and an interpreter writes its own.  But
// each line that Icon would write counts &trace down, which a program
// can see, so a translated program counts what it does not write: see
// CountTrace and TraceCall.
var Trace = Int(0)

// CountTrace has the run-time system count &trace down for the events
// of co-expressions that Icon traces: an activation, a result, and a
// failure.  A translated program that uses &trace sets it; a runner
// that writes the lines counts them as it writes them.
var CountTrace bool

// countTrace counts &trace down for an event that Icon traces.
func countTrace() {
	if Trace.n != 0 {
		Trace = Int(Trace.n - 1)
	}
}

// A TracedCall counts &trace down for the events of a call of a
// procedure of a translated program that uses &trace: the call, each
// suspension and the resumption after it, and the return or failure.
// TraceCall begins it, as the procedure begins; End is deferred, and a
// generator's yield is Yield's.
type TracedCall struct {
	over bool // it has returned, or its caller has left it: no more is counted
}

func TraceCall() *TracedCall {
	countTrace()
	return &TracedCall{}
}

// Yield is yield, with the suspension and the resumption counted.
func (c *TracedCall) Yield(yield func(V) bool) func(V) bool {
	return func(v V) bool {
		if c.over {
			return yield(v) // the value of return (see Return)
		}
		countTrace()
		if !yield(v) {
			c.over = true // left: Icon traces nothing more of it
			return false
		}
		countTrace()
		return true
	}
}

// Return counts a generator's return, which yields its value: that is
// not a suspension.
func (c *TracedCall) Return() {
	countTrace()
	c.over = true
}

// End counts the end of the call, unless that is counted already.
func (c *TracedCall) End() {
	if !c.over {
		countTrace()
	}
}

type traceVar struct{}

var TraceVar = varV(traceVar{})

func (traceVar) Get() V       { return Trace }
func (traceVar) Set(v V) bool { SetTrace(v); return true }

func SetTrace(v V) { Trace = Int(toInt(v)) }

// Runerr is runerr(i, x): it ends the program with run-time error i.
func Runerr(i, x V) V {
	n := toInt(i)
	msg := errorText[n]
	if msg == "" {
		msg = "program-defined error"
	}
	panic(&Error{Num: n, Msg: msg, Val: x, HasVal: !x.IsNull()})
}

var errorText = map[int]string{
	101: "integer expected or out of range", 102: "numeric expected", 103: "string expected",
	104: "cset expected", 105: "file expected", 106: "procedure or integer expected",
	107: "record expected", 108: "list expected", 109: "string or file expected",
	110: "string or list expected", 111: "variable expected", 112: "invalid type to size operation",
	113: "invalid type to random operation", 114: "invalid type to subscript operation",
	115: "structure expected", 116: "invalid type to element generator", 117: "missing main procedure",
	118: "co-expression expected", 119: "set expected", 120: "two csets or two sets expected",
	121: "function not supported", 122: "set or table expected", 123: "invalid type",
	124: "table expected", 125: "list, record, or set expected", 126: "list or record expected",
	201: "division by zero", 202: "remaindering by zero", 203: "integer overflow",
	204: "real overflow, underflow, or division by zero", 205: "invalid value",
	206: "negative first argument to real exponentiation", 207: "invalid field name",
	208: "second and third arguments to map of unequal length", 209: "invalid second argument to open",
	210: "non-ascending arguments to detab/entab", 211: "by value equal to zero",
	212: "attempt to read file not open for reading", 213: "attempt to write file not open for writing",
	214: "input/output error", 215: "attempt to refresh &main", 216: "external function not found",
	301: "evaluation stack overflow", 302: "memory violation", 303: "inadequate space for evaluation stack",
	304: "inadequate space in qualifier list", 305: "inadequate space for static allocation",
	306: "inadequate space in string region", 307: "inadequate space in block region",
	308: "system stack overflow in co-expression", 401: "co-expressions not implemented",
	402: "program not compiled with debugging option", 500: "program malfunction",
	600: "vidget usage error",
}

// Name is name(v): the name of the variable v.  The translator gives the
// name of a variable that the program names; this is for the others.
func Name(v V) V { return NameIn(v, nil) }

// NameIn is Name for an interpreter, which knows the names of its own
// variables: named gives the name of the variable *p, if it is one of
// them.
func NameIn(v V, named func(p *V) (string, bool)) V {
	s, ok := nameOf(v, named)
	if !ok {
		fail(111, "variable expected", v)
	}
	return Str(s)
}

func nameOf(v V, named func(p *V) (string, bool)) (string, bool) {
	if v.k == kProc {
		return v.proc().name, true // (a procedure that the program names, given as its value)
	}
	if v.k != kVar {
		return "", false
	}
	switch x := v.val().(type) {
	case namedVar:
		return x.name, true
	case errorsVar:
		return "&error", true
	case field:
		return x.r.t.Name + "." + x.r.t.Fields[x.i], true
	case listElem:
		return "L[" + strconv.Itoa(x.i+1) + "]", true
	case tableElem:
		return "T[" + Image(x.key) + "]", true
	case *substr:
		// the name of the variable it is part of, with where it is in
		// that: s[3+:2][1] is s[3:4]
		i, j, base := x.i, x.j, x.base
		for {
			b, ok := base.(*substr)
			if !ok {
				break
			}
			i, j, base = i+b.i, j+b.i, b.base
		}
		s, ok := nameOf(varV(base), named)
		return fmt.Sprintf("%s[%d:%d]", s, i+1, j+1), ok
	case posVar:
		return "&pos", true
	case subjectVar:
		return "&subject", true
	case randomVar:
		return "&random", true
	case traceVar:
		return "&trace", true
	}
	if p := RefOf(v); named != nil && p != nil {
		return named(p)
	}
	if r, ok := refOf(v.variable()); named != nil && ok {
		return named(r.p)
	}
	return "", false
}

// Delay is delay(i): it waits i milliseconds.
func Delay(i V) V {
	time.Sleep(time.Duration(toInt(i)) * time.Millisecond)
	return Null
}

// Allocated is &allocated: the storage allocated since the program
// began, all of it counted as blocks.
func Allocated() iter.Seq[V] {
	return func(yield func(V) bool) {
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		_ = yield(Int(int(m.TotalAlloc))) && yield(Int(0)) && yield(Int(0)) && yield(Int(int(m.TotalAlloc)))
	}
}

// Chdir is chdir(s), which fails if the directory cannot be made the
// current one.
func Chdir(s V) (V, bool) {
	if os.Chdir(toStr(s)) != nil {
		return Null, false
	}
	return Null, true
}
