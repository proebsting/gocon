package rt

import (
	"fmt"
	"os"
	"slices"
	"strings"
)

// What follows is for a program that gocon translated to Go: where in
// the source it is, which a run-time error and &trace report, and the
// calls of its procedures that are under way, which the traceback of an
// error shows.
//
// Each procedure begins with Begin and defers Leave, which keep the
// place of its caller and put it back when the call ends.  The program
// sets Line as it goes.  A run-time error is a panic, and as it passes
// the calls under way, each adds itself to the error (see unwound).
//
// Unlike Icon's, the traceback does not end with the operation that
// raised the error, as "{1 + &null} from line 3 in a.icn": only the
// operation knows its operands, and to have each operation of the
// run-time system keep them in case of an error would cost every
// operation of every program time (doc/FINDINGS.md).

// A ProcInfo is what a translated program tells the run-time system of
// one of its procedures: its file and its name.
type ProcInfo struct {
	File, Name string
}

// Line and procNow are where the program is: the line of the source of
// what it is doing, and the procedure under way.
var (
	Line    int
	procNow = &ProcInfo{}
)

// Traces says that the run-time system writes the trace messages of
// co-expressions, as a translated program has it do.  A runner that
// writes its own (goconx) leaves it false.
var Traces bool

// tracing reports whether &trace is not zero, and if so counts it down:
// the caller then writes a trace message.
func tracing() bool {
	if Trace.n == 0 {
		return false
	}
	Trace = Int(Trace.n - 1)
	return true
}

// TraceAt writes a trace message: the file and the line, a bar for each
// of the level calls under way, and what happened.
func TraceAt(file string, line, level int, what string) {
	Flush(Output) // so that what the program wrote before is before
	if len(file) > 13 {
		file = file[len(file)-13:]
	}
	Write(Errout, Str(fmt.Sprintf("%-13s: %4d  %s%s", file, line, strings.Repeat("| ", level), what)))
}

// traceHere writes a trace message of where the program is.
func traceHere(level int, what string) { TraceAt(procNow.File, Line, level, what) }

// A place is where a program is: the procedure, and the line in it.
type place struct {
	proc *ProcInfo
	line int
}

func here() place              { return place{procNow, Line} }
func (p place) enter()         { procNow, Line = p.proc, p.line }
func (p place) String() string { return fmt.Sprintf("line %d in %s", p.line, p.proc.File) }

// maxLevel is how many calls of procedures can be under way before a
// call is run-time error 301, as in goconx (see internal/ucode/goconx).
const maxLevel = 10000

// An Activation is a call of a procedure that is under way.
//
// Begin, Return, Fail and Leave are what every call does, and are kept
// small, so that Go puts them in line in the procedure; what they do
// for &trace and for a run-time error is in functions of its own.
type Activation struct {
	proc   *ProcInfo
	own    place // where it is, while it is suspended
	caller place // where its caller is, to go back to
	state  int
}

// The states of an Activation.
const (
	active    = iota
	suspended // it suspended, and its caller has not resumed it
	ended     // it returned or failed, or its caller left it
)

// Begin begins a call of the procedure p, with the arguments args.
func Begin(p *ProcInfo, args ...V) Activation {
	if Trace.n != 0 || Level >= maxLevel {
		beginTraced(p, args) // (which may be a call too many)
	}
	Level++
	a := Activation{proc: p, caller: here()}
	procNow = p
	return a
}

// beginTraced is the rest of Begin, where &trace is not zero or the
// call is one too many.  (It is apart so that Go puts Begin in line.)
func beginTraced(p *ProcInfo, args []V) {
	if tracing() {
		traceHere(Level, p.Name+"("+traceImages(args)+")")
	}
	if Level >= maxLevel {
		panic(&Error{Num: 301, Msg: "evaluation stack overflow", Fatal: true})
	}
}

// leave ends the call: the caller goes on.
func (a *Activation) leave(state int) {
	Level--
	a.caller.enter()
	a.state = state
}

