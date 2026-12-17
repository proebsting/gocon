// Package goconx runs an Icon program as Icon's own interpreter does:
// icon-in-icon's translator writes the program as ucode, the code of Icon's
// virtual machine, and a machine here carries it out.  The values, the
// operators, the functions and the co-expressions are those of package
// rt, the run-time system of the Go that gocon writes.
//
// # The machine
//
// It has a stack of values.  An operation takes its operands from the
// top of the stack and leaves its result there.  Beside the stack it has
// three kinds of frame, which are what makes it Icon's:
//
// A procedure frame (frame) is a call under way.  It has the arguments
// and the local variables, and what the caller goes on with.
//
// An expression frame (exprFrame) bounds an expression.  "mark" makes
// one, and says where to go on if the expression fails; "unmark" removes
// it when the expression has its result, and with it all that the
// expression left on the stack and every generator that it left waiting.
//
// A generator frame (genFrame) is something that has given a result and
// can give another: a procedure that suspended, a function that
// generates, an alternative.  It is made by suspend, and it keeps the
// stack as it was then.  The expression goes on above it, with a copy of
// what it had under way and the result.  When something later fails,
// fail goes back to the newest generator frame of the expression frame:
// what was put on the stack since is dropped, and the generator goes on
// from where it was.  Only if the expression frame has none does the
// expression fail.
//
// So Icon's backtracking needs no recursion here, and no goroutine: a
// procedure that suspends just stays where it is, under a generator
// frame.  A function of rt that generates is a sequence of Go, and
// iter.Pull makes of it what a generator frame needs, a function that
// gives the next result.  A co-expression is a machine of its own, in a
// goroutine that rt has for it.
package goconx

import (
	"iter"

	"gocon/rt"
)

// A machine carries out the code of a program for one co-expression.
type machine struct {
	p     *Program
	pc    int    // the next instruction
	stack []rt.V //
	fr    *frame // the call under way
	efs   []exprFrame
	efp   int // the expression frame that is current, or -1
	gfs   []genFrame
	gfp   int    // the newest generator frame of that expression frame, or -1
	line  int    // where the program is, for &line and messages
	file  string //

	yield   func(rt.V) bool // takes a result of the co-expression, if this is not the main one
	co      bool            // it is a co-expression, and not a call for the run-time system
	failing bool            // an error has just been made a failure
	applied applied         // of the last call f ! l, for the traceback
}

// applied is the list l of a call f ! l, whose n elements are on the
// stack as the arguments (n is -1 until they are).
type applied struct {
	list rt.V
	n    int
}

// A frame is a call of a procedure.
type frame struct {
	rt.Frame // what display shows of it
	proc     *procedure
	vars     []rt.V  // the parameters, and then the locals that are not static
	few      [6]rt.V // where they are, if they are no more than this

	// what the caller goes on with
	caller   *frame
	ret      int    // its next instruction
	efp, gfp int    // its frames
	line     int    // where it is
	file     string //

	// The scans that the call has under way, the outermost first: see
	// scan.go.
	scans []*scanEnv

	// The heights of the three stacks when the call began.  The result
	// goes on the stack at base, where the procedure and its arguments
	// were.
	base, nefs, ngfs int
}

// Vars gives the variables of the call to display and variable.
func (f *frame) Vars() ([]string, []*rt.V) {
	vars := make([]*rt.V, 0, len(f.proc.names))
	for i := range f.vars {
		vars = append(vars, &f.vars[i])
	}
	for i := range f.proc.statics {
		vars = append(vars, &f.proc.statics[i])
	}
	return f.proc.names, vars
}

// An exprFrame bounds an expression.
type exprFrame struct {
	fail     int // where to go on if the expression fails; 0 if what is around it fails then
	sp       int // the height of the stack when it was made
	efp, gfp int // the frames that were current then
	ngfs     int // the number of generator frames then
	limit    int // the results that e1 \ e2 may yet have
}

// The kinds of generator frame, which differ in what resuming them does.
const (
	gExpr   = iota // an expression that esusp left: what is inside it is resumed
	gProc          // a procedure that suspended goes on
	gPull          // a sequence of rt, or a stepper, gives its next result
	gTo            // i to j by k counts on
	gPos           // &pos is put back, and what is before is resumed
	gAssign        // a variable is given back its value
	gBscan         // a scan is left
	gEscan         // a scan is entered again
)

// A genFrame is something that can be resumed.
type genFrame struct {
	kind     int
	pc       int // where the program goes on when it has a result
	sp       int // the height of the stack when it was made
	lo, hi   int // the part of the stack that is copied above it for each result
	efp, gfp int // the frames that were current then
	nefs     int // the number of expression frames then

	fr      *frame              // gProc: the call, and where it was; gBscan, gEscan: the call
	env     *scanEnv            // gBscan, gEscan
	line    int                 //
	file    string              //
	next    func() (rt.V, bool) // gPull
	stop    func()              // (nil for a stepper)
	i, j, k int                 // gTo: the last result, the limit and the step; gPos: &pos
	v, x    rt.V                // gAssign: the value, and the variable
}

