package rt

import "iter"

// ---- an ordered map
//
// Tables and sets keep their members in the order in which they were
// first inserted, so that a program's output does not depend on Go's
// map order.  It is not the order of Icon 9.

type entry struct {
	key, val V
	live     bool
}

type omap struct {
	idx     map[V]int
	entries []entry
	live    int
}

func (m *omap) get(key V) (V, bool) {
	if i, ok := m.idx[key]; ok {
		return m.entries[i].val, true
	}
	return nil, false
}

func (m *omap) put(key, val V) {
	if i, ok := m.idx[key]; ok {
		m.entries[i].val = val
		return
	}
	if m.idx == nil {
		m.idx = map[V]int{}
	}
	m.idx[key] = len(m.entries)
	m.entries = append(m.entries, entry{key, val, true})
	m.live++
}

func (m *omap) remove(key V) {
	i, ok := m.idx[key]
	if !ok {
		return
	}
	delete(m.idx, key)
	m.entries[i] = entry{}
	m.live--
	if len(m.entries) > 32 && m.live < len(m.entries)/2 {
		kept := m.entries[:0]
		for _, e := range m.entries {
			if e.live {
				m.idx[e.key] = len(kept)
				kept = append(kept, e)
			}
		}
		clear(m.entries[len(kept):])
		m.entries = kept
	}
}

// all generates the indexes of the live entries, including those added
// while it runs.
func (m *omap) all(yield func(int) bool) {
	for i := 0; i < len(m.entries); i++ {
		if m.entries[i].live && !yield(i) {
			return
		}
	}
}

// ---- the structures

type List struct {
	e      []V
	serial int
}

type Table struct {
	m      omap
	dflt   V
	serial int
}

type Set struct {
	m      omap
	serial int
}

type RecordType struct {
	Name   string
	Fields []string
	count  int
}

type Record struct {
	t      *RecordType
	f      []V
	serial int
}

var nlists, ntables, nsets int

// NewList is [x1, x2, ...].
func NewList(elems ...V) V {
	nlists++
	return &List{e: elems, serial: nlists}
}

// NewRecordType is the declaration "record name(field, ...)".
func NewRecordType(name string, fields ...string) *RecordType {
	return &RecordType{Name: name, Fields: fields}
}

// NewRecord is a call of the record constructor of t.
func NewRecord(t *RecordType, args ...V) V {
	t.count++
	r := &Record{t: t, f: make([]V, len(t.Fields)), serial: t.count}
	copy(r.f, args)
	return r
}

func (t *RecordType) index(name string) (int, bool) {
	for i, f := range t.Fields {
		if f == name {
			return i, true
		}
	}
	return 0, false
}

// ---- subscripting

// element returns the index of element i of n, by Icon's rule: 1 is the
// first and -1 the last.
func element(i V, n int) (int, bool) {
	k := toInt(i)
	if k < 0 {
		k += n + 1
	}
	return k - 1, k >= 1 && k <= n
}

// position returns the offset of position i in a sequence of n elements:
// 1 is before the first, and 0 is after the last.
func position(i V, n int) (int, bool) {
	k := toInt(i)
	if k <= 0 {
		k += n + 1
	}
	return k - 1, k >= 1 && k <= n+1
}

func recordIndex(r *Record, i V) (int, bool) {
	if name, ok := i.(string); ok {
		if k, ok := r.t.index(name); ok {
			return k, true
		}
	}
	return element(i, len(r.f))
}

// Index is the value of x[i].
func Index(x, i V) (V, bool) {
	switch x := x.(type) {
	case *List:
		if k, ok := element(i, len(x.e)); ok {
			return x.e[k], true
		}
		return nil, false
	case *Table:
		return tableElem{x, i}.Get(), true
	case *Record:
		if k, ok := recordIndex(x, i); ok {
			return x.f[k], true
		}
		return nil, false
	case string, int, Cset:
		s := toStr(x)
		if k, ok := element(i, len(s)); ok {
			return s[k : k+1], true
		}
		return nil, false
	}
	fail(114, "invalid type to subscript operation", x)
	return nil, false
}

// IndexVar is x[i] as a variable, where x is the named variable *p.
func IndexVar(p *V, i V) (V, bool) {
	switch (*p).(type) {
	case string, int:
		return IndexOf(ref{p}, i)
	}
	return IndexOf(*p, i)
}

