package ext

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"sync"
	"weak"
)

// Connect starts the helper that the command names, and returns its
// package: each function and keyword of it asks the helper, and waits
// for its answer.  The helper ends when this process does.
func Connect(command string, args ...string) (*Package, error) {
	cmd := exec.Command(command, args...)
	cmd.Stderr = os.Stderr
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	p, err := ConnectOn(out, in)
	if err != nil {
		return nil, fmt.Errorf("%s: %v", command, err)
	}
	return p, nil
}

// ConnectOn is Connect on a connection that is given: what the helper
// writes is read from in, and what it reads is written to out.
func ConnectOn(in io.Reader, out io.Writer) (*Package, error) {
	c := &client{c: conn{bufio.NewReader(in), bufio.NewWriter(out)}, known: map[uint64]*known{},
		lists: map[uint64]*List{}, listIDs: map[*List]uint64{}}
	msg, err := c.c.receive()
	if err != nil {
		return nil, fmt.Errorf("the helper did not say what it has: %v", err)
	}
	p := &Package{Funcs: map[string]Func{}, Keywords: map[string]Keyword{}}
	err = c.decoding(func() {
		d := c.decoder(msg)
		p.Name = d.string()
		for range d.count() {
			name := d.string()
			p.Funcs[name] = func(args []Value) ([]Value, error) {
				return c.ask('C', func(e *encoder) error {
					e.string(name)
					return e.values(args)
				})
			}
		}
		for range d.count() {
			name := d.string()
			k := Keyword{Get: func() ([]Value, error) {
				return c.ask('G', func(e *encoder) error { e.string(name); return nil })
			}}
			if d.byte() != 0 {
				k.Set = func(v Value) error {
					_, err := c.ask('S', func(e *encoder) error { e.string(name); return e.value(v, 0) })
					return err
				}
			}
			p.Keywords[name] = k
		}
	})
	return p, err
}

// one is the answer to what has a value or fails.  Where it is used
// there is nothing to return an error to, and an error is failure: the
// helper is lost, and the next call of a function says so.
func one(vs []Value, err error) (Value, bool) {
	if err != nil || len(vs) == 0 {
		return nil, false
	}
	return vs[0], true
}

// A client is the Icon system's end.  It has a remote for each Object
// of the helper that the program has: one remote for one Object, while
// the program has it, so that the program's values are the same value
// when the helper's are.  When the program has dropped a remote, the
// helper is told, with the next thing that is asked of it.
type client struct {
	mu      sync.Mutex // one thing is asked at a time
	c       conn
	known   map[uint64]*known
	dropped []uint64 // (under gone)
	gone    sync.Mutex
	broken  error // the helper is lost

	// the shared lists of the helper, which the program has
	lists   map[uint64]*List
	listIDs map[*List]uint64
}

type known struct {
	r     weak.Pointer[remote]
	given int // how often the helper has given the object
}

// A remote is an Object of the helper, as the program has it.
type remote struct {
	c   *client
	id  uint64
	can byte
	typ string
}

func (r *remote) Type() string { return r.typ }

func (r *remote) Image() string {
	v, _ := one(r.ask('I', nil))
	s, _ := v.(string)
	return s
}

func (r *remote) ask(what byte, more func(e *encoder) error) ([]Value, error) {
	return r.c.ask(what, func(e *encoder) error {
		e.uint(r.id)
		if more != nil {
			return more(e)
		}
		return nil
	})
}

func (r *remote) Field(name string) (Value, bool) {
	return one(r.ask('F', func(e *encoder) error { e.string(name); return nil }))
}

func (r *remote) SetField(name string, v Value) error {
	_, err := r.ask('A', func(e *encoder) error { e.string(name); return e.value(v, 0) })
	return err
}

func (r *remote) WriteString(s string) error {
	_, err := r.ask('W', func(e *encoder) error { e.string(s); return nil })
	return err
}

func (r *remote) ReadLine() (string, error) { return text(r.ask('R', nil)) }

func (r *remote) ReadString(n int) (string, error) {
	return text(r.ask('N', func(e *encoder) error { e.int(n); return nil }))
}

// text is what was read, or io.EOF if nothing was.
func text(vs []Value, err error) (string, error) {
	if err != nil {
		return "", err
	}
	if len(vs) == 0 {
		return "", io.EOF
	}
	s, _ := vs[0].(string)
	return s, nil
}

func (r *remote) Close() error {
	_, err := r.ask('X', nil)
	return err
}

// The abilities of an Object of the helper: see Fields and the others.
func (r *remote) able(can byte) bool { return r.can&can != 0 }

// shared is a shared list of the helper, as it comes: the first time,
// with its values, and it is then a List that whoever is given it has.
func (c *client) shared(d *decoder) *List {
	id := d.uint()
	if d.byte() != 0 {
		l := NewList(d.values()...)
		c.lists[id], c.listIDs[l] = l, id
	}
	l := c.lists[id]
	if l == nil {
		panic(malformed{})
	}
	return l
}

