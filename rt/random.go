package rt

// Random selection, with the generator of Icon 9 so that a program
// chooses as it does there.  Jcon's iKeyword.java has the same one.

// Random is &random, the seed.
var Random int

const (
	randA    = 1103515245
	randC    = 453816694
	ranScale = 4.65661286e-10
)

// rnd returns the next random real, at least 0 and less than 1.
func rnd() float64 {
	Random = (randA*Random + randC) & 0x7fffffff
	return ranScale * float64(Random)
}

// pick returns a random index less than n.
func pick(n int) int { return int(rnd() * float64(n)) }

// SetRandom is &random := i.
func SetRandom(i V) { Random = toInt(i) }

type randomVar struct{}

// RandomVar is &random as a variable.
var RandomVar = varV(randomVar{})

func (randomVar) Get() V       { return Int(Random) }
func (randomVar) Set(v V) bool { SetRandom(v); return true }

// Rand is the value of ?x.
func Rand(x V) (V, bool) {
	v, ok := RandOf(x)
	return Deref(v), ok
}

// RandVar is ?x as a variable, where x is the named variable *p.
func RandVar(p *V) (V, bool) {
	if p.k == kStr {
		return RandOf(varV(ref{p}))
	}
	return RandOf(*p)
}

// RandOf is ?x as a variable where it can be one; see IndexOf.
//
// The element of a table or set is chosen by its place in the order of
// insertion, which is not the order Icon 9 chooses by, so for those the
// choice differs from Icon's.
func RandOf(x V) (V, bool) {
	var base Var
	isVar := x.k == kVar
	if isVar {
		base = x.variable()
		x = base.Get()
	}
	switch x.k {
	case kInt, kReal:
		n := toInt(x)
		if n < 0 {
			fail(205, "invalid value", x)
		}
		if n == 0 {
			return Real(rnd()), true
		}
		return Int(pick(n) + 1), true
	case kStr:
		s := x.str()
		if s == "" {
			return Null, false
		}
		k := pick(len(s))
		if isVar {
			return varV(&substr{base, k, k + 1}), true
		}
		return Str(s[k : k+1]), true
	}
	switch x := x.val().(type) {
	case Cset:
		s := x.members()
		if s == "" {
			return Null, false
		}
		k := pick(len(s))
		return Str(s[k : k+1]), true
	case *List:
		if len(x.e) == 0 {
			return Null, false
		}
		return varV(listElem{x, pick(len(x.e))}), true
	case *Record:
		if len(x.f) == 0 {
			return Null, false
		}
		return varV(field{x, pick(len(x.f))}), true
	case *Table:
		if x.m.live == 0 {
			return Null, false
		}
		e, _ := x.m.nth(pick(x.m.live))
		return varV(tableElem{x, e.key}), true
	case *Set:
		if x.m.live == 0 {
			return Null, false
		}
		e, _ := x.m.nth(pick(x.m.live))
		return e.key, true
	}
	fail(113, "invalid type to random operation", x)
	return Null, false
}
