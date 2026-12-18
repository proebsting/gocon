package rt

import (
	"fmt"
	"iter"
	"strings"
	"unsafe"
)

// What follows is for a program that is not Go text that gocon wrote: an
// interpreter (see internal/ucode/goconx), which has the variables of the Icon
// program in slices of its own and its procedures as data.

// A V that is a variable points to a Var, but for a named variable it
// may point to the V itself: V.n says which.  That way to refer to a
// variable allocates nothing.
const (
	isVar   = iota // p is a *Var
	isRef          // p is the *V of a variable
	isLocal        // the same, of a variable that ends with a call
)

// Local is Ref for a local variable or parameter of a call of an Icon
// procedure.  Such a variable is no more when the call returns: see
// Returned.
func Local(p *V) V { return V{p: unsafe.Pointer(p), n: isLocal, k: kVar} }

// a local variable, as a Var
type local struct{ ref }

// Returned is what a procedure that returns or suspends v gives its
// caller: v, or its value if it is a local variable of the call, or part
// of one.
func Returned(v V) V {
	if v.k != kVar {
		return v
	}
	if v.n == isLocal {
		return *(*V)(v.p)
	}
	if v.n == isVar {
		if s, ok := v.variable().(*substr); ok {
			if _, ok := s.base.(local); ok {
				return s.Get()
			}
		}
	}
	return v
}

// IsVar reports whether v is a variable.
func IsVar(v V) bool { return v.k == kVar }

// IntOf returns the integer v as an int; it is an error if v is not an
// integer that fits one.
func IntOf(v V) int { return toInt(v) }

// NewProcOf is NewProc for a procedure that the caller has as impl.
func NewProcOf(name string, arity int, impl any, call func(args []V) iter.Seq[V]) V {
	v := NewProc(name, arity, call)
	v.proc().impl = impl
	return v
}

// AsProc returns the Proc that v is, if it is a procedure, function or
// record constructor.
func AsProc(v V) (*Proc, bool) {
	if v.k != kProc {
		return nil, false
	}
	return v.proc(), true
}

// Callee returns what a call of f with n arguments calls: a Proc, or
// (if that is nil) the integer that selects an argument.
func Callee(f V, n int) (*Proc, int) { return callable(f, n) }

// Impl returns what NewProcOf was given for p, or nil.
func (p *Proc) Impl() any { return p.impl }

// Variables reports whether p is given its arguments as variables, as
// the assignments are.
func (p *Proc) Variables() bool { return p.variables }

// Name returns the name of p.
func (p *Proc) Name() string { return p.name }

// Results calls p.
func (p *Proc) Results(args []V) iter.Seq[V] { return p.call(p.fit(args)) }

// Arity returns the number of parameters of p, or -n if the n'th takes
// all the arguments that are left.
func (p *Proc) Arity() int { return p.arity }

// steppers has the functions whose results can be had one at a time
// without a sequence: see Stepper.
var steppers = map[string]func(args []V) func() (V, bool){"find": findStep, "upto": uptoStep}

// What an interpreter asks of a Proc at each call is found once, and
// kept in it.
func (p *Proc) classify() {
	p.classified = true
	if funcs[p.name] == p {
		p.stepper = steppers[p.name]
	}
}

// Single reports whether p has one result at most, which Once then
// gives.  It is so for a record constructor, and for the functions and
// operators that do not generate.
func (p *Proc) Single() bool { return p.once != nil }

// Once calls p, which must be Single, and returns its result: what
// Results would give, without a sequence made for it.
func (p *Proc) Once(args []V) (V, bool) { return p.once(p.fit(args)) }

// Stepper returns a function that gives the results of p(args...) one
// at a time, and false after the last, or nil if p has none such.  It
// is the sequence that Results gives, for one who would otherwise use
// iter.Pull: that makes a coroutine of the sequence, and switches to it
// for each result.  The functions that generate most often have one.
// args must be as many as p has parameters.
func (p *Proc) Stepper(args []V) func() (V, bool) {
	if !p.classified {
		p.classify()
	}
	if p.stepper == nil {
		return nil
	}
	return p.stepper(args)
}

