package rt

import (
	"bufio"
	"bytes"
	"runtime"
	"sync"
	"time"
)

// This file is for a Go program that has an Icon program inside it, as
// gocon translated it to a package, and runs it as a part of itself and
// not as a process: gocon's own commands do so with Jcon's translator.

// Memory, if it is not nil, has files that are in memory and not on
// disk, by the names that open is given.  While it is set, a file that
// is opened to be read is taken from it if it is there, and every file
// that is written is put in it and not on disk.
var Memory map[string][]byte

// embedded is the program that Embed is running, or nil.
var embedded *embedding

var embedding1 sync.Mutex // held while a program is embedded

type embedding struct {
	args []string
	done chan int // the status that the program ended with
}

// Embed runs an Icon program inside this process.  Run is the function
// Main of the package that gocon made of it; args are the arguments
// that its main procedure is given; and files is what Memory is while
// it runs, so the program can be handed its input and its output can
// be taken from there.
//
// Embed returns when the program has ended: the status it ended with,
// as exit(i) or stop() or the end of main gives it, and what it wrote
// to &output and &errout.  The run-time system is then as it is when a
// program begins (see Fresh), for the next one.  A run-time error still
// ends the process.
//
// The run-time system is one program's at a time, so a call of Embed
// waits for one that is under way.
func Embed(run func(), args []string, files map[string][]byte) (status int, written []byte) {
	embedding1.Lock()
	defer embedding1.Unlock()
	var text bytes.Buffer
	out, err := output.w, errout.w
	output.w, errout.w = bufio.NewWriter(&text), bufio.NewWriter(&text)
	memory := Memory
	Memory = files
	embedded = &embedding{args: args, done: make(chan int, 1)}

	// The program has a goroutine of its own, so that exit can end it
	// from wherever it is called, which may be in a co-expression.
	go func() {
		run()
		embedded.done <- 0
	}()
	status = <-embedded.done

	flushAll()
	for f := range openFiles {
		if f.f == nil {
			delete(openFiles, f) // a file in memory that the program left open
		}
	}
	output.w, errout.w = out, err
	Memory = memory
	embedded = nil
	Fresh()
	return status, text.Bytes()
}

// leave ends the embedded program with the status code.  The goroutine
// that called exit ends here; those of the program that wait for it
// wait for ever, which is all that is left of the program.
func leave(code int) {
	flushAll()
	embedded.done <- code
	runtime.Goexit()
}

// Fresh makes the run-time system as it is when a program begins, as
// far as a program that ran before could have changed it: the numbers
// that the next list, table, set and co-expression get, &main and
// &current, &subject and &pos, &level, &random, the last error, and
// where &collections and &time count from.
// What a program told of itself is another matter: see Forget.
func Fresh() {
	nlists, ntables, nsets = 0, 0, 0
	ncoexps = 1
	mainCo.wake = make(chan struct{})
	mainCo.activator = mainCo
	mainCo.frames = nil
	mainCo.in, mainCo.inOK = Null, false
	curCo = mainCo
	Subject, Pos = "", 1
	Level = 0
	frames = nil
	Random = 0
	lastError = nil
	// &collections and &time count from here.  What the last program
	// left is collected now, and not at some time in the next.
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	collects, forced = 0, int(m.NumGC)
	started = time.Now()
}

// memWriter writes a file of Memory.
type memWriter struct{ name string }

func (w memWriter) Write(p []byte) (int, error) {
	Memory[w.name] = append(Memory[w.name], p...)
	return len(p), nil
}

// openMemory opens a file of Memory, if open(name, mode) means one.
func openMemory(name string, read, write, appending bool) (*File, bool) {
	f := &File{name: name}
	switch {
	case write:
		if !appending || Memory[name] == nil {
			Memory[name] = []byte{}
		}
		f.w = bufio.NewWriter(memWriter{name})
		openFiles[f] = true
	default:
		data, ok := Memory[name]
		if !ok {
			return nil, false
		}
		f.r = bufio.NewReader(bytes.NewReader(data))
	}
	return f, true
}
