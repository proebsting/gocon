package fastwalk

import (
	"fmt"
	"iter"
	"slices"

	"gocon/internal/frontend/ast"
	"gocon/rt"
)

// A proc is a procedure of the program.
type proc struct {
	prog     *Program
	name     string
	nparams  int
	varargs  bool     // the last parameter is a list of the arguments from there on
	names    []string // of the parameters and locals, which are the variables of a frame
	statics  []*rt.V
	snames   []string
	initial  expr // may be nil
	started  bool // the initial clause has been evaluated
	body     []expr
	end      *ast.Coord // where the procedure ends, for tracing
	value    rt.V       // the procedure as a value of Icon
	suspends bool       // it has a suspend, and so may have several results
	free     []*frame   // frames that calls are done with, to be used again
}

// A frame is a call of a procedure that is under way.
type frame struct {
	p      *proc
	vars   []rt.V          // the parameters and locals
	exit   exit            // what is leaving the expressions, if anything
	scans  []*rt.ScanEnv   // the scans under way, innermost last
	yield  func(rt.V) bool // the caller's, which takes each result
	caller *frame          // the frame of the call that made this one
	at     *ast.Coord      // where it was made
	rf     rt.Frame        // for display and the like
	got    collector       // for first
	stack  []rt.V          // the arguments of operations under way: see push
}

// An exit is a transfer of control out of the expressions that are
// being evaluated, which break, next, return, fail and suspend begin.
// While one is under way, every eval returns false, until the loop or
// call it is for takes it.
type exit struct {
	kind  exitKind
	loop  expr       // of break and next
	value expr       // of break
	v     rt.V       // of return
	at    *ast.Coord // of return and fail, for &trace
}

type exitKind int

const (
	none      exitKind = iota
	breaking           // out of loop
	nexting            // to the next iteration of loop
	returning          // from the call, with v
	failing            // from the call, without a result
	abandoned          // the caller wants no more results of the call
)

// exiting reports whether an exit is under way.
func (f *frame) exiting() bool { return f.exit.kind != none }

// first evaluates e for its first result only, as Icon evaluates a
// statement or the control expression of if or while.  ok is false if e
// has no result, and also if an exit began, which f.exiting then tells.
func (f *frame) first(e expr) (v rt.V, ok bool) {
	if s, isSingle := e.(single); isSingle {
		return s.value(f)
	}
	c := &f.got
	was := *c
	c.v, c.ok = rt.Null, false
	e.eval(f, c.take)
	v, ok = c.v, c.ok
	c.v, c.ok = was.v, was.ok
	return v, ok
}

// A collector takes the first result of an expression, for first: take
// is its method collect, made once for a frame, so that first makes no
// closure.  One collector serves all the calls of first in a frame,
// though they nest: each puts back what it found in the collector, so
// that an outer one sees a result only if its own expression had one.
type collector struct {
	v    rt.V
	ok   bool
	take func(rt.V) bool
}

func (c *collector) collect(v rt.V) bool {
	c.v, c.ok = v, true
	return false
}

// newFrame makes a frame for a call of p, or for a co-expression made in
// one, with the variables vars.
func newFrame(p *proc, vars []rt.V) *frame {
	f := &frame{p: p, vars: vars}
	f.got.take = f.got.collect
	return f
}

// stmt evaluates e as a statement, and reports whether evaluation is to
// go on after it: false if an exit began.
func (f *frame) stmt(e expr) bool {
	f.first(e)
	return !f.exiting()
}

// next reports whether the exit under way is a next of loop, which it
// then ends.
func (f *frame) next(loop expr) bool {
	if f.exit.kind == nexting && f.exit.loop == loop {
		f.exit = exit{}
		return true
	}
	return false
}

