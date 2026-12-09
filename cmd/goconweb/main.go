//go:build js && wasm

// Goconweb is gocon for a page in a browser: the translator and the
// interpreter as WebAssembly, to run in a Web Worker (see web).
//
//	GOOS=js GOARCH=wasm go build -o web/gocon.wasm ./cmd/goconweb
//
// It does what it is asked by messages, which the worker's script hands
// to the function goconRequest, and answers with messages to the page
// (postMessage).  A request is an object with a type:
//
//	{type: "check", id, source}
//	    translate the program, and answer
//	    {type: "checked", id, ok, problems: [{line, message, warning}],
//	     u1, u2, ms}
//	    where u1 and u2 are the program as ucode, if ok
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
package main

import (
	"syscall/js"
	"time"

	"gocon/internal/sandbox"
)

func post(message map[string]any) { js.Global().Call("postMessage", message) }

// out sends what a program writes to the page.
type out struct{}

func (out) Write(p []byte) (int, error) {
	post(map[string]any{"type": "out", "text": string(p)})
	return len(p), nil
}

func main() {
	// The function only notes the request: a function that JavaScript
	// calls must not wait, and the work is done here, in main.
	requests := make(chan js.Value, 1024)
	js.Global().Set("goconRequest", js.FuncOf(func(this js.Value, args []js.Value) any {
		requests <- args[0]
		return nil
	}))
	post(map[string]any{"type": "ready"})
	for r := range requests {
		start := time.Now()
		ms := func() float64 { return float64(time.Since(start).Microseconds()) / 1000 }
		switch r.Get("type").String() {
		case "check":
			c := sandbox.Check(r.Get("source").String())
			problems := make([]any, len(c.Problems))
			for i, p := range c.Problems {
				problems[i] = map[string]any{"line": p.Line, "message": p.Message, "warning": p.Warning}
			}
			post(map[string]any{
				"type": "checked", "id": r.Get("id"), "ok": c.OK, "problems": problems,
				"u1": c.U1, "u2": c.U2, "ms": ms(),
			})
		case "run":
			var args []string
			for i := range r.Get("args").Length() {
				args = append(args, r.Get("args").Index(i).String())
			}
			end := sandbox.Run{
				U1: r.Get("u1").String(), U2: r.Get("u2").String(),
				Args: args, Input: r.Get("input").String(), Trace: r.Get("trace").Int(),
				Output: out{}, Errout: out{},
			}.Do()
			post(map[string]any{
				"type": "done", "status": end.Status, "error": end.Error,
				"line": end.Line, "traceback": end.Traceback, "ms": ms(),
			})
		}
	}
}
