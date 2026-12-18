package seq

import (
	"fmt"
	"iter"
	"slices"

	"gocon/rt"
)

// A Program is the procedures of the files of a program, linked, and
// its global variables.
type Program struct {
	globals []rt.V
	names   []string // of the globals
	index   map[string]int
	main    *proc
}

// A proc is a procedure of the program.
type proc struct {
	name     string
	prog     *Program
	value    rt.V
	nparams  int
	varargs  bool     // the last parameter takes a list of the rest
	names    []string // of the parameters and locals
	nvars    int
	statics  []rt.V
	snames   []string
	nstatics int
	code     []insn
	start    int  // where a call begins
	inited   bool //
	suspends bool // it may have more than one result
	free     []*frame

	ntmps, nsites, njoins, nflags int
}

type opcode uint8

const (
	opGoto opcode = iota
	opLocal
	opStatic
	opGlobal
	opLocalValue // the value of a variable, where the value is all that is wanted
	opStaticValue
	opGlobalValue
	opConst
	opMove
	opDeref
	opAssign
	opMakeList
	opField
	opBinary   // an operator of two values that has a result
	opCompare  // a comparison
	opAssignOp // x := v
	opSimple   // another operator or keyword that has a result at most
	opGen      // one that may have more
	opMatch    // =s
	opCoact    // v @ c
	opCall
	opResume
	opEnterInit
	opDeliver
	opResumeJoin
	opCut
	opClearFlag
	opSetFlag
	opGotoIf
	opSucceed
	opFail
	opCreate
	opCoRet
	opCoFail
	opScanSwap
	opUnreachable
)

// An insn is an instruction of the IR, with its names made indices.
type insn struct {
	op      opcode
	lhs     int   // the temporary that has the result, or -1
	args    []int // the temporaries of the operands
	n       int   // a variable, a site, a join or a flag
	next    int   // the instruction that follows
	target  int   // a label: where to go, or to go on when resumed
	other   int   // a second label: Deliver's resumeLabel, GotoIf's elseLabel
	fail    int   // the failLabel, or -1
	site    int   // the site of an invocation that is resumed, or -1
	cut     []int // the sites of a Cut
	val     rt.V
	name    string
	values  bool // the operation dereferences all its operands
	binary  func(a, b rt.V) rt.V
	compare comparison
	simple  func(a []rt.V) (rt.V, bool)
	gen     func(a []rt.V) iter.Seq[rt.V]
	line    int
	file    string
}

// A frame is a call of a procedure, which all the runs of the
// interpreter for it share.
type frame struct {
	p      *proc
	vars   []rt.V // the parameters and locals
	t      []rt.V // the temporaries
	joins  []int  // the label at which each join goes on
	flags  []bool
	done   []bool          // the sites whose last result was returned
	invs   []invocation    // the invocation under way at each site
	yield  func(rt.V) bool // takes each result of the call; nil if only one is wanted
	val    rt.V            // the last result, if the call returned it
	has    bool            //
	got    collector       // for the first result of a sequence
	caller *frame          // the call that made this one, if any
	from   *insn           // the instruction in it that did
	args   [8]rt.V         // operands of an operation that has one result
	rf     rt.Frame        // for display and the like
}

// An invocation is what a site that is waiting to be resumed has: next,
// which is given each result, and where the code that uses it is.
// Since a site does not begin again while it is waiting, a frame has
// one for each site, which a call of the frame's procedure uses again.
type invocation struct {
	f             *frame
	site          int
	at, lhs, fail int  // where the next result goes, and what follows
	why           sig  // why the code ended, if it did not resume the site
	stopped       bool //
	next          func(rt.V) bool
	args          [8]rt.V // the arguments of a function that generates, which it keeps
}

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
func (f *frame) first(seq iter.Seq[rt.V]) (rt.V, bool) {
	c := &f.got
	c.v, c.ok = rt.Null, false
	seq(c.take)
	v, ok := c.v, c.ok
	c.v = rt.Null
	return v, ok
}