func newMachine(p *Program, pc int) *machine {
	return &machine{p: p, pc: pc, efp: -1, gfp: -1, fr: &frame{proc: &procedure{}}}
}

func (m *machine) push(v rt.V) { m.stack = append(m.stack, v) }

// marker returns the height that the stack had when the current
// expression began, or last had a result: what is above is what the
// expression has under way.
func (m *machine) marker() int { return m.markerOf(m.fr, m.efp, m.gfp) }

func (m *machine) markerOf(fr *frame, efp, gfp int) int {
	switch {
	case gfp >= 0:
		return m.gfs[gfp].sp
	case efp >= 0:
		return m.efs[efp].sp
	}
	return fr.base
}

// suspend makes a generator frame of g over the n operands on top of the
// stack, and copies above it what the expression has under way below
// them.  The caller then pushes the result, and the program goes on as
// if the operation had just had that result; but fail can come back.
func (m *machine) suspend(g genFrame, n int) {
	g.sp = len(m.stack)
	g.lo, g.hi = m.marker(), g.sp-n
	g.pc, g.efp, g.gfp, g.nefs = m.pc, m.efp, m.gfp, len(m.efs)
	m.resumable(g)
}

// resumable puts g on the stack of generator frames and makes the copy.
func (m *machine) resumable(g genFrame) {
	m.gfs = append(m.gfs, g)
	m.gfp = len(m.gfs) - 1
	m.stack = append(m.stack, m.stack[g.lo:g.hi]...)
}

// cut removes the generator frames above the first n.  A sequence of rt
// that is so left is told to stop, and a scan of the call under way is
// left.
func (m *machine) cut(n int) {
	for i := len(m.gfs) - 1; i >= n; i-- {
		switch g := &m.gfs[i]; g.kind {
		case gPull:
			if g.stop != nil {
				g.stop()
			}
		case gBscan, gEscan:
			m.unscan(g)
		}
	}
	m.gfs = m.gfs[:n]
}

// unmark removes the current expression frame, and so all that the
// expression left.
func (m *machine) unmark() {
	ef := &m.efs[m.efp]
	m.cut(ef.ngfs)
	m.stack = m.stack[:ef.sp]
	m.efs, m.efp, m.gfp = m.efs[:m.efp], ef.efp, ef.gfp
}

// fail is what follows a failure.  The newest generator of the current
// expression frame is resumed, and the program goes on with its next
// result; if it has none, the one before it is resumed.  If the frame
// has no generator, the expression has failed: the frame is removed, and
// the program goes on where the frame says, or what is around the
// expression fails in turn.
func (m *machine) fail() {
	for {
		if m.gfp < 0 {
			if m.efp < 0 {
				m.pfail()
				continue
			}
			at := m.efs[m.efp].fail
			m.unmark()
			if at != 0 {
				m.pc = at
				return
			}
			continue
		}

		g := m.gfs[m.gfp]
		at := m.gfp
		m.gfs, m.stack, m.efs = m.gfs[:at], m.stack[:g.sp], m.efs[:g.nefs]
		m.efp, m.gfp = g.efp, g.gfp
		switch g.kind {
		case gExpr:
			continue
		case gProc:
			if tracing() {
				m.trace(rt.Level, g.fr.proc.name+" resumed")
			}
			m.fr, m.pc, m.line, m.file = g.fr, g.pc, g.line, g.file
			rt.Level++
			m.fr.In()
			m.fr.outside()
			return
		case gPull:
			v, ok := g.next()
			if !ok {
				continue
			}
			m.resumable(g)
			m.push(v)
		case gTo:
			g.i += g.k
			if g.k > 0 && g.i > g.j || g.k < 0 && g.i < g.j {
				continue
			}
			m.resumable(g)
			m.push(rt.Int(g.i))
		case gPos:
			rt.Pos = g.i
			continue
		case gAssign:
			rt.Assign(g.x, g.v)
			continue
		case gBscan, gEscan:
			m.unscan(&g)
			continue
		}
		m.pc = g.pc
		return
	}
}

// generate is for an operation whose results are a sequence of rt, over
// n operands.
func (m *machine) generate(seq iter.Seq[rt.V], n int) {
	next, stop := iter.Pull(seq)
	v, ok := next()
	if !ok {
		m.fail()
		return
	}
	m.suspend(genFrame{kind: gPull, next: next, stop: stop}, n)
	m.push(v)
}

// step is generate for an operation whose results come from next, one
// at a time.  The generator frame is the same, but nothing has to be
// told to stop.
func (m *machine) step(next func() (rt.V, bool), n int) {
	v, ok := next()
	if !ok {
		m.fail()
		return
	}
	m.suspend(genFrame{kind: gPull, next: next}, n)
	m.push(v)
}

// first returns the first result of a sequence that has one at most.
func first(seq iter.Seq[rt.V]) (v rt.V, ok bool) {
	seq(func(x rt.V) bool {
		v, ok = x, true
		return false
	})
	return v, ok
}

// run carries out the code until the program, or the co-expression,
// ends.
func (m *machine) run() {
	for !m.exec() {
	}
	m.cut(0)
}