// Return ends the call with the result v.
func (a *Activation) Return(v V) (V, bool) {
	if Trace.n != 0 {
		a.traceReturn(v)
	}
	a.leave(ended)
	return v, true
}

// Fail ends the call with no result.  A generator that its caller left
// (see Yield) has ended already.
func (a *Activation) Fail() (V, bool) {
	if a.state == ended {
		return Null, false
	}
	if Trace.n != 0 {
		a.traceEnd(" failed")
	}
	a.leave(ended)
	return Null, false
}

func (a *Activation) traceReturn(v V) { a.traceEnd(" returned " + TraceImage(v)) }

// traceEnd traces the end of the call, as what says.
func (a *Activation) traceEnd(what string) {
	if tracing() {
		traceHere(Level-1, a.proc.Name+what)
	}
}

// Yield is the yield of a procedure that suspends: it is yield, with
// the call put aside while the caller has the result.  The result of a
// return, after Return, is only yielded.
func (a *Activation) Yield(yield func(V) bool) func(V) bool {
	return func(v V) bool {
		if a.state == ended {
			return yield(v)
		}
		if tracing() {
			traceHere(Level-1, a.proc.Name+" suspended "+TraceImage(v))
		}
		a.own = here()
		a.leave(suspended)
		if !yield(v) {
			a.state = ended // left: nothing more of it is traced
			return false
		}
		if tracing() {
			traceHere(Level, a.proc.Name+" resumed")
		}
		a.caller = here() // (the caller may have gone on to another line)
		Level++
		a.own.enter()
		a.state = active
		return true
	}
}

// Leave is deferred by the procedure, with what recover gives and the
// values of its parameters then.
func (a *Activation) Leave(r any, args ...V) {
	if r != nil {
		a.unwind(r, args)
	}
	if a.state == active { // (a goroutine that ends, as runtime.Goexit ends it)
		a.leave(ended)
	}
}

// unwind is Leave for a panic, r: a run-time error that passes a call
// under way adds the call to the traceback.
func (a *Activation) unwind(r any, args []V) {
	if a.state == active {
		if e, ok := r.(*Error); ok {
			e.unwound(a.proc.Name+"("+traceImages(args)+")", a.caller)
		}
		Level--
	}
	panic(r)
}

// A call is a call of a procedure that a run-time error ended, and the
// place of its caller.
type call struct {
	image  string
	caller place
}

// unwound adds the call image, whose caller was at caller, to the calls
// that the error e has passed.  The first is the one where e was raised.
func (e *Error) unwound(image string, caller place) {
	if len(e.calls) == 0 && e.Where == "" {
		e.Where = fmt.Sprintf("File %s; Line %d", procNow.File, Line)
		e.frames = slices.Clone(frames)
	}
	e.calls = append(e.calls, call{image, caller})
}

// traceback returns the traceback of an error that a translated program
// raised: the calls under way, the oldest first.
func (e *Error) traceback() string {
	var lines []string
	for i := len(e.calls) - 1; i >= 0; i-- {
		c := e.calls[i]
		if c.caller.proc.File == "" { // (main, which nothing in the program called)
			lines = append(lines, c.image)
		} else {
			lines = append(lines, c.image+" from "+c.caller.String())
		}
	}
	return "\nTraceback:\n" + strings.Join(lines, "\n")
}

// traceImages returns the images of the values, as a trace message or a
// traceback shows the arguments of a call.
func traceImages(vs []V) string {
	images := make([]string, len(vs))
	for i, v := range vs {
		images[i] = TraceImage(v)
	}
	return strings.Join(images, ",")
}

// startTrace gives &trace the value of $TRACE, as Icon does, if that is
// set.
func startTrace() {
	if s := os.Getenv("TRACE"); s != "" {
		if v, ok := Integer(Str(s)); ok && v.k == kInt {
			Trace = v
		}
	}
}
