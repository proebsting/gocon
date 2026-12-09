package interp

import "gocon/rt"

// String scanning, "s ? e".  The code is
//
//	s; bscan; e; escan
//
// bscan makes s the subject, and escan makes the subject what it was
// before.  Each leaves a generator frame, since each must be undone if
// the program comes back: if e fails, bscan's frame is resumed, and the
// scan is left; if what follows the scan fails, escan's frame is
// resumed, and the scan is entered again, so that e can be resumed.
//
// A scan is also left when its frames are removed, as "break" does, and
// when the procedure returns, fails or suspends.  All this is as in
// Icon's interpreter.

// A scanEnv is a subject and a position that are put aside: for a scan
// that is under way, those of what is outside it.
type scanEnv struct {
	subject string
	pos     int
}

// swap exchanges what is put aside with &subject and &pos.
func (e *scanEnv) swap() {
	e.subject, rt.Subject = rt.Subject, e.subject
	e.pos, rt.Pos = rt.Pos, e.pos
}

// bscan begins a scan of the value on top of the stack, in place of
// which it leaves a null value, for escan to remove.
func (m *machine) bscan() {
	env := &scanEnv{rt.Subject, rt.Pos}
	rt.SetSubject(rt.Deref(m.stack[len(m.stack)-1]))
	m.fr.scans = append(m.fr.scans, env)
	m.suspend(genFrame{kind: gBscan, fr: m.fr, env: env}, 1)
	m.push(rt.Null)
}

// escan ends a scan with the result of its expression, which is on top
// of the stack.  The environment keeps the subject and position of the
// scan, in case it is entered again.
func (m *machine) escan() {
	fr := m.fr
	v := m.stack[len(m.stack)-1]
	env := fr.scans[len(fr.scans)-1]
	fr.scans = fr.scans[:len(fr.scans)-1]
	env.swap()
	m.suspend(genFrame{kind: gEscan, fr: fr, env: env}, 2)
	m.push(v)
}

// unscan is for a generator frame of bscan or escan that is resumed or
// removed.  bscan's leaves the scan, and escan's enters it again, which
// an outer bscan's frame, if it is removed too, then leaves.  The frame
// of a call that is not the one under way does nothing: the call has
// suspended, and has left its scans itself (outside).
func (m *machine) unscan(g *genFrame) {
	if g.fr != m.fr {
		return
	}
	g.env.swap()
	if g.kind == gBscan {
		g.fr.scans = g.fr.scans[:len(g.fr.scans)-1]
	} else {
		g.fr.scans = append(g.fr.scans, g.env)
	}
}

// outside exchanges &subject and &pos with those that the outermost
// scan of the call put aside.  A call that returns, fails or suspends
// does so, to leave its scans, and one that is resumed does so again, to
// be where it was.
func (f *frame) outside() {
	if len(f.scans) > 0 {
		f.scans[0].swap()
	}
}
