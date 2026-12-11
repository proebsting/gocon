// Package run is what a program that fastirgo writes needs besides the
// run-time system: the procedures as rt sees them, the frames of their
// calls, invocations that are resumed, co-expressions, and the
// tracebacks of errors.  It is package irgo's run, made fast as package
// seq is (see doc/FINDINGS.md): frames are used again, each has a record
// for each site, and a call allocates as little as it can.
//
// fastirgo makes each procedure a Go function, its Code: the IR's
// instructions, labeled, in which a jump whose target is known is a goto,
// and a switch on pc, at the top, for the instructions gone to by number,
// where a run of the code may begin.  Code is given the frame of the call, where to begin, and the
// level: the site whose result this run of the code uses, or -1 for the
// run that begins the call.  It returns a Sig, which says why it ended.
//
// An invocation that may be resumed is given a function, the
// invocation's yield, that runs the code that uses each result: Code is
// run again, inside yield, beginning after the invocation, with that
// site as its level.  That run ends when it comes to the ResumeSite of
// its site, and yield returns true for the next result; or to a Cut that
// names its site, or the end of the call, and yield returns false.  So
// what is waiting to be resumed is on Go's stack.  (See package seq, and
// proto/seq/DESIGN.md in Jcon's repository.)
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
	Names   []string // of the parameters and locals
	Statics []rt.V
	Snames  []string // of the statics

	// How many of each the code numbers
	Temps, Sites, Joins, Flags int

	Start    int  // the instruction a call begins at
	Suspends bool // it may have more than one result
	Code     func(f *Frame, pc, level int) Sig
	Insns    []Insn // what is known of each instruction, for errors and invocations
	Inited   bool   // its initial clause has been done

	prog  *Program
	value rt.V
	free  []*Frame // frames that calls are done with
}

// An Insn is what is known of an instruction of the IR outside its code.
type Insn struct {
	File string
	Line int
	Op   string // the operator, "call", "field", or "" for none
	Args []int  // the temporaries of the operands (for a call, what is called first)
	Lhs  int    // the temporary that has the result, or -1
	Fail int    // where to go if there is no result, or -1 for the next instruction
	Site int    // the site of an invocation that is resumed, or -1
	Cut  []int  // the sites that a Cut abandons
}

// A Frame is a call of a procedure, which every run of its code shares.
type Frame struct {
	P     *Proc
	Vars  []rt.V // the parameters and locals
	T     []rt.V // the temporaries
	Joins []int  // the instruction at which each join goes on
	Flags []bool
	Done  []bool // the sites whose last result has been had
	At    int    // the instruction under way, for errors

	yield  func(rt.V) bool // takes each result of the call; nil if only one is wanted
	val    rt.V            // the last result, if the call returned it
	has    bool            //
	caller *Frame          // the call that made this one, if any
	from   *Insn           // the instruction in it that did
	rf     rt.Frame        // for display and the like
	invs   []invocation    // the invocation under way at each site
	got    collector       // for the first result of a sequence
	Args   [8]rt.V         // the arguments of a call, which its code puts here
}

