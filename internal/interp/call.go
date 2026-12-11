package interp

import (
	"slices"

	"gocon/rt"
)

// invoke calls what is on the stack below n arguments.
func (m *machine) invoke(n int) {
	base := len(m.stack) - n - 1
	args := m.stack[base+1:]
	p, i := rt.Callee(rt.Deref(m.stack[base]), n)
	if p == nil { // i(e1, e2, ...) is one of its arguments
		if i < 0 {
			i += n + 1
		}
		if i < 1 || i > n {
			m.fail()
			return
		}
		m.stack[base] = args[i-1]
		m.stack = m.stack[:base+1]
		return
	}
	if p == m.p.name && n > 0 { // name(v), which is given the variable
		if s, ok := m.nameOf(args[0]); ok {
			m.stack = append(m.stack[:base], rt.Str(s))
			return
		}
		args = args[:0]
	}
	for i := range args {
		args[i] = rt.Deref(args[i])
	}
	if proc, ok := p.Impl().(*procedure); ok {
		m.call(proc, base, args)
		return
	}

	// A function, or a record constructor.  It is given as many arguments
	// as it has parameters.  Those that the call lacks are null, and are
	// put above the top of the stack, in room that the stack has, so
	// that no slice is made for them: the stack itself stays as it is,
	// for the traceback if the call is an error.
	want := p.Arity()
	if want < 0 {
		want = max(n, -want-1)
	}
	if want > n {
		for range want - n {
			m.stack = append(m.stack, rt.Null)
		}
		m.stack = m.stack[:base+1+n]
	}
	args = m.stack[base+1 : base+1+want : base+1+want]

	switch {
	case p == m.p.tab || p == m.p.move: // which put &pos back if they are resumed
		pos, arg := rt.Pos, rt.Null
		if n > 0 {
			arg = args[0]
		}
		match := rt.Tab
		if p == m.p.move {
			match = rt.Move
		}
		if v, ok := match(arg); ok {
			m.suspend(genFrame{kind: gPos, i: pos}, n+1)
			m.push(v)
		} else {
			m.fail()
		}
	case p.Single():
		v, ok := first(p.Results(args))
		m.stack = m.stack[:base]
		if ok {
			m.push(v)
		} else {
			m.fail()
		}
	default:
		// (a copy of the arguments, since the stack will change under it)
		args = slices.Clone(args)
		if next := p.Stepper(args); next != nil {
			m.step(next, n+1)
		} else {
			m.generate(p.Results(args), n+1)
		}
	}
}

// nameOf returns the name of v, if v is a variable that the program
// names: one of the call under way, or a global.
func (m *machine) nameOf(v rt.V) (string, bool) {
	at := rt.RefOf(v)
	if at == nil {
		return "", false
	}
	names, vars := m.fr.Vars()
	for i, p := range vars {
		if p == at {
			return names[i], true
		}
	}
	for i := range m.p.globals {
		if &m.p.globals[i] == at {
			return m.p.names[i], true
		}
	}
	return "", false
}

// call begins a call of a procedure of the program.  The stack is cut
// back to where the procedure was; its result will go there.
func (m *machine) call(p *procedure, base int, args []rt.V) {
	if rt.Level >= maxLevel {
		panic(&rt.Error{Num: 301, Msg: "evaluation stack overflow", Fatal: true,
			Where: m.where(), Trace: m.traceback(false)})
	}
	fr := &frame{proc: p, caller: m.fr, ret: m.pc, efp: m.efp, gfp: m.gfp,
		line: m.line, file: m.file, base: base, nefs: len(m.efs), ngfs: len(m.gfs)}
	// The variables are in the frame itself if they are few, so that a
	// call is one allocation and not two.
	if p.nvars <= len(fr.few) {
		fr.vars = fr.few[:p.nvars]
	} else {
		fr.vars = make([]rt.V, p.nvars)
	}
	if p.varargs {
		fixed := p.nparams - 1
		copy(fr.vars[:fixed], args)
		fr.vars[fixed] = rt.NewList(slices.Clone(args[min(fixed, len(args)):])...)
	} else {
		copy(fr.vars[:p.nparams], args)
	}
	if tracing() {
		m.trace(rt.Level, fr.image())
	}
	m.stack = m.stack[:base]
	m.fr, m.efp, m.gfp, m.pc = fr, -1, -1, p.entry
	rt.Level++
	fr.Begin(p.name, fr)
	fr.In()
}

// maxLevel is how many calls of procedures can be under way, in the
// program or in a co-expression, before a call is run-time error 301,
// which ends the program.  Icon's stack has room for about 500 calls,
// unless $MSTKSIZE makes it larger; this has room for more, but not for
// a recursion without end, which would take all the memory there is.
const maxLevel = 10000

// leave ends the call under way, or puts it aside if it suspends: the
// caller goes on.
func (m *machine) leave() *frame {
	fr := m.fr
	fr.outside()
	m.fr, m.efp, m.pc, m.line, m.file = fr.caller, fr.efp, fr.ret, fr.line, fr.file
	rt.Level--
	fr.Out()
	return fr
}

// pret is "return e", with the value of e on the stack.
func (m *machine) pret() {
	if m.fr.caller == nil { // a co-expression, which has no caller to return to
		rt.Runerr(rt.Int(212), rt.Null)
	}
	v := rt.Returned(m.stack[len(m.stack)-1])
	if tracing() {
		m.trace(rt.Level-1, m.fr.proc.name+" returned "+rt.TraceImage(v))
	}
	fr := m.leave()
	m.cut(fr.ngfs)
	m.efs, m.gfp = m.efs[:fr.nefs], fr.gfp
	m.stack = append(m.stack[:fr.base], v)
}

// pfail is "fail", or the end of a procedure.  The caller must then
// fail.
func (m *machine) pfail() {
	if m.fr.caller == nil {
		rt.Runerr(rt.Int(212), rt.Null)
	}
	if tracing() {
		m.trace(rt.Level-1, m.fr.proc.name+" failed")
	}
	fr := m.leave()
	m.cut(fr.ngfs)
	m.efs, m.gfp = m.efs[:fr.nefs], fr.gfp
	m.stack = m.stack[:fr.base]
}

// psusp is "suspend e", with a result of e on the stack.  The call
// stays as it is, under a generator frame, and the caller goes on with
// the result and a copy of what it had under way below the call.
func (m *machine) psusp() {
	if m.fr.caller == nil {
		rt.Runerr(rt.Int(212), rt.Null)
	}
	v := rt.Returned(m.stack[len(m.stack)-1])
	if tracing() {
		m.trace(rt.Level-1, m.fr.proc.name+" suspended "+rt.TraceImage(v))
	}
	g := genFrame{kind: gProc, pc: m.pc, sp: len(m.stack), efp: m.efp, gfp: m.gfp, nefs: len(m.efs),
		fr: m.fr, line: m.line, file: m.file}
	fr := m.leave()
	g.lo, g.hi = m.markerOf(fr.caller, fr.efp, fr.gfp), fr.base
	m.resumable(g)
	m.push(v)
}
