package rt

import (
	"fmt"
	"iter"
	"math/big"
	"os"
	"reflect"
	"strings"
	"unsafe"

	"gocon/ext"
)

// This file is all that the run-time system has for extensions: what
// package ext lets Go code give an Icon program.  A program has the
// functions of an extension as it has Icon's own, its keywords, and its
// objects as values of one more kind.
//
// What passes between the program and an extension is copied, whether
// or not the extension is in another process: see package ext.

// Use gives the program the functions and keywords of the package p.
// It is an error if a function is one that Icon has, or that another
// package has given.
func Use(p *ext.Package) error {
	for name := range p.Funcs {
		if _, ok := funcs[name]; ok {
			return fmt.Errorf("the extension %s has the function %s, which there is already", p.Name, name)
		}
	}
	for name := range p.Keywords {
		if _, ok := extended.keywords[name]; ok {
			return fmt.Errorf("the extension %s has the keyword &%s, which there is already", p.Name, name)
		}
	}
	for name, f := range p.Funcs {
		funcs[name] = extProc(name, f)
		extended.funcs = append(extended.funcs, name)
	}
	for _, f := range p.Features {
		Feature(f)
	}
	for name, k := range p.Keywords {
		if extended.keywords == nil {
			extended.keywords = map[string]ext.Keyword{}
		}
		extended.keywords[name] = k
	}
	openArity()
	return nil
}

// openArity makes args(open) what Icon gives: 2, as open(name, mode)
// in an Icon without graphics, or -3 if an extension has a mode for
// open (see openExtended), as open(name, mode, attr, ...) in an Icon
// with graphics, where what follows the mode is a window's attributes.
// The arity is also how many arguments open is given when it is called
// as a value: the rest are dropped.
func openArity() {
	arity := 2
	for name := range funcs {
		if strings.HasPrefix(name, "open(") {
			arity = -3
		}
	}
	funcs["open"].arity = arity
}

// extended is what extensions have given the program, which is the
// program's: see Forget.
var extended extensions

type extensions struct {
	funcs    []string // the names in funcs that are theirs
	keywords map[string]ext.Keyword
	records  map[string]*RecordType // the types of records that they returned

	// the lists that they share with the program (ext.List), each way
	lists  map[*ext.List]*List
	shared map[*List]*ext.List
}

// drop takes from the run-time system what extensions gave, and put
// gives it back.
func (x *extensions) drop() map[string]*Proc {
	theirs := map[string]*Proc{}
	for _, name := range x.funcs {
		theirs[name] = funcs[name]
		delete(funcs, name)
	}
	openArity()
	return theirs
}

func (x *extensions) put(theirs map[string]*Proc) {
	for name, p := range theirs {
		funcs[name] = p
	}
	openArity()
}

// extProc is the function f of an extension as a function of Icon.  It
// may generate, for all that is known of it.
func extProc(name string, f ext.Func) *Proc {
	return &Proc{name: name, kind: "function", arity: -1, call: extCall(f), classified: true}
}

// extCall is the function f as the run-time system calls one.
func extCall(f ext.Func) func(args []V) iter.Seq[V] {
	return func(args []V) iter.Seq[V] {
		given := make([]ext.Value, len(args))
		for i, a := range args {
			given[i] = toExt(Deref(a), 0)
		}
		results, err := f(given)
		extFailed(err)
		return func(yield func(V) bool) {
			for _, r := range results {
				if !yield(fromExt(r)) {
					return
				}
			}
		}
	}
}

// extFailed makes an error of an extension the run-time error it is.
func extFailed(err error) {
	if err == nil {
		return
	}
	if e, ok := err.(*ext.Error); ok {
		panic(&Error{Num: e.Number, Msg: e.Message, Val: fromExt(e.Offending), HasVal: e.HasValue})
	}
	panic(&Error{Num: 1000, Msg: err.Error()})
}

// HasKeyword reports whether an extension has the keyword &name.
func HasKeyword(name string) bool {
	_, found := extended.keywords[name]
	return found
}