// endLoop is what follows loop.  If a break out of it is under way, the
// results of the break's expression are those of the loop.  Any other
// exit goes on out.  A loop that ended otherwise has no result.
func (f *frame) endLoop(loop expr, yield func(rt.V) bool) bool {
	switch {
	case !f.exiting():
		return true
	case f.exit.kind == breaking && f.exit.loop == loop:
		value := f.exit.value
		f.exit = exit{}
		if value == nil {
			return yield(rt.Null)
		}
		return value.eval(f, yield)
	}
	return false
}

// ---- calls

// A call is f(e1, e2, ...).  f is evaluated first, then the arguments
// from left to right, and f is called with each combination of
// their results.
type call struct {
	at   *ast.Coord
	fn   expr
	args []expr
}

func (e *call) eval(f *frame, yield func(rt.V) bool) bool {
	if fn, isSingle := e.fn.(single); isSingle { // as it nearly always is
		v, ok := fn.value(f)
		return !ok || e.withArgs(f, v, yield)
	}
	return e.fn.eval(f, func(fn rt.V) bool { return e.withArgs(f, fn, yield) })
}

// withArgs evaluates the arguments and calls fn with each combination of
// their results.  If every argument has one result at most, as it
// usually has, fn is called with them, and no closure is made.
func (e *call) withArgs(f *frame, fn rt.V, yield func(rt.V) bool) bool {
	fn = rt.Deref(fn)
	n := len(e.args)
	results := f.push(n)
	defer f.pop(n)
	i := 0
	for ; i < n; i++ {
		v, ok, isOne := oneOf(f, e.args[i])
		if !isOne {
			break
		}
		if !ok {
			return true
		}
		results[i] = v
	}
	if i == n {
		return f.invoke(e, fn, results, yield)
	}
	return f.eachFrom(i, e.args, results, func(results []rt.V) bool {
		args := f.push(n)
		copy(args, results)
		more := f.invoke(e, fn, args, yield)
		f.pop(n)
		return more
	})
}

// The operands and arguments of the operations under way in a frame are
// on its stack, so that an operation need not make a slice for them.
// push makes room for n of them, and pop takes the room away again, in
// the order of a stack: an operation that is under way when another
// begins (as a generator is, while what uses its results runs) is over
// before it.  If the stack grows, an operation keeps the old room, which
// is then its alone.  What the run-time system is given it does not
// keep, but for the time of the call, as a generator does.
//
// The room has spare places beyond the n: a function of the run-time
// system is given its arguments padded with &null to the number of its
// parameters, and they then need no slice of their own.
const spare = 4

// push returns room for n values on the stack, with spare places.
func (f *frame) push(n int) []rt.V {
	m := len(f.stack)
	f.stack = slices.Grow(f.stack, n+spare)[:m+n+spare]
	return f.stack[m : m+n : m+n+spare]
}

// pop takes away the room that push(n) made.
func (f *frame) pop(n int) {
	m := len(f.stack) - n - spare
	clear(f.stack[m:])
	f.stack = f.stack[:m]
}

