// Package run is what a program that fastirgo writes needs besides the
// run-time system: the procedures as rt sees them, the frames of their
// calls, invocations of generators, co-expressions, and the tracebacks of
// errors.
//
// fastirgo makes each procedure a Go function, its Code, in the shape
// that proto/seq/DESIGN.md in Jcon's repository describes: a generator
// is given a function, its yield, that runs the code that uses each
// result, and returns whether the generator is to give another.  So an
// invocation that may be resumed passes a closure, the code from it to
// its ResumeSites, and what is waiting to be resumed is on Go's stack.
// The variables of a call are Go variables, which the closures share;
// the frame has only the parameters (and, in a program that calls
// display, variable or name, the locals), and what a traceback reads.
// A site resumed in place, with no closure, keeps what it needs in a
// Go variable: a stepper (Stepper), &pos, or a variable's old value
// (Reversible).
package run

import (
	"fmt"
	"iter"
	"os"
	"slices"
	"strconv"
	"strings"

	"gocon/rt"
)

// A Program is the global variables of a program and its procedures.
type Program struct {
	Name    string   // what &progname is
	Names   []string // of the globals
	Globals []rt.V
	Procs   []*Proc
}

// A Proc is a procedure: what fastirgo writes of it.
type Proc struct {
	Name    string
	Params  int
	Varargs bool     // the last parameter takes a list of the rest
	Names   []string // of the variables in the frame: the parameters, and perhaps the locals
	Statics []rt.V
	Snames  []string // of the statics
	Temps   int      // the temporaries the IR numbers, whose values a traceback may show
	MaxArgs int      // the most arguments that a call in its code passes

	Suspends bool // it may have more than one result
	Code     func(f *Frame, yield func(rt.V) bool)
	Insns    []Insn // what is known of each instruction, for errors and &trace
	Inited   bool   // its initial clause has been done

	prog  *Program
	value rt.V
	free  []*Frame // frames that calls are done with
}

// An Insn is what is known of an instruction of the IR outside its code.
type Insn struct {
	File     string
	Line     int
	Op       string // the operator, "call", "field", or "" for none
	Operands []int  // the temporaries of the operands (for a call, what is called first), for a traceback
}

// A Frame is a call of a procedure, or a co-expression.
type Frame struct {
	P             *Proc
	Vars          []rt.V // the parameters, and perhaps the locals
	TraceOperands []rt.V // the operands of the instruction under way, by temporary: only for a traceback
	TraceAt       int    // the instruction under way: only for error messages, tracebacks and &trace

	// Yield gives each result of the call to consumer, the code of the
	// caller that uses it, and reports whether another is wanted.  It
	// is f.suspend, made once for the frame.
	Yield     func(rt.V) bool
	consumer  func(rt.V) bool
	returning bool      // only for &trace: the result given is the last, by return
	caller    *Frame    // the call that made this one, if any
	from      *Insn     // the instruction in it that did
	rf        rt.Frame  // for display and the like
	got       collector // for the first result of a sequence
	Args      []rt.V    // the arguments of a call, which its code puts here
}

// here is the frame whose code is running, where an error is.
var here *Frame

// None and Exit are what a code's out may be besides the Cut that ended
// a run of a closure: nothing has ended it, or the call is over.
const (
	None = -1
	Exit = -2
)

// A collector takes the first result of a sequence: take, made once for
// a frame, is what the sequence is given.
type collector struct {
	v    rt.V
	ok   bool
	take func(rt.V) bool
}

func (c *collector) collect(v rt.V) bool {
	c.v, c.ok = v, true
	return false
}

// first returns the first result of seq, if it has one.
func (f *Frame) first(seq iter.Seq[rt.V]) (rt.V, bool) {
	c := &f.got
	c.v, c.ok = rt.Null, false
	seq(c.take)
	v, ok := c.v, c.ok
	c.v = rt.Null
	return v, ok
}

func newFrame(p *Proc) *Frame {
	f := &Frame{P: p, Vars: make([]rt.V, len(p.Names)), TraceOperands: make([]rt.V, p.Temps), Args: make([]rt.V, p.MaxArgs)}
	f.got.take = f.got.collect
	f.Yield = f.suspend
	return f
}

