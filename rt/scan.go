package rt

import (
	"iter"
	"strings"
)

// String scanning.
//
// Subject and Pos are &subject and &pos.  Pos is Icon's position: 1 is
// before the first character.

var (
	Subject string
	Pos     = 1
)

// A ScanEnv holds the values of &subject and &pos that are not current:
// those of the expression outside "s ? e" while e is evaluated.
type ScanEnv struct {
	subject string
	pos     int
	out     bool // the environment held is the inner one: the outer is current
}

// Scan begins "s ? e": it makes s the subject and returns the
// environment to go back to.
func Scan(s V) *ScanEnv {
	str := toStr(s)
	e := &ScanEnv{subject: Subject, pos: Pos}
	Subject, Pos = str, 1
	return e
}

// End leaves the scanning expression for good.  It does nothing if the
// outer environment is already current.
func (e *ScanEnv) End() {
	if !e.out {
		Subject, Pos = e.subject, e.pos
		e.out = true
	}
}

// Swap exchanges the current environment with the one held.  It is done
// when a scanning expression produces a result, and done again if the
// expression is resumed.
func (e *ScanEnv) Swap() {
	e.subject, Subject = Subject, e.subject
	e.pos, Pos = Pos, e.pos
	e.out = !e.out
}

// SetSubject is &subject := s.
func SetSubject(s V) {
	Subject, Pos = toStr(s), 1
}

// SetPos is &pos := i, which fails if there is no such position.
func SetPos(i V) bool {
	k, ok := position(i, len(Subject))
	if ok {
		Pos = k + 1
	}
	return ok
}

// ---- matching functions

func tabTo(k int) V {
	old := Pos - 1
	Pos = k + 1
	if k < old {
		return Str(Subject[k:old])
	}
	return Str(Subject[old:k])
}

// Tab is tab(i) where it is not resumed.
func Tab(i V) (V, bool) {
	k, ok := position(i, len(Subject))
	if !ok {
		return Null, false
	}
	return tabTo(k), true
}

// Move is move(i) where it is not resumed.
func Move(i V) (V, bool) {
	k := Pos - 1 + toInt(i)
	if k < 0 || k > len(Subject) {
		return Null, false
	}
	return tabTo(k), true
}

// TabMatch is =s where it is not resumed.
func TabMatch(s V) (V, bool) {
	if p, ok := Match(s); ok {
		return Tab(p)
	}
	return Null, false
}

// undo makes a matching function a generator: it has one result, and if
// it is resumed it puts &pos back where it was and fails.
func undo(match func() (V, bool)) iter.Seq[V] {
	return func(yield func(V) bool) {
		old := Pos
		if v, ok := match(); ok && yield(v) {
			Pos = old
		}
	}
}

// TabGen is tab(i) where it may be resumed.
func TabGen(i V) iter.Seq[V] { return undo(func() (V, bool) { return Tab(i) }) }

// MoveGen is move(i) where it may be resumed.
func MoveGen(i V) iter.Seq[V] { return undo(func() (V, bool) { return Move(i) }) }

// TabMatchGen is =s where it may be resumed.
func TabMatchGen(s V) iter.Seq[V] { return undo(func() (V, bool) { return TabMatch(s) }) }

// PosIs is pos(i).
func PosIs(i V) (V, bool) {
	if k, ok := position(i, len(Subject)); ok && k+1 == Pos {
		return Int(Pos), true
	}
	return Null, false
}

// ---- analysis functions
//
// Each takes, after its own argument, the optional s, i and j: the
// string to look in and the positions that bound the part to look at.
// Without s, that is the subject from &pos to its end.

func scanned(opt []V) (s string, lo, hi int, ok bool) {
	var arg [3]V
	copy(arg[:], opt)
	lo = 0
	if arg[0].IsNull() {
		s, lo = Subject, Pos-1
	} else {
		s = toStr(arg[0])
	}
	hi = len(s)
	ok = true
	if !arg[1].IsNull() {
		lo, ok = position(arg[1], len(s))
	}
	if !arg[2].IsNull() && ok {
		hi, ok = position(arg[2], len(s))
	}
	if lo > hi {
		lo, hi = hi, lo
	}
	return s, lo, hi, ok
}

// Find is find(s1, s2, i, j).
func Find(s1 V, opt ...V) iter.Seq[V] {
	return func(yield func(V) bool) {
		sub := toStr(s1)
		s, lo, hi, ok := scanned(opt)
		for ok && lo+len(sub) <= hi {
			k := strings.Index(s[lo:hi], sub)
			if k < 0 || !yield(Int(lo+k+1)) {
				return
			}
			lo += k + 1
		}
	}
}

// Upto is upto(c, s, i, j).
func Upto(c V, opt ...V) iter.Seq[V] {
	return func(yield func(V) bool) {
		set := toCset(c)
		s, lo, hi, ok := scanned(opt)
		for k := lo; ok && k < hi; k++ {
			if set.has(s[k]) && !yield(Int(k+1)) {
				return
			}
		}
	}
}

// Many is many(c, s, i, j).
func Many(c V, opt ...V) (V, bool) {
	set := toCset(c)
	s, lo, hi, ok := scanned(opt)
	k := lo
	for ok && k < hi && set.has(s[k]) {
		k++
	}
	return Int(k + 1), ok && k > lo
}

