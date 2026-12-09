package rt

import (
	"fmt"
	"iter"
)

// A Coexp is a co-expression: an expression whose results are asked for
// one at a time, with @.
//
// It is a Go iterator that is pulled.  The expression has its own
// copies of the local variables it uses, with the values they had when
// the co-expression was created; saved has those values, for ^c.
//
// What is not there: a co-expression cannot activate the one that
// activated it (&source, &main), and it shares &subject and &pos with
// the rest of the program.
type Coexp struct {
	serial int
	saved  []V
	make   func(locals []V) iter.Seq[V]
	next   func() (V, bool)
	count  int // the results it has produced
}

var ncoexps = 1 // &main is the first

// Create is "create e".  make returns the results of e, given the values
// of the local variables.
func Create(locals []V, make func(locals []V) iter.Seq[V]) V {
	ncoexps++
	return &Coexp{serial: ncoexps, saved: append([]V(nil), locals...), make: make}
}

func toCoexp(c V) *Coexp {
	x, ok := c.(*Coexp)
	if !ok {
		fail(118, "co-expression expected", c)
	}
	return x
}

// Activate is "@c": the next result of c.
func Activate(c V) (V, bool) {
	x := toCoexp(c)
	if x.next == nil {
		x.next, _ = iter.Pull(x.make(append([]V(nil), x.saved...)))
	}
	v, ok := x.next()
	if ok {
		x.count++
	}
	return Deref(v), ok
}

// Transmit is "v @ c".  The value is not passed on: a co-expression here
// only produces results.
func Transmit(v, c V) (V, bool) { return Activate(c) }

// Refresh is "^c": a co-expression as c was when it was created.
func Refresh(c V) V {
	x := toCoexp(c)
	return Create(x.saved, x.make)
}

func (c *Coexp) image() string { return fmt.Sprintf("co-expression_%d(%d)", c.serial, c.count) }