// findStep is Find, a result at a time.
func findStep(a []V) func() (V, bool) {
	sub := toStr(a[0])
	s, lo, hi, ok := scanned(a[1:])
	return func() (V, bool) {
		if !ok || lo+len(sub) > hi {
			return Null, false
		}
		k := strings.Index(s[lo:hi], sub)
		if k < 0 {
			ok = false
			return Null, false
		}
		lo += k + 1
		return Int(lo), true
	}
}

// uptoStep is Upto, a result at a time.
func uptoStep(a []V) func() (V, bool) {
	set := toCset(a[0])
	s, k, hi, ok := scanned(a[1:])
	return func() (V, bool) {
		for ; ok && k < hi; k++ {
			if set.has(s[k]) {
				k++
				return Int(k), true
			}
		}
		return Null, false
	}
}

// BangStep is BangOf, a result at a time, for a list, a record or a
// string; for anything else it returns nil.
func BangStep(x V) func() (V, bool) {
	var base Var
	isVar := x.k == kVar
	if isVar {
		base = x.variable()
		x = base.Get()
	}
	i := -1
	switch x.k {
	case kList:
		l := x.list()
		return func() (V, bool) {
			if i++; i < len(l.e) {
				return varV(listElem{l, i}), true
			}
			return Null, false
		}
	case kRecord:
		r := x.rec()
		return func() (V, bool) {
			if i++; i < len(r.f) {
				return varV(field{r, i}), true
			}
			return Null, false
		}
	case kStr:
		if isVar { // (it is read again each time: see BangOf)
			return func() (V, bool) {
				if i++; i < len(toStr(base.Get())) {
					return substrV(base, i, i+1), true
				}
				return Null, false
			}
		}
		s := x.str()
		return func() (V, bool) {
			if i++; i < len(s) {
				return Str(s[i : i+1]), true
			}
			return Null, false
		}
	}
	return nil
}

// Ended reports whether c is a co-expression that has no more results.
func Ended(c V) bool { return c.k == kCoexp && c.coexp().done }

// SetNote has the co-expression c keep note, for an interpreter, and
// Note returns what it keeps.  A co-expression that ^c makes keeps
// nothing.
func SetNote(c V, note any) { toCoexp(c).note = note }
func Note(c V) any          { return toCoexp(c).note }

// AtExit has f called when the program ends: when its main procedure
// returns, or it calls exit or stop, or a run-time error ends it.
func AtExit(f func()) { atExit = append(atExit, f) }

// Dumps says that &dump is to be honoured: an interpreter, which keeps
// a Frame for each call under way, sets it.  Then if &dump is not zero
// when the program ends, the variables are written, as display(1)
// writes them (see termination).
var Dumps bool

// termination writes the termination dump, if there is to be one.
func termination() {
	if Dumps && Dump.n != 0 {
		errout.w.Flush()
		put(errout, []V{Str("\nTermination dump:\n\n" + displayed(len(frames), "co-expression #"+fmt.Sprint(curCo.serial)+"("+fmt.Sprint(curCo.count)+")\n"))}, "")
	}
}

// Function returns the function called name, if there is one.
func Function(name string) (V, bool) {
	f, ok := funcs[name]
	return procV(f), ok
}

// Converted is for what a panic gave.  It reports whether that is a
// run-time error that &error makes a failure; it is then noted for
// &errornumber and the rest.
func Converted(r any) bool {
	e, ok := r.(*Error)
	if !ok || e.Fatal || Errors.n == 0 {
		return false
	}
	Errors.n--
	lastError = e
	return true
}

// Die ends the program for the run-time error that a panic gave.
func Die(r any) { die(r) }