// How a site that waits to be resumed is resumed.  Most are nested:
// the code that uses the result runs inside the invocation's yield, and
// ResumeSite returns to it.  But a generator whose state is small needs
// none of that: its invocation keeps the state in the site's record and
// goes on, and ResumeSite gives the next result itself, or fails, and
// goes on in the same run of the code.  The nesting of the sites (see
// Jcon's ir.icn) is what makes this right: when the site is resumed,
// whatever was invoked after it is over.
const (
	nested   = iota
	counting // i to limit by step, all small integers
	stepping // a function of the run-time system that has a Stepper
	undoing  // tab, move or =s, which put &pos back and fail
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

// A Sig is why a run of the code ended: a site is resumed (Resume), or
// abandoned (Cut), or the call is over (Exit); At is the ResumeSite or
// Cut.  Go is what Invoke and Call give when the code is to go on.
type Sig struct {
	Kind uint8
	At   int
}

const (
	Go = iota
	Resume
	Cut
	Exit
)

// Exited is the Sig of a call that is over.
var Exited = Sig{Kind: Exit}

func newFrame(p *Proc) *Frame {
	f := &Frame{
		P:     p,
		Vars:  make([]rt.V, len(p.Names)),
		T:     make([]rt.V, p.Temps),
		Joins: make([]int, p.Joins),
		Flags: make([]bool, p.Flags),
		Done:  make([]bool, p.Sites),
		invs:  make([]invocation, p.Sites),
	}
	f.got.take = f.got.collect
	for i := range f.invs {
		iv := &f.invs[i]
		iv.f, iv.site = f, i
		iv.next = iv.step
	}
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

// release gives back a frame that a call is done with.  The temporaries
// are not cleared: the code writes each before it reads it.
func (p *Proc) release(f *Frame) {
	clear(f.Vars)
	clear(f.Flags)
	clear(f.Done)
	for i := range f.invs {
		iv := &f.invs[i]
		iv.why, iv.how, iv.stepper = Sig{}, nested, nil
	}
	f.yield, f.val, f.has = nil, rt.Null, false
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
// true; or, if yield is nil, the first is returned.  The last may be
// returned (with true) in place of being given to yield.
func (p *Proc) call(args []rt.V, yield func(rt.V) bool, caller *Frame, from *Insn) (rt.V, bool) {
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
	f.yield, f.caller, f.from = yield, caller, from
	if tracing() {
		trace(rt.Level, from, f.image())
	}
	rt.Level++
	f.rf.Begin(p.Name, framed{f})
	f.rf.In()
	f.Run(p.Start, -1)
	v, ok := f.val, f.has
	rt.Level--
	f.rf.Out()
	p.release(f)
	return v, ok
}

// results is the procedure as the run-time system calls it.
func (p *Proc) results(args []rt.V) iter.Seq[rt.V] {
	return func(yield func(rt.V) bool) {
		if v, ok := p.call(args, yield, calledFrom.f, calledFrom.in); ok {
			yield(v)
		}
	}
}

// Run runs the code of the frame from pc on, at level (see Code).  An
// error that &error makes a failure is a failure of the instruction
// that made it, and the code goes on.
func (f *Frame) Run(pc, level int) Sig {
	for {
		s, failed := f.exec(pc, level)
		if failed < 0 {
			return s
		}
		pc = failed
	}
}

// exec is Run, but for an error that &error makes a failure: it then
// returns where the code is to go on.
func (f *Frame) exec(pc, level int) (s Sig, failed int) {
	defer func() {
		if r := recover(); r != nil {
			failed = f.caught(r)
		}
	}()
	return f.P.Code(f, pc, level), -1
}

// caught is for a panic in the instruction f.At.  If it is an error that
// &error makes a failure, caught returns where the code goes on: the
// instruction's failure label, or, if it has none, the next instruction,
// as in Jcon.  Otherwise the panic goes on, with where the error is
// noted if it was here.
func (f *Frame) caught(r any) int {
	e, ok := r.(*rt.Error)
	if ok && e.Where != "" { // from further in
		panic(r)
	}
	in := &f.P.Insns[f.At]
	if rt.Converted(r) {
		return f.failure(f.At)
	}
	if ok {
		e.Where = fmt.Sprintf("File %s; Line %d", in.File, in.Line)
		e.Trace = f.traceback(in, !e.Fatal) // (as for 301, which is no operation's)
	}
	panic(r)
}

// failure returns where the instruction k goes if it has no result.
func (f *Frame) failure(k int) int {
	if fail := f.P.Insns[k].Fail; fail >= 0 {
		return fail
	}
	return k + 1
}

// ---- invocations

// An invocation is that of an instruction whose site waits to be
// resumed: next is given each result, and runs the code that uses it.
// Since a site does not begin again while it is waiting, a frame has one
// for each site.
type invocation struct {
	f             *Frame
	k             int // the instruction
	site          int
	at, lhs, fail int  // where the next result goes, and what follows
	why           Sig  // why the code ended, if it did not resume the site
	stopped       bool //
	next          func(rt.V) bool
	args          [8]rt.V // the arguments of a function that generates, which it keeps

	how          uint8 // nested, or how the site is resumed without nesting
	i, limit, by int   // of counting
	stepper      func() (rt.V, bool)
	pos          int // of undoing
}

// step is next: it runs the code that uses the result v, and reports
// whether that code resumes the site.
func (iv *invocation) step(v rt.V) bool {
	f := iv.f
	if iv.lhs >= 0 {
		f.T[iv.lhs] = v
	}
	r := f.Run(iv.at, iv.site)
	f.At = iv.k // which is under way again
	if r.Kind == Resume {
		resumedAt = &f.P.Insns[r.At]
		iv.at, iv.lhs, iv.fail = r.At+1, f.P.Insns[r.At].Lhs, f.failure(r.At)
		return true
	}
	iv.why, iv.stopped = r, true
	return false
}

// Invoke is the instruction k, whose results are those of seq.  It
// returns where the code goes on, or a Sig that is not Go if the run is
// to end.
func (f *Frame) Invoke(k, level int, seq iter.Seq[rt.V]) (int, Sig) {
	in := &f.P.Insns[k]
	calledFrom.f, calledFrom.in = f, in // if seq calls a procedure, as p ! l does
	if in.Site < 0 {
		// Never resumed: the first result is all that is wanted.
		v, ok := f.first(seq)
		return f.got1(k, v, ok)
	}
	iv := f.begin(k)
	seq(iv.next)
	return f.finish(iv, rt.Null, false, level)
}

// got1 is the end of an invocation that has had its one result, v, if
// ok.
func (f *Frame) got1(k int, v rt.V, ok bool) (int, Sig) {
	if !ok {
		return f.failure(k), Sig{}
	}
	in := &f.P.Insns[k]
	if in.Site >= 0 {
		f.Done[in.Site] = true
	}
	if in.Lhs >= 0 {
		f.T[in.Lhs] = v
	}
	return k + 1, Sig{}
}

// begin begins an invocation by the instruction k, at its site.
func (f *Frame) begin(k int) *invocation {
	in := &f.P.Insns[k]
	iv := &f.invs[in.Site]
	iv.k, iv.at, iv.lhs, iv.fail, iv.stopped = k, k+1, in.Lhs, f.failure(k), false
	iv.how, iv.stepper = nested, nil
	f.Done[in.Site] = false
	return iv
}

// unnested begins an invocation by the instruction k that is resumed
// without nesting (how), and whose first result is v.
func (f *Frame) unnested(k int, how uint8, v rt.V) *invocation {
	in := &f.P.Insns[k]
	iv := &f.invs[in.Site]
	iv.how = how
	f.Done[in.Site] = false
	if in.Lhs >= 0 {
		f.T[in.Lhs] = v
	}
	return iv
}

// ResumeSite is the ResumeSite instruction k, of site.  It returns where
// the code goes on, or a Sig that is not Go if this run is to end, for
// the site's invocation to give its next result.
func (f *Frame) ResumeSite(k, site, level int) (int, Sig) {
	if f.Done[site] { // it had one result
		f.Done[site] = false
		return f.failure(k), Sig{}
	}
	iv := &f.invs[site]
	in := &f.P.Insns[k]
	var v rt.V
	switch iv.how {
	case nested:
		return 0, f.Resume(k, site, level)
	case counting:
		if iv.by > 0 && iv.i > iv.limit-iv.by || iv.by < 0 && iv.i < iv.limit-iv.by {
			iv.how = nested
			return f.failure(k), Sig{}
		}
		iv.i += iv.by
		v = rt.Int(iv.i)
	case stepping:
		var ok bool
		if v, ok = iv.stepper(); !ok {
			iv.how, iv.stepper = nested, nil
			clear(iv.args[:])
			return f.failure(k), Sig{}
		}
	case undoing:
		rt.Pos = iv.pos
		iv.how = nested
		return f.failure(k), Sig{}
	}
	if in.Lhs >= 0 {
		f.T[in.Lhs] = v
	}
	return k + 1, Sig{}
}

// ToBy is i to limit by step, the instruction k.  If they are small
// integers, the site is resumed without nesting.
func (f *Frame) ToBy(k, level int, i, limit, step rt.V) (int, Sig) {
	in := &f.P.Insns[k]
	a, ok1 := rt.AsInt(i)
	b, ok2 := rt.AsInt(limit)
	c, ok3 := rt.AsInt(step)
	const big = 1 << 60 // (so that a step past the limit cannot overflow)
	if in.Site < 0 || !ok1 || !ok2 || !ok3 || c == 0 || max(a, b, c) > big || min(a, b, c) < -big {
		return f.Invoke(k, level, rt.ToBy(i, limit, step))
	}
	if c > 0 && a > b || c < 0 && a < b {
		return f.failure(k), Sig{}
	}
	iv := f.unnested(k, counting, rt.Int(a))
	iv.i, iv.limit, iv.by = a, b, c
	return k + 1, Sig{}
}

// finish is the end of an invocation iv: what follows when it is over,
// ok if it returned the last result.
func (f *Frame) finish(iv *invocation, last rt.V, ok bool, level int) (int, Sig) {
	clear(iv.args[:])
	switch {
	case !iv.stopped && ok: // the last result, returned
		if iv.lhs >= 0 {
			f.T[iv.lhs] = last
		}
		f.Done[iv.site] = true
		return iv.at, Sig{}
	case !iv.stopped: // no more results
		return iv.fail, Sig{}
	}
	why := iv.why
	iv.why = Sig{}
	if why.Kind == Exit || level >= 0 && slices.Contains(f.P.Insns[why.At].Cut, level) {
		return 0, why // further out
	}
	return why.At + 1, Sig{} // a Cut of this site
}

// Call is the Call instruction k, of fn with n arguments.  The code
// has put the arguments' values in f.Args, if there are as many places;
// otherwise Call gets them from the instruction's temporaries.
func (f *Frame) Call(k, level int, fn rt.V, n int) (int, Sig) {
	in := &f.P.Insns[k]
	p, i := rt.Callee(fn, n)
	if p == nil { // i(e1, e2, ...) is the i'th of them
		if i < 0 {
			i += n + 1
		}
		if i < 1 || i > n {
			return f.failure(k), Sig{}
		}
		return f.got1(k, f.T[in.Args[i]], true)
	}
	// the arguments' values, as many as a function has parameters (so
	// that the run-time system need not make a slice of them)
	q, ours := p.Impl().(*Proc)
	m := n
	if !ours && p.Arity() > n {
		m = p.Arity()
	}
	var a []rt.V
	if m <= len(f.Args) {
		a = f.Args[:m]
	} else {
		a = make([]rt.V, m)
	}
	if n > len(f.Args) {
		for j, x := range in.Args[1:] {
			a[j] = Deref(f.T[x])
		}
	}
	clear(a[n:])
	if p == nameFunc && n > 0 { // name(v), which is given the variable
		if s, ok := f.nameOf(f.T[in.Args[1]]); ok {
			a[0], p = rt.Str(s), idFunc
		} else {
			a[0] = f.T[in.Args[1]]
		}
	}
	switch {
	case p == tabFunc:
		return f.Match(k, level, rt.Tab, a[0])
	case p == moveFunc:
		return f.Match(k, level, rt.Move, a[0])
	case ours && q.Suspends:
		if in.Site < 0 {
			v, ok := q.call(a, nil, f, in)
			return f.got1(k, v, ok)
		}
		iv := f.begin(k)
		last, ok := q.call(a, iv.next, f, in)
		return f.finish(iv, last, ok, level)
	case ours: // one result at most: nothing is to be resumed
		v, ok := q.call(a, nil, f, in)
		return f.got1(k, v, ok)
	}
	calledFrom.f, calledFrom.in = f, in
	if p.Single() {
		v, ok := f.first(p.Results(a))
		return f.got1(k, v, ok)
	}
	if in.Site < 0 {
		v, ok := f.first(p.Results(slices.Clone(a)))
		return f.got1(k, v, ok)
	}
	// A function that generates keeps its arguments while the site
	// waits, and the site has room for them.
	iv := f.begin(k)
	kept := a
	if len(a) <= len(iv.args) {
		kept = iv.args[:len(a)]
		copy(kept, a)
	} else {
		kept = slices.Clone(a)
	}
	if step := p.Stepper(kept); step != nil {
		// find and upto, which generate most often, give a result at a
		// time, so that the site need not be nested
		v, ok := step()
		if !ok {
			clear(iv.args[:])
			return f.failure(k), Sig{}
		}
		f.unnested(k, stepping, v).stepper = step
		return k + 1, Sig{}
	}
	p.Results(kept)(iv.next)
	return f.finish(iv, rt.Null, false, level)
}

// tab and move, which Match is used for
var tabFunc, moveFunc = func() (*rt.Proc, *rt.Proc) {
	tab, _ := rt.Callee(rt.Func("tab"), 1)
	move, _ := rt.Callee(rt.Func("move"), 1)
	return tab, move
}()

// Match is an invocation by the instruction k of a function of scanning
// that has one result, and that, if it is resumed, puts &pos back and
// fails: tab(x), move(x) or =x.  Its site is resumed without nesting.
func (f *Frame) Match(k, level int, match func(rt.V) (rt.V, bool), x rt.V) (int, Sig) {
	pos := rt.Pos
	v, ok := match(x)
	if !ok {
		return f.failure(k), Sig{}
	}
	in := &f.P.Insns[k]
	if in.Site < 0 {
		if in.Lhs >= 0 {
			f.T[in.Lhs] = v
		}
		return k + 1, Sig{}
	}
	f.unnested(k, undoing, v).pos = pos
	return k + 1, Sig{}
}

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

// Resume is the ResumeSite instruction k, of site, which must be the
// level of this run (Jcon's IR promises it).
func (f *Frame) Resume(k, site, level int) Sig {
	if site != level {
		panic(fmt.Sprintf("fastfastirgo: procedure %s resumes site %d inside %d", f.P.Name, site, level))
	}
	return Sig{Resume, k}
}

// Cut is the Cut instruction k: the run ends if its site is one of
// those cut.
func (f *Frame) Cut(k, level int) Sig {
	if level >= 0 && slices.Contains(f.P.Insns[k].Cut, level) {
		return Sig{Cut, k}
	}
	return Sig{}
}

// ---- results

// Return is the Succeed instruction k that returns v.
func (f *Frame) Return(k int, v rt.V) Sig {
	v = rt.Returned(v)
	if tracing() {
		trace(rt.Level-1, &f.P.Insns[k], f.P.Name+" returned "+rt.TraceImage(v))
	}
	f.val, f.has = v, true
	return Exited
}

// Suspend is the Succeed instruction k that suspends v.  It reports
// whether the call is resumed.
func (f *Frame) Suspend(k int, v rt.V) bool {
	v = rt.Returned(v)
	if tracing() {
		trace(rt.Level-1, &f.P.Insns[k], f.P.Name+" suspended "+rt.TraceImage(v))
	}
	if f.yield == nil { // only one result is wanted
		f.val, f.has = v, true
		return false
	}
	// The call is not under way while its caller has the result.
	rt.Level--
	f.rf.Out()
	more := f.yield(v)
	if more && tracing() {
		trace(rt.Level, resumedAt, f.P.Name+" resumed")
	}
	rt.Level++
	f.rf.In()
	return more
}

// Fail is the Fail instruction k.
func (f *Frame) Fail(k int) Sig {
	if tracing() {
		trace(rt.Level-1, &f.P.Insns[k], f.P.Name+" failed")
	}
	return Exited
}

// ---- co-expressions

// Create is "create e", e's code being at pc: a co-expression with a
// frame of its own, which has a copy of the variables and temporaries.
func (f *Frame) Create(pc int) rt.V {
	p, t := f.P, slices.Clone(f.T)
	return rt.Create(f.Vars, func(vars []rt.V) iter.Seq[rt.V] {
		return func(yield func(rt.V) bool) {
			co := newFrame(p)
			copy(co.Vars, vars)
			copy(co.T, t)
			co.yield = yield
			co.rf.Begin(p.Name, framed{co})
			co.rf.In()
			co.Run(pc, -1)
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
	return f.yield(v)
}

// CoFail is the CoFail instruction k.
func (f *Frame) CoFail(k int) Sig {
	if tracing() {
		trace(rt.Level, &f.P.Insns[k], f.P.Name+"; "+coName(rt.Current())+" failed to "+coName(rt.Source()))
		failedAt[serial(rt.Current())] = failure{&f.P.Insns[k], f.P.Name}
	}
	return Exited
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
	if !ok && over && tracing() {
		// It had failed, and fails again without running.
		trace(rt.Level, at.in, at.proc+"; "+coName(Deref(c))+" failed to "+coName(rt.Current()))
	}
	return r, ok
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
		var arg []rt.V
		if main.Params > 0 {
			arg = append(arg, rt.NewList(list...))
		}
		main.call(arg, nil, nil, nil)
	})
}
