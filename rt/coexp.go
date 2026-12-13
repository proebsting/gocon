package rt

import (
	"fmt"
	"iter"
	"runtime"
	"sync"
	"sync/atomic"
	"weak"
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
// ends when the expression has no more results, or when the program has
// dropped the co-expression: see coHandle.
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
	note      any      // what an interpreter keeps with it (see SetNote)
	at        place    // where it is, while another runs (see translated.go)
	failedAt  place    // where it failed, for the trace of a later activation

	handle weak.Pointer[coHandle]
	idle   bool          // it waits to be activated for its next result
	orphan bool          // it was found dropped when it was not idle
	dying  bool          // it is being ended
	gone   chan struct{} // its goroutine says here that it has ended
}

// A coHandle is what a value that is a co-expression points to: the
// program has the handle, and the goroutine has only the Coexp.
//
// A goroutine that waits is never collected, nor is what it refers to,
// so a co-expression that the program dropped before its last result
// would stay for ever.  But its handle is collected, and Go then calls a
// cleanup, which puts the Coexp on the list of the dropped.  The cleanup
// runs beside the program, so it does no more than that.  The program
// itself ends those on the list when it next makes or activates a
// co-expression (reap): it wakes each one's goroutine, which leaves its
// expression as a break leaves a loop, and waits until it has.
//
// Go collects when the heap has grown, and a goroutine that waits is
// not much heap, so the program also asks for a collection when it has
// twice the goroutines that were left the last time (running, and
// limit).
//
// Only a co-expression that waits to be activated is ended.  One that
// waits for a co-expression that it activated may yet go on, and may get
// a handle again from &running or &source; it is looked at again when it
// has its next result.  Co-expressions whose variables refer to one
// another in a circle are never found dropped: each goroutine keeps the
// handle of the next.
type coHandle struct{ c *Coexp }

var (
	dropMu  sync.Mutex
	dropped []*Coexp
	drops   atomic.Bool // there may be some

	running = 0        // the goroutines of co-expressions
	limit   = minLimit // a collection is asked for when there are more
)

const minLimit = 10000

func drop(c *Coexp) {
	dropMu.Lock()
	dropped = append(dropped, c)
	dropMu.Unlock()
	drops.Store(true)
}

// handleOf returns the handle of c, which is a new one if the program
// had dropped the last.
func (c *Coexp) handleOf() *coHandle {
	if h := c.handle.Value(); h != nil {
		return h
	}
	h := &coHandle{c}
	c.handle = weak.Make(h)
	c.orphan = false
	runtime.AddCleanup(h, drop, c)
	return h
}

// reap ends the co-expressions that the program has dropped.
func reap() {
	if !drops.Load() {
		return
	}
	dropMu.Lock()
	list := dropped
	dropped = nil
	drops.Store(false)
	dropMu.Unlock()
	for _, c := range list {
		switch {
		case c.handle.Value() != nil, !c.started, c.done:
			// it has a handle again, or it has no goroutine
		case !c.idle:
			c.orphan = true
		default:
			c.end()
		}
	}
	limit = max(minLimit, 2*running)
}

// end ends the goroutine of c, which is idle.  What its expression does
// as it is left (it ends its calls and its scanning) is kept from the
// program: &subject, &pos and &level are as they were.
func (c *Coexp) end() {
	subject, pos, level, mine, at := Subject, Pos, Level, frames, here()
	frames = c.frames
	c.dying, c.gone = true, make(chan struct{})
	c.wake <- struct{}{}
	<-c.gone
	c.frames, c.saved, c.make = nil, nil, nil
	Subject, Pos, Level, frames = subject, pos, level, mine
	at.enter()
}

// MainCo is &main, the co-expression that is the program.
var (
	mainCo = &Coexp{serial: 1, count: 1, started: true, wake: make(chan struct{})}
	MainCo = coexpV(mainCo)
)

var curCo = mainCo

func init() { mainCo.activator = mainCo }

var ncoexps = 1 // &main is the first

// Current is &running, and Source is &source.
func Current() V { return coexpV(curCo) }
func Source() V  { return coexpV(curCo.activator) }

// Create is "create e".  make returns the results of e, given the values
// of the local variables.
func Create(locals []V, make func(locals []V) iter.Seq[V]) V {
	reap()
	ncoexps++
	// (it begins where it is created, in the procedure that creates it)
	return coexpV(&Coexp{serial: ncoexps, saved: append([]V(nil), locals...), make: make, at: here()})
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
	c.at = here()
	t.at.enter()
	curCo = t
	if t.started {
		t.wake <- struct{}{}
		return
	}
	t.started = true
	t.wake = make(chan struct{})
	if running++; running > limit {
		limit = 2 * running // (until reap finds what this leaves)
		runtime.GC()
	}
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
		running--
		if c.dying {
			c.done = true
			close(c.gone)
		}
	}()
	for v := range c.make(append([]V(nil), c.saved...)) {
		c.count++
		// (this before control goes: another goroutine runs after that)
		c.idle = true
		if c.orphan && c.handle.Value() == nil {
			drop(c)
		}
		if Traces && tracing() {
			traceHere(Level, procNow.Name+"; "+c.name()+" returned "+TraceImage(v)+" to "+c.activator.name())
		}
		c.hand(c.activator, Deref(v), true)
		<-c.wake // what it is handed now is dropped: it goes on for its next result
		if c.dying {
			return
		}
		c.idle = false
	}
	c.done = true
	c.failedAt = here()
	if Traces && tracing() {
		traceHere(Level, procNow.Name+"; "+c.name()+" failed to "+c.activator.name())
	}
	c.hand(c.activator, Null, false)
}

// Activate is "@c": control goes to c, and the result is what comes back,
// which is the next result of c if c does not itself use @.
func Activate(c V) (V, bool) { return Transmit(Null, c) }

// Transmit is "v @ c".  If c waits in an activation of its own, v is the
// result of that; otherwise v is dropped.
func Transmit(v, c V) (V, bool) {
	reap()
	t, self := toCoexp(c), curCo
	if Traces && tracing() {
		traceHere(Level, procNow.Name+"; "+self.name()+" : "+TraceImage(v)+" @ "+t.name())
	}
	if t == self {
		return Deref(v), true
	}
	t.activator = self
	if t.done {
		// it fails again, which is traced as its failure was
		if f := t.failedAt; Traces && tracing() {
			TraceAt(f.proc.File, f.line, Level, f.proc.Name+"; "+t.name()+" failed to "+self.name())
		}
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

// name is the image of c less the count of its results, as a trace
// message names it.
func (c *Coexp) name() string { return fmt.Sprintf("co-expression_%d", c.serial) }

func (c *Coexp) image() string { return fmt.Sprintf("co-expression_%d(%d)", c.serial, c.count) }
