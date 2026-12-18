package rt

import (
	"iter"
	"runtime"
	"sort"
)

// rank orders the types as Icon's sort does.
var rank = [...]int{kNull: 0, kInt: 1, kBig: 1, kReal: 2, kStr: 3, kCset: 4, kFile: 5, kCoexp: 6, kProc: 7,
	kList: 8, kSet: 9, kTable: 10, kRecord: 11, kObject: 12, kVar: 13}

// less orders two values as Icon's sort does: by type, and within a
// type by value, or for structures by age.
func less(a, b V) bool {
	if ra, rb := rank[a.k], rank[b.k]; ra != rb {
		return ra < rb
	}
	switch a.k {
	case kInt, kBig:
		return Lt(a, b)
	case kReal:
		return a.real() < b.real()
	case kStr:
		return a.str() < b.str()
	case kCset:
		return a.cset().members() < b.cset().members()
	case kProc:
		return a.proc().name < b.proc().name
	case kCoexp:
		return a.coexp().serial < b.coexp().serial
	case kFile:
		return a.file().name < b.file().name
	case kObject:
		return a.object().Type() < b.object().Type()
	case kList:
		return a.list().serial < b.list().serial
	case kSet:
		return a.set().serial < b.set().serial
	case kTable:
		return a.table().serial < b.table().serial
	case kRecord:
		x, y := a.rec(), b.rec()
		if x.t != y.t {
			return x.t.Name < y.t.Name
		}
		return x.serial < y.serial
	}
	return false
}

// Sort is sort(X, i).
func Sort(x, i V) V {
	switch x := x.val().(type) {
	case *List:
		out := append([]V(nil), x.e...)
		sort.SliceStable(out, func(i, j int) bool { return less(out[i], out[j]) })
		return NewList(out...)
	case *Set:
		var out []V
		for k := range x.m.all {
			out = append(out, x.m.entries[k].key)
		}
		sort.SliceStable(out, func(i, j int) bool { return less(out[i], out[j]) })
		return NewList(out...)
	case *Record:
		out := append([]V(nil), x.f...)
		sort.SliceStable(out, func(i, j int) bool { return less(out[i], out[j]) })
		return NewList(out...)
	case *Table:
		how := 1
		if !i.IsNull() {
			how = toInt(i)
		}
		if how < 1 || how > 4 {
			fail(205, "invalid value", i)
		}
		var pairs []entry
		for k := range x.m.all {
			pairs = append(pairs, x.m.entries[k])
		}
		byValue := how == 2 || how == 4
		sort.SliceStable(pairs, func(i, j int) bool {
			if byValue {
				return less(pairs[i].val, pairs[j].val)
			}
			return less(pairs[i].key, pairs[j].key)
		})
		// the list of the result is made first, as in Icon: its
		// serial number is lower than those of the pairs
		list := NewList()
		result := list.list()
		for _, p := range pairs {
			if how <= 2 {
				result.e = append(result.e, NewList(p.key, p.val))
			} else {
				result.e = append(result.e, p.key, p.val)
			}
		}
		return list
	}
	fail(115, "structure expected", x)
	return Null
}

// ---- reversible assignment and exchange

// RevAssign is "x <- v" where it may be resumed: it assigns, and if it
// is resumed it puts the old value back and fails.
func RevAssign(target, v V) iter.Seq[V] {
	return func(yield func(V) bool) {
		x := toVar(target)
		old := x.Get()
		if x.Set(v) && yield(target) {
			x.Set(old)
		}
	}
}

// Swap is "x :=: y".  It fails if either assignment does; the first is
// not undone if the second fails, as in Icon 9.
func Swap(a, b V) bool {
	x, y := toVar(a), toVar(b)
	if swapParts(x, y) {
		return true
	}
	old := x.Get()
	return x.Set(y.Get()) && y.Set(old)
}

