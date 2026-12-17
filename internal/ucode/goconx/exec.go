package goconx

import (
	"iter"

	"gocon/rt"
)

// exec carries out instructions until the program or the co-expression
// ends, when it returns true, or until a run-time error is made a
// failure by &error, when it returns false and is called again.
// profiled is whether the program is being profiled (see rt.Visit).
var profiled bool

func (m *machine) exec() (done bool) {
	defer func() {
		if r := recover(); r != nil {
			if rt.Converted(r) {
				m.failing = true
				return
			}
			if e, ok := r.(*rt.Error); ok && e.Where == "" {
				e.Where, e.Trace = m.where(), m.traceback(true)
			}
			panic(r)
		}
	}()
	if m.failing {
		m.failing = false
		m.fail()
	}

	code := m.p.code
	for {
		in := &code[m.pc]
		m.pc++
		n := len(m.stack)
		switch in.op {

		// ---- values and variables

		case opConst:
			m.push(m.p.consts[in.n])
		case opPnull:
			m.push(rt.Null)
		case opPush1:
			m.push(rt.Int(1))
		case opPushn1:
			m.push(rt.Int(-1))
		case opLocal:
			m.push(rt.Local(&m.fr.vars[in.n]))
		case opStatic:
			m.push(rt.Ref(&m.fr.proc.statics[in.n]))
		case opGlobal:
			m.push(rt.Ref(&m.p.globals[in.n]))
		case opLocalValue: // (these three where only the value is used: see shortcut.go)
			m.push(m.fr.vars[in.n])
		case opStaticValue:
			m.push(m.fr.proc.statics[in.n])
		case opGlobalValue:
			m.push(m.p.globals[in.n])
		case opKeywd:
			if in.n != 0 {
				m.extKeyword(in.s)
			} else {
				m.keyword(in.s)
			}
		case opPop:
			m.stack = m.stack[:n-1]
		case opDup:
			m.stack = append(m.stack, rt.Null, m.stack[n-1])
		case opSdup:
			m.push(m.stack[n-1])
		case opLine:
			m.line = in.n
			if profiled {
				rt.Visit(m.pc-1, m.file, m.line)
			}
		case opFile:
			m.file = in.s

		// ---- operators with two operands and a value

		case opPlus:
			m.binary(rt.Add(m.two()))
		case opMinus:
			m.binary(rt.Sub(m.two()))
		case opMult:
			m.binary(rt.Mul(m.two()))
		case opDiv:
			m.binary(rt.Div(m.two()))
		case opMod:
			m.binary(rt.Mod(m.two()))
		case opPower:
			m.binary(rt.Pow(m.two()))
		case opCat:
			m.binary(rt.Cat(m.two()))
		case opLconcat:
			m.binary(rt.LCat(m.two()))
		case opDiff:
			m.binary(rt.Diff(m.two()))
		case opInter:
			m.binary(rt.Inter(m.two()))
		case opUnions:
			m.binary(rt.Union(m.two()))

		// ---- comparisons: the result is the right operand

		case opNumlt:
			a, b := m.two()
			m.test(rt.Lt(a, b), rt.Coerced(a, b))
		case opNumle:
			a, b := m.two()
			m.test(rt.Le(a, b), rt.Coerced(a, b))
		case opNumgt:
			a, b := m.two()
			m.test(rt.Gt(a, b), rt.Coerced(a, b))
		case opNumge:
			a, b := m.two()
			m.test(rt.Ge(a, b), rt.Coerced(a, b))
		case opNumeq:
			a, b := m.two()
			m.test(rt.Eq(a, b), rt.Coerced(a, b))
		case opNumne:
			a, b := m.two()
			m.test(rt.Ne(a, b), rt.Coerced(a, b))
		case opLexlt:
			a, b := m.two()
			m.test(rt.SLt(a, b), rt.StrOf(b))
		case opLexle:
			a, b := m.two()
			m.test(rt.SLe(a, b), rt.StrOf(b))
		case opLexgt:
			a, b := m.two()
			m.test(rt.SGt(a, b), rt.StrOf(b))
		case opLexge:
			a, b := m.two()
			m.test(rt.SGe(a, b), rt.StrOf(b))
		case opLexeq:
			a, b := m.two()
			m.test(rt.SEq(a, b), rt.StrOf(b))
		case opLexne:
			a, b := m.two()
			m.test(rt.SNe(a, b), rt.StrOf(b))
		case opEqv:
			a, b := m.two()
			m.test(rt.Same(a, b), b)
		case opNeqv:
			a, b := m.two()
			m.test(rt.Differ(a, b), b)

		// ---- operators with one operand

		case opNeg:
			m.unary(rt.Neg(rt.Deref(m.stack[n-1])))
		case opNumber:
			m.unary(rt.Num(rt.Deref(m.stack[n-1])))
		case opSize:
			m.unary(rt.Size(rt.Deref(m.stack[n-1])))
		case opCompl:
			m.unary(rt.Compl(rt.Deref(m.stack[n-1])))
		case opValue:
			m.unary(rt.Deref(m.stack[n-1]))
		case opRefresh:
			m.unary(rt.Refresh(rt.Deref(m.stack[n-1])))
		case opNonnull: // \x is x, a variable if x is one
			if rt.Deref(m.stack[n-1]).IsNull() {
				m.fail()
			} else {
				m.unary(m.stack[n-1])
			}
		case opNull:
			if rt.Deref(m.stack[n-1]).IsNull() {
				m.unary(m.stack[n-1])
			} else {
				m.fail()
			}
		case opRandom:
			if v, ok := rt.RandOf(m.stack[n-1]); ok {
				m.unary(v)
			} else {
				m.fail()
			}
		case opBang:
			if next := rt.BangStep(m.stack[n-1]); next != nil {
				m.step(next, 2)
			} else {
				m.generate(rt.BangOf(m.stack[n-1]), 2)
			}
		case opTabmat: // =s, which puts &pos back if it is resumed
			pos := rt.Pos
			if v, ok := rt.TabMatch(rt.Deref(m.stack[n-1])); ok {
				m.suspend(genFrame{kind: gPos, i: pos}, 2)
				m.push(v)
			} else {
				m.fail()
			}

		// ---- variables: assignment, and what refers to part of a value

		case opAsgn:
			if rt.Assign(m.stack[n-2], rt.Deref(m.stack[n-1])) {
				m.binary(m.stack[n-2])
			} else {
				m.fail()
			}
		case opRasgn: // x <- v, which gives x its value back if it is resumed
			x := m.stack[n-2]
			old := rt.Deref(x)
			if rt.Assign(x, rt.Deref(m.stack[n-1])) {
				m.suspend(genFrame{kind: gAssign, x: x, v: old}, 3)
				m.push(x)
			} else {
				m.fail()
			}
		case opSwap:
			if rt.Swap(m.stack[n-2], m.stack[n-1]) {
				m.binary(m.stack[n-2])
			} else {
				m.fail()
			}
		case opRswap:
			m.generate(rt.RevSwap(m.stack[n-2], m.stack[n-1]), 3)
		case opSubsc:
			if v, ok := rt.IndexOf(m.stack[n-2], rt.Deref(m.stack[n-1])); ok {
				m.binary(v)
			} else {
				m.fail()
			}
		case opSubscValue: // x[i] where only the value is used
			if v, ok := rt.Index(rt.Deref(m.stack[n-2]), rt.Deref(m.stack[n-1])); ok {
				m.binary(v)
			} else {
				m.fail()
			}
		case opSect:
			v, ok := rt.SectionOf(m.stack[n-3], rt.Deref(m.stack[n-2]), rt.Deref(m.stack[n-1]))
			if ok {
				m.stack[n-4] = v
				m.stack = m.stack[:n-3]
			} else {
				m.fail()
			}
		case opField:
			m.unary(rt.FieldVar(rt.Deref(m.stack[n-1]), in.s))
		case opFieldValue: // r.f where only the value is used
			m.unary(rt.Field(rt.Deref(m.stack[n-1]), in.s))
		case opLlist:
			elems := make([]rt.V, in.n)
			for i := range elems {
				elems[i] = rt.Deref(m.stack[n-in.n+i])
			}
			m.stack[n-in.n-1] = rt.NewList(elems...)
			m.stack = m.stack[:n-in.n]
		case opToby:
			m.toBy()

		// ---- control

		case opGoto:
			m.pc = in.n
		case opMark:
			m.mark(in.n)
		case opMark0:
			m.mark(0)
		case opUnmark:
			m.unmark()
		case opEfail:
			m.fail()
		case opChfail:
			m.efs[m.efp].fail = in.n
		case opEret: // the expression has its result, and no other
			v := m.stack[n-1]
			m.unmark()
			m.push(v)
		case opEsusp: // it has a result, and may have another
			m.esusp(0)
		case opLimit: // e1 \ e2, with the value of e2 on the stack
			limit := rt.IntOf(rt.Deref(m.stack[n-1]))
			if limit < 0 {
				rt.Runerr(rt.Int(205), m.stack[n-1])
			}
			if limit == 0 {
				m.fail()
				break
			}
			m.mark(0)
			m.efs[m.efp].limit = limit
		case opLsusp: // e1 has a result
			ef := &m.efs[m.efp]
			if ef.limit--; ef.limit > 0 {
				m.esusp(1)
				break
			}
			v := m.stack[n-1] // the last it may have: it takes the place of the limit
			m.unmark()
			m.stack[len(m.stack)-1] = v
		case opCcase: // the value that a case selects by, which is below the frame
			m.stack = append(m.stack, rt.Null, m.stack[m.efs[m.efp].sp-1])
		case opInit: // the initial clause follows; it is skipped but the first time
			if p := m.fr.proc; p.started {
				m.pc = in.n
			} else {
				p.started = true
			}

		// ---- scanning

		case opBscan:
			m.bscan()
		case opEscan:
			m.escan()

		// ---- procedures

		case opInvoke:
			if in.n < 0 { // f ! l
				m.applied = applied{n: -1} // until the elements are on the stack
				l := rt.Deref(m.stack[n-1])
				elems := rt.Elements(l)
				m.applied = applied{l, len(elems)}
				m.stack = append(m.stack[:n-1], elems...)
				m.invoke(len(elems))
			} else {
				m.invoke(in.n)
			}
		case opInvokeAll:
			m.invoke(n - 1)
		case opPret:
			m.pret()
		case opPfail:
			m.pfail()
			m.fail()
		case opPsusp:
			m.psusp()

		// ---- co-expressions

		case opCreate:
			m.push(m.create(in.n))
		case opCoact:
			if tracing() {
				m.trace(rt.Level, m.fr.proc.name+"; "+coName(rt.Current())+" : "+rt.TraceImage(m.stack[n-2])+
					" @ "+coName(rt.Deref(m.stack[n-1])))
			}
			c := rt.Deref(m.stack[n-1])
			ended := rt.Ended(c) // (it fails again, which is traced as its failure was)
			if v, ok := rt.Transmit(rt.Deref(m.stack[n-2]), c); ok {
				m.stack[n-2] = v
				m.stack = m.stack[:n-1]
			} else {
				if f, ok := rt.Note(c).(failure); ended && ok && tracing() {
					traceAt(f.file, f.line, rt.Level, f.proc+"; "+coName(c)+" failed to "+coName(rt.Current()))
				}
				m.fail()
			}
		case opCoret: // the co-expression has a result
			if m.co && tracing() {
				m.trace(rt.Level, m.fr.proc.name+"; "+coName(rt.Current())+" returned "+
					rt.TraceImage(m.stack[n-1])+" to "+coName(rt.Source()))
			}
			if !m.yield(rt.Deref(m.stack[n-1])) {
				return true
			}
		case opCofail:
			if m.co {
				rt.SetNote(rt.Current(), failure{m.file, m.line, m.fr.proc.name})
			}
			if m.co && tracing() {
				m.trace(rt.Level, m.fr.proc.name+"; "+coName(rt.Current())+" failed to "+coName(rt.Source()))
			}
			return true
		case opQuit:
			return true

		default:
			panic("gocon: the machine has no such operation")
		}
	}
}

