package goconx

import (
	"fmt"
	"iter"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gocon/ext"
	"gocon/internal/ucode"
	"gocon/rt"
)

// A Program is an Icon program that is ready to run.
type Program struct {
	code    []instr
	consts  []rt.V
	globals []rt.V
	names   []string // of the globals
	main    *procedure

	tab, move, name *rt.Proc // the functions, which are called apart

	before *rt.Told // what the run-time system had been told of before this program

	// Undeclared has a line, as Icon's linker writes it, for each
	// identifier that no file declares and that is not a function: it is
	// a local variable of the procedure it is in.
	Undeclared []string
}

// A procedure is a procedure of the program.
type procedure struct {
	name    string
	nparams int
	varargs bool     // the last parameter takes all the arguments that are left
	nvars   int      // the parameters and the locals that are not static
	names   []string // of those, and then of the statics
	statics []rt.V
	entry   int  // where its code is
	started bool // its initial clause has been entered
	value   rt.V // the procedure as a value
}

// The code begins with what calls the main procedure, and what calls a
// procedure for the run-time system: see Program.Run and Program.call.
const (
	bootMain = 0
	bootCall = 4
)

var boot = []instr{
	bootMain: {op: opMark, n: 3},
	{op: opInvoke, n: 1},
	{op: opQuit},
	{op: opQuit},
	bootCall: {op: opMark, n: 8},
	{op: opInvokeAll},
	{op: opCoret},
	{op: opEfail},
	{op: opCofail},
}

// constKeywords are the keywords that are the same value all through.
var constKeywords = map[string]rt.V{
	"null": rt.Null, "digits": rt.Digits, "lcase": rt.Lcase, "ucase": rt.Ucase, "letters": rt.Letters,
	"ascii": rt.Ascii, "cset": rt.AllChars, "e": rt.E, "pi": rt.Pi, "phi": rt.Phi,
	"input": rt.Input, "output": rt.Output, "errout": rt.Errout, "main": rt.MainCo, "version": rt.Version,
	"lpress": rt.Int(-1), "mpress": rt.Int(-2), "rpress": rt.Int(-3), "lrelease": rt.Int(-4),
	"mrelease": rt.Int(-5), "rrelease": rt.Int(-6), "ldrag": rt.Int(-7), "mdrag": rt.Int(-8),
	"rdrag": rt.Int(-9), "resize": rt.Int(-10),
}

// Link makes a program that can be run of the ucode of its files, the
// main file first.  Name is what &progname is to be.
//
// The program has the extensions with, those that its files link (a
// file that is the manifest of one: see ucode.Linked), and those of the
// Icon system (ext.System).  Where two have the same name, the first of
// them in that order is the one.
func Link(name string, files []ucode.File, with ...*ext.Package) (*Program, error) {
	rt.SetProgname(rt.Str(name))
	var units []*unit
	manifests := ext.System()
	for i := len(files) - 1; i >= 0; i-- {
		if f := files[i]; f.IsExtension() {
			manifests = append([]string{f.Name}, manifests...)
		}
	}
	for _, f := range files {
		if f.IsExtension() {
			continue
		}
		u, err := read(f.Name, f.U1, f.U2)
		if err != nil {
			return nil, err
		}
		units = append(units, u)
	}
	have := map[string]bool{}
	for _, p := range with {
		have[p.Name] = true
	}
	for _, path := range manifests {
		if _, err := os.Stat(path); err != nil {
			// not where it was when the program was linked
			name := strings.TrimSuffix(filepath.Base(path), ".ext")
			if found := ext.Find(name, ext.Dirs()); found != "" {
				path = found
			}
		}
		p, err := ext.Load(path)
		if err != nil {
			return nil, err
		}
		if !have[p.Name] {
			have[p.Name] = true
			with = append(with, p)
		}
	}
	return link(units, with)
}

