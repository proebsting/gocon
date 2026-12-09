package ext

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
)

// This file is the form of what passes between an Icon system and a
// helper.  A message is its length and then its bytes; the first byte
// says what it is.  The Icon system asks and the helper answers, one
// message for one, and the helper says nothing unasked but for the
// first message, which says what it has (hello).
//
// What is asked:
//
//	call     C name n value...      a function
//	invoke   M object n value...    a method (an object that is callable)
//	get      G name                 a keyword
//	set      S name value           a keyword := value
//	field    F object name          x.name
//	setfield A object name value    x.name := value
//	write    W object string        write(x, s)
//	read     R object               read(x)
//	reads    N object n             reads(x, n)
//	close    X object               close(x)
//	image    I object               image(x)
//	drop     D object n             the program no longer has the object,
//	                                which it was given n times
//
// What is answered:
//
//	results  = n value...           (none is failure)
//	error    ! number message has value
//
// An integer is a varint, a string its length and its bytes, and a
// value a byte that says what kind it is, and the value:
//
//	n            null
//	i varint     an integer
//	b string     a large integer, in decimal
//	r 8 bytes    a real
//	s string     a string
//	c string     a cset
//	l n value...                        a list
//	e n value...                        a set
//	t value n (value value)...          a table: its default, and its pairs
//	d string n string... value...       a record: its type and field names
//	o id flags string                   an object: what the helper knows it
//	                                    by, what it can do, and its type
//
//	L id first [n value...]             a shared list (List): what the
//	                                    helper knows it by, and its values
//	                                    the first time it is sent
//
// An object goes to the helper as its id alone (o id), and a shared
// list as L id 0.
//
// While it does what it was asked, the helper may ask for a shared
// list, or change one, any number of times before it answers:
//
//	getlist  g id                   answered with: v n value...
//	setlist  p id n value...        answered with: v 0

const (
	canField = 1 << iota
	canWrite
	canRead
	canClose
	canCall
)

type conn struct {
	r *bufio.Reader
	w *bufio.Writer
}

func (c *conn) send(msg []byte) error {
	var n [binary.MaxVarintLen64]byte
	c.w.Write(n[:binary.PutUvarint(n[:], uint64(len(msg)))])
	c.w.Write(msg)
	return c.w.Flush()
}

func (c *conn) receive() ([]byte, error) {
	n, err := binary.ReadUvarint(c.r)
	if err != nil {
		return nil, err
	}
	msg := make([]byte, n)
	_, err = io.ReadFull(c.r, msg)
	return msg, err
}

// An encoder writes a message.  Object is how an Object is written: it
// differs at the two ends.
type encoder struct {
	b      []byte
	object func(e *encoder, o Object) error
	list   func(e *encoder, l *List) error
}

func (e *encoder) byte(b byte)   { e.b = append(e.b, b) }
func (e *encoder) uint(n uint64) { e.b = binary.AppendUvarint(e.b, n) }
func (e *encoder) int(n int)     { e.b = binary.AppendVarint(e.b, int64(n)) }
func (e *encoder) string(s string) {
	e.uint(uint64(len(s)))
	e.b = append(e.b, s...)
}

func (e *encoder) values(vs []Value) error {
	e.uint(uint64(len(vs)))
	for _, v := range vs {
		if err := e.value(v, 0); err != nil {
			return err
		}
	}
	return nil
}

