package rt

import (
	"iter"
	"os"
)

// The functions of Icon.  One that cannot fail returns its result; one
// that can returns a bool as well; a generator returns an iter.Seq[V].

// ImageOf is image(x).
func ImageOf(x V) V { return Str(Image(x)) }

// Type is type(x).
func Type(x V) V { return Str(typeName(x)) }

func typeName(x V) string {
	switch x.k {
	case kNull:
		return "null"
	case kInt, kBig:
		return "integer"
	case kReal:
		return "real"
	case kStr:
		return "string"
	case kCset:
		return "cset"
	case kList:
		return "list"
	case kTable:
		return "table"
	case kSet:
		return "set"
	case kRecord:
		return x.rec().t.Name
	case kProc:
		return "procedure"
	case kFile:
		return "file"
	case kCoexp:
		return "co-expression"
	case kObject:
		return x.object().Type()
	}
	return "?"
}

// String is string(x).
func String(x V) (V, bool) {
	if x.k == kStr {
		return x, true
	}
	if !isStr(x) {
		return Null, false
	}
	return Str(toStr(x)), true
}

// ---- lists

func toList(x V) *List {
	if x.k != kList {
		fail(108, "list expected", x)
	}
	return x.list()
}

// ListOf is list(n, x).
func ListOf(n, x V) V {
	size := 0
	if !n.IsNull() {
		size = toInt(n)
	}
	if size < 0 {
		fail(205, "invalid value", n)
	}
	e := make([]V, size)
	for i := range e {
		e[i] = x
	}
	return NewList(e...)
}

// Put is put(L, x1, x2, ...).
func Put(l V, xs ...V) V {
	list := toList(l)
	if len(xs) == 0 {
		xs = []V{Null}
	}
	list.e = append(list.e, xs...)
	return l
}

// Push is push(L, x1, x2, ...).
func Push(l V, xs ...V) V {
	list := toList(l)
	if len(xs) == 0 {
		xs = []V{Null}
	}
	e := make([]V, 0, len(list.e)+len(xs))
	for i := len(xs) - 1; i >= 0; i-- {
		e = append(e, xs[i])
	}
	list.e = append(e, list.e...)
	return l
}

// Get is get(L) and pop(L).
func Get(l V) (V, bool) {
	list := toList(l)
	if len(list.e) == 0 {
		return Null, false
	}
	v := list.e[0]
	list.e[0] = Null
	list.e = list.e[1:]
	return v, true
}

// Pull is pull(L).
func Pull(l V) (V, bool) {
	list := toList(l)
	n := len(list.e)
	if n == 0 {
		return Null, false
	}
	v := list.e[n-1]
	list.e[n-1] = Null
	list.e = list.e[:n-1]
	return v, true
}

// ---- tables and sets

// TableOf is table(x).
func TableOf(dflt V) V {
	ntables++
	return tableV(&Table{dflt: dflt, serial: ntables})
}

// SetOf is set(L).
func SetOf(l V) V {
	s := newSet()
	if !l.IsNull() {
		for _, x := range toList(l).e {
			s.m.put(x, Null)
		}
	}
	return setV(s)
}

func newSet() *Set {
	nsets++
	return &Set{serial: nsets}
}

func members(x V) *omap {
	switch x.k {
	case kTable:
		return &x.table().m
	case kSet:
		return &x.set().m
	}
	fail(122, "set or table expected", x)
	return nil
}

// Insert is insert(X, x, y).
func Insert(s, x, y V) V {
	members(s).put(x, y)
	return s
}

// Delete is delete(X, x).
func Delete(s, x V) V {
	members(s).remove(x)
	return s
}

// Member is member(X, x).
func Member(s, x V) (V, bool) {
	if _, ok := members(s).get(x); ok {
		return x, true
	}
	return Null, false
}

// Key is key(T).
func Key(t V) iter.Seq[V] {
	if t.k != kTable {
		fail(124, "table expected", t)
	}
	table := t.table()
	return func(yield func(V) bool) {
		for i := range table.m.all {
			if !yield(table.m.entries[i].key) {
				return
			}
		}
	}
}

// Seq is seq(i, j).
func Seq(i, j V) iter.Seq[V] {
	from, by := 1, 1
	if !i.IsNull() {
		from = toInt(i)
	}
	if !j.IsNull() {
		by = toInt(j)
	}
	return func(yield func(V) bool) {
		for n := from; yield(Int(n)); n += by {
		}
	}
}

// Args returns the list of the program's arguments, for main.
func Args() V {
	given := os.Args[1:]
	if embedded != nil {
		given = embedded.Args
	}
	args := make([]V, 0, len(given))
	for _, a := range given {
		args = append(args, Str(a))
	}
	return NewList(args...)
}
