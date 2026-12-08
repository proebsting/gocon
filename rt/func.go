package rt

import (
	"bufio"
	"iter"
	"os"
	"strconv"
	"strings"
)

// The functions of Icon.  One that cannot fail returns its result; one
// that can returns a bool as well; a generator returns an iter.Seq[V].

var stdin = bufio.NewReader(os.Stdin)

// Read is read(): the next line of standard input.
func Read() (V, bool) {
	line, err := stdin.ReadString('\n')
	if err != nil && line == "" {
		return nil, false
	}
	return strings.TrimSuffix(line, "\n"), true
}

// Stop is stop(x1, x2, ...).
func Stop(args ...V) V {
	stdout.Flush()
	out := stdout
	stdout = bufio.NewWriter(os.Stderr)
	Write(args...)
	stdout.Flush()
	stdout = out
	os.Exit(1)
	return nil
}

// ImageOf is image(x).
func ImageOf(x V) V { return Image(x) }

// Type is type(x).
func Type(x V) V {
	switch x := x.(type) {
	case nil:
		return "null"
	case int:
		return "integer"
	case string:
		return "string"
	case Cset:
		return "cset"
	case *List:
		return "list"
	case *Table:
		return "table"
	case *Set:
		return "set"
	case *Record:
		return x.t.Name
	}
	return "?"
}

// Integer is integer(x).
func Integer(x V) (V, bool) {
	switch x := x.(type) {
	case int:
		return x, true
	case string:
		if n, err := strconv.Atoi(strings.Trim(x, " \t")); err == nil {
			return n, true
		}
	}
	return nil, false
}

// Numeric is numeric(x).
func Numeric(x V) (V, bool) { return Integer(x) }

// String is string(x).
func String(x V) (V, bool) {
	switch x := x.(type) {
	case string:
		return x, true
	case int:
		return strconv.Itoa(x), true
	case Cset:
		return x.members(), true
	}
	return nil, false
}

// ---- lists

func toList(x V) *List {
	l, ok := x.(*List)
	if !ok {
		fail(108, "list expected", x)
	}
	return l
}

// ListOf is list(n, x).
func ListOf(n, x V) V {
	size := 0
	if n != nil {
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
		xs = []V{nil}
	}
	list.e = append(list.e, xs...)
	return l
}

// Push is push(L, x1, x2, ...).
func Push(l V, xs ...V) V {
	list := toList(l)
	if len(xs) == 0 {
		xs = []V{nil}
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
		return nil, false
	}
	v := list.e[0]
	list.e[0] = nil
	list.e = list.e[1:]
	return v, true
}

// Pull is pull(L).
func Pull(l V) (V, bool) {
	list := toList(l)
	n := len(list.e)
	if n == 0 {
		return nil, false
	}
	v := list.e[n-1]
	list.e[n-1] = nil
	list.e = list.e[:n-1]
	return v, true
}

// ---- tables and sets

// TableOf is table(x).
func TableOf(dflt V) V {
	ntables++
	return &Table{dflt: dflt, serial: ntables}
}

// SetOf is set(L).
func SetOf(l V) V {
	nsets++
	s := &Set{serial: nsets}
	if l != nil {
		for _, x := range toList(l).e {
			s.m.put(x, nil)
		}
	}
	return s
}

func members(x V) *omap {
	switch x := x.(type) {
	case *Table:
		return &x.m
	case *Set:
		return &x.m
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
	return nil, false
}

// Key is key(T).
func Key(t V) iter.Seq[V] {
	table, ok := t.(*Table)
	if !ok {
		fail(124, "table expected", t)
	}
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
	if i != nil {
		from = toInt(i)
	}
	if j != nil {
		by = toInt(j)
	}
	return func(yield func(V) bool) {
		for n := from; yield(n); n += by {
		}
	}
}

// Args returns the list of the program's arguments, for main.
func Args() V {
	args := make([]V, 0, len(os.Args))
	for _, a := range os.Args[1:] {
		args = append(args, a)
	}
	return NewList(args...)
}