// frame returns a frame for a call of p: one that an earlier call is
// done with, if there is one.  Nothing refers to the variables of a call
// that is over, since a co-expression has a copy of them.
func (p *Proc) frame() *Frame {
	if n := len(p.free); n > 0 {
		f := p.free[n-1]
		p.free = p.free[:n-1]
		return f
	}
	return newFrame(p)
}

// release gives back a frame that a call is done with.
func (p *Proc) release(f *Frame) {
	clear(f.Vars)
	f.consumer, f.returning = nil, false
	f.caller, f.from = nil, nil
	p.free = append(p.free, f)
}

// framed is a frame as rt sees it, for display.
type framed struct{ f *Frame }

// Vars gives the names and variables of the frame.
func (x framed) Vars() ([]string, []*rt.V) {
	f := x.f
	names := append(slices.Clip(f.P.Names), f.P.Snames...)
	var vars []*rt.V
	for i := range f.Vars {
		vars = append(vars, &f.Vars[i])
	}
	for i := range f.P.Statics {
		vars = append(vars, &f.P.Statics[i])
	}
	return names, vars
}

// maxLevel is as for package interp: the calls that can be under way
// before a call is error 301.
const maxLevel = 10000

// call calls p.  Each result goes to yield, as long as yield returns
// true.
func (p *Proc) call(args []rt.V, yield func(rt.V) bool, caller *Frame, from *Insn) {
	if rt.Level >= maxLevel {
		panic(&rt.Error{Num: 301, Msg: "evaluation stack overflow", Fatal: true})
	}
	f := p.frame()
	if p.Varargs {
		fixed := p.Params - 1
		copy(f.Vars[:fixed], args)
		f.Vars[fixed] = rt.NewList(slices.Clone(args[min(fixed, len(args)):])...)
	} else {
		copy(f.Vars[:p.Params], args)
	}
	f.consumer, f.caller, f.from = yield, caller, from
	if tracing() {
		trace(rt.Level, from, f.image())
	}
	rt.Level++
	f.rf.Begin(p.Name, framed{f})
	f.rf.In()
	here = f
	p.Code(f, f.Yield)
	here = caller
	rt.Level--
	f.rf.Out()
	p.release(f)
}

// callFirst calls q, by the instruction in of f, for its first result:
// the consumer it is given keeps that and wants no more.
func (f *Frame) callFirst(q *Proc, args []rt.V, in *Insn) (rt.V, bool) {
	c := &f.got
	c.v, c.ok = rt.Null, false
	q.call(args, c.take, f, in)
	v, ok := c.v, c.ok
	c.v = rt.Null
	return v, ok
}

// results is the procedure as the run-time system calls it.
func (p *Proc) results(args []rt.V) iter.Seq[rt.V] {
	return func(yield func(rt.V) bool) {
		p.call(args, yield, calledFrom.f, calledFrom.in)
	}
}

// ---- invocations

// First is the instruction k when it is never resumed: the first result
// of seq.
func (f *Frame) First(k int, seq iter.Seq[rt.V]) (rt.V, bool) {
	calledFrom.f, calledFrom.in = f, &f.P.Insns[k] // if seq calls a procedure, as p ! l does
	return f.first(seq)
}

// Each is the instruction k: each result of seq goes to body.
func (f *Frame) Each(k int, seq iter.Seq[rt.V], body func(rt.V) bool) {
	calledFrom.f, calledFrom.in = f, &f.P.Insns[k]
	seq(body)
}

// Once is an instruction whose one result, v, goes to body.
func Once(v rt.V, body func(rt.V) bool) {
	body(v)
}

// ToBy is i to limit by step: each result goes to body.
func ToBy(i, limit, step rt.V, body func(rt.V) bool) {
	a, ok1 := rt.AsInt(i)
	b, ok2 := rt.AsInt(limit)
	c, ok3 := rt.AsInt(step)
	const big = 1 << 60 // (so that a step past the limit cannot overflow)
	if !ok1 || !ok2 || !ok3 || c == 0 || max(a, b, c) > big || min(a, b, c) < -big {
		rt.ToBy(i, limit, step)(body)
		return
	}
	if c > 0 {
		for ; a <= b; a += c {
			if !body(rt.Int(a)) {
				return
			}
		}
	} else {
		for ; a >= b; a += c {
			if !body(rt.Int(a)) {
				return
			}
		}
	}
}

