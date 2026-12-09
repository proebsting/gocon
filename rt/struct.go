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

// An omap finds an entry by its key in one of three maps of Go, so that
// the usual keys, strings and integers, are hashed as what they are.
type omap struct {
	strs    map[string]int
	ints    map[int]int
	rest    map[mapKey]int
	entries []entry
	live    int
	walks   int // the number of generations of its members under way
}

// find returns the index of the entry with the given key.
func (m *omap) find(k V) (i int, ok bool) {
	switch k.k {
	case kStr:
		i, ok = m.strs[k.str()]
	case kInt:
		i, ok = m.ints[k.n]
	default:
		i, ok = m.rest[k.mapKey()]
	}
	return i, ok
}

// index records that the entry with the given key is at i.
func (m *omap) index(k V, i int) {
	switch k.k {
	case kStr:
		if m.strs == nil {
			m.strs = map[string]int{}
		}
		m.strs[k.str()] = i
	case kInt:
		if m.ints == nil {
			m.ints = map[int]int{}
		}
		m.ints[k.n] = i
	default:
		if m.rest == nil {
			m.rest = map[mapKey]int{}
		}
		m.rest[k.mapKey()] = i
	}
}

func (m *omap) get(key V) (V, bool) {
	if i, ok := m.find(key); ok {
		return m.entries[i].val, true
	}
	return Null, false
}

func (m *omap) put(key, val V) {
	if i, ok := m.find(key); ok {
		m.entries[i].val = val
		return
	}
	m.index(key, len(m.entries))
	m.entries = append(m.entries, entry{key, val, true})
	m.live++
}

func (m *omap) remove(k V) {
	i, ok := m.find(k)
	if !ok {
		return
	}
	switch k.k {
	case kStr:
		delete(m.strs, k.str())
	case kInt:
		delete(m.ints, k.n)
	default:
		delete(m.rest, k.mapKey())
	}
	m.entries[i] = entry{}
	m.live--
	// The space of removed entries is reclaimed, but not while members
	// are being generated: that goes by position.
	if m.walks == 0 && len(m.entries) > 32 && m.live < len(m.entries)/2 {
		kept := m.entries[:0]
		for _, e := range m.entries {
			if e.live {
				m.index(e.key, len(kept))
				kept = append(kept, e)
			}
		}
		clear(m.entries[len(kept):])
		m.entries = kept
	}
}

// nth returns the live entry with k live entries before it.
func (m *omap) nth(k int) (entry, bool) {
	for _, e := range m.entries {
		if e.live {
			if k == 0 {
				return e, true
			}
			k--
		}
	}
	return entry{}, false
}

// all generates the indexes of the live entries, including those added
// while it runs.
func (m *omap) all(yield func(int) bool) {
	m.walks++
	defer func() { m.walks-- }()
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
	proc   *Proc // its constructor as a value, once that is asked for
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
	return listV(&List{e: elems, serial: nlists})
}

// NewRecordType is the declaration "record name(field, ...)".
func NewRecordType(name string, fields ...string) *RecordType {
	t := &RecordType{Name: name, Fields: fields}
	recordTypes[name] = t
	return t
}

// recordTypes has the record types by name, for proc("name").
var recordTypes = map[string]*RecordType{}

// NewRecord is a call of the record constructor of t.
func NewRecord(t *RecordType, args ...V) V {
	t.count++
	r := &Record{t: t, f: make([]V, len(t.Fields)), serial: t.count}
	copy(r.f, args)
	return recV(r)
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
	if i.k == kStr {
		if k, ok := r.t.index(i.str()); ok {
			return k, true
		}
		if _, ok := number(i); !ok {
			return 0, false // not a field and not a number
		}
	}
	return element(i, len(r.f))
}

// Index is the value of x[i].
func Index(x, i V) (V, bool) {
	switch x.k {
	case kList:
		l := x.list()
		if k, ok := element(i, len(l.e)); ok {
			return l.e[k], true
		}
		return Null, false
	case kTable:
		return tableElem{x.table(), i}.Get(), true
	case kRecord:
		r := x.rec()
		if k, ok := recordIndex(r, i); ok {
			return r.f[k], true
		}
		return Null, false
	case kStr, kInt, kReal, kBig, kCset:
		s := toStr(x)
		if k, ok := element(i, len(s)); ok {
			return Str(s[k : k+1]), true
		}
		return Null, false
	}
	fail(114, "invalid type to subscript operation", x)
	return Null, false
}

// IndexVar is x[i] as a variable, where x is the named variable *p.
func IndexVar(p *V, i V) (V, bool) {
	switch p.k {
	case kStr, kInt, kReal, kBig:
		return IndexOf(varV(ref{p}), i)
	}
	return IndexOf(*p, i)
}

// IndexOf is x[i] as a variable where it can be one.  If x is a variable
// that holds a string, the result is a substring of that variable; if x
// is just a string, the result is a string.
func IndexOf(x, i V) (V, bool) {
	var base Var
	isVar := x.k == kVar
	if isVar {
		base = x.variable()
		x = base.Get()
	}
	switch x.k {
	case kList:
		l := x.list()
		if k, ok := element(i, len(l.e)); ok {
			return varV(listElem{l, k}), true
		}
		return Null, false
	case kTable:
		return varV(tableElem{x.table(), i}), true
	case kRecord:
		r := x.rec()
		if k, ok := recordIndex(r, i); ok {
			return varV(field{r, k}), true
		}
		return Null, false
	case kStr, kInt, kReal, kBig, kCset:
		s := toStr(x)
		k, ok := element(i, len(s))
		if !ok {
			return Null, false
		}
		if isVar && x.k == kStr { // (part of a variable only if that has a string)
			return substrV(base, k, k+1), true
		}
		return Str(s[k : k+1]), true
	}
	fail(114, "invalid type to subscript operation", x)
	return Null, false
}

