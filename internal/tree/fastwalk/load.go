package fastwalk

import (
	"fmt"
	"path/filepath"
	"strings"

	"gocon/internal/frontend/ast"
	"gocon/internal/frontend/front"
	"gocon/rt"
)

// A Program is an Icon program, ready to run.
type Program struct {
	globals map[string]*rt.V // the global variables, by name
	names   []string         // their names, in the order they were made
	main    *proc
	once    map[string]bool // the names whose calls have one result at most: see oneResult
}

// Load reads the program whose main source file is at path, with the
// files in more and those that they link, and makes its procedures.
// &progname is the name of the main file, without ".icn".
func Load(path string, more ...string) (*Program, error) {
	tree, _, err := front.Tree(path, more...)
	if err != nil {
		return nil, err
	}
	if len(tree.Extensions) > 0 {
		return nil, fmt.Errorf("%s: the extension %s is not supported", path, tree.Extensions[0].Name)
	}
	// The translator, which front.Tree ran in this process, told the
	// run-time system of its own procedures and globals.
	rt.Forget()
	rt.SetProgname(rt.Str(strings.TrimSuffix(filepath.Base(path), ".icn")))

	prog := &Program{globals: map[string]*rt.V{}, once: oneResult(tree.Declarations)}
	for _, d := range tree.Declarations {
		switch d.Type {
		case "Global":
			for _, id := range d.IdList {
				prog.global(id.Name)
			}
		case "Record":
			var fields []string
			for _, id := range d.IdList {
				fields = append(fields, id.Name)
			}
			*prog.global(d.Ident.Name) = rt.Constructor(rt.NewRecordType(d.Ident.Name, fields...))
		}
	}
	for _, d := range tree.Declarations {
		if d.Type == "ProcDecl" {
			p, err := prog.procedure(d)
			if err != nil {
				return nil, err
			}
			*prog.global(p.name) = p.value
		}
	}
	if m, ok := prog.globals["main"]; ok {
		if p, _ := rt.Callee(*m, 0); p != nil {
			prog.main, _ = p.Impl().(*proc)
		}
	}
	// (with no procedure main, the program stops with run-time error 117
	// when it starts: see Run)

	// A global named as a function of Icon has that function, unless
	// it is a procedure or a record.  The run-time system is told of
	// the globals, for display and variable, and that the name of a
	// procedure, record or function means what its variable has.
	var plain []string
	var vars []*rt.V
	for _, name := range prog.names {
		v := prog.globals[name]
		if fn, ok := rt.Function(name); ok && v.IsNull() {
			*v = fn
		}
		if v.IsNull() {
			plain = append(plain, name)
			vars = append(vars, v)
		} else {
			rt.Reassigned(name, v)
		}
	}
	rt.Globals(strings.Join(plain, " "), vars...)
	return prog, nil
}

// oneResult returns the names of the procedures, record constructors
// and functions of Icon whose calls have one result at most: a procedure
// with no suspend, a record constructor, and a function that does not
// generate.  A call of one is a single (singleCall).  That holds only if
// the global variable of the name keeps its value, and so a name is left
// out if it is anywhere in the program but as what a call calls, where
// it might be assigned to; and there are none if the program calls
// variable, which can assign to a global named by a string.
func oneResult(decls []*ast.Node) map[string]bool {
	declared := map[string]bool{} // the globals, procedures and records
	once := map[string]bool{}
	for _, d := range decls {
		switch d.Type {
		case "Global":
			for _, id := range d.IdList {
				declared[id.Name] = true
			}
		case "Record":
			declared[d.Ident.Name] = true
			once[d.Ident.Name] = true
		case "ProcDecl":
			declared[d.Ident.Name] = true
			once[d.Ident.Name] = !hasSuspend(d.Code)
		}
	}

	// the names that are used other than as what a call calls
	used := map[string]bool{}
	called := map[string]bool{}
	var look func(n *ast.Node)
	look = func(n *ast.Node) {
		for _, c := range n.Children() {
			if n.Type == "Call" && c == n.Fn && c.Type == "Ident" {
				called[c.Name] = true
				continue
			}
			if c.Type == "Ident" {
				used[c.Name] = true
			}
			look(c)
		}
	}
	for _, d := range decls {
		if d.Type == "ProcDecl" && d.Code != nil {
			look(d.Code)
		}
	}
	if called["variable"] || used["variable"] {
		return map[string]bool{}
	}

	for name := range called {
		if fn, ok := rt.Function(name); ok && !declared[name] {
			p, _ := rt.Callee(fn, 0)
			once[name] = p != nil && p.Single()
		}
	}
	for name := range used {
		delete(once, name)
	}
	return once
}

// hasSuspend reports whether there is a suspend in n.
func hasSuspend(n *ast.Node) bool {
	if n == nil {
		return false
	}
	if n.Type == "Suspend" {
		return true
	}
	for _, c := range n.Children() {
		if hasSuspend(c) {
			return true
		}
	}
	return false
}

// global returns the global variable called name, which it makes if
// there is none.
func (prog *Program) global(name string) *rt.V {
	v, ok := prog.globals[name]
	if !ok {
		v = new(rt.V)
		prog.globals[name] = v
		prog.names = append(prog.names, name)
	}
	return v
}

// Run runs the program, with the arguments args for its main procedure,
// and ends the process.
func (prog *Program) Run(args []string) {
	if prog.main == nil {
		rt.Run(rt.MissingMain)
		return
	}
	list := make([]rt.V, len(args))
	for i, a := range args {
		list[i] = rt.Str(a)
	}
	rt.Run(func() {
		var arg []rt.V
		if prog.main.nparams > 0 {
			arg = []rt.V{rt.NewList(list...)}
		}
		prog.main.call(arg, func(rt.V) bool { return false }, nil, nil)
	})
}
