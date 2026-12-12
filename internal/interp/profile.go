package interp

import (
	"cmp"
	"fmt"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"gocon/rt"
)

// Execution profiling, as in Icon 9.5: a program linked with "gocont -p",
// or while $ICONPROFILE was set, writes a profile to the file that
// $ICONPROFILE names when it runs.  For each line of the program that
// was reached, the profile has the number of times it was reached and
// the number of timer ticks while the program was there.
//
// A line is reached when a "line" instruction is carried out: Icon
// counts each of these on its own, and then each line once, so that is
// done here too.  Icon's timer counts the time the processor gives the
// program; this one counts every millisecond.

// profile is the profile under way, or nil.
var profile *profiler

type profiler struct {
	out    *os.File
	where  []bin          // what each "line" instruction has, by its pc
	latest atomic.Int64   // the pc of the last one carried out, or -1
	stop   chan struct{}  // (to the ticker)
	ticked sync.WaitGroup //
}

// A bin has what is counted of a "line" instruction.
type bin struct {
	file          string
	line          int
	visits, ticks int64
}

// startProfile begins a profile of p, if $ICONPROFILE names a file.
func startProfile(p *Program) {
	name := os.Getenv("ICONPROFILE")
	if name == "" {
		return
	}
	fmt.Fprintf(os.Stderr, "[profiling to $ICONPROFILE = %s]\n", name)
	out, err := os.Create(name)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error in startup code\n%s: cannot open for profiler output\n", name)
		os.Exit(1)
	}
	profile = &profiler{out: out, where: make([]bin, len(p.code)), stop: make(chan struct{})}
	profile.latest.Store(-1)
	profile.ticked.Add(1)
	go profile.tick()
	rt.AtExit(profile.finish)
}

// visit counts the "line" instruction at pc, of the line in the file.
func (p *profiler) visit(pc int, file string, line int) {
	b := &p.where[pc]
	b.file, b.line = file, line
	b.visits++
	p.latest.Store(int64(pc))
}

// tick gives each tick of the timer to the line that was last reached.
func (p *profiler) tick() {
	defer p.ticked.Done()
	t := time.NewTicker(time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-p.stop:
			return
		case <-t.C:
			if pc := p.latest.Load(); pc >= 0 {
				p.where[pc].ticks++
			}
		}
	}
}

// finish writes the profile: a line for each line of the program that
// was reached, file by file in the order of the code, and in the order
// of the lines in each.
func (p *profiler) finish() {
	close(p.stop)
	p.ticked.Wait()
	var reached []bin
	for _, b := range p.where {
		if b.visits > 0 {
			reached = append(reached, b)
		}
	}
	// the files in the order the code first reaches them
	order := map[string]int{}
	for _, b := range reached {
		if _, ok := order[b.file]; !ok {
			order[b.file] = len(order)
		}
	}
	slices.SortStableFunc(reached, func(a, b bin) int {
		return cmp.Or(cmp.Compare(order[a.file], order[b.file]), cmp.Compare(a.line, b.line))
	})
	// the instructions of one line together
	var lines []bin
	for _, b := range reached {
		if n := len(lines); n > 0 && lines[n-1].file == b.file && lines[n-1].line == b.line {
			lines[n-1].visits = max(lines[n-1].visits, b.visits)
			lines[n-1].ticks += b.ticks
			continue
		}
		lines = append(lines, b)
	}
	for _, b := range lines {
		fmt.Fprintf(p.out, "%5d %10d  %s %d\n", b.ticks, b.visits, b.file, b.line)
	}
	p.out.Close()
}