// IndexOf is x[i] as a variable where it can be one.  If x is a variable
// that holds a string, the result is a substring of that variable; if x
// is just a string, the result is a string.
func IndexOf(x, i V) (V, bool) {
	base, isVar := x.(Var)
	if isVar {
		x = base.Get()
	}
	switch x := x.(type) {
	case *List:
		if k, ok := element(i, len(x.e)); ok {
			return listElem{x, k}, true
		}
		return nil, false
	case *Table:
		return tableElem{x, i}, true
	case *Record:
		if k, ok := recordIndex(x, i); ok {
			return field{x, k}, true
		}
		return nil, false
	case string, int:
		s := toStr(x)
		k, ok := element(i, len(s))
		if !ok {
			return nil, false
		}
		if isVar {
			return &substr{base, k, k + 1}, true
		}
		return s[k : k+1], true
	}
	fail(114, "invalid type to subscript operation", x)
	return nil, false
}

func span(i, j V, n int) (lo, hi int, ok bool) {
	lo, ok1 := position(i, n)
	hi, ok2 := position(j, n)
	if lo > hi {
		lo, hi = hi, lo
	}
	return lo, hi, ok1 && ok2
}

// Section is the value of x[i:j].
func Section(x, i, j V) (V, bool) {
	if l, ok := x.(*List); ok {
		lo, hi, ok := span(i, j, len(l.e))
		if !ok {
			return nil, false
		}
		return NewList(append([]V(nil), l.e[lo:hi]...)...), true
	}
	s := toStr(x)
	lo, hi, ok := span(i, j, len(s))
	if !ok {
		return nil, false
	}
	return s[lo:hi], true
}

// SectionVar is x[i:j] as a variable, where x is the named variable *p.
func SectionVar(p *V, i, j V) (V, bool) {
	if _, ok := (*p).(*List); ok {
		return Section(*p, i, j)
	}
	return SectionOf(ref{p}, i, j)
}

// SectionOf is x[i:j] as a variable where it can be one; see IndexOf.
func SectionOf(x, i, j V) (V, bool) {
	base, isVar := x.(Var)
	if !isVar {
		return Section(x, i, j)
	}
	if _, ok := base.Get().(*List); ok {
		return Section(base.Get(), i, j)
	}
	s := toStr(base.Get())
	lo, hi, ok := span(i, j, len(s))
	if !ok {
		return nil, false
	}
	return &substr{base, lo, hi}, true
}

// ---- fields

func fieldOf(r V, name string) field {
	rec, ok := r.(*Record)
	if !ok {
		fail(107, "record expected", r)
	}
	i, ok := rec.t.index(name)
	if !ok {
		fail(207, "invalid field name", r)
	}
	return field{rec, i}
}

// Field is the value of r.name.
func Field(r V, name string) V { return fieldOf(r, name).Get() }

// FieldVar is r.name as a variable.
func FieldVar(r V, name string) V { return fieldOf(r, name) }

// ---- element generation

// Bang generates the values of !x.
func Bang(x V) iter.Seq[V] {
	return func(yield func(V) bool) {
		for v := range BangOf(x) {
			if !yield(Deref(v)) {
				return
			}
		}
	}
}

// BangVar generates !x as variables, where x is the named variable *p.
func BangVar(p *V) iter.Seq[V] {
	switch (*p).(type) {
	case string, int:
		return BangOf(ref{p})
	}
	return BangOf(*p)
}

// BangOf generates !x as variables where they can be; see IndexOf.
func BangOf(x V) iter.Seq[V] {
	base, isVar := x.(Var)
	if isVar {
		x = base.Get()
	}
	return func(yield func(V) bool) {
		switch x := x.(type) {
		case *List:
			for i := 0; i < len(x.e); i++ {
				if !yield(listElem{x, i}) {
					return
				}
			}
		case *Table:
			for i := range x.m.all {
				if !yield(tableElem{x, x.m.entries[i].key}) {
					return
				}
			}
		case *Set:
			for i := range x.m.all {
				if !yield(x.m.entries[i].key) {
					return
				}
			}
		case *Record:
			for i := range x.f {
				if !yield(field{x, i}) {
					return
				}
			}
		case Cset:
			s := x.members()
			for i := 0; i < len(s); i++ {
				if !yield(s[i : i+1]) {
					return
				}
			}
		case string, int:
			if !isVar {
				s := toStr(x)
				for i := 0; i < len(s); i++ {
					if !yield(s[i : i+1]) {
						return
					}
				}
				return
			}
			// The string is read again each time: an assignment
			// to an element may have changed its length.
			for i := 0; i < len(toStr(base.Get())); i++ {
				if !yield(&substr{base, i, i + 1}) {
					return
				}
			}
		default:
			fail(116, "invalid type to element generator", x)
		}
	}
}