// step is next: it runs the code that uses the result v, and reports
// whether that code resumes the site.
func (iv *invocation) step(v rt.V) bool {
	f := iv.f
	if iv.lhs >= 0 {
		f.t[iv.lhs] = v
	}
	r := f.run(iv.at, iv.site)
	if r.kind == sResume {
		resumedAt = r.in
		iv.at, iv.lhs, iv.fail = r.in.next, r.in.lhs, r.in.fail
		return true
	}
	iv.why, iv.stopped = r, true
	return false
}

func (p *proc) newFrame() *frame {
	f := &frame{p: p}
	f.got.take = f.got.collect
	f.vars = make([]rt.V, p.nvars+p.ntmps)
	f.vars, f.t = f.vars[:p.nvars:p.nvars], f.vars[p.nvars:]
	if p.njoins > 0 {
		f.joins = make([]int, p.njoins)
	}
	if n := p.nflags + p.nsites; n > 0 {
		b := make([]bool, n)
		f.flags, f.done = b[:p.nflags], b[p.nflags:]
	}
	if p.nsites > 0 {
		f.invs = make([]invocation, p.nsites)
		for i := range f.invs {
			iv := &f.invs[i]
			iv.f, iv.site = f, i
			iv.next = iv.step
		}
	}
	return f
}

// frame returns a frame for a call of p: one that an earlier call is
// done with, if there is one.  Nothing refers to the variables of a call
// that is over, since a co-expression has a copy of them.
func (p *proc) frame() *frame {
	if n := len(p.free); n > 0 {
		f := p.free[n-1]
		p.free = p.free[:n-1]
		return f
	}
	return p.newFrame()
}

// release gives back a frame that a call is done with.
func (p *proc) release(f *frame) {
	clear(f.vars)
	clear(f.t)
	clear(f.flags)
	clear(f.done)
	for i := range f.invs {
		f.invs[i].why = sig{}
	}
	f.yield, f.val, f.has = nil, rt.Null, false
	f.caller, f.from = nil, nil
	p.free = append(p.free, f)
}

// Vars gives the names and variables of the frame, for display.
func (f *frame) Vars() ([]string, []*rt.V) {
	names := append(slices.Clip(f.p.names), f.p.snames...)
	vars := make([]*rt.V, 0, len(names))
	for i := range f.vars {
		vars = append(vars, &f.vars[i])
	}
	for i := range f.p.statics {
		vars = append(vars, &f.p.statics[i])
	}
	return names, vars
}

// maxLevel is as for package goconx: the calls that can be under way
// before a call is error 301.
const maxLevel = 10000

// call calls p.  Each result goes to yield, as long as yield returns
// true; or, if yield is nil, the first is returned.  The last may be
// returned (with true) in place of being given to yield.
func (p *proc) call(args []rt.V, yield func(rt.V) bool, caller *frame, from *insn) (rt.V, bool) {
	if rt.Level >= maxLevel {
		panic(&rt.Error{Num: 301, Msg: "evaluation stack overflow", Fatal: true})
	}
	f := p.frame()
	if p.varargs {
		fixed := p.nparams - 1
		copy(f.vars[:fixed], args)
		f.vars[fixed] = rt.NewList(slices.Clone(args[min(fixed, len(args)):])...)
	} else {
		copy(f.vars[:p.nparams], args)
	}
	f.yield, f.caller, f.from = yield, caller, from
	if tracing() {
		trace(rt.Level, from, f.image())
	}
	rt.Level++
	f.rf.Begin(p.name, f)
	f.rf.In()
	f.run(p.start, -1)
	v, ok := f.val, f.has
	rt.Level--
	f.rf.Out()
	p.release(f)
	return v, ok
}

// results is the procedure as the run-time system calls it.
func (p *proc) results(args []rt.V) iter.Seq[rt.V] {
	return func(yield func(rt.V) bool) {
		if v, ok := p.call(args, yield, calledFrom.f, calledFrom.in); ok {
			yield(v)
		}
	}
}

// What a run of the interpreter ends with: why, and the instruction it
// ends at, a ResumeSite or a Cut.  (A call that is over has its last
// result, if it returns one, in the frame.)
type sig struct {
	kind uint8
	in   *insn
}

const (
	sResume = iota // the run's own site is to give its next result
	sCut           // the run's site is abandoned: go on at pc, further out
	sExit          // the call is over
)

