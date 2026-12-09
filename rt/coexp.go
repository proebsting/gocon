package rt

import (
	"fmt"
	"iter"
)

// A Coexp is a co-expression: an expression that is evaluated apart from
// the rest of the program, which it trades control with by @.
//
// Each is a goroutine, of which only one runs: the curCo one hands
// control to another and waits to be handed it back.  The expression has
// its own copies of the local variables it uses, with the values they had
// when the co-expression was created; saved has those values, for ^c.
//
// It shares &subject and &pos with the rest of the program.
//
// A goroutine is started when a co-expression is first activated, and
// ends when the expression has no more results.  If the program drops a
// co-expression before that, the goroutine waits on wake for ever: Go
// collects neither it nor what its stack refers to, so that storage is
// lost until the program ends.  This is a leak that Icon does not have.
// To mend it would take something that tells a waiting goroutine to
// end when its Coexp is no longer reachable.
type Coexp struct {
	serial    int
	saved     []V
	make      func(locals []V) iter.Seq[V]
	count     int           // the results it has produced
	wake      chan struct{} // it waits here for control
	started   bool
	done      bool     // it has no more results
	activator *Coexp   // the last to activate it: &source
	frames    []*Frame // its calls under way, while another runs
	in        V        // what it is handed with control,
	inOK      bool     // or false if an activation of its failed
}

// MainCo is &main, the co-expression that is the program.
var (
	mainCo = &Coexp{serial: 1, count: 1, started: true, wake: make(chan struct{})}
	MainCo = coexpV(mainCo)
)

var curCo = mainCo

func init() { mainCo.activator = mainCo }

var ncoexps = 1 // &main is the first

// Current is &current, and Source is &source.
func Current() V { return coexpV(curCo) }
func Source() V  { return coexpV(curCo.activator) }

// Create is "create e".  make returns the results of e, given the values
// of the local variables.
func Create(locals []V, make func(locals []V) iter.Seq[V]) V {
	ncoexps++
	return coexpV(&Coexp{serial: ncoexps, saved: append([]V(nil), locals...), make: make})
}

func toCoexp(c V) *Coexp {
	if c.k != kCoexp {
		fail(118, "co-expression expected", c)
	}
	return c.coexp()
}

// hand gives control to t, with the value v or the failure of an
// activation.  It does not wait to get control back.  &level stays as it
// is, as in Icon 9: it counts the calls under way in all co-expressions.
func (c *Coexp) hand(t *Coexp, v V, ok bool) {
	t.in, t.inOK = v, ok
	c.frames, frames = frames, t.frames
	curCo = t
	if t.started {
		t.wake <- struct{}{}
		return
	}
	t.started = true
	t.wake = make(chan struct{})
	go t.run()
}

// run evaluates the expression.  Each result goes to the co-expression
// that last activated this one, and so does the failure that follows the
// last result.
func (c *Coexp) run() {
	defer func() {
		if r := recover(); r != nil {
			die(r)
		}
	}()
	for v := range c.make(append([]V(nil), c.saved...)) {
		c.count++
		c.hand(c.activator, Deref(v), true)
		<-c.wake // what it is handed now is dropped: it goes on for its next result
	}
	c.done = true
	c.hand(c.activator, Null, false)
}

// Activate is "@c": control goes to c, and the result is what comes back,
// which is the next result of c if c does not itself use @.
func Activate(c V) (V, bool) { return Transmit(Null, c) }

// Transmit is "v @ c".  If c waits in an activation of its own, v is the
// result of that; otherwise v is dropped.
func Transmit(v, c V) (V, bool) {
	t, self := toCoexp(c), curCo
	if t == self {
		return Deref(v), true
	}
	t.activator = self
	if t.done {
		return Null, false
	}
	self.hand(t, Deref(v), true)
	<-self.wake
	return self.in, self.inOK
}

// Refresh is "^c": a co-expression as c was when it was created.
func Refresh(c V) V {
	x := toCoexp(c)
	if x == mainCo {
		failBare(215, "attempt to refresh &main")
	}
	return Create(x.saved, x.make)
}

func (c *Coexp) image() string { return fmt.Sprintf("co-expression_%d(%d)", c.serial, c.count) }
