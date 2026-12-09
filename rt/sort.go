package rt

import (
	"iter"
	"runtime"
	"sort"
)

// rank orders the types as Icon's sort does.
func rank(v V) int {
	switch v.(type) {
	case nil:
		return 0
	case int, Big:
		return 1
	case float64:
		return 2
	case string:
		return 3
	case Cset:
		return 4
	case *File:
		return 5
	case *Coexp:
		return 6
	case *Proc:
		return 7
	case *List:
		return 8
	case *Set:
		return 9
	case *Table:
		return 10
	case *Record:
		return 11
	}
	return 12
}

// less orders two values as Icon's sort does: by type, and within a
// type by value, or for structures by age.
func less(a, b V) bool {
	if ra, rb := rank(a), rank(b); ra != rb {
		return ra < rb
	}
	switch x := a.(type) {
	case int, Big:
		return Lt(a, b)
	case float64:
		return x < b.(float64)
	case string:
		return x < b.(string)
	case Cset:
		return x.members() < b.(Cset).members()
	case *Proc:
		return x.name < b.(*Proc).name
	case *Coexp:
		return x.serial < b.(*Coexp).serial
	case *File:
		return x.name < b.(*File).name
	case *List:
		return x.serial < b.(*List).serial
	case *Set:
		return x.serial < b.(*Set).serial
	case *Table:
		return x.serial < b.(*Table).serial
	case *Record:
		y := b.(*Record)
		if x.t != y.t {
			return x.t.Name < y.t.Name
		}
		return x.serial < y.serial
	}
	return false
}

// Sort is sort(X, i).
func Sort(x, i V) V {
	switch x := x.(type) {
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
		if i != nil {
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
		result := NewList().(*List)
		for _, p := range pairs {
			if how <= 2 {
				result.e = append(result.e, NewList(p.key, p.val))
			} else {
				result.e = append(result.e, p.key, p.val)
			}
		}
		return result
	}
	fail(115, "structure expected", x)
	return nil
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
	old := x.Get()
	return x.Set(y.Get()) && y.Set(old)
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
	k := 1
	if i != nil {
		k = toInt(i)
	}
	if k == 0 {
		fail(205, "invalid value", i)
	}
	nlists-- // the list that sort makes is not one of the program's
	l := toList(Sort(x, nil))
	field := func(v V) (V, bool) {
		var e []V
		switch v := v.(type) {
		case *List:
			e = v.e
		case *Record:
			e = v.f
		default:
			return nil, false
		}
		n := k
		if n < 0 {
			n += len(e) + 1
		}
		if n < 1 || n > len(e) {
			return nil, false
		}
		return e[n-1], true
	}
	sameKind := func(a, b V) bool {
		switch a.(type) {
		case *List:
			_, ok := b.(*List)
			return ok
		case *Record:
			_, ok := b.(*Record)
			return ok
		}
		return false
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
	switch x := x.(type) {
	case *List:
		return x.serial, true
	case *Table:
		return x.serial, true
	case *Set:
		return x.serial, true
	case *Record:
		return x.serial, true
	case *Coexp:
		return x.serial, true
	}
	return nil, false
}

// Collect is collect(i, j).  Go collects garbage when it likes.
func Collect(i, j V) V {
	runtime.GC()
	collects++
	forced++
	return nil
}

// collects counts the calls of collect, which &collections has in its
// total, and forced the collections that they caused, which are no
// region's.
var collects, forced int