// A spanner finds the part of a sequence of n elements that a section
// selects.
type spanner func(n int) (lo, hi int, ok bool)

// between is the section [i:j].
func between(i, j V) spanner {
	return func(n int) (int, int, bool) {
		lo, ok1 := position(i, n)
		hi, ok2 := position(j, n)
		if lo > hi {
			lo, hi = hi, lo
		}
		return lo, hi, ok1 && ok2
	}
}

// from is the section [i+:k]; k may be negative.  As in Icon 9, i+k is
// then taken as a position in its own right, so a nonpositive sum counts
// from the right end.
func from(i, k V) spanner { return between(i, Int(toInt(i)+toInt(k))) }

func section(x V, sp spanner) (V, bool) {
	if x.k == kList {
		l := x.list()
		lo, hi, ok := sp(len(l.e))
		if !ok {
			return Null, false
		}
		return NewList(append([]V(nil), l.e[lo:hi]...)...), true
	}
	s := strOr(x, 110, "string or list expected")
	lo, hi, ok := sp(len(s))
	if !ok {
		return Null, false
	}
	return Str(s[lo:hi]), true
}

func sectionVar(p *V, sp spanner) (V, bool) {
	if p.k == kList {
		return section(*p, sp)
	}
	return sectionOf(varV(ref{p}), sp)
}

func sectionOf(x V, sp spanner) (V, bool) {
	if x.k != kVar {
		return section(x, sp)
	}
	base := x.variable()
	if base.Get().k != kStr { // (part of a variable only if that has a string)
		return section(base.Get(), sp)
	}
	s := strOr(base.Get(), 110, "string or list expected")
	lo, hi, ok := sp(len(s))
	if !ok {
		return Null, false
	}
	return substrV(base, lo, hi), true
}

// Section is the value of x[i:j], and SectionLen that of x[i+:k].  The
// Var forms are for x a named variable *p, and the Of forms give a
// variable where there can be one; see IndexVar and IndexOf.
func Section(x, i, j V) (V, bool)          { return section(x, between(i, j)) }
func SectionVar(p *V, i, j V) (V, bool)    { return sectionVar(p, between(i, j)) }
func SectionOf(x, i, j V) (V, bool)        { return sectionOf(x, between(i, j)) }
func SectionLen(x, i, k V) (V, bool)       { return section(x, from(i, k)) }
func SectionLenVar(p *V, i, k V) (V, bool) { return sectionVar(p, from(i, k)) }
func SectionLenOf(x, i, k V) (V, bool)     { return sectionOf(x, from(i, k)) }

// ---- fields

func fieldOf(r V, name string) field {
	if r.k != kRecord {
		fail(107, "record expected", r)
	}
	rec := r.rec()
	i, ok := rec.t.index(name)
	if !ok {
		fail(207, "invalid field name", r)
	}
	return field{rec, i}
}

// Field is the value of r.name.
func Field(r V, name string) V {
	if r.k == kObject {
		return fieldOfObject(r, name).Get()
	}
	return fieldOf(r, name).Get()
}

// FieldVar is r.name as a variable.
func FieldVar(r V, name string) V {
	if r.k == kObject {
		return varV(fieldOfObject(r, name))
	}
	return varV(fieldOf(r, name))
}

// ---- element generation

// Bang generates the values of !x.
func Bang(x V) iter.Seq[V] {
	x = Deref(x)
	switch x.k {
	case kList:
		l := x.list()
		return func(yield func(V) bool) {
			for i := 0; i < len(l.e); i++ {
				if !yield(l.e[i]) {
					return
				}
			}
		}
	case kStr:
		s := x.str()
		return func(yield func(V) bool) {
			for i := 0; i < len(s); i++ {
				if !yield(Str(s[i : i+1])) {
					return
				}
			}
		}
	}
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
	switch p.k {
	case kStr, kInt, kReal, kBig:
		return BangOf(varV(ref{p}))
	}
	return BangOf(*p)
}

// BangOf generates !x as variables where they can be; see IndexOf.
func BangOf(x V) iter.Seq[V] {
	var base Var
	isVar := x.k == kVar
	if isVar {
		base = x.variable()
		x = base.Get()
	}
	return func(yield func(V) bool) {
		switch x := x.val().(type) {
		case *List:
			for i := 0; i < len(x.e); i++ {
				if !yield(varV(listElem{x, i})) {
					return
				}
			}
		case *Table:
			for i := range x.m.all {
				if !yield(varV(tableElem{x, x.m.entries[i].key})) {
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
				if !yield(varV(field{x, i})) {
					return
				}
			}
		case *File:
			x.lines()(yield)
		case Cset:
			s := x.members()
			for i := 0; i < len(s); i++ {
				if !yield(Str(s[i : i+1])) {
					return
				}
			}
		case string, int, float64, Big:
			if !isVar {
				s := toStr(of(x))
				for i := 0; i < len(s); i++ {
					if !yield(Str(s[i : i+1])) {
						return
					}
				}
				return
			}
			// The string is read again each time: an assignment
			// to an element may have changed its length.
			for i := 0; i < len(toStr(base.Get())); i++ {
				if !yield(substrV(base, i, i+1)) {
					return
				}
			}
		default:
			fail(116, "invalid type to element generator", of(x))
		}
	}
}