// link makes one program of the units: it gives each global variable a
// place, finds what each name in a procedure means, and puts the code of
// all the procedures in one slice, with a place in it for each label.
func link(units []*unit, extensions []*ext.Package) (*Program, error) {
	p := &Program{code: append([]instr(nil), boot...)}
	p.before = rt.Forget()
	for _, x := range extensions {
		if err := rt.Use(x); err != nil {
			rt.Recall(p.before)
			return nil, err
		}
	}
	p.tab, _ = rt.Callee(rt.Func("tab"), 1)
	p.move, _ = rt.Callee(rt.Func("move"), 1)
	p.name, _ = rt.Callee(rt.Func("name"), 1)

	// the globals
	index := map[string]int{}
	declared := map[string]string{} // the file that makes a name a procedure or a record
	var names []string
	global := func(name string) int {
		i, ok := index[name]
		if !ok {
			i = len(p.globals)
			index[name] = i
			p.globals = append(p.globals, rt.Null)
			names = append(names, name)
		}
		return i
	}
	arity := map[string]int{}
	for _, u := range units {
		for _, g := range u.globals {
			global(g.name)
			if g.flags&(isProc|isRecord) != 0 {
				if was := declared[g.name]; was != "" {
					return nil, fmt.Errorf("%s: %q: inconsistent redeclaration (it is also declared in %s)", u.name, g.name, was)
				}
				declared[g.name] = u.name
				arity[g.name] = g.nargs
			}
		}
	}
	for _, u := range units {
		for _, r := range u.records {
			p.globals[index[r.name]] = rt.Constructor(rt.NewRecordType(r.name, r.fields...))
		}
	}

	// the procedures
	for _, u := range units {
		for _, up := range u.procs {
			if err := p.procedure(u.name, up, arity[up.name], global, index); err != nil {
				return nil, fmt.Errorf("%s: %v", u.name, err)
			}
		}
	}
	main, ok := index["main"]
	if ok {
		if proc, _ := rt.Callee(p.globals[main], 0); proc != nil {
			p.main, _ = proc.Impl().(*procedure)
		}
	}
	// (with no procedure main, the program stops with run-time error 117
	// when it starts: see Run)

	// The run-time system is told of the globals, for display and
	// variable, and that a procedure's name means what its variable has.
	var plain []string
	var vars []*rt.V
	for i, name := range names {
		if p.globals[i].IsNull() {
			plain = append(plain, name)
			vars = append(vars, &p.globals[i])
		} else {
			rt.Reassigned(name, &p.globals[i])
		}
	}
	rt.Globals(strings.Join(plain, " "), vars...)
	p.names = names
	return p, nil
}