// Match1 is tab(x), move(x) or =x, which match is, when it is never
// resumed.
func Match1(match func(rt.V) (rt.V, bool), x rt.V) (rt.V, bool) {
	return match(x)
}

// Match is tab(x), move(x) or =x, which match is: its one result goes to
// body, and if it is resumed it puts &pos back.
func Match(match func(rt.V) (rt.V, bool), x rt.V, body func(rt.V) bool) {
	pos := rt.Pos
	if v, ok := match(x); ok && body(v) {
		rt.Pos = pos
	}
}

// arguments returns the values of the n arguments in f.Args, where the
// code has put them, padded with null to as many as a function of the
// run-time system has parameters (so that it need not make a slice of
// them).
func (f *Frame) arguments(p *rt.Proc, n int) []rt.V {
	m := n
	if _, ours := p.Impl().(*Proc); !ours && p.Arity() > n {
		m = p.Arity()
	}
	if m > len(f.Args) { // (the frame keeps the room, for the next call)
		f.Args = append(f.Args, make([]rt.V, m-len(f.Args))...)
	}
	a := f.Args[:m]
	for j := range n {
		a[j] = Deref(a[j])
	}
	clear(a[n:])
	return a
}

// callee returns what the instruction k calls, fn with n arguments: a
// procedure and its arguments; or, if fn is an integer, the argument
// that it selects, a variable, and whether there is one.
func (f *Frame) callee(k int, fn rt.V, n int) (p *rt.Proc, a []rt.V, v rt.V, ok bool) {
	p, i := rt.Callee(fn, n)
	if p == nil { // i(e1, e2, ...) is the i'th of them, a variable if it is one
		if i < 0 {
			i += n + 1
		}
		if i < 1 || i > n {
			return nil, nil, rt.Null, false
		}
		return nil, nil, f.Args[i-1], true
	}
	if p == nameFunc && n > 0 { // name(v), which is given the variable
		x := f.Args[0]
		a = f.arguments(p, n)
		if s, ok := f.nameOf(x); ok {
			a[0], p = rt.Str(s), idFunc
		} else {
			a[0] = x
		}
		return p, a, rt.Null, false
	}
	return p, f.arguments(p, n), rt.Null, false
}

// Call1 is the Call instruction k, of fn with n arguments, when it is
// never resumed: its first result.
func (f *Frame) Call1(k int, fn rt.V, n int) (rt.V, bool) {
	p, a, v, ok := f.callee(k, fn, n)
	switch {
	case p == nil:
		return v, ok
	case p == tabFunc:
		return rt.Tab(a[0])
	case p == moveFunc:
		return rt.Move(a[0])
	}
	in := &f.P.Insns[k]
	if q, ours := p.Impl().(*Proc); ours {
		return f.callFirst(q, a, in)
	}
	calledFrom.f, calledFrom.in = f, in
	if p.Single() {
		return f.first(p.Results(a))
	}
	return f.first(p.Results(slices.Clone(a)))
}

// Each is a call of q, a procedure that the compiler knows is called, by
// the instruction k of f, with n arguments, which the code has put in
// f.Args: each result goes to consumer.
func (q *Proc) Each(f *Frame, k, n int, consumer func(rt.V) bool) {
	a := f.Args[:n]  // (q has them in its own frame as it begins)
	if !q.Suspends { // (its one result, if any, is used when it is over)
		if v, ok := f.callFirst(q, a, &f.P.Insns[k]); ok {
			consumer(v)
		}
		return
	}
	q.call(a, consumer, f, &f.P.Insns[k])
}

// Call1 is as Each, when only the first result is wanted.
func (q *Proc) Call1(f *Frame, k, n int) (rt.V, bool) {
	return f.callFirst(q, f.Args[:n], &f.P.Insns[k])
}

// CallEach is the Call instruction k, of fn with n arguments: each
// result goes to body.
func (f *Frame) CallEach(k int, fn rt.V, n int, body func(rt.V) bool) {
	p, a, v, ok := f.callee(k, fn, n)
	switch {
	case p == nil:
		if ok {
			body(v)
		}
		return
	case p == tabFunc:
		Match(rt.Tab, a[0], body)
		return
	case p == moveFunc:
		Match(rt.Move, a[0], body)
		return
	}
	in := &f.P.Insns[k]
	if q, ours := p.Impl().(*Proc); ours {
		if !q.Suspends { // (its one result, if any, is used when it is over)
			if v, ok := f.callFirst(q, a, in); ok {
				body(v)
			}
			return
		}
		q.call(a, body, f, in) // (q has them in its own frame as it begins)
		return
	}
	calledFrom.f, calledFrom.in = f, in
	if p.Single() {
		if v, ok := f.first(p.Results(a)); ok {
			body(v)
		}
		return
	}
	p.Results(slices.Clone(a))(body)
}

