package rt

import (
	"bufio"
	"bytes"
	"io"
	"runtime"
	"strings"
	"sync"
)

// This file is for a Go program that has an Icon program inside it, as
// gocon translated it to a package, and runs it as a part of itself and
// not as a process: gocon's own commands do so with the translator.

// Memory, if it is not nil, has files that are in memory and not on
// disk, by the names that open is given.  While it is set, a file that
// is opened to be read is taken from it if it is there, and every file
// that is written is put in it and not on disk.
var Memory map[string][]byte

// An Embedded is an Icon program that runs inside this process, and not
// as the whole of it: what it is given, and where what it writes goes.
type Embedded struct {
	Args   []string          // the arguments of its main procedure
	Files  map[string][]byte // what Memory is while it runs
	Output io.Writer         // where &output goes; each write of the program is passed on at once
	Errout io.Writer         // where &errout goes
	Input  io.Reader         // what &input reads; nothing, if it is nil

	// Error is the run-time error that ended the program, if one did.
	// Its message has by then been written to &errout.
	Error *Error

	done chan int // the status that the program ended with
}

// embedded is the program that is running embedded, or nil.
var embedded *Embedded

var embedding sync.Mutex // held while a program is embedded

// Run runs the program, and returns when it has ended: the status it
// ended with, as exit(i) or stop() or the end of main gives it, or 2
// after a run-time error.  Run is what runs the program: the function
// Main of a package that gocon made, or what has an interpreter carry
// it out, which must call rt.Run as Main does.
//
// The run-time system is then as it is when a program begins (see
// Fresh), for the next one.  It is one program's at a time, so a call
// of Run waits for one that is under way.
func (e *Embedded) Run(run func()) (status int) {
	embedding.Lock()
	defer embedding.Unlock()

	in, out, err := input.r, output.w, errout.w
	eager := output.eager
	defer func() {
		input.r, output.w, errout.w, output.eager = in, out, err, eager
	}()
	if e.Input == nil {
		e.Input = strings.NewReader("")
	}
	input.r = bufio.NewReader(e.Input)
	output.w, output.eager = bufio.NewWriter(e.Output), true
	errout.w = bufio.NewWriter(e.Errout)
	memory := Memory
	Memory = e.Files
	// what a translated program sets as it begins, for itself alone
	traces, dumps := Traces, Dumps
	e.done = make(chan int, 1)
	embedded = e

	// The program has a goroutine of its own, so that exit can end it
	// from wherever it is called, which may be in a co-expression.
	go func() {
		run()
		flushAll()
		e.done <- 0
	}()
	status = <-e.done

	for f := range openFiles {
		if f.f == nil {
			delete(openFiles, f) // a file in memory that the program left open
		}
	}
	Memory = memory
	Traces, Dumps = traces, dumps
	embedded = nil
	Fresh()
	return status
}

// Embed runs an Icon program inside this process.  Run is the function
// Main of the package that gocon made of it; args are the arguments
// that its main procedure is given; and files is what Memory is while
// it runs, so the program can be handed its input and its output can
// be taken from there.  Embed returns the status the program ended
// with and what it wrote to &output and &errout.
func Embed(run func(), args []string, files map[string][]byte) (status int, written []byte) {
	var text bytes.Buffer
	e := &Embedded{Args: args, Files: files, Output: &text, Errout: &text}
	status = e.Run(run)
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
// &current, &subject and &pos, &level, &random, &trace, &dump, &error,
// the last error, and where &collections and &time count from.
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
	Trace, Dump, Errors = Int(0), Int(0), Int(0)
	// &collections and &time count from here.  What the last program
	// left is collected now, and not at some time in the next.
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	collects, forced = 0, int(m.NumGC)
	started = cpuTime()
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
