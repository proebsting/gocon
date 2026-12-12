package ext

import (
	"io"
	"math/big"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"testing"
)

type thing struct{ n int }

func (t *thing) Type() string  { return "thing" }
func (t *thing) Image() string { return "thing" }
func (t *thing) Field(name string) (Value, bool) {
	if name == "double" {
		return Method("double", func([]Value) ([]Value, error) { return One(2 * t.n) }), true
	}
	return t.n, name == "n"
}
func (t *thing) SetField(name string, v Value) error {
	n, err := Int(v, 0)
	t.n = n
	return err
}

// connected returns the package as the Icon system has it, at the other
// end of a connection from the one that serves it.
func connected(t *testing.T, p *Package) (*Package, *server) {
	t.Helper()
	asked, asking := io.Pipe()
	answering, answered := io.Pipe()
	s := newServer(p, asked, answered)
	go s.serve()
	t.Cleanup(func() { asking.Close() })
	far, err := ConnectOn(answering, asking)
	if err != nil {
		t.Fatal(err)
	}
	return far, s
}

// TestConnection passes values of every kind to a package at the other
// end of a connection and back, and uses an object of it.
func TestConnection(t *testing.T) {
	p, s := connected(t, &Package{
		Name: "test",
		Funcs: map[string]Func{
			"echo":  func(args []Value) ([]Value, error) { return args, nil },
			"thing": func(args []Value) ([]Value, error) { return One(&thing{n: 3}) },
			"bad":   func(args []Value) ([]Value, error) { return nil, Errorf(205, args[0], "invalid value") },
		},
		Keywords: map[string]Keyword{"k": {Get: func() ([]Value, error) { return Fail() }}},
	})
	huge, _ := new(big.Int).SetString("-123456789012345678901234567890", 10)
	values := []Value{nil, 3, -4, huge, 2.5, "a\x00b", Cset("abc"), []Value{1, []Value{"x"}}, Set{1, "one"},
		&Table{Default: 0, Keys: []Value{"k"}, Values: []Value{[]Value{}}},
		&Record{Name: "r", Fields: []string{"a", "b"}, Values: []Value{1, nil}}}
	got, err := p.Funcs["echo"](values)
	if err != nil || !reflect.DeepEqual(got, values) {
		t.Errorf("echo gave %v, %v", got, err)
	}
	if _, err := p.Funcs["bad"]([]Value{7}); !reflect.DeepEqual(err, &Error{Number: 205, Message: "invalid value", Offending: 7, HasValue: true}) {
		t.Errorf("an error came as %#v", err)
	}
	if got, err := p.Keywords["k"].Get(); len(got) != 0 || err != nil || p.Keywords["k"].Set != nil {
		t.Errorf("a keyword that fails gave %v, %v", got, err)
	}

	one, _ := p.Funcs["thing"](nil)
	o := one[0].(Object)
	if again, _ := p.Funcs["echo"]([]Value{o}); again[0] != o {
		t.Errorf("an object came back as another")
	}
	f, ok := Fields(o)
	if _, writes := Writes(o); !ok || writes || o.Type() != "thing" || o.Image() != "thing" {
		t.Fatalf("the object is a %s that has fields: %v, and can be written: %v", o.Type(), ok, writes)
	}
	if err := f.SetField("n", 21); err != nil {
		t.Error(err)
	}
	m, _ := f.Field("double")
	double, ok := Callable(m)
	if !ok {
		t.Fatalf("a method came as %#v", m)
	}
	if got, err := double(nil); err != nil || !reflect.DeepEqual(got, []Value{42}) {
		t.Errorf("the method gave %v, %v", got, err)
	}

	// The helper keeps an object while the program has it, and no longer.
	for range 100 {
		p.Funcs["thing"](nil)
	}
	one, o, f, m, double = nil, nil, nil, nil, nil
	for range 5 {
		runtime.GC()
		p.Funcs["echo"](nil)
	}
	if n := len(s.objs); n != 0 {
		t.Errorf("the helper still has %d objects that were dropped", n)
	}
}

// TestManifestFeatures checks that the features of a package, as
// "graphics", are in its manifest and come back from it.
func TestManifestFeatures(t *testing.T) {
	p := &Package{Name: "featured", Features: []string{"graphics", "X Windows"}}
	path := filepath.Join(t.TempDir(), "featured.ext")
	if err := os.WriteFile(path, []byte(Manifest(p, "featured-helper")), 0o644); err != nil {
		t.Fatal(err)
	}
	q, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(q.Features, p.Features) {
		t.Errorf("the features are %q, not %q", q.Features, p.Features)
	}
}