// run carries out the instructions from pc on.  level is the site whose
// result this run uses, or -1 for the run that begins the call: the run
// ends when that site is resumed or abandoned, or the call ends.
func (f *frame) run(pc, level int) sig {
	for {
		s, failed := f.exec(pc, level)
		if failed < 0 {
			return s
		}
		pc = failed // where &error made an error a failure
	}
}

// exec is run, but for an error that &error makes a failure: it then
// returns the failure label of the instruction that made it.
func (f *frame) exec(pc, level int) (s sig, failed int) {
	code := f.p.code
	cur := pc
	defer func() {
		if r := recover(); r != nil {
			failed = f.caught(r, cur)
		}
	}()
	failed = -1
	t := f.t
	for {
		cur = pc
		in := &code[pc]
		pc = in.next
		switch in.op {
		case opGoto:
			pc = in.target
		case opLocal:
			t[in.lhs] = rt.Local(&f.vars[in.n])
		case opStatic:
			t[in.lhs] = rt.Ref(&f.p.statics[in.n])
		case opGlobal:
			t[in.lhs] = rt.Ref(&f.p.prog.globals[in.n])
		case opLocalValue:
			t[in.lhs] = f.vars[in.n]
		case opStaticValue:
			t[in.lhs] = f.p.statics[in.n]
		case opGlobalValue:
			t[in.lhs] = f.p.prog.globals[in.n]
		case opConst:
			if in.lhs >= 0 {
				t[in.lhs] = in.val
			}
		case opMove:
			t[in.lhs] = t[in.args[0]]
		case opDeref:
			t[in.lhs] = deref(t[in.args[0]])
		case opAssign:
			rt.Assign(t[in.args[0]], deref(t[in.args[1]]))
		case opMakeList:
			elems := make([]rt.V, len(in.args))
			for i, a := range in.args {
				elems[i] = deref(t[a])
			}
			t[in.lhs] = rt.NewList(elems...)
		case opField:
			t[in.lhs] = rt.FieldVar(deref(t[in.args[0]]), in.name)

		case opBinary:
			v := in.binary(deref(t[in.args[0]]), deref(t[in.args[1]]))
			if in.lhs >= 0 {
				t[in.lhs] = v
			}
		case opCompare:
			a, b := deref(t[in.args[0]]), deref(t[in.args[1]])
			if !in.compare.test(a, b) {
				pc = in.fail
				break
			}
			if in.lhs >= 0 {
				t[in.lhs] = in.compare.result(a, b)
			}
		case opAssignOp:
			x := t[in.args[0]]
			if !rt.Assign(x, deref(t[in.args[1]])) {
				pc = in.fail
				break
			}
			if in.lhs >= 0 {
				t[in.lhs] = x
			}
		case opSimple:
			calledFrom.f, calledFrom.in = f, in
			a := f.args[:len(in.args)]
			for i, x := range in.args {
				a[i] = t[x]
			}
			v, ok := in.simple(a)
			if !ok {
				pc = in.fail
				break
			}
			if in.site >= 0 {
				f.done[in.site] = true
			}
			if in.lhs >= 0 {
				t[in.lhs] = v
			}
		case opCoact: // v @ c, which is (c, v) in the IR
			c, v := t[in.args[0]], t[in.args[1]]
			if tracing() {
				trace(rt.Level, in, f.p.name+"; "+coName(rt.Current())+" : "+rt.TraceImage(v)+
					" @ "+coName(deref(c)))
			}
			var at failure
			over := false
			if len(failedAt) > 0 { // (only if &trace has been on)
				at, over = failedAt[serial(deref(c))]
			}
			if r, ok := rt.Transmit(deref(v), deref(c)); !ok {
				if over && tracing() {
					// It had failed, and fails again without running.
					trace(rt.Level, at.in, at.proc+"; "+coName(deref(c))+" failed to "+coName(rt.Current()))
				}
				pc = in.fail
			} else if in.lhs >= 0 {
				t[in.lhs] = r
			}
		case opMatch:
			var r sig
			var exit bool
			pc, r, exit = f.match(in, pc, level, rt.TabMatch, deref(t[in.args[0]]))
			if exit {
				return r, -1
			}
		case opGen:
			calledFrom.f, calledFrom.in = f, in
			a := make([]rt.V, len(in.args))
			for i, x := range in.args {
				a[i] = t[x]
			}
			var r sig
			var exit bool
			pc, r, exit = f.invoke(in, pc, level, nil, nil, in.gen(a))
			if exit {
				return r, -1
			}
		case opCall:
			var r sig
			var exit bool
			pc, r, exit = f.callOf(in, pc, level)
			if exit {
				return r, -1
			}

		case opResume:
			if f.done[in.n] {
				f.done[in.n] = false
				pc = in.fail
				break
			}
			if in.n != level {
				panic(fmt.Sprintf("seq: procedure %s resumes site %d inside %d", f.p.name, in.n, level))
			}
			return sig{sResume, in}, -1
		case opCut:
			if level >= 0 && slices.Contains(in.cut, level) {
				return sig{sCut, in}, -1
			}

		case opEnterInit:
			if f.p.inited {
				pc = in.target
			}
			f.p.inited = true
		case opDeliver:
			f.joins[in.n] = in.other
			pc = in.target
		case opResumeJoin:
			pc = f.joins[in.n]
		case opClearFlag:
			f.flags[in.n] = false
		case opSetFlag:
			f.flags[in.n] = true
		case opGotoIf:
			if f.flags[in.n] {
				pc = in.target
			} else {
				pc = in.other
			}

		case opSucceed:
			v := rt.Returned(t[in.args[0]])
			if tracing() {
				how := " returned "
				if in.target >= 0 {
					how = " suspended "
				}
				trace(rt.Level-1, in, f.p.name+how+rt.TraceImage(v))
			}
			if in.target < 0 || f.yield == nil {
				f.val, f.has = v, true
				return sig{kind: sExit}, -1
			}
			// suspend: the call is not under way while its caller has
			// the result
			rt.Level--
			f.rf.Out()
			more := f.yield(v)
			if more && tracing() {
				trace(rt.Level, resumedAt, f.p.name+" resumed")
			}
			rt.Level++
			f.rf.In()
			if !more {
				return sig{kind: sExit}, -1
			}
			pc = in.target
		case opFail:
			if tracing() {
				trace(rt.Level-1, in, f.p.name+" failed")
			}
			return sig{kind: sExit}, -1
		case opCoFail:
			if tracing() {
				trace(rt.Level, in, f.p.name+"; "+coName(rt.Current())+" failed to "+coName(rt.Source()))
				failedAt[serial(rt.Current())] = failure{in, f.p.name}
			}
			return sig{kind: sExit}, -1

		case opCreate:
			t[in.lhs] = f.create(in.target)
		case opCoRet:
			if tracing() {
				trace(rt.Level, in, f.p.name+"; "+coName(rt.Current())+" returned "+
					rt.TraceImage(deref(t[in.args[0]]))+" to "+coName(rt.Source()))
			}
			if !f.yield(deref(t[in.args[0]])) {
				return sig{kind: sExit}, -1
			}
			pc = in.target

		case opScanSwap:
			sv, pv := in.args[0], in.args[1]
			subject, pos := t[sv], t[pv]
			t[sv], t[pv] = rt.Str(rt.Subject), rt.Int(rt.Pos)
			rt.Subject, rt.Pos = rt.StringOf(subject), rt.IntOf(pos)

		case opUnreachable:
			panic("seq: unreachable code reached in " + f.p.name)
		}
	}
}