// procedure adds the procedure up to the program.
func (p *Program) procedure(file string, up *uproc, arity int, global func(string) int, index map[string]int) error {
	proc := &procedure{name: up.name, entry: len(p.code), nparams: max(arity, -arity), varargs: arity < 0}

	// What each name means: a place among the variables of a call, among
	// the statics, or among the globals.  A name that is not declared is
	// a global if some file declares it, a function if there is one, and
	// otherwise a local.
	type place struct {
		op op
		n  int
	}
	places := make([]place, len(up.locals))
	var statics []string
	for i, l := range up.locals {
		switch {
		case l.flags&isStatic != 0:
			places[i] = place{opStatic, len(statics)}
			statics = append(statics, l.name)
			continue
		case l.flags&(isArgument|isDynamic) == 0:
			if g, ok := index[l.name]; ok {
				places[i] = place{opGlobal, g}
				continue
			}
			if f, ok := rt.Function(l.name); ok {
				g := global(l.name)
				p.globals[g] = f
				places[i] = place{opGlobal, g}
				continue
			}
		}
		if l.flags == 0 {
			p.Undeclared = append(p.Undeclared,
				fmt.Sprintf("%s: %q: undeclared identifier, procedure %s", file, l.name, up.name))
		}
		places[i] = place{opLocal, len(proc.names)}
		proc.names = append(proc.names, l.name)
	}
	proc.nvars = len(proc.names)
	proc.names = append(proc.names, statics...)
	proc.statics = make([]rt.V, len(statics))

	// where the labels are
	labels := map[string]int{}
	pc := len(p.code)
	for _, l := range up.code {
		switch l.op {
		case "lab":
			labels[l.arg] = pc
		case "colm":
		default:
			pc++
		}
	}

	consts := len(p.consts)
	p.consts = append(p.consts, up.consts...)
	for _, l := range up.code {
		in := instr{op: ops[l.op]}
		switch l.op {
		case "lab", "colm":
			continue
		case "var":
			k, err := strconv.Atoi(l.arg)
			if err != nil || k >= len(places) {
				return fmt.Errorf("procedure %s: var %s", up.name, l.arg)
			}
			in.op, in.n = places[k].op, places[k].n
		case "int", "real", "str", "cset":
			k, err := strconv.Atoi(l.arg)
			if err != nil || k >= len(up.consts) {
				return fmt.Errorf("procedure %s: %s %s", up.name, l.op, l.arg)
			}
			in.op, in.n = opConst, consts+k
		case "filen":
			in.op, in.s = opFile, l.arg
		case "mark", "chfail", "goto", "init", "create":
			at, ok := labels[l.arg]
			if !ok {
				return fmt.Errorf("procedure %s: no label %s", up.name, l.arg)
			}
			in.n = at
		case "invoke", "llist", "line":
			in.n, _ = strconv.Atoi(l.arg)
		case "field":
			in.s = l.arg
		case "keywd":
			in.s = l.arg
			if rt.HasKeyword(l.arg) {
				in.n = 1 // an extension has it: see extKeyword
			} else if v, ok := constKeywords[l.arg]; ok {
				in.op, in.n = opConst, len(p.consts)
				p.consts = append(p.consts, v)
			} else if l.arg == "fail" {
				in.op = opEfail
			}
		default:
			if in.op == opNone {
				return fmt.Errorf("procedure %s: ucode operation %q is not known", up.name, l.op)
			}
		}
		p.code = append(p.code, in)
	}

	p.shortcuts(proc.entry)

	proc.value = rt.NewProcOf(up.name, arity, proc, p.call(proc))
	p.globals[global(up.name)] = proc.value
	return nil
}

// call returns the procedure as the run-time system calls it, which it
// does when it is given one as a value: a machine of its own runs it.
func (p *Program) call(proc *procedure) func(args []rt.V) iter.Seq[rt.V] {
	return func(args []rt.V) iter.Seq[rt.V] {
		return func(yield func(rt.V) bool) {
			m := newMachine(p, bootCall)
			m.stack = append(append(m.stack, proc.value), args...)
			m.yield = yield
			m.run()
		}
	}
}

// Unlink takes the program out of the run-time system, which is then
// told of what it was told of before the program was linked.  A process
// that links more than one program, or has the translator run after it
// has linked one, calls it when it is done with each.
func (p *Program) Unlink() { rt.Recall(p.before) }

// Exec links the program prog and runs it, with the arguments args for
// its main procedure, and ends the process.  Name is what &progname is
// to be.  If undeclared is set, the identifiers that are declared
// nowhere are first reported.  &trace begins as $TRACE, if that is set,
// and otherwise as the program was linked to have it.
func Exec(name string, prog *ucode.Program, args []string, undeclared bool) {
	p, err := Link(name, prog.Files)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if undeclared {
		for _, line := range p.Undeclared {
			fmt.Fprintln(os.Stderr, line)
		}
	}
	trace := prog.Trace
	if n, err := strconv.Atoi(os.Getenv("TRACE")); err == nil {
		trace = n
	}
	rt.Trace = rt.Int(trace)
	rt.Dumps = true // (each call has a frame)
	if prog.Profile {
		profiled = rt.StartProfile(len(p.code))
	}
	p.Run(args)
}

// Run runs the program, with the arguments args for its main procedure,
// and ends the process.
func (p *Program) Run(args []string) {
	if p.main == nil {
		rt.Run(rt.MissingMain)
		return
	}
	list := make([]rt.V, len(args))
	for i, a := range args {
		list[i] = rt.Str(a)
	}
	rt.Run(func() {
		m := newMachine(p, bootMain)
		m.fr.proc.name = "main" // (for what is said of the program when no call is under way)
		// (Icon makes no list for a main procedure that has no parameter)
		arg := rt.Null
		if p.main.nparams > 0 {
			arg = rt.NewList(list...)
		}
		m.stack = append(m.stack, p.main.value, arg)
		m.run()
	})
}