// swapParts does x :=: y where they are parts of one string variable
// that do not overlap, as in "s[i] :=: s[j]".  The two assignments would
// each make a new string, and this makes one.  It also puts the second
// part where the first assignment leaves it, if the parts differ in
// length, as Icon 9 does.
func swapParts(x, y Var) bool {
	s, ok1 := x.(*substr)
	t, ok2 := y.(*substr)
	if !ok1 || !ok2 || s.i < t.j && t.i < s.j {
		return false
	}
	p, ok1 := refOf(s.base)
	q, ok2 := refOf(t.base)
	if !ok1 || !ok2 || p.p != q.p || p.p.k != kStr || s.j > p.p.n || t.j > p.p.n {
		return false
	}
	a, b := s, t // in the order in which they are in the string
	if b.i < a.i {
		a, b = b, a
	}
	str := p.p.str()
	first, second := str[a.i:a.j], str[b.i:b.j]
	if len(first) == len(second) {
		// nothing moves but the two parts
		out := []byte(str)
		copy(out[a.i:], second)
		copy(out[b.i:], first)
		*p.p = Str(string(out))
		return true
	}
	out := make([]byte, 0, len(str))
	out = append(out, str[:a.i]...)
	out = append(out, second...)
	out = append(out, str[a.j:b.i]...)
	out = append(out, first...)
	out = append(out, str[b.j:]...)
	*p.p = Str(string(out))
	// each now covers what it was given
	b.i += len(second) - len(first)
	a.j, b.j = a.i+len(second), b.i+len(first)
	return true
}

// RevSwap is "x <-> y" where it may be resumed.  If it is, both
// variables are given back the values they had.
func RevSwap(a, b V) iter.Seq[V] {
	return func(yield func(V) bool) {
		x, y := toVar(a), toVar(b)
		oldx, oldy := x.Get(), y.Get()
		if x.Set(oldy) && y.Set(oldx) && yield(a) {
			// in this order, stopping if one fails
			_ = x.Set(oldx) && y.Set(oldy)
		}
	}
}

// Sortf is sortf(x, i): as sort, but lists and records are ordered by
// their i'th elements.  A value that has no such element is ordered as
// sort orders it, before those that have.
func Sortf(x, i V) V {
	// Icon checks x first, and sorts no table by a field (fmisc.r)
	switch x.k {
	case kList, kRecord, kSet:
	default:
		fail(125, "list, record, or set expected", x)
	}
	k := 1
	if !i.IsNull() {
		k = toInt(i)
	}
	if k == 0 {
		fail(205, "invalid value", i)
	}
	nlists-- // the list that sort makes is not one of the program's
	l := toList(Sort(x, Null))
	field := func(v V) (V, bool) {
		var e []V
		switch v.k {
		case kList:
			e = v.list().e
		case kRecord:
			e = v.rec().f
		default:
			return Null, false
		}
		n := k
		if n < 0 {
			n += len(e) + 1
		}
		if n < 1 || n > len(e) {
			return Null, false
		}
		return e[n-1], true
	}
	sameKind := func(a, b V) bool {
		return a.k == b.k && (a.k == kList || a.k == kRecord)
	}
	out := append([]V(nil), l.e...)
	sort.SliceStable(out, func(a, b int) bool {
		if !sameKind(out[a], out[b]) {
			return less(out[a], out[b])
		}
		x, ok1 := field(out[a])
		y, ok2 := field(out[b])
		switch {
		case ok1 != ok2:
			return ok2 // the one with no such element is first
		case ok1 && (less(x, y) || less(y, x)):
			return less(x, y)
		}
		return less(out[a], out[b])
	})
	return NewList(out...)
}

// Serial is serial(x): the serial number of a structure.
func Serial(x V) (V, bool) {
	switch x := x.val().(type) {
	case *List:
		return Int(x.serial), true
	case *Table:
		return Int(x.serial), true
	case *Set:
		return Int(x.serial), true
	case *Record:
		return Int(x.serial), true
	case *Coexp:
		return Int(x.serial), true
	}
	return Null, false
}

// Collect is collect(i, j).  Go collects garbage when it likes.
func Collect(i, j V) V {
	runtime.GC()
	collects++
	forced++
	return Null
}

// collects counts the calls of collect, which &collections has in its
// total, and forced the collections that they caused, which are no
// region's.
var collects, forced int