func (e *encoder) value(v Value, depth int) error {
	if depth > 100 {
		return errors.New("a structure is too deep, or has itself in it, to pass to or from an extension")
	}
	switch x := v.(type) {
	case nil:
		e.byte('n')
	case int:
		e.byte('i')
		e.int(x)
	case *big.Int:
		e.byte('b')
		e.string(x.String())
	case float64:
		e.byte('r')
		e.b = binary.LittleEndian.AppendUint64(e.b, math.Float64bits(x))
	case string:
		e.byte('s')
		e.string(x)
	case Cset:
		e.byte('c')
		e.string(string(x))
	case []Value:
		e.byte('l')
		e.uint(uint64(len(x)))
		for _, m := range x {
			if err := e.value(m, depth+1); err != nil {
				return err
			}
		}
	case Set:
		e.byte('e')
		e.uint(uint64(len(x)))
		for _, m := range x {
			if err := e.value(m, depth+1); err != nil {
				return err
			}
		}
	case *Table:
		e.byte('t')
		if err := e.value(x.Default, depth+1); err != nil {
			return err
		}
		e.uint(uint64(len(x.Keys)))
		for i := range x.Keys {
			if err := e.value(x.Keys[i], depth+1); err != nil {
				return err
			}
			if err := e.value(x.Values[i], depth+1); err != nil {
				return err
			}
		}
	case *Record:
		e.byte('d')
		e.string(x.Name)
		e.uint(uint64(len(x.Fields)))
		for _, f := range x.Fields {
			e.string(f)
		}
		for i := range x.Fields {
			if err := e.value(x.Values[i], depth+1); err != nil {
				return err
			}
		}
	case *List:
		e.byte('L')
		return e.list(e, x)
	case Object:
		e.byte('o')
		return e.object(e, x)
	default:
		return fmt.Errorf("%T is not an Icon value", v)
	}
	return nil
}

// A decoder reads a message.  It panics with a malformed if the message
// is not one, since then the two ends have lost each other.
type decoder struct {
	b      []byte
	object func(d *decoder) Object
	list   func(d *decoder) *List
}

type malformed struct{}

func (d *decoder) byte() byte {
	if len(d.b) == 0 {
		panic(malformed{})
	}
	b := d.b[0]
	d.b = d.b[1:]
	return b
}

func (d *decoder) uint() uint64 {
	n, k := binary.Uvarint(d.b)
	if k <= 0 {
		panic(malformed{})
	}
	d.b = d.b[k:]
	return n
}

func (d *decoder) int() int {
	n, k := binary.Varint(d.b)
	if k <= 0 {
		panic(malformed{})
	}
	d.b = d.b[k:]
	return int(n)
}

func (d *decoder) string() string {
	n := d.uint()
	if n > uint64(len(d.b)) {
		panic(malformed{})
	}
	s := string(d.b[:n])
	d.b = d.b[n:]
	return s
}

func (d *decoder) count() int {
	n := d.uint()
	if n > uint64(len(d.b)) { // (each thing counted is a byte at least)
		panic(malformed{})
	}
	return int(n)
}

func (d *decoder) values() []Value {
	vs := make([]Value, d.count())
	for i := range vs {
		vs[i] = d.value()
	}
	return vs
}

func (d *decoder) value() Value {
	switch d.byte() {
	case 'n':
		return nil
	case 'i':
		return d.int()
	case 'b':
		n, ok := new(big.Int).SetString(d.string(), 10)
		if !ok {
			panic(malformed{})
		}
		return n
	case 'r':
		if len(d.b) < 8 {
			panic(malformed{})
		}
		f := math.Float64frombits(binary.LittleEndian.Uint64(d.b))
		d.b = d.b[8:]
		return f
	case 's':
		return d.string()
	case 'c':
		return Cset(d.string())
	case 'l':
		return d.values()
	case 'e':
		return Set(d.values())
	case 't':
		t := &Table{Default: d.value()}
		n := d.count()
		for range n {
			t.Keys = append(t.Keys, d.value())
			t.Values = append(t.Values, d.value())
		}
		return t
	case 'd':
		r := &Record{Name: d.string()}
		n := d.count()
		for range n {
			r.Fields = append(r.Fields, d.string())
		}
		for range n {
			r.Values = append(r.Values, d.value())
		}
		return r
	case 'o':
		return d.object(d)
	case 'L':
		return d.list(d)
	}
	panic(malformed{})
}