// two returns the values of the two operands on top of the stack.
func (m *machine) two() (a, b rt.V) {
	n := len(m.stack)
	return rt.Deref(m.stack[n-2]), rt.Deref(m.stack[n-1])
}

// binary puts the result of an operation in place of its two operands
// and what is below them, and unary does so for one operand.
func (m *machine) binary(v rt.V) {
	n := len(m.stack)
	m.stack[n-3] = v
	m.stack = m.stack[:n-2]
}

func (m *machine) unary(v rt.V) {
	n := len(m.stack)
	m.stack[n-2] = v
	m.stack = m.stack[:n-1]
}

// test is the end of a comparison.
func (m *machine) test(ok bool, v rt.V) {
	if ok {
		m.binary(v)
	} else {
		m.fail()
	}
}

// mark makes an expression frame.
func (m *machine) mark(fail int) {
	m.efs = append(m.efs, exprFrame{fail: fail, sp: len(m.stack), efp: m.efp, gfp: m.gfp, ngfs: len(m.gfs)})
	m.efp, m.gfp = len(m.efs)-1, -1
}

// esusp is for an expression in a frame that has a result and may have
// another: the frame stays, under a generator frame, and the program
// goes on outside it with the result.  The copy is of what the
// expression outside had under way when the frame was made, less the
// top below values of it.
func (m *machine) esusp(below int) {
	ef := m.efs[m.efp]
	v := m.stack[len(m.stack)-1]
	g := genFrame{kind: gExpr, pc: m.pc, sp: len(m.stack), efp: m.efp, gfp: m.gfp, nefs: len(m.efs)}
	g.lo, g.hi = m.markerOf(m.fr, ef.efp, ef.gfp), ef.sp-below
	m.efp = ef.efp
	m.resumable(g)
	m.push(v)
}