// A FrameVars gives the names and the variables of a call under way
// when they are asked for.
type FrameVars interface {
	Vars() (names []string, vars []*V)
}

// Begin makes f the frame of a call of proc, whose variables from has.
func (f *Frame) Begin(proc string, from FrameVars) { f.proc, f.from = proc, from }

// fill gets the variables of a frame that Begin made.
func (f *Frame) fill() {
	if f.from != nil {
		f.names, f.vars = f.from.Vars()
	}
}

// Elements returns the elements of the list l, or the fields of the
// record l, for "f ! l".
func Elements(l V) []V {
	switch l.k {
	case kList:
		return append([]V(nil), l.list().e...)
	case kRecord:
		return append([]V(nil), l.rec().f...)
	}
	fail(126, "list or record expected", l)
	return nil
}

// StringOf returns the string v as a Go string.
func StringOf(v V) string { return toStr(v) }

// AsInt returns v as an int, if it is an integer that fits one.
func AsInt(v V) (int, bool) { return v.n, v.k == kInt }

// refOf returns the variable x as a ref, if it is a named variable.
func refOf(x Var) (ref, bool) {
	switch x := x.(type) {
	case ref:
		return x, true
	case local:
		return x.ref, true
	}
	return ref{}, false
}

// RefOf returns the place of the value of the variable v, if v is a
// named variable that Ref or Local made.
func RefOf(v V) *V {
	if v.k == kVar && v.n != isVar {
		return (*V)(v.p)
	}
	return nil
}

// Told is what the run-time system has been told of a program: its
// procedures, record types and global variables, and what extensions
// gave it.
type Told struct {
	procs       map[string]*Proc
	vars        map[string]*V
	recordTypes map[string]*RecordType
	globals     map[string]*V
	used        []string
	extended    extensions
	theirs      map[string]*Proc // the functions of the extensions
}

// Forget drops what the run-time system has been told of a program, and
// returns it.  An interpreter calls it before it loads a program, since
// the process may have Go text that gocon wrote, such as the
// translator, which told of its own.  Recall puts back what Forget
// returned, in place of what there is: the translator can then run
// again.
func Forget() *Told {
	t := &Told{procs, vars, recordTypes, globals, used, extended, extended.drop()}
	procs, vars = map[string]*Proc{}, map[string]*V{}
	recordTypes, globals = map[string]*RecordType{}, map[string]*V{}
	used = nil
	extended = extensions{}
	return t
}

func Recall(t *Told) {
	procs, vars, recordTypes, globals, used = t.procs, t.vars, t.recordTypes, t.globals, t.used
	extended.drop()
	extended = t.extended
	extended.put(t.theirs)
}

// TraceImage returns v as Icon shows a value in a line of tracing or in
// the traceback of an error: as display does, and for a variable with
// its value, as in "&pos = 1" or "(variable = 3)".
func TraceImage(v V) string {
	if v.k != kVar {
		return report(v)
	}
	if v.n == isVar {
		switch x := v.variable().(type) {
		case posVar, subjectVar, randomVar, traceVar, errorsVar, dumpVar, prognameVar:
			return Name(v).str() + " = " + report(x.Get())
		case *substr:
			// what it is part of, which may itself be part of a variable
			i, base := x.i, x.base
			for {
				inner, ok := base.(*substr)
				if !ok {
					break
				}
				i, base = i+inner.i, inner.base
			}
			whole := report(base.Get())
			if _, ok := base.(subjectVar); ok {
				whole = "&subject"
			}
			if x.j-x.i == 1 {
				return fmt.Sprintf("%s[%d] = %s", whole, i+1, report(x.Get()))
			}
			return fmt.Sprintf("%s[%d+:%d] = %s", whole, i+1, x.j-x.i, report(x.Get()))
		}
	}
	return "(variable = " + report(Deref(v)) + ")"
}
