package rt

import (
	"iter"
	"math"
	"strings"
)

// The keywords &e, &pi and &phi.
var (
	E   = Real(math.E)
	Pi  = Real(math.Pi)
	Phi = Real(math.Phi)
)

// Copy is copy(x): a new structure with the same elements, or x itself
// if it is not a structure.
func Copy(x V) V {
	switch x := x.val().(type) {
	case *List:
		return NewList(append([]V(nil), x.e...)...)
	case *Table:
		t := TableOf(x.dflt)
		for i := range x.m.all {
			t.table().m.put(x.m.entries[i].key, x.m.entries[i].val)
		}
		return t
	case *Set:
		s := newSet()
		for i := range x.m.all {
			s.m.put(x.m.entries[i].key, Null)
		}
		return setV(s)
	case *Record:
		return NewRecord(x.t, x.f...)
	}
	return x
}

// LCat is "a ||| b".
func LCat(a, b V) V {
	x, y := toList(a), toList(b)
	return NewList(append(append([]V(nil), x.e...), y.e...)...)
}

// Bal is bal(c1, c2, c3, s, i, j).
func Bal(args ...V) iter.Seq[V] {
	return func(yield func(V) bool) {
		var arg [6]V
		copy(arg[:], args)
		c1, open, shut := AllChars.cset(), csetOf("("), csetOf(")")
		if !arg[0].IsNull() {
			c1 = toCset(arg[0])
		}
		if !arg[1].IsNull() {
			open = toCset(arg[1])
		}
		if !arg[2].IsNull() {
			shut = toCset(arg[2])
		}
		s, lo, hi, ok := scanned(arg[3:])
		depth := 0
		for k := lo; ok && k < hi; k++ {
			c := s[k]
			if depth == 0 && c1.has(c) && !yield(Int(k+1)) {
				return
			}
			if open.has(c) {
				depth++
			} else if shut.has(c) {
				depth--
				if depth < 0 {
					return
				}
			}
		}
	}
}

// tabStops returns the columns of the tab stops that the arguments
// after the first of entab and detab give.  The last interval repeats.
func tabStops(args []V) []int {
	if len(args) == 0 {
		return []int{1, 9}
	}
	stops := []int{1}
	for _, a := range args {
		k := toInt(a)
		if k <= stops[len(stops)-1] {
			fail(210, "non-ascending sequence", a)
		}
		stops = append(stops, k)
	}
	return stops
}

func nextTab(stops []int, col int) int {
	for _, s := range stops[1:] {
		if s > col {
			return s
		}
	}
	n := len(stops)
	interval := stops[n-1] - stops[n-2]
	return col + interval - (col-stops[n-1])%interval
}

// Detab is detab(s, i, ...): the tabs of s become spaces.
func Detab(s V, stops ...V) V {
	str := toStr(s)
	tabs := tabStops(stops)
	var b strings.Builder
	col := 1
	for i := 0; i < len(str); i++ {
		switch c := str[i]; c {
		case '\b':
			b.WriteByte(c)
			col--
		case '\n', '\r':
			b.WriteByte(c)
			col = 1
		case '\t':
			for target := nextTab(tabs, col); col < target; col++ {
				b.WriteByte(' ')
			}
		default:
			b.WriteByte(c)
			if c >= ' ' && c != 0x7f {
				col++
			}
		}
	}
	return Str(b.String())
}

// Entab is entab(s, i, ...): runs of spaces of s become tabs where they
// reach a tab stop.
func Entab(s V, stops ...V) V {
	str := toStr(s)
	tabs := tabStops(stops)
	var b strings.Builder
	col := 1
	for i := 0; i < len(str); i++ {
		switch c := str[i]; c {
		case '\b':
			b.WriteByte(c)
			col--
		case '\n', '\r':
			b.WriteByte(c)
			col = 1
		case '\t':
			b.WriteByte(c)
			col = nextTab(tabs, col)
		case ' ':
			n := 1
			for i+1 < len(str) && str[i+1] == ' ' {
				n++
				i++
			}
			if n == 1 { // one space is never a tab
				b.WriteByte(c)
				col++
				break
			}
			if nextTab(tabs, col+1) <= col+n {
				for next := nextTab(tabs, col); next <= col+n; next = nextTab(tabs, col) {
					b.WriteByte('\t')
					n -= next - col
					col = next
				}
			}
			for ; n > 0; n-- {
				b.WriteByte(' ')
				col++
			}
		default:
			b.WriteByte(c)
			if c >= ' ' && c != 0x7f {
				col++
			}
		}
	}
	return Str(b.String())
}