// invoke calls fn with args, which may be variables, for the call e,
// and gives each result to yield.  args is invoke's, to change.  fn may be a procedure, a function or
// a record constructor; an integer, which selects one of the arguments;
// or a string that names a procedure, function or operator.
func (f *frame) invoke(e *call, fn rt.V, args []rt.V, yield func(rt.V) bool) bool {
	show := func() string { return showCall(fn, derefs(args)) }
	var p *rt.Proc
	i := 0
	if _, ok := f.try(e.at, show, func() (rt.V, bool) {
		p, i = rt.Callee(fn, len(args))
		return rt.Null, true
	}); !ok {
		return true
	}
	if p == nil { // i(e1, e2, ...) is the i'th argument, as it is
		if i <= 0 {
			i += len(args) + 1
		}
		if i < 1 || i > len(args) {
			return true
		}
		return yield(args[i-1])
	}
	if p == nameFunc && len(args) > 0 {
		return f.name(e, args[0], yield)
	}
	if !p.Variables() { // as the assignments are not
		for i, a := range args {
			args[i] = rt.Deref(a)
		}
	}
	if q, ours := p.Impl().(*proc); ours {
		return q.call(args, yield, f, e.at)
	}
	if n, given := p.Arity(), len(args); n > given && n <= cap(args) {
		args = args[:n]
		for i := given; i < n; i++ {
			args[i] = rt.Null
		}
	}
	switch {
	case (p == tabFunc || p == moveFunc) && len(args) > 0:
		return f.match(e.at, show, p, args[0], yield)
	case p.Single():
		v, ok := f.try(e.at, show, func() (rt.V, bool) { return p.Once(args) })
		return !ok || yield(v)
	case len(args) == p.Arity():
		// find and upto, the functions that generate most often, have
		// a form that gives a result at a time, which costs less
		if step := p.Stepper(args); step != nil {
			for {
				v, ok := f.try(e.at, show, step)
				if !ok {
					return true
				}
				if !yield(v) {
					return false
				}
			}
		}
	}
	return f.results(e.at, show, func() iter.Seq[rt.V] { return p.Results(args) }, yield)
}

// the functions that match does
var (
	tabFunc, _  = rt.Callee(rt.Func("tab"), 1)
	moveFunc, _ = rt.Callee(rt.Func("move"), 1)
)

// match is tab(x), move(x) or, if p is nil, the operator =x: it
// moves &pos, and gives the result to yield, and if it is resumed it puts
// &pos back as it was, and fails.  The run-time system has these as
// generators, which cost more.
func (f *frame) match(at *ast.Coord, show func() string, p *rt.Proc, x rt.V, yield func(rt.V) bool) bool {
	pos := rt.Pos
	v, ok := f.try(at, show, func() (rt.V, bool) {
		switch p {
		case tabFunc:
			return rt.Tab(x)
		case moveFunc:
			return rt.Move(x)
		}
		return rt.TabMatch(x)
	})
	if !ok {
		return true
	}
	if !yield(v) {
		return false
	}
	rt.Pos = pos
	return true
}

// results gives each result of the sequence that seq makes, an
// operation of the program at at, to yield.  A run-time error that
// &error makes a failure ends the sequence.  show shows the operation,
// for the traceback of an error.
func (f *frame) results(at *ast.Coord, show func() string, seq func() iter.Seq[rt.V], yield func(rt.V) bool) (more bool) {
	defer func() {
		if r := recover(); r != nil {
			f.caught(r, at, show)
			more = true
		}
	}()
	calling.f, calling.at = f, at
	for v := range seq() {
		if !yield(v) {
			return false
		}
	}
	return true
}

// the function name, which is given the variable, not its value
var nameFunc, _ = rt.Callee(rt.Func("name"), 1)

// name is name(x).  A variable of the program is named here, since the
// run-time system does not know the names of locals.
func (f *frame) name(e *call, x rt.V, yield func(rt.V) bool) bool {
	if s, ok := f.nameOf(x); ok {
		return yield(rt.Str(s))
	}
	show := func() string { return showCall(rt.Func("name"), []rt.V{x}) }
	v, ok := f.try(e.at, show, func() (rt.V, bool) { return rt.Name(x), true })
	return !ok || yield(v)
}

// nameOf returns the name of x, if x is a variable of the call, a static
// variable or a global.
func (f *frame) nameOf(x rt.V) (string, bool) {
	at := rt.RefOf(x)
	if at == nil {
		return "", false
	}
	for i := range f.vars {
		if &f.vars[i] == at {
			return f.p.names[i], true
		}
	}
	for i, v := range f.p.statics {
		if v == at {
			return f.p.snames[i], true
		}
	}
	for name, v := range f.p.prog.globals {
		if v == at {
			return name, true
		}
	}
	return "", false
}

