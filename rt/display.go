package rt

import (
	"fmt"
	"sort"
	"strings"
)

// A program that calls display or variable keeps the names and the
// variables of the procedures under way, each in a Frame; a program that
// calls neither has none of this.

// A Frame has the parameters, locals and statics of a call of a
// procedure.
type Frame struct {
	proc  string
	names []string
	vars  []*V
	from  FrameVars // has the names and the variables, if not nil
}

// frames has the calls under way in the current co-expression, the
// latest last.
var frames []*Frame

// Enter begins a call of the procedure proc, whose variables have the
// given names, which a space separates.
func Enter(proc, names string, vars ...*V) *Frame {
	f := &Frame{proc: proc, names: strings.Fields(names), vars: vars}
	frames = append(frames, f)
	return f
}

// Leave ends the call.  Out is for where the procedure suspends, since
// the call is then not under way, and In for where it is resumed.
func (f *Frame) Out() {
	// It is not the last if a run-time error ends a procedure that is
	// suspended.
	if n := len(frames); n > 0 && frames[n-1] == f {
		frames = frames[:n-1]
	}
}
func (f *Frame) Leave() { f.Out() }
func (f *Frame) In()    { frames = append(frames, f) }

// globals has the global variables by name, and used the names of the
// functions that the program mentions.
var (
	globals = map[string]*V{}
	used    []string
)

// Globals gives the global variables of the program, and Uses the
// functions it mentions; the names are separated by a space.
func Globals(names string, vars ...*V) {
	for i, name := range strings.Fields(names) {
		globals[name] = vars[i]
	}
}

func Uses(names string) { used = append(used, strings.Fields(names)...) }

// a variable that has a name
type namedVar struct {
	ref
	name string
}

// Named is the variable *p, which the program calls name.
func Named(p *V, name string) V { return varV(namedVar{ref{p}, name}) }

// Variable is variable(s): the variable called s, which is one of the
// current procedure, a global, or a keyword that can be assigned to.
// For a procedure, function or record constructor that the program does
// not assign to, it is the value.
func Variable(s V) (V, bool) {
	name := toStr(s)
	if len(frames) > 0 {
		f := frames[len(frames)-1]
		f.fill()
		for i, n := range f.names {
			if n == name {
				return Named(f.vars[i], name), true
			}
		}
	}
	if p, ok := globals[name]; ok {
		return Named(p, name), true
	}
	if p, ok := vars[name]; ok {
		return Named(p, name), true
	}
	// A procedure, function or record constructor that the program does
	// not assign to is no variable in the Go program: this is one that
	// has it, but assigning to it changes nothing else.
	if p, ok := current(name); ok {
		v := procV(p)
		return Named(&v, name), true
	}
	if p, ok := funcs[name]; ok {
		v := procV(p)
		return Named(&v, name), true
	}
	switch name {
	case "&subject":
		return SubjectVar, true
	case "&pos":
		return PosVar, true
	case "&random":
		return RandomVar, true
	case "&trace":
		return TraceVar, true
	}
	return Null, false
}

// Display is display(i, f): it writes to f the variables of the last i
// calls under way, which is all of them if i is null, and the globals.
func Display(i, f V) V {
	n := len(frames)
	if !i.IsNull() {
		n = min(max(toInt(i), 0), n)
	}
	put(toFile(f, Errout), []V{Str(displayed(n, curCo.image()+"\n\n"))}, "")
	return Null
}

// displayed returns what display writes of the last n calls under way,
// after head, which names the co-expression.
func displayed(n int, head string) string {
	var b strings.Builder
	b.WriteString(head)
	for k := len(frames) - 1; k >= len(frames)-n; k-- {
		fr := frames[k]
		fr.fill()
		fmt.Fprintf(&b, "%s local identifiers:\n", fr.proc)
		for j, name := range fr.names {
			fmt.Fprintf(&b, "   %s = %s\n", name, report(*fr.vars[j]))
		}
	}
	b.WriteString("\nglobal identifiers:\n")
	values := map[string]V{}
	for name, p := range globals {
		values[name] = *p
	}
	for name, p := range procs {
		values[name] = procV(p)
	}
	for name, t := range recordTypes {
		values[name] = Constructor(t)
	}
	for _, name := range used {
		if p, ok := funcs[name]; ok {
			values[name] = procV(p)
		}
	}
	for name, p := range vars {
		values[name] = *p
	}
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		fmt.Fprintf(&b, "   %s = %s\n", name, report(values[name]))
	}
	return b.String()
}

// report returns v as display and the message of a run-time error show
// it: like image, but with the elements of a list and the fields of a
// record, and only the start of a long string or cset.
func report(v V) string {
	switch v := Deref(v).val().(type) {
	case *List:
		var parts []string
		for i, e := range v.e {
			if len(v.e) > 6 && i == 3 {
				parts = append(parts, "...")
			}
			if len(v.e) <= 6 || i < 3 || i >= len(v.e)-3 {
				parts = append(parts, brief(e))
			}
		}
		return fmt.Sprintf("list_%d = [%s]", v.serial, strings.Join(parts, ","))
	case *Record:
		parts := make([]string, len(v.f))
		for i, e := range v.f {
			parts[i] = brief(e)
		}
		return fmt.Sprintf("record %s_%d(%s)", v.t.Name, v.serial, strings.Join(parts, ","))
	}
	return brief(v)
}

// brief is image, but with only the start of a long string or cset
// that is not a keyword's, and with an empty list shown as report shows
// it.
func brief(v V) string {
	switch v := Deref(v).val().(type) {
	case string:
		if len(v) > 16 {
			s := Image(Str(v[:16]))
			return s[:len(s)-1] + `..."`
		}
	case Cset:
		if img := imageCset(v); img[0] == '&' {
			return img // a keyword, such as &lcase, by its name
		}
		if s := v.members(); len(s) > 16 {
			img := imageCset(csetOf(s[:16]))
			return img[:len(img)-1] + "...'"
		}
	case *List:
		if len(v.e) == 0 {
			return fmt.Sprintf("list_%d = []", v.serial)
		}
	}
	return Image(Deref(v))
}