// toBy is i to j by k.
func (m *machine) toBy() {
	n := len(m.stack)
	a, b, c := rt.Deref(m.stack[n-3]), rt.Deref(m.stack[n-2]), rt.Deref(m.stack[n-1])
	i, ok1 := rt.AsInt(a)
	j, ok2 := rt.AsInt(b)
	k, ok3 := rt.AsInt(c)
	if !ok1 || !ok2 || !ok3 || k == 0 {
		m.generate(rt.ToBy(a, b, c), 4)
		return
	}
	if k > 0 && i > j || k < 0 && i < j {
		m.fail()
		return
	}
	m.suspend(genFrame{kind: gTo, i: i, j: j, k: k}, 4)
	m.push(a)
}

// create is "create e", where the code of e is at pc.  The co-expression
// is a machine of its own, which has a copy of the variables of the call
// that creates it.
func (m *machine) create(pc int) rt.V {
	p, proc, line, file := m.p, m.fr.proc, m.line, m.file
	return rt.Create(m.fr.vars, func(vars []rt.V) iter.Seq[rt.V] {
		return func(yield func(rt.V) bool) {
			co := newMachine(p, pc)
			co.fr = &frame{proc: proc, vars: vars}
			co.fr.Begin(proc.name, co.fr)
			co.fr.In()
			co.line, co.file = line, file
			co.push(rt.Null) // what the first activation sends, which is not used
			co.yield, co.co = yield, true
			co.run()
		}
	})
}
