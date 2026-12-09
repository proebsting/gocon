package rt

import (
	"math"
	"unsafe"

	"gocon/ext"
)

// A V is an Icon value: a kind, and the value in the form that the kind
// has.  It holds an integer or a real in itself, so arithmetic allocates
// nothing, and a string as its address and length.  The zero V is the
// null value.
//
// This file is the one place that knows the layout, and with cat.go the
// one that needs package unsafe: the pointer is to the characters of a
// string, or to the structure, and which it is the kind says.
type V struct {
	_ [0]func()      // Go's == on two values is not Icon's ===, so there is none: see Same
	p unsafe.Pointer // a string's characters, or the value of another kind
	n int            // an integer, the bits of a real, or the length of a string
	k kind
}

type kind uint8

const (
	kNull kind = iota
	kInt
	kReal
	kStr
	kBig    // *Big
	kCset   // *Cset
	kList   // *List
	kTable  // *Table
	kSet    // *Set
	kRecord // *Record
	kProc   // *Proc
	kCoexp  // *coHandle
	kFile   // *File
	kObject // *ext.Object: a value of an extension (ext.go)
	kVar    // *Var: a variable (var.go)
)

// Null is the null value.
var Null V

// Int, Real and Str are the values of an integer, a real and a string of
// Go.
func Int(n int) V      { return V{n: n, k: kInt} }
func Real(f float64) V { return V{n: int(math.Float64bits(f)), k: kReal} }
func Str(s string) V   { return V{p: unsafe.Pointer(unsafe.StringData(s)), n: len(s), k: kStr} }

// IsNull reports whether v is the null value.
func (v V) IsNull() bool { return v.k == kNull }

func (v V) real() float64 { return math.Float64frombits(uint64(v.n)) }
func (v V) str() string   { return unsafe.String((*byte)(v.p), v.n) }
func (v V) big() Big      { return *(*Big)(v.p) }
func (v V) cset() Cset    { return *(*Cset)(v.p) }
func (v V) list() *List   { return (*List)(v.p) }
func (v V) table() *Table { return (*Table)(v.p) }
func (v V) set() *Set     { return (*Set)(v.p) }
func (v V) rec() *Record  { return (*Record)(v.p) }
func (v V) proc() *Proc   { return (*Proc)(v.p) }
func (v V) coexp() *Coexp { return (*coHandle)(v.p).c }
func (v V) file() *File   { return (*File)(v.p) }
func (v V) variable() Var {
	switch v.n {
	case isRef:
		return ref{(*V)(v.p)}
	case isLocal:
		return local{ref{(*V)(v.p)}}
	}
	return *(*Var)(v.p)
}

func bigV(b Big) V      { return V{p: unsafe.Pointer(&b), k: kBig} }
func csetV(c Cset) V    { return V{p: unsafe.Pointer(&c), k: kCset} }
func listV(l *List) V   { return V{p: unsafe.Pointer(l), k: kList} }
func tableV(t *Table) V { return V{p: unsafe.Pointer(t), k: kTable} }
func setV(s *Set) V     { return V{p: unsafe.Pointer(s), k: kSet} }
func recV(r *Record) V  { return V{p: unsafe.Pointer(r), k: kRecord} }
func procV(p *Proc) V   { return V{p: unsafe.Pointer(p), k: kProc} }
func coexpV(c *Coexp) V { return V{p: unsafe.Pointer(c.handleOf()), k: kCoexp} }
func fileV(f *File) V   { return V{p: unsafe.Pointer(f), k: kFile} }
func varV(x Var) V      { return V{p: unsafe.Pointer(&x), k: kVar} }

// substrV is the variable that is the bytes [i, j) of the string
// variable base.  The substr holds the interface that the V points to, so
// that the two are one allocation.
func substrV(base Var, i, j int) V {
	s := &substr{base: base, i: i, j: j}
	s.self = s
	return V{p: unsafe.Pointer(&s.self), k: kVar}
}

// val returns v as the Go value that its kind has: nil, an int, a
// float64, a string, a Big, a Cset, a pointer to a structure, or a Var.
// It is for code that tells the kinds apart with a type switch, where
// that reads better and speed does not matter: to put an integer, a real
// or a string in an interface may allocate.
func (v V) val() any {
	switch v.k {
	case kInt:
		return v.n
	case kReal:
		return v.real()
	case kStr:
		return v.str()
	case kBig:
		return v.big()
	case kCset:
		return v.cset()
	case kList:
		return v.list()
	case kTable:
		return v.table()
	case kSet:
		return v.set()
	case kRecord:
		return v.rec()
	case kProc:
		return v.proc()
	case kCoexp:
		return v.coexp()
	case kFile:
		return v.file()
	case kObject:
		return v.object()
	case kVar:
		return v.variable()
	}
	return nil
}

// of is the inverse of val.
func of(x any) V {
	switch x := x.(type) {
	case nil:
		return Null
	case V:
		return x
	case int:
		return Int(x)
	case float64:
		return Real(x)
	case string:
		return Str(x)
	case Big:
		return bigV(x)
	case Cset:
		return csetV(x)
	case *List:
		return listV(x)
	case *Table:
		return tableV(x)
	case *Set:
		return setV(x)
	case *Record:
		return recV(x)
	case *Proc:
		return procV(x)
	case *Coexp:
		return coexpV(x)
	case *File:
		return fileV(x)
	case Var:
		return varV(x)
	case ext.Object:
		return objectV(x)
	}
	panic("gocon: not an Icon value")
}

// Same is a === b: the same type and the same value.
func Same(a, b V) bool {
	if a.k != b.k {
		return false
	}
	switch a.k {
	case kStr:
		return a.str() == b.str()
	case kReal:
		return a.real() == b.real()
	case kBig:
		return a.big() == b.big()
	case kCset:
		return a.cset() == b.cset()
	case kObject:
		return sameObject(a, b)
	}
	return a.p == b.p && a.n == b.n
}

// Differ is a ~=== b.
func Differ(a, b V) bool { return !Same(a, b) }

// A mapKey is what a table or set knows a member by, other than a string
// or an integer that fits an int: two values have the same key if they
// are the same value (===).
type mapKey struct {
	k kind
	n int
	p unsafe.Pointer
	s string // the contents of a large integer or a cset
}

func (v V) mapKey() mapKey {
	switch v.k {
	case kReal:
		return mapKey{k: kReal, n: int(math.Float64bits(v.real() + 0))} // -0.0 is 0.0
	case kBig:
		b := v.big()
		n := 0
		if b.neg {
			n = 1
		}
		return mapKey{k: kBig, n: n, s: b.mag}
	case kCset:
		c := v.cset()
		return mapKey{k: kCset, s: string(unsafe.Slice((*byte)(unsafe.Pointer(&c)), unsafe.Sizeof(c)))}
	case kObject:
		return objectKey(v.object())
	}
	return mapKey{k: v.k, n: v.n, p: v.p}
}