// Any is any(c, s, i, j).
func Any(c V, opt ...V) (V, bool) {
	set := toCset(c)
	s, lo, hi, ok := scanned(opt)
	if ok && lo < hi && set.has(s[lo]) {
		return Int(lo + 2), true
	}
	return Null, false
}

// Match is match(s1, s2, i, j).
func Match(s1 V, opt ...V) (V, bool) {
	sub := toStr(s1)
	s, lo, hi, ok := scanned(opt)
	if ok && strings.HasPrefix(s[lo:hi], sub) {
		return Int(lo + len(sub) + 1), true
	}
	return Null, false
}

// ---- string functions

func padding(n V, pad V) (int, string) {
	width := 1
	if !n.IsNull() {
		width = toInt(n)
	}
	if width < 0 {
		fail(205, "invalid value", n)
	}
	p := " "
	if !pad.IsNull() {
		p = toStr(pad)
	}
	if p == "" {
		p = " "
	}
	return width, p
}

// fill returns n characters of padding.  The padding string is repeated
// so that a whole copy ends at the right, as left() pads, or begins at
// the left, as right() does.
func fill(n int, pad string, wholeAtRight bool) string {
	if n <= 0 {
		return ""
	}
	s := strings.Repeat(pad, n/len(pad)+1)
	if wholeAtRight {
		return s[len(s)-n:]
	}
	return s[:n]
}

// Left is left(s1, i, s2).
func Left(s, n, pad V) V {
	str := toStr(s)
	width, p := padding(n, pad)
	if len(str) >= width {
		return Str(str[:width])
	}
	return Str(str + fill(width-len(str), p, true))
}

// Right is right(s1, i, s2).
func Right(s, n, pad V) V {
	str := toStr(s)
	width, p := padding(n, pad)
	if len(str) >= width {
		return Str(str[len(str)-width:])
	}
	return Str(fill(width-len(str), p, false) + str)
}

// Center is center(s1, i, s2).
func Center(s, n, pad V) V {
	str := toStr(s)
	width, p := padding(n, pad)
	if len(str) >= width {
		start := (len(str) - width + 1) / 2
		return Str(str[start : start+width])
	}
	left := (width - len(str)) / 2
	return Str(fill(left, p, false) + str + fill(width-len(str)-left, p, true))
}

// Trim is trim(s, c).
func Trim(s, c V) V {
	str := toStr(s)
	set := csetOf(" ")
	if !c.IsNull() {
		set = toCset(c)
	}
	n := len(str)
	for n > 0 && set.has(str[n-1]) {
		n--
	}
	return Str(str[:n])
}

// Map is map(s1, s2, s3).
func Map(s1, s2, s3 V) V {
	str := toStr(s1)
	from, to := toStr(Ucase), toStr(Lcase)
	if !s2.IsNull() {
		from = toStr(s2)
	}
	if !s3.IsNull() {
		to = toStr(s3)
	}
	if len(from) != len(to) {
		fail(208, "second and third arguments to map of unequal length", s2)
	}
	table := mapTable(from, to)
	out := make([]byte, len(str))
	for i := 0; i < len(str); i++ {
		out[i] = table[str[i]]
	}
	return Str(string(out))
}

// Repl is repl(s, i).
func Repl(s, n V) V {
	count := toInt(n)
	if count < 0 {
		fail(205, "invalid value", n)
	}
	return Str(strings.Repeat(toStr(s), count))
}

// Reverse is reverse(s).
func Reverse(s V) V {
	b := []byte(toStr(s))
	for i, j := 0, len(b)-1; i < j; i, j = i+1, j-1 {
		b[i], b[j] = b[j], b[i]
	}
	return Str(string(b))
}

// Char is char(i).
func Char(i V) V {
	n := toInt(i)
	if n < 0 || n > 255 {
		fail(205, "invalid value", i)
	}
	return Str(chars[n : n+1])
}

// Ord is ord(s).
func Ord(s V) V {
	str := toStr(s)
	if len(str) != 1 {
		fail(205, "invalid value", s)
	}
	return Int(int(str[0]))
}

// chars has every character, so that a string of one is a part of it.
var chars = func() string {
	var b [256]byte
	for i := range b {
		b[i] = byte(i)
	}
	return string(b[:])
}()

// A mapping is the table of a map: what each character becomes.
type mapping struct {
	from, to string
	made     bool
	table    [256]byte
}

// mappings has the tables of the last few maps: a program tends to
// repeat the ones it does.
var (
	mappings [8]mapping
	mapNext  int
)

func mapTable(from, to string) *[256]byte {
	for i := range mappings {
		if m := &mappings[i]; m.made && m.from == from && m.to == to {
			return &m.table
		}
	}
	m := &mappings[mapNext]
	mapNext = (mapNext + 1) % len(mappings)
	m.from, m.to, m.made = from, to, true
	for i := range m.table {
		m.table[i] = byte(i)
	}
	for i := 0; i < len(from); i++ {
		m.table[from[i]] = to[i]
	}
	return &m.table
}