// maxLevel is the number of calls that can be under way before a call
// is run-time error 301, as for gocon's other interpreters.
const maxLevel = 10000

// call calls p with args, which are values, and gives each result to
// yield, for a call at at in the frame caller (nil for main).  The
// variables of the call are in a frame of their own.  A procedure that
// cannot suspend has one result at most, which is given to yield when
// the call is over.
func (p *proc) call(args []rt.V, yield func(rt.V) bool, caller *frame, at *ast.Coord) bool {
	if !p.suspends {
		v, ok := p.callOnce(args, caller, at)
		return !ok || yield(v)
	}
	f := p.begin(args, yield, caller, at)
	v, ok := p.run(f)
	abandoned := f.exit.kind == abandoned
	p.release(f)
	switch {
	case ok:
		return yield(v)
	case abandoned:
		return false
	}
	return true
}

// callOnce calls p, which cannot suspend, and returns its result.
func (p *proc) callOnce(args []rt.V, caller *frame, at *ast.Coord) (rt.V, bool) {
	f := p.begin(args, nil, caller, at)
	v, ok := p.run(f)
	p.release(f)
	return v, ok
}

// begin begins a call of p: it makes its frame.
func (p *proc) begin(args []rt.V, yield func(rt.V) bool, caller *frame, at *ast.Coord) *frame {
	if rt.Level >= maxLevel {
		e := &rt.Error{Num: 301, Msg: "evaluation stack overflow", Fatal: true}
		if caller != nil && at != nil {
			e.Where = fmt.Sprintf("File %s; Line %d", at.File, at.Line)
			e.Trace = caller.traceback(at, nil, false)
		}
		panic(e)
	}
	f := p.frame()
	f.yield, f.caller, f.at = yield, caller, at
	fixed := p.nparams
	if p.varargs {
		fixed--
		f.vars[fixed] = rt.NewList(slices.Clone(args[min(fixed, len(args)):])...)
	}
	copy(f.vars[:fixed], args)
	return f
}

// run evaluates the body of the call f, and returns its result, if it
// returned one.
func (p *proc) run(f *frame) (rt.V, bool) {
	if tracing() {
		trace(rt.Level, f.at, f.image())
	}
	rt.Level++
	f.rf.Begin(p.name, f)
	f.rf.In()
	if p.initial != nil && !p.started {
		p.started = true
		f.stmt(p.initial)
	}
	for _, s := range p.body {
		if !f.stmt(s) {
			break
		}
	}
	rt.Level--
	f.rf.Out()

	switch f.exit.kind {
	case returning:
		if tracing() {
			trace(rt.Level, f.exit.at, p.name+" returned "+rt.TraceImage(f.exit.v))
		}
		return f.exit.v, true
	case abandoned:
		return rt.Null, false
	}
	if tracing() {
		where := p.end
		if f.exit.kind == failing {
			where = f.exit.at
		}
		trace(rt.Level, where, p.name+" failed")
	}
	return rt.Null, false
}

// frame returns a frame for a call of p: one that an earlier call is
// done with, if there is one.  Nothing refers to the variables of a call
// that is over: a co-expression has copies of them.
func (p *proc) frame() *frame {
	if n := len(p.free); n > 0 {
		f := p.free[n-1]
		p.free = p.free[:n-1]
		return f
	}
	return newFrame(p, make([]rt.V, len(p.names)))
}

// release gives back the frame of a call that is over.
func (p *proc) release(f *frame) {
	clear(f.vars)
	f.exit = exit{}
	f.stack = f.stack[:0]
	f.scans = f.scans[:0]
	f.yield, f.caller, f.at = nil, nil, nil
	p.free = append(p.free, f)
}

// Vars gives the names and variables of the frame, for display.
func (f *frame) Vars() ([]string, []*rt.V) {
	names := append(slices.Clip(f.p.names), f.p.snames...)
	var vars []*rt.V
	for i := range f.vars {
		vars = append(vars, &f.vars[i])
	}
	return names, append(vars, f.p.statics...)
}