// Stepper is the Call instruction k, of fn with n arguments, when fn is
// find or upto: what gives its results one at a time.
func (f *Frame) Stepper(k int, fn rt.V, n int) func() (rt.V, bool) {
	p, a, _, _ := f.callee(k, fn, n)
	return p.Stepper(slices.Clone(a))
}

// tab and move, which are done in place
var tabFunc, moveFunc = func() (*rt.Proc, *rt.Proc) {
	tab, _ := rt.Callee(rt.Func("tab"), 1)
	move, _ := rt.Callee(rt.Func("move"), 1)
	return tab, move
}()

// name and a function that gives its argument back, for name(v)
var nameFunc, idFunc = func() (*rt.Proc, *rt.Proc) {
	name, _ := rt.Callee(rt.Func("name"), 1)
	id, _ := rt.Callee(rt.Func("string"), 1)
	return name, id
}()

// nameOf returns the name of v, if v is a variable that the program
// names: one of the call, or a global.
func (f *Frame) nameOf(v rt.V) (string, bool) {
	at := rt.RefOf(v)
	if at == nil {
		return "", false
	}
	for i := range f.Vars {
		if &f.Vars[i] == at {
			return f.P.Names[i], true
		}
	}
	for i := range f.P.Statics {
		if &f.P.Statics[i] == at {
			return f.P.Snames[i], true
		}
	}
	g := f.P.prog
	for i := range g.Globals {
		if &g.Globals[i] == at {
			return g.Names[i], true
		}
	}
	return "", false
}

// ---- results

// TraceReturn is only for &trace: the result that the call gives next,
// by its Yield, is its last, by return.
func (f *Frame) TraceReturn() {
	f.returning = true
}

// at returns the instruction under way in the frame f, if there is one.
// When f's code asks a generator for another result, it is the
// invocation of the generator again, which a ResumeSite is on the line
// of.
func (f *Frame) at() *Insn {
	if f == nil {
		return nil
	}
	return &f.P.Insns[f.TraceAt]
}

// suspend is a frame's Yield: it gives v, a result of the call, at the
// instruction f.TraceAt, to the consumer, its caller's code, and reports
// whether the consumer wants another.  The call is not under way while
// the consumer has the result.  A local variable is given as its value.
func (f *Frame) suspend(v rt.V) bool {
	v = rt.Returned(v)
	if tracing() {
		how := " suspended "
		if f.returning {
			how = " returned "
		}
		trace(rt.Level-1, &f.P.Insns[f.TraceAt], f.P.Name+how+rt.TraceImage(v))
	}
	rt.Level--
	f.rf.Out()
	here = f.caller
	more := f.consumer(v)
	here = f
	if more && !f.returning && tracing() {
		trace(rt.Level, f.caller.at(), f.P.Name+" resumed")
	}
	rt.Level++
	f.rf.In()
	return more
}

// TraceFail is only for &trace: it notes that the call fails, at the
// Fail instruction k.
func (f *Frame) TraceFail(k int) {
	if tracing() {
		trace(rt.Level-1, &f.P.Insns[k], f.P.Name+" failed")
	}
}

// ---- co-expressions

// Create is "create e", the instruction k.  The co-expression has a
// frame of its own, with a copy of the variables of this one, and
// copies of the values vars, which body, the code of e, gets.
func (f *Frame) Create(k int, vars []rt.V, body func(f *Frame, vars []rt.V)) rt.V {
	p, n := f.P, len(f.Vars)
	return rt.Create(append(slices.Clone(f.Vars), vars...), func(all []rt.V) iter.Seq[rt.V] {
		return func(yield func(rt.V) bool) {
			defer func() { // (rt ends the program for it, in this goroutine)
				if r := recover(); r != nil {
					noted(r)
					panic(r)
				}
			}()
			co := newFrame(p)
			copy(co.Vars, all[:n])
			co.consumer = yield
			co.rf.Begin(p.Name, framed{co})
			co.rf.In()
			here = co
			body(co, all[n:])
		}
	})
}

