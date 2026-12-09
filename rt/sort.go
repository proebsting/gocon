package rt

import (
	"iter"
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
		return x.serial < b.(*File).serial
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
		var out []V
		for _, p := range pairs {
			if how <= 2 {
				out = append(out, NewList(p.key, p.val))
			} else {
				out = append(out, p.key, p.val)
			}
		}
		return NewList(out...)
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