// Keyword returns the value of the keyword &name that an extension has:
// a variable, if the keyword can be assigned.  Found is false if no
// extension has it, and ok if it fails.
func Keyword(name string) (v V, ok, found bool) {
	k, found := extended.keywords[name]
	if !found {
		return Null, false, false
	}
	if k.Set != nil {
		return varV(extKeyword{k}), true, true
	}
	results, err := k.Get()
	extFailed(err)
	if len(results) == 0 {
		return Null, false, true
	}
	return fromExt(results[0]), true, true
}

// a keyword of an extension that can be assigned, as a variable
type extKeyword struct{ k ext.Keyword }

func (k extKeyword) Get() V {
	results, err := k.k.Get()
	extFailed(err)
	if len(results) == 0 {
		return Null
	}
	return fromExt(results[0])
}

func (k extKeyword) Set(v V) bool {
	extFailed(k.k.Set(toExt(v, 0)))
	return true
}

// ---- objects

// An object is a V whose pointer is to an ext.Object.
func objectV(o ext.Object) V   { return V{p: unsafe.Pointer(&o), k: kObject} }
func (v V) object() ext.Object { return *(*ext.Object)(v.p) }

// sameObject is a === b for two objects: they are the same pointer.
func sameObject(a, b V) bool { return a.object() == b.object() }

// objectKey is what a table knows an object by.
func objectKey(o ext.Object) mapKey {
	return mapKey{k: kObject, p: reflect.ValueOf(o).UnsafePointer(), s: reflect.TypeOf(o).String()}
}

// a field of an object, as a variable
type objectField struct {
	o    V
	f    ext.Fielder
	name string
}

func (f objectField) Get() V {
	v, ok := f.f.Field(f.name)
	if !ok {
		fail(207, "invalid field name", f.o)
	}
	return fromExt(v)
}

func (f objectField) Set(v V) bool {
	extFailed(f.f.SetField(f.name, toExt(v, 0)))
	return true
}

// fieldOfObject is x.name for an object x.
func fieldOfObject(x V, name string) objectField {
	f, ok := ext.Fields(x.object())
	if !ok {
		fail(107, "record expected", x)
	}
	return objectField{x, f, name}
}

// ---- values

// toExt returns the value v as an extension is given it: a copy.
func toExt(v V, depth int) ext.Value {
	if depth > 100 {
		panic(&Error{Num: 1000, Msg: "a structure is too deep, or has itself in it, to give to an extension"})
	}
	switch x := v.val().(type) {
	case nil, int, float64, string, ext.Object:
		return x
	case Big:
		return x.int()
	case Cset:
		return ext.Cset(x.members())
	case *List:
		if s, ok := extended.shared[x]; ok {
			return s // a list that an extension shares, which it has as that
		}
		l := make([]ext.Value, len(x.e))
		for i, e := range x.e {
			l[i] = toExt(e, depth+1)
		}
		return l
	case *Set:
		s := ext.Set{}
		for i := range x.m.all {
			s = append(s, toExt(x.m.entries[i].key, depth+1))
		}
		return s
	case *Table:
		t := &ext.Table{Default: toExt(x.dflt, depth+1)}
		for i := range x.m.all {
			t.Keys = append(t.Keys, toExt(x.m.entries[i].key, depth+1))
			t.Values = append(t.Values, toExt(x.m.entries[i].val, depth+1))
		}
		return t
	case *Record:
		r := &ext.Record{Name: x.t.Name, Fields: x.t.Fields}
		for _, f := range x.f {
			r.Values = append(r.Values, toExt(f, depth+1))
		}
		return r
	}
	fail(123, "invalid type", v) // a procedure, a co-expression or a file
	return nil
}