// deref is rt.Deref, but for a value it does not call it.
func deref(v rt.V) rt.V {
	if rt.IsVar(v) {
		return rt.Deref(v)
	}
	return v
}

// callOf is a Call instruction.
func (f *frame) callOf(in *insn, pc, level int) (int, sig, bool) {
	t := f.t
	fn := deref(t[in.args[0]])
	n := len(in.args) - 1
	p, i := rt.Callee(fn, n)
	if p == nil { // i(e1, e2, ...) is the i'th of them
		if i < 0 {
			i += n + 1
		}
		if i < 1 || i > n {
			return in.fail, sig{}, false
		}
		if in.site >= 0 {
			f.done[in.site] = true
		}
		if in.lhs >= 0 {
			t[in.lhs] = t[in.args[i]]
		}
		return pc, sig{}, false
	}
	// the arguments' values, as many as a function has parameters (so
	// that the run-time system need not make a slice of them)
	m := n
	if _, ours := p.Impl().(*proc); !ours && p.Arity() > n {
		m = p.Arity()
	}
	var a []rt.V
	if m <= len(f.args) {
		a = f.args[:m]
	} else {
		a = make([]rt.V, m)
	}
	for k, x := range in.args[1:] {
		a[k] = t[x]
		if !p.Variables() { // as the assignments are not
			a[k] = deref(a[k])
		}
	}
	clear(a[n:])
	if p == nameFunc && n > 0 { // name(v), which is given the variable
		if s, ok := f.nameOf(t[in.args[1]]); ok {
			a[0] = rt.Str(s)
			p = idFunc
		} else {
			a[0] = t[in.args[1]]
		}
	}
	if p == tabFunc || p == moveFunc {
		match := rt.Tab
		if p == moveFunc {
			match = rt.Move
		}
		return f.match(in, pc, level, match, a[0])
	}
	q, ours := p.Impl().(*proc)
	if !ours {
		calledFrom.f, calledFrom.in = f, in
	}
	if ours && q.suspends {
		return f.invoke(in, pc, level, q, a, nil)
	}
	if ours || p.Single() { // one result at most: nothing is to be resumed
		var v rt.V
		var ok bool
		if ours {
			v, ok = q.call(a, nil, f, in)
		} else {
			v, ok = f.first(p.Results(a))
		}
		if !ok {
			return in.fail, sig{}, false
		}
		if in.site >= 0 {
			f.done[in.site] = true
		}
		if in.lhs >= 0 {
			t[in.lhs] = v
		}
		return pc, sig{}, false
	}
	if in.site >= 0 && len(a) <= len(f.invs[in.site].args) {
		// The function keeps its arguments while the site waits, and
		// the site has room for them.
		kept := f.invs[in.site].args[:len(a)]
		copy(kept, a)
		return f.invoke(in, pc, level, nil, nil, p.Results(kept))
	}
	return f.invoke(in, pc, level, nil, nil, p.Results(slices.Clone(a)))
}

