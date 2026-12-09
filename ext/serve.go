package ext

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
)

// Serve is the main of a helper: it does for an Icon system, which has
// started this process, what the system asks of the package p, and
// returns when the system has gone.  The asking and the answers are on
// standard input and output, so the helper must write nothing else to
// standard output; Serve makes os.Stdout the standard error file, so
// that what the package prints goes there.
//
// If the command's argument is -manifest, Serve instead writes the
// manifest of the package to standard output, and returns: see
// Manifest.
func Serve(p *Package) {
	if len(os.Args) == 2 && os.Args[1] == "-manifest" {
		fmt.Print(Manifest(p, filepath.Base(os.Args[0])))
		return
	}
	in, out := os.Stdin, os.Stdout
	os.Stdout = os.Stderr
	if err := ServeOn(p, in, out); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", filepath.Base(os.Args[0]), err)
		os.Exit(1)
	}
}

// ServeOn is Serve on a connection that is given.
func ServeOn(p *Package, in io.Reader, out io.Writer) error {
	return newServer(p, in, out).serve()
}

func newServer(p *Package, in io.Reader, out io.Writer) *server {
	return &server{
		p:    p,
		c:    conn{bufio.NewReader(in), bufio.NewWriter(out)},
		ids:  map[Object]uint64{},
		objs: map[uint64]*held{},
	}
}

func (s *server) serve() error {
	p := s.p
	// what it has
	hello := s.encoder()
	hello.string(p.Name)
	hello.uint(uint64(len(p.Funcs)))
	for _, name := range names(p.Funcs) {
		hello.string(name)
	}
	hello.uint(uint64(len(p.Keywords)))
	for _, name := range names(p.Keywords) {
		hello.string(name)
		hello.byte(flag(p.Keywords[name].Set != nil))
	}
	if err := s.c.send(hello.b); err != nil {
		return err
	}
	for {
		msg, err := s.c.receive()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if err := s.c.send(s.answer(msg)); err != nil {
			return err
		}
	}
}

func flag(b bool) byte {
	if b {
		return 1
	}
	return 0
}

func names[T any](m map[string]T) []string {
	var names []string
	for name := range m {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// A server is the helper's end.  It knows each Object that the program
// has by a number, and keeps it until the program has dropped it as
// often as it was given it.
type server struct {
	p    *Package
	c    conn
	ids  map[Object]uint64
	objs map[uint64]*held
	last uint64
}

type held struct {
	o     Object
	given int
}

func (s *server) encoder() *encoder {
	return &encoder{object: func(e *encoder, o Object) error {
		id, ok := s.ids[o]
		if !ok {
			s.last++
			id = s.last
			s.ids[o] = id
			s.objs[id] = &held{o: o}
		}
		s.objs[id].given++
		e.uint(id)
		e.byte(abilities(o))
		if m, ok := o.(*method); ok {
			e.string(m.name) // (what a method is called, since its type says nothing)
		} else {
			e.string(o.Type())
		}
		return nil
	}}
}

func abilities(o Object) byte {
	var can byte
	if _, ok := o.(Fielder); ok {
		can |= canField
	}
	if _, ok := o.(Writer); ok {
		can |= canWrite
	}
	if _, ok := o.(Reader); ok {
		can |= canRead
	}
	if _, ok := o.(Closer); ok {
		can |= canClose
	}
	if _, ok := o.(*method); ok {
		can |= canCall
	}
	return can
}

// answer does what one message asks, and returns the answer.
func (s *server) answer(msg []byte) (reply []byte) {
	e := s.encoder()
	fail := func(err error) []byte {
		e := s.encoder()
		e.byte('!')
		x, ok := err.(*Error)
		if !ok {
			x = &Error{Number: 1000, Message: err.Error()}
		}
		e.int(x.Number)
		e.string(x.Message)
		e.byte(flag(x.HasValue))
		if x.HasValue && e.value(x.Offending, 0) != nil {
			e.byte('n')
		}
		return e.b
	}
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(malformed); !ok {
				panic(r)
			}
			reply = fail(fmt.Errorf("the extension %s was asked what it did not understand", s.p.Name))
		}
	}()
	d := &decoder{b: msg[1:]}
	d.object = func(d *decoder) Object {
		h := s.objs[d.uint()]
		if h == nil {
			panic(malformed{})
		}
		return h.o
	}
	object := func() Object { return d.object(d) }
	results := func(vs []Value, err error) []byte {
		if err != nil {
			return fail(err)
		}
		e.byte('=')
		if err := e.values(vs); err != nil {
			return fail(err)
		}
		return e.b
	}
	maybe := func(v Value, ok bool) []byte {
		if !ok {
			return results(nil, nil)
		}
		return results([]Value{v}, nil)
	}
	unable := func(o Object, what string) []byte {
		return fail(fmt.Errorf("%s cannot be %s", o.Image(), what))
	}

	switch msg[0] {
	case 'C':
		name := d.string()
		f, ok := s.p.Funcs[name]
		if !ok {
			return fail(fmt.Errorf("the extension %s has no function %s", s.p.Name, name))
		}
		return results(f(d.values()))
	case 'M':
		o := object()
		f, ok := Callable(o)
		if !ok {
			return unable(o, "called")
		}
		return results(f(d.values()))
	case 'G':
		name := d.string()
		k, ok := s.p.Keywords[name]
		if !ok {
			return fail(fmt.Errorf("the extension %s has no keyword &%s", s.p.Name, name))
		}
		return results(k.Get())
	case 'S':
		k := s.p.Keywords[d.string()]
		if k.Set == nil {
			return fail(&Error{Number: 111, Message: "variable expected"})
		}
		return results(nil, k.Set(d.value()))
	case 'F':
		o := object()
		if f, ok := o.(Fielder); ok {
			return maybe(f.Field(d.string()))
		}
		return maybe(nil, false)
	case 'A':
		o := object()
		if f, ok := o.(Fielder); ok {
			name := d.string()
			return results(nil, f.SetField(name, d.value()))
		}
		return unable(o, "assigned to")
	case 'W':
		o := object()
		if w, ok := o.(Writer); ok {
			return results(nil, w.WriteString(d.string()))
		}
		return unable(o, "written to")
	case 'R':
		o := object()
		if r, ok := o.(Reader); ok {
			return maybe(valued(r.ReadLine()))
		}
		return unable(o, "read")
	case 'N':
		o := object()
		if r, ok := o.(Reader); ok {
			return maybe(valued(r.ReadString(d.int())))
		}
		return unable(o, "read")
	case 'X':
		o := object()
		if c, ok := o.(Closer); ok {
			return results(nil, c.Close())
		}
		return results(nil, nil)
	case 'I':
		return results([]Value{object().Image()}, nil)
	case 'D':
		id := d.uint()
		if h := s.objs[id]; h != nil {
			if h.given -= d.int(); h.given <= 0 {
				delete(s.objs, id)
				delete(s.ids, h.o)
			}
		}
		return results(nil, nil)
	}
	panic(malformed{})
}

func valued(s string, ok bool) (Value, bool) { return s, ok }
