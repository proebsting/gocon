package fastwalk

import (
	"fmt"
	"slices"
	"strings"

	"gocon/internal/frontend/ast"
	"gocon/rt"
)

// The traceback of a run-time error, as Icon's interpreter writes it:
// the calls under way, the oldest first, each with the values its
// parameters have now and the line it was called from, and then the
// operation that went wrong, with its operands.

// traceback returns the traceback of an error in f, in the operation at
// at, which show shows; operation says whether the operation is shown.
func (f *frame) traceback(at *ast.Coord, show func() string, operation bool) string {
	var lines []string
	for g := f; g != nil; g = g.caller {
		line := g.image()
		if g.caller != nil && g.at != nil {
			line += fmt.Sprintf(" from line %d in %s", g.at.Line, g.at.File)
		}
		lines = append(lines, line)
	}
	slices.Reverse(lines)
	if operation && show != nil {
		lines = append(lines, fmt.Sprintf("%s from line %d in %s", show(), at.Line, at.File))
	}
	return "\nTraceback:\n" + strings.Join(lines, "\n")
}

// image returns the call as text: the procedure and the values of its
// parameters.
func (f *frame) image() string {
	args := make([]string, f.p.nparams)
	for i := range args {
		args[i] = rt.TraceImage(f.vars[i])
	}
	return f.p.name + "(" + strings.Join(args, ",") + ")"
}

// ---- &trace

// tracing reports whether &trace is not zero, and if so counts it down:
// the caller then writes a line with trace.  (This is as gocon's other
// interpreters do it.)
func tracing() bool {
	n, _ := rt.AsInt(rt.Trace)
	if n == 0 {
		return false
	}
	rt.Trace = rt.Int(n - 1)
	return true
}

// trace writes a line for &trace: where the program is, a bar for each
// of the level calls under way, and what happened.
func trace(level int, at *ast.Coord, what string) {
	rt.Flush(rt.Output) // so that what the program wrote before is before
	file, line := "", 0
	if at != nil {
		file, line = at.File, at.Line
	}
	if len(file) > 13 {
		file = file[len(file)-13:]
	}
	rt.Write(rt.Errout, rt.Str(fmt.Sprintf("%-13s: %4d  %s%s", file, line, strings.Repeat("| ", level), what)))
}

// coName returns the name of the co-expression c, which is its image
// less the count of its results.
func coName(c rt.V) string {
	name, _, _ := strings.Cut(rt.Image(c), "(")
	return name
}

// failedAt has where each co-expression failed for the last time, if
// &trace was on then: one that is activated after that fails without
// running, and Icon traces that failure as it traced the last.
var failedAt = map[int]coFailure{}

type coFailure struct {
	at   *ast.Coord
	proc string
}

// serial returns the serial number of the co-expression c.
func serial(c rt.V) int {
	n, _ := rt.Serial(c)
	i, _ := rt.AsInt(n)
	return i
}