// tab and move, which match is used for (see match)
var tabFunc, moveFunc = func() (*rt.Proc, *rt.Proc) {
	tab, _ := rt.Callee(rt.Func("tab"), 1)
	move, _ := rt.Callee(rt.Func("move"), 1)
	return tab, move
}()

// match is an invocation of a function of scanning that has one result,
// and that, if it is resumed, puts &pos back and fails: tab(i), move(i)
// or =s, whose operand is x.
func (f *frame) match(in *insn, pc, level int, match func(rt.V) (rt.V, bool), x rt.V) (int, sig, bool) {
	pos := rt.Pos
	v, ok := match(x)
	if !ok {
		return in.fail, sig{}, false
	}
	if in.site < 0 {
		if in.lhs >= 0 {
			f.t[in.lhs] = v
		}
		return pc, sig{}, false
	}
	iv := f.begin(in, pc)
	if iv.next(v) {
		rt.Pos = pos
	}
	return f.finish(in, iv, rt.Null, false, level)
}

// name and a function that gives its argument back, for name(v)
var nameFunc, idFunc = func() (*rt.Proc, *rt.Proc) {
	name, _ := rt.Callee(rt.Func("name"), 1)
	id, _ := rt.Callee(rt.Func("string"), 1)
	return name, id
}()

// nameOf returns the name of v, if v is a variable that the program
// names: one of the call, or a global.
func (f *frame) nameOf(v rt.V) (string, bool) {
	at := rt.RefOf(v)
	if at == nil {
		return "", false
	}
	for i := range f.vars {
		if &f.vars[i] == at {
			return f.p.names[i], true
		}
	}
	for i := range f.p.statics {
		if &f.p.statics[i] == at {
			return f.p.snames[i], true
		}
	}
	g := f.p.prog
	for i := range g.globals {
		if &g.globals[i] == at {
			return g.names[i], true
		}
	}
	return "", false
}