// results is the procedure as the run-time system calls it: from "p ! l",
// for instance.  The call is from the frame that is calling the run-time
// system, if there is one.
func (p *proc) results(args []rt.V) iter.Seq[rt.V] {
	return func(yield func(rt.V) bool) {
		p.call(args, yield, calling.f, calling.at)
	}
}

// calling is the frame that called the run-time system last, and where,
// for a call of a procedure that the run-time system makes.
var calling struct {
	f  *frame
	at *ast.Coord
}

// A ret is "return e" (e may be nil, for &null) and "fail".  The value
// of e is the first.  A local variable is given as its value, since the
// call that has it is ending.
type ret struct {
	at    *ast.Coord
	value expr
	fail  bool
}

func (e *ret) eval(f *frame, yield func(rt.V) bool) bool {
	if e.fail {
		f.exit = exit{kind: failing, at: e.at}
		return false
	}
	v, ok := rt.Null, true
	if e.value != nil {
		v, ok = f.first(e.value)
	}
	switch {
	case f.exiting():
	case ok:
		f.exit = exit{kind: returning, v: rt.Returned(v), at: e.at}
	default:
		f.exit = exit{kind: failing, at: e.at}
	}
	return false
}

// A suspend is "suspend e1 do e2": each result of e1 is given to the
// caller, and when the call is resumed, e2 is evaluated and the next
// result of e1 found.  While the caller has the result, the subject and
// position are those outside the procedure's scans.
type suspend struct {
	at          *ast.Coord
	value, body expr
}

func (e *suspend) eval(f *frame, yield func(rt.V) bool) bool {
	e.value.eval(f, func(v rt.V) bool {
		if !f.suspend(e.at, rt.Returned(v)) {
			return false
		}
		if e.body != nil && !f.stmt(e.body) {
			return f.next(e)
		}
		return true
	})
	return f.endLoop(e, yield)
}

// suspend gives v to the caller, and reports whether the caller resumed
// the call.  If it did not, the call is abandoned.
func (f *frame) suspend(at *ast.Coord, v rt.V) bool {
	if tracing() {
		trace(rt.Level-1, at, f.p.name+" suspended "+rt.TraceImage(v))
	}
	for i := len(f.scans) - 1; i >= 0; i-- {
		f.scans[i].Swap()
	}
	rt.Level--
	f.rf.Out()
	more := f.yield(v)
	rt.Level++
	f.rf.In()
	for _, s := range f.scans {
		s.Swap()
	}
	if !more {
		f.exit = exit{kind: abandoned}
		return false
	}
	if tracing() {
		trace(rt.Level-1, f.at, f.p.name+" resumed")
	}
	return true
}

// ---- run-time errors

// try carries out op, an operation of the program at at.  If op raises
// a run-time error that &error makes a failure, try returns false; any
// other error goes on, with where it was.  show shows the operation, for
// the traceback.
func (f *frame) try(at *ast.Coord, show func() string, op func() (rt.V, bool)) (v rt.V, ok bool) {
	defer func() {
		if r := recover(); r != nil {
			f.caught(r, at, show)
			v, ok = rt.Null, false
		}
	}()
	return op()
}

// caught is for a panic in an operation at at.  It returns if the panic
// is a run-time error that &error makes a failure.  Otherwise the panic
// goes on, with where the error is noted if it was in this operation.
func (f *frame) caught(r any, at *ast.Coord, show func() string) {
	e, ok := r.(*rt.Error)
	if ok && e.Where != "" { // from further in, and noted there
		panic(r)
	}
	if rt.Converted(r) {
		return
	}
	if ok {
		e.Where = fmt.Sprintf("File %s; Line %d", at.File, at.Line)
		e.Trace = f.traceback(at, show, !e.Fatal)
	}
	panic(r)
}
