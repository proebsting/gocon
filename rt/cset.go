package rt

import (
	mbits "math/bits"
	"strings"
)

// A Cset is a set of 8-bit characters: one bit for each.  It is a value,
// so Go's == on two of them is Icon's ===.
type Cset [4]uint64

func (c *Cset) add(b byte)     { c[b>>6] |= 1 << (b & 63) }
func (c Cset) has(b byte) bool { return c[b>>6]&(1<<(b&63)) != 0 }

func (c Cset) size() int {
	n := 0
	for i := 0; i < 256; i++ {
		if c.has(byte(i)) {
			n++
		}
	}
	return n
}

// members returns the characters of c, in order.
func (c Cset) members() string {
	var buf [256]byte
	n := 0
	for w, word := range c {
		for word != 0 {
			buf[n] = byte(w<<6 + mbits.TrailingZeros64(word))
			n++
			word &= word - 1
		}
	}
	return string(buf[:n])
}

func csetOf(s string) Cset {
	var c Cset
	for i := 0; i < len(s); i++ {
		c.add(s[i])
	}
	return c
}

func csetRange(lo, hi byte) Cset {
	var c Cset
	for i := int(lo); i <= int(hi); i++ {
		c.add(byte(i))
	}
	return c
}

// NewCset is a cset literal: the cset of the characters of s.
func NewCset(s string) V { return csetOf(s) }

// The cset keywords.
var (
	Digits   V = csetRange('0', '9')
	Lcase    V = csetRange('a', 'z')
	Ucase    V = csetRange('A', 'Z')
	Letters  V = Union(Lcase, Ucase)
	Ascii    V = csetRange(0, 127)
	AllChars V = csetRange(0, 255) // &cset
)

func toCset(v V) Cset {
	switch v := v.(type) {
	case Cset:
		return v
	case string:
		return csetOf(v)
	case int, float64, Big:
		return csetOf(toStr(v))
	}
	fail(104, "cset expected", v)
	return Cset{}
}

// CsetOf is cset(x).
func CsetOf(x V) (V, bool) {
	switch x.(type) {
	case Cset, string, int, float64:
		return toCset(x), true
	}
	return nil, false
}

// Union is c1 ++ c2.
func Union(a, b V) V {
	if x, ok := a.(*Set); ok {
		return setOp(x, b, 0)
	}
	x, y := csets(a, b)
	return Cset{x[0] | y[0], x[1] | y[1], x[2] | y[2], x[3] | y[3]}
}

// Inter is c1 ** c2.
func Inter(a, b V) V {
	if x, ok := a.(*Set); ok {
		return setOp(x, b, 1)
	}
	x, y := csets(a, b)
	return Cset{x[0] & y[0], x[1] & y[1], x[2] & y[2], x[3] & y[3]}
}

// Diff is c1 -- c2.
func Diff(a, b V) V {
	if x, ok := a.(*Set); ok {
		return setOp(x, b, 2)
	}
	x, y := csets(a, b)
	return Cset{x[0] &^ y[0], x[1] &^ y[1], x[2] &^ y[2], x[3] &^ y[3]}
}

// csets returns the operands of a cset operator as csets.
func csets(a, b V) (Cset, Cset) {
	for _, v := range []V{a, b} {
		if !isStr(v) {
			fail(120, "two csets or two sets expected", v)
		}
	}
	return toCset(a), toCset(b)
}

// Compl is ~c.
func Compl(a V) V {
	x := toCset(a)
	return Cset{^x[0], ^x[1], ^x[2], ^x[3]}
}

func imageCset(c Cset) string {
	switch V(c) {
	case Digits:
		return "&digits"
	case Lcase:
		return "&lcase"
	case Ucase:
		return "&ucase"
	case Letters:
		return "&letters"
	case Ascii:
		return "&ascii"
	case AllChars:
		return "&cset"
	}
	var b strings.Builder
	b.WriteByte('\'')
	s := c.members()
	for i := 0; i < len(s); i++ {
		if s[i] == '\'' {
			b.WriteString(`\'`)
		} else {
			imageChar(&b, s[i], '\'')
		}
	}
	b.WriteByte('\'')
	return b.String()
}

// setOp is ++ (op 0), ** (1) or -- (2) on sets.
func setOp(x *Set, b V, op int) V {
	y, ok := b.(*Set)
	if !ok {
		fail(120, "two csets or two sets expected", x)
	}
	out := SetOf(nil).(*Set)
	for i := range x.m.all {
		key := x.m.entries[i].key
		_, in := y.m.get(key)
		if op == 0 || in == (op == 1) {
			out.m.put(key, nil)
		}
	}
	if op == 0 {
		for i := range y.m.all {
			out.m.put(y.m.entries[i].key, nil)
		}
	}
	return out
}