// invoke is an invocation: of the procedure q with the arguments a, or
// else of the sequence seq.  It returns where to go on, or, if the call
// is to end or what is waiting further out is abandoned, true and the
// signal for that.
func (f *frame) invoke(in *insn, pc, level int, q *proc, a []rt.V, seq iter.Seq[rt.V]) (int, sig, bool) {
	t := f.t
	if in.site < 0 {
		// Never resumed: the first result is all that is wanted.
		var v rt.V
		var ok bool
		if q != nil {
			v, ok = q.call(a, nil, f, in)
		} else {
			v, ok = f.first(seq)
		}
		if !ok {
			return in.fail, sig{}, false
		}
		if in.lhs >= 0 {
			t[in.lhs] = v
		}
		return pc, sig{}, false
	}
	// The code that uses a result, up to the site's ResumeSite or a Cut
	// that names it, runs inside the invocation's next.
	iv := f.begin(in, pc)
	var last rt.V
	ok := false
	if q != nil {
		last, ok = q.call(a, iv.next, f, in)
	} else {
		seq(iv.next)
	}
	return f.finish(in, iv, last, ok, level)
}

// begin begins an invocation at in's site, whose results are to go on
// at pc.
func (f *frame) begin(in *insn, pc int) *invocation {
	iv := &f.invs[in.site]
	iv.at, iv.lhs, iv.fail, iv.stopped = pc, in.lhs, in.fail, false
	f.done[in.site] = false
	return iv
}

// finish is the end of invoke: what happens when the invocation iv is
// over, ok if it returned the last result.
func (f *frame) finish(in *insn, iv *invocation, last rt.V, ok bool, level int) (int, sig, bool) {
	t := f.t
	clear(iv.args[:])
	switch {
	case !iv.stopped && ok: // the last result, returned
		if iv.lhs >= 0 {
			t[iv.lhs] = last
		}
		f.done[in.site] = true
		return iv.at, sig{}, false
	case !iv.stopped:
		return iv.fail, sig{}, false
	}
	why := iv.why
	iv.why = sig{}
	if why.kind == sExit || level >= 0 && slices.Contains(why.in.cut, level) {
		return 0, why, true
	}
	return why.in.next, sig{}, false
}

// create is "create e", e's code being at pc: a co-expression with a
// frame of its own, which has a copy of the variables and temporaries.
func (f *frame) create(pc int) rt.V {
	p, t := f.p, slices.Clone(f.t)
	return rt.Create(f.vars, func(vars []rt.V) iter.Seq[rt.V] {
		return func(yield func(rt.V) bool) {
			co := p.newFrame()
			copy(co.vars, vars)
			copy(co.t, t)
			co.yield = yield
			co.rf.Begin(p.name, co)
			co.rf.In()
			co.run(pc, -1)
		}
	})
}

// caught is for a panic in the instruction at pc.  If it is an error
// that &error makes a failure, caught returns where the program goes
// on: the instruction's failure label, or, if it has none, the next
// instruction, as in Jcon.  (The IR leaves out the label where failure
// goes on as success would, or where the operation cannot fail but for
// an error.)  Otherwise the panic goes on, with where the error is
// noted if it was at pc.
func (f *frame) caught(r any, pc int) int {
	e, ok := r.(*rt.Error)
	if ok && e.Where != "" { // from further in
		panic(r)
	}
	in := &f.p.code[pc]
	if rt.Converted(r) {
		if in.fail >= 0 {
			return in.fail
		}
		return in.next
	}
	if ok {
		e.Where = fmt.Sprintf("File %s; Line %d", in.file, in.line)
		e.Trace = f.traceback(in, !e.Fatal) // (as for 301, which is no operation's)
	}
	panic(r)
}

// Run runs the program, with the arguments args for its main procedure,
// and ends the process.
func (p *Program) Run(args []string) {
	if p.main == nil {
		rt.Run(rt.MissingMain)
		return
	}
	list := make([]rt.V, len(args))
	for i, a := range args {
		list[i] = rt.Str(a)
	}
	rt.Run(func() {
		arg := []rt.V{}
		if p.main.nparams > 0 {
			arg = append(arg, rt.NewList(list...))
		}
		p.main.call(arg, nil, nil, nil)
	})
}