// CoRet is the CoRet instruction k, which gives v to what activated the
// co-expression.  It reports whether the co-expression is activated
// again.
func (f *Frame) CoRet(k int, v rt.V) bool {
	v = Deref(v)
	if tracing() {
		trace(rt.Level, &f.P.Insns[k], f.P.Name+"; "+coName(rt.Current())+" returned "+
			rt.TraceImage(v)+" to "+coName(rt.Source()))
	}
	more := f.consumer(v)
	here = f
	return more
}

// TraceCoFail is only for &trace: it notes that the co-expression
// fails, at the CoFail instruction k, and where, for a later trace of
// its activation.
func (f *Frame) TraceCoFail(k int) {
	if tracing() {
		trace(rt.Level, &f.P.Insns[k], f.P.Name+"; "+coName(rt.Current())+" failed to "+coName(rt.Source()))
		failedAt[serial(rt.Current())] = failure{&f.P.Insns[k], f.P.Name}
	}
}

// Coact is v @ c, the instruction k.
func (f *Frame) Coact(k int, c, v rt.V) (rt.V, bool) {
	in := &f.P.Insns[k]
	if tracing() {
		trace(rt.Level, in, f.P.Name+"; "+coName(rt.Current())+" : "+rt.TraceImage(v)+" @ "+coName(Deref(c)))
	}
	var at failure
	over := false
	if len(failedAt) > 0 { // (only if &trace has been on)
		at, over = failedAt[serial(Deref(c))]
	}
	r, ok := rt.Transmit(Deref(v), Deref(c))
	here = f
	if !ok && over && tracing() {
		// It had failed, and fails again without running.
		trace(rt.Level, at.in, at.proc+"; "+coName(Deref(c))+" failed to "+coName(rt.Current()))
	}
	return r, ok
}

// Activate is @c, the instruction k.
func (f *Frame) Activate(c rt.V) (rt.V, bool) {
	r, ok := rt.Activate(c)
	here = f
	return r, ok
}

// ---- errors

// noted gives an error where it is, and its traceback, from the frame
// whose code was running and the instruction under way in it.
func noted(r any) {
	e, ok := r.(*rt.Error)
	if !ok || e.Where != "" || here == nil {
		return
	}
	in := &here.P.Insns[here.TraceAt]
	e.Where = fmt.Sprintf("File %s; Line %d", in.File, in.Line)
	e.Trace = here.traceback(in, !e.Fatal) // (as for 301, which is no operation's)
}

// ---- the program

// Run runs the program, with the arguments args for its main procedure,
// and ends the process.  &trace begins as $TRACE, if that is set.
func (p *Program) Run(args []string) {
	rt.SetProgname(rt.Str(p.Name))
	index := map[string]int{}
	for i, name := range p.Names {
		index[name] = i
	}
	var main *Proc
	for _, q := range p.Procs {
		arity := q.Params
		if q.Varargs {
			arity = -q.Params
		}
		q.prog = p
		q.value = rt.NewProcOf(q.Name, arity, q, q.results)
		p.Globals[index[q.Name]] = q.value
		if q.Name == "main" {
			main = q
		}
	}
	if main == nil {
		fmt.Fprintln(os.Stderr, "no main procedure")
		os.Exit(1)
	}
	// The run-time system is told of the globals, for display and
	// variable, and that a procedure's name means what its variable has.
	var plain []string
	var vars []*rt.V
	for i, name := range p.Names {
		if p.Globals[i].IsNull() {
			plain = append(plain, name)
			vars = append(vars, &p.Globals[i])
		} else {
			rt.Reassigned(name, &p.Globals[i])
		}
	}
	rt.Globals(strings.Join(plain, " "), vars...)
	if n, err := strconv.Atoi(os.Getenv("TRACE")); err == nil {
		rt.Trace = rt.Int(n)
	}

	list := make([]rt.V, len(args))
	for i, a := range args {
		list[i] = rt.Str(a)
	}
	rt.Run(func() {
		defer func() {
			if r := recover(); r != nil {
				noted(r)
				panic(r)
			}
		}()
		var arg []rt.V
		if main.Params > 0 {
			arg = append(arg, rt.NewList(list...))
		}
		main.call(arg, func(rt.V) bool { return false }, nil, nil) // (its result is not used)
	})
}
