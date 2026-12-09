package rt

import (
	"iter"
	"runtime"
	"testing"
	"time"
)

// forever is the expression of a co-expression that never runs out of
// results.  ended counts those that were left.
func forever(ended *int) func([]V) iter.Seq[V] {
	return func([]V) iter.Seq[V] {
		return func(yield func(V) bool) {
			defer func() { *ended++ }()
			for i := 1; yield(Int(i)); i++ {
			}
		}
	}
}

// A co-expression that the program drops before its last result is
// ended, and its goroutine with it.
func TestDroppedCoexpEnds(t *testing.T) {
	before := runtime.NumGoroutine()
	ended := 0
	const n = 20000
	for i := 0; i < n; i++ {
		c := Create(nil, forever(&ended))
		for want := 1; want <= 2; want++ {
			if v, ok := Activate(c); !ok || v.n != want {
				t.Fatalf("result %d of co-expression %d: %v %v", want, i, v.n, ok)
			}
		}
		if i%1000 == 999 {
			runtime.GC()
			time.Sleep(time.Millisecond) // the cleanups run beside this
		}
	}
	runtime.GC()
	time.Sleep(10 * time.Millisecond)
	reap()
	if left := runtime.NumGoroutine() - before; left > n/10 {
		t.Errorf("%d goroutines are left of %d co-expressions", left, n)
	}
	if ended < n*9/10 {
		t.Errorf("%d of %d expressions were left", ended, n)
	}
	t.Logf("%d goroutines left, %d expressions ended", runtime.NumGoroutine()-before, ended)
}

// One that the program still has is not ended, and neither is one that
// gets a handle again from &source.
func TestKeptCoexpGoesOn(t *testing.T) {
	ended := 0
	kept := Create(nil, forever(&ended))
	Activate(kept)
	// a co-expression whose results are &source: the one that activates it
	source := Create(nil, func([]V) iter.Seq[V] {
		return func(yield func(V) bool) {
			for yield(Source()) {
			}
		}
	})
	// inner activates source, so that source's activator is inner, then
	// waits to be activated again
	var again V
	func() {
		inner := Create(nil, func([]V) iter.Seq[V] {
			return func(yield func(V) bool) {
				Activate(source)
				for i := 1; yield(Int(i)); i++ {
				}
			}
		})
		Activate(inner)
	}()
	for i := 0; i < 5; i++ {
		runtime.GC()
		time.Sleep(time.Millisecond)
	}
	// inner has no handle now, but source can still name it
	source.coexp().activator.handleOf()
	again = coexpV(source.coexp().activator)
	reap()
	if v, ok := Activate(again); !ok || v.n != 2 {
		t.Errorf("the co-expression that &source named gave %v %v, not 2", v.n, ok)
	}
	if v, ok := Activate(kept); !ok || v.n != 2 {
		t.Errorf("the kept co-expression gave %v %v, not 2", v.n, ok)
	}
	if ended != 0 {
		t.Errorf("%d expressions were left", ended)
	}
}
