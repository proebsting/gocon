package rt

import "unsafe"

// A Var is an Icon variable as a value: something that can be assigned
// to.  The compiler makes one only where the program's text does not say
// which variable is meant, as in "every !l := 0" or "return t[k]"; a
// named variable is otherwise just a Go variable.
//
// Set reports whether the assignment succeeded.  Only an assignment to
// &pos can fail.
type Var interface {
	Get() V
	Set(V) bool
}

// Deref returns the value of v if it is a variable, and otherwise v.
func Deref(v V) V {
	if v.k == kVar {
		if v.n != isVar {
			return *(*V)(v.p)
		}
		return v.variable().Get()
	}
	return v
}

// Assign assigns the value v to the variable target, and reports whether
// that succeeded.
func Assign(target, v V) bool {
	if target.k == kVar && target.n != isVar {
		*(*V)(target.p) = v
		return true
	}
	return toVar(target).Set(v)
}

func toVar(v V) Var {
	if v.k != kVar {
		fail(111, "variable expected", v)
	}
	return v.variable()
}

// ---- the kinds of variable

// a named variable
type ref struct{ p *V }

// Ref returns the named variable *p as a value.
func Ref(p *V) V { return V{p: unsafe.Pointer(p), n: isRef, k: kVar} }

func (r ref) Get() V       { return *r.p }
func (r ref) Set(v V) bool { *r.p = v; return true }

// an element of a list
type listElem struct {
	l *List
	i int
}

func (e listElem) Get() V {
	if e.i < len(e.l.e) {
		return e.l.e[e.i]
	}
	return Null
}

func (e listElem) Set(v V) bool {
	if e.i < len(e.l.e) {
		e.l.e[e.i] = v
	}
	return true
}

// an element of a table: it need not exist until it is assigned
type tableElem struct {
	t   *Table
	key V
}

func (e tableElem) Get() V {
	if v, ok := e.t.m.get(e.key); ok {
		return v
	}
	return e.t.dflt
}

func (e tableElem) Set(v V) bool { e.t.m.put(e.key, v); return true }

// a field of a record
type field struct {
	r *Record
	i int
}

func (e field) Get() V       { return e.r.f[e.i] }
func (e field) Set(v V) bool { e.r.f[e.i] = v; return true }

// A substring of a string variable.  Assigning to it changes the
// variable, and the substring then covers what was assigned.
type substr struct {
	self Var // itself: see substrV
	base Var
	i, j int // the bytes [i, j) of the base
}

func (s *substr) Get() V {
	str := toStr(s.base.Get())
	if s.j > len(str) {
		fail(205, "invalid value", Str(str))
	}
	return Str(str[s.i:s.j])
}

func (s *substr) Set(v V) bool {
	str := toStr(s.base.Get())
	if s.j > len(str) {
		fail(205, "invalid value", Str(str))
	}
	mid := toStr(v)
	if !s.base.Set(Str(str[:s.i] + mid + str[s.j:])) {
		return false
	}
	s.j = s.i + len(mid)
	return true
}

// the keywords &pos and &subject
type posVar struct{}
type subjectVar struct{}

// PosVar and SubjectVar are &pos and &subject as variables.
var (
	PosVar     = varV(posVar{})
	SubjectVar = varV(subjectVar{})
)

func (posVar) Get() V           { return Int(Pos) }
func (posVar) Set(v V) bool     { return SetPos(v) }
func (subjectVar) Get() V       { return Str(Subject) }
func (subjectVar) Set(v V) bool { SetSubject(v); return true }