// fromExt returns what an extension gave as a value of the program: a
// copy, but for an object.
func fromExt(v ext.Value) V {
	switch x := v.(type) {
	case nil:
		return Null
	case int:
		return Int(x)
	case *big.Int:
		return norm(x)
	case float64:
		return Real(x)
	case string:
		return Str(x)
	case ext.Cset:
		return csetV(csetOf(string(x)))
	case []ext.Value:
		l := make([]V, len(x))
		for i, e := range x {
			l[i] = fromExt(e)
		}
		return NewList(l...)
	case ext.Set:
		s := newSet()
		for _, e := range x {
			s.m.put(fromExt(e), Null)
		}
		return setV(s)
	case *ext.Table:
		t := TableOf(fromExt(x.Default))
		for i := range x.Keys {
			t.table().m.put(fromExt(x.Keys[i]), fromExt(x.Values[i]))
		}
		return t
	case *ext.Record:
		values := make([]V, len(x.Values))
		for i, e := range x.Values {
			values[i] = fromExt(e)
		}
		return NewRecord(extRecordType(x), values...)
	case *ext.List:
		return listV(sharedList(x))
	case ext.Object:
		if f, ok := ext.Callable(x); ok {
			// a method: a function, to the program
			return procV(extProc(strings.TrimPrefix(x.Image(), "function "), f))
		}
		if reflect.ValueOf(x).Kind() != reflect.Pointer {
			panic(fmt.Sprintf("gocon: an object of an extension is not a pointer: %T", x))
		}
		return objectV(x)
	}
	panic(fmt.Sprintf("gocon: an extension gave what is not an Icon value: %T", v))
}

// extRecordType returns the type of a record that an extension gave:
// the program's type of that name, if it has those fields, and
// otherwise one of its own.
func extRecordType(r *ext.Record) *RecordType {
	if t, ok := recordTypes[r.Name]; ok && strings.Join(t.Fields, ",") == strings.Join(r.Fields, ",") {
		return t
	}
	key := r.Name + "(" + strings.Join(r.Fields, ",") + ")"
	t, ok := extended.records[key]
	if !ok {
		t = &RecordType{Name: r.Name, Fields: r.Fields}
		if extended.records == nil {
			extended.records = map[string]*RecordType{}
		}
		extended.records[key] = t
	}
	return t
}

// Extension gives the program the extension called name, whose manifest
// was at path when the program was translated, or is now where the
// Icon system has its extensions.  A program that gocon translated to
// Go calls it as it begins, and ends there if the extension cannot be
// found.
func Extension(name, path string) {
	if _, err := os.Stat(path); err != nil {
		if found := ext.Find(name, ext.Dirs()); found != "" {
			path = found
		}
	}
	p, err := ext.Load(path)
	if err == nil {
		err = Use(p)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// KeywordVar is the keyword &name of an extension, which can be
// assigned, as a variable.
func KeywordVar(name string) V {
	v, _, _ := Keyword(name)
	return v
}

// KeywordValue is the value of the keyword &name of an extension, and
// false if it fails.
func KeywordValue(name string) (V, bool) {
	v, ok, _ := Keyword(name)
	return Deref(v), ok
}

// openExtended is open(name, mode, ...) for a mode that an extension
// has: Icon opens a window with the mode "g", and what follows the mode
// is then the window's attributes.  An extension has the mode if it has
// a function called "open(g)", which no program can call by that name;
// it is given all the arguments of open.  Found is false if no
// extension has the mode.
func openExtended(mode string, args []V) (v V, ok, found bool) {
	for _, c := range mode {
		p, has := funcs["open("+string(c)+")"]
		if !has {
			continue
		}
		for v := range p.call(args) {
			return v, true, true
		}
		return Null, false, true
	}
	return Null, false, false
}

// sharedList returns the list of the program that is the shared list s
// of an extension: one list, which the program has from when it is
// first given it, and which the extension reads and changes by s.
func sharedList(s *ext.List) *List {
	if l, ok := extended.lists[s]; ok {
		return l
	}
	l := NewList().list()
	if extended.lists == nil {
		extended.lists, extended.shared = map[*ext.List]*List{}, map[*List]*ext.List{}
	}
	extended.lists[s], extended.shared[l] = l, s
	set := func(values []ext.Value) {
		e := make([]V, len(values))
		for i, v := range values {
			e[i] = fromExt(v)
		}
		l.e = e
	}
	set(s.Bind(
		func() []ext.Value {
			values := make([]ext.Value, len(l.e))
			for i, v := range l.e {
				values[i] = toExt(v, 1)
			}
			return values
		},
		set))
	return l
}
