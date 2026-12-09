//go:build js && wasm

// Package webworker is gocon in a Web Worker of a page in a browser:
// what cmd/goconweb is, for a command that has extensions to add.
//
// It does what it is asked by messages, which the worker's script hands
// to the function goconRequest, and answers with messages to the page
// (postMessage).  A request is an object with a type:
//
//	{type: "check", id, source}
//	    translate the program, and answer
//	    {type: "checked", id, ok, problems: [{line, message, warning}],
//	     u1, u2, need: [...], ms}
//	    where u1 and u2 are the program as ucode, if ok, and need is
//	    the names of the files it links that are not there
//
//	{type: "library", files: [{name, u1, u2}, ...]}
//	    have these files, translated, for programs to link from now on
//
//	{type: "run", u1, u2, args: [...], input, trace}
//	    run the program, with {type: "out", text} for what it writes as
//	    it writes it, and at its end
//	    {type: "done", status, error, line, traceback, ms}
//
// When it is ready for the first request it says {type: "ready"}.
//
// One request is done at a time.  A program that runs is not
// interrupted: the page ends the worker to stop one.
package webworker

import (
	"syscall/js"
	"time"

	"gocon/ext"
	"gocon/internal/sandbox"
	"gocon/internal/ucode"
)

// Post sends a message to the page.
func Post(message map[string]any) { js.Global().Call("postMessage", message) }

// out sends what a program writes to the page.
type out struct{}

func (out) Write(p []byte) (int, error) {
	Post(map[string]any{"type": "out", "text": string(p)})
	return len(p), nil
}

// Serve does what the page asks, and does not return.
//
// Extensions, if it is not nil, gives the extensions that a program
// has: it is called for each program that is checked or run, so that
// each has them anew.  Other, if it is not nil, is given at once each
// request that is neither to check nor to run, even while a program
// runs: it is called from JavaScript, and so must not wait.
func Serve(extensions func() []*ext.Package, other func(request js.Value)) {
	with := func() []*ext.Package {
		if extensions == nil {
			return nil
		}
		return extensions()
	}
	// The function only notes the request: a function that JavaScript
	// calls must not wait, and the work is done below.
	requests := make(chan js.Value, 1024)
	js.Global().Set("goconRequest", js.FuncOf(func(this js.Value, args []js.Value) any {
		switch args[0].Get("type").String() {
		case "check", "run", "library":
			requests <- args[0]
		default:
			if other != nil {
				other(args[0])
			}
		}
		return nil
	}))
	Post(map[string]any{"type": "ready"})
	library := sandbox.Library{}
	for r := range requests {
		start := time.Now()
		ms := func() float64 { return float64(time.Since(start).Microseconds()) / 1000 }
		switch r.Get("type").String() {
		case "library":
			files := r.Get("files")
			for i := range files.Length() {
				f := files.Index(i)
				name := f.Get("name").String()
				library[name] = ucode.File{Name: name + ".icn", U1: []byte(f.Get("u1").String()), U2: []byte(f.Get("u2").String())}
			}
		case "check":
			c := library.Check(r.Get("source").String(), with()...)
			need := make([]any, len(c.Need))
			for i, name := range c.Need {
				need[i] = name
			}
			problems := make([]any, len(c.Problems))
			for i, p := range c.Problems {
				problems[i] = map[string]any{"line": p.Line, "message": p.Message, "warning": p.Warning}
			}
			Post(map[string]any{
				"type": "checked", "id": r.Get("id"), "ok": c.OK, "problems": problems,
				"u1": c.U1, "u2": c.U2, "need": need, "ms": ms(),
			})
		case "run":
			var args []string
			for i := range r.Get("args").Length() {
				args = append(args, r.Get("args").Index(i).String())
			}
			end := sandbox.Run{
				U1: r.Get("u1").String(), U2: r.Get("u2").String(),
				Args: args, Input: r.Get("input").String(), Trace: r.Get("trace").Int(),
				Output: out{}, Errout: out{}, Extensions: with(), Library: library,
			}.Do()
			Post(map[string]any{
				"type": "done", "status": end.Status, "error": end.Error,
				"line": end.Line, "traceback": end.Traceback, "ms": ms(),
			})
		}
	}
}