func (c *client) decoder(msg []byte) *decoder {
	return &decoder{b: msg, list: c.shared, object: func(d *decoder) Object {
		id, can, typ := d.uint(), d.byte(), d.string()
		k := c.known[id]
		if k == nil {
			k = &known{}
			c.known[id] = k
		}
		k.given++
		r := k.r.Value()
		if r == nil {
			r = &remote{c: c, id: id, can: can, typ: typ}
			k.r = weak.Make(r)
			runtime.AddCleanup(r, func(id uint64) {
				c.gone.Lock()
				c.dropped = append(c.dropped, id)
				c.gone.Unlock()
			}, id)
		}
		if can&canCall != 0 {
			// a method: the program has a procedure, which has the remote
			return &method{typ, func(args []Value) ([]Value, error) {
				return r.ask('M', func(e *encoder) error { return e.values(args) })
			}}
		}
		return r
	}}
}

// decoding does f, which reads a message, and returns an error if the
// message was not one.
func (c *client) decoding(f func()) (err error) {
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(malformed); !ok {
				panic(r)
			}
			c.broken = fmt.Errorf("an extension answered what could not be understood")
			err = c.broken
		}
	}()
	f()
	return nil
}

// ask asks one thing of the helper and returns its answer.
func (c *client) ask(what byte, more func(e *encoder) error) ([]Value, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.broken != nil {
		return nil, c.broken
	}
	c.drop()
	e := c.encoder()
	e.byte(what)
	if err := more(e); err != nil {
		return nil, err
	}
	msg, err := c.exchange(e.b)
	// before it answers, the helper may ask for shared lists, and change them
	for err == nil && len(msg) > 0 && (msg[0] == 'g' || msg[0] == 'p') {
		reply := c.encoder()
		reply.byte('v')
		failed := c.decoding(func() {
			d := c.decoder(msg[1:])
			l := c.lists[d.uint()]
			if l == nil {
				panic(malformed{})
			}
			if msg[0] == 'p' {
				l.Set(d.values())
				reply.uint(0)
			} else if reply.values(l.Get()) != nil {
				panic(malformed{})
			}
		})
		if failed != nil {
			return nil, failed
		}
		msg, err = c.exchange(reply.b)
	}
	if err != nil {
		return nil, err
	}
	var vs []Value
	var failure error
	err = c.decoding(func() {
		d := c.decoder(msg)
		switch d.byte() {
		case '=':
			vs = d.values()
		case '!':
			x := &Error{Number: d.int(), Message: d.string()}
			if x.HasValue = d.byte() != 0; x.HasValue {
				x.Offending = d.value()
			}
			failure = x
		default:
			panic(malformed{})
		}
	})
	if err != nil {
		return nil, err
	}
	return vs, failure
}

func (c *client) exchange(msg []byte) ([]byte, error) {
	err := c.c.send(msg)
	var answer []byte
	if err == nil {
		answer, err = c.c.receive()
	}
	if err != nil {
		c.broken = fmt.Errorf("an extension has ended, or cannot be reached: %v", err)
		return nil, c.broken
	}
	return answer, nil
}

// drop tells the helper of the objects that the program has dropped.
func (c *client) drop() {
	c.gone.Lock()
	dropped := c.dropped
	c.dropped = nil
	c.gone.Unlock()
	for _, id := range dropped {
		k := c.known[id]
		if k == nil || k.r.Value() != nil {
			continue // (the helper gave it again since, and the program has it)
		}
		delete(c.known, id)
		e := c.encoder()
		e.byte('D')
		e.uint(id)
		e.int(k.given)
		if _, err := c.exchange(e.b); err != nil {
			return
		}
	}
}

func (c *client) encoder() *encoder {
	return &encoder{list: func(e *encoder, l *List) error {
		id, ok := c.listIDs[l]
		if !ok {
			return fmt.Errorf("a list that is shared with one extension was given to another")
		}
		e.uint(id)
		e.byte(0)
		return nil
	}, object: func(e *encoder, o Object) error {
		r, ok := o.(*remote)
		if !ok || r.c != c {
			return fmt.Errorf("%s is not a value of the extension it was given to", o.Image())
		}
		e.uint(r.id)
		return nil
	}}
}

// Fields returns o as what has fields, if it has: an Object of a helper
// has them if it has them there.  Writes, Reads and Closes are the same
// for the other things an Object may be.
func Fields(o Object) (Fielder, bool) {
	if r, ok := o.(*remote); ok {
		return r, r.able(canField)
	}
	f, ok := o.(Fielder)
	return f, ok
}

func Writes(o Object) (Writer, bool) {
	if r, ok := o.(*remote); ok {
		return r, r.able(canWrite)
	}
	w, ok := o.(Writer)
	return w, ok
}

func Reads(o Object) (Reader, bool) {
	if r, ok := o.(*remote); ok {
		return r, r.able(canRead)
	}
	rd, ok := o.(Reader)
	return rd, ok
}

func Closes(o Object) (Closer, bool) {
	if r, ok := o.(*remote); ok {
		return r, r.able(canClose)
	}
	c, ok := o.(Closer)
	return c, ok
}
