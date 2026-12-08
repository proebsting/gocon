package rt

// A Var is an Icon variable as a value: something that can be assigned
// to.  The compiler makes one only where the program's text does not say
// which variable is meant, as in "every !l := 0" or "return t[k]"; a
// named variable is otherwise just a Go variable.
type Var interface {
	Get() V
	Set(V)
}

// Deref returns the value of v if it is a variable, and otherwise v.
func Deref(v V) V {
	if x, ok := v.(Var); ok {
		return x.Get()
	}
	return v
}

// Assign assigns the value v to the variable target.
func Assign(target, v V) {
	x, ok := target.(Var)
	if !ok {
		fail(111, "variable expected", target)
	}
	x.Set(v)
}

// ---- the kinds of variable

// a named variable
type ref struct{ p *V }

// Ref returns the named variable *p as a value.
func Ref(p *V) V { return ref{p} }

func (r ref) Get() V  { return *r.p }
func (r ref) Set(v V) { *r.p = v }

// an element of a list
type listElem struct {
	l *List
	i int
}

func (e listElem) Get() V {
	if e.i < len(e.l.e) {
		return e.l.e[e.i]
	}
	return nil
}

func (e listElem) Set(v V) {
	if e.i < len(e.l.e) {
		e.l.e[e.i] = v
	}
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

func (e tableElem) Set(v V) { e.t.m.put(e.key, v) }

// a field of a record
type field struct {
	r *Record
	i int
}

func (e field) Get() V  { return e.r.f[e.i] }
func (e field) Set(v V) { e.r.f[e.i] = v }

// A substring of a string variable.  Assigning to it changes the
// variable, and the substring then covers what was assigned.
type substr struct {
	base Var
	i, j int // the bytes [i, j) of the base
}

func (s *substr) Get() V {
	str := toStr(s.base.Get())
	if s.j > len(str) {
		fail(205, "invalid value", str)
	}
	return str[s.i:s.j]
}

func (s *substr) Set(v V) {
	str := toStr(s.base.Get())
	if s.j > len(str) {
		fail(205, "invalid value", str)
	}
	mid := toStr(v)
	s.base.Set(str[:s.i] + mid + str[s.j:])
	s.j = s.i + len(mid)
}
