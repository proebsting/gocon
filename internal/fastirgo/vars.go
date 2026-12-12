package fastirgo

import (
	"cmp"
	"fmt"
)

// A goVar is a Go variable of a procedure's code.  What it is decides
// its type and where it is declared (see place); its name is only
// written.
type goVar struct {
	kind varKind
	n    int    // of a temporary: its number
	id   string // of a local: its name; of a site, a flag or a join: the IR's id
}

type varKind int

const (
	tmpVar   varKind = iota // a temporary, tmpN
	localVar                // an Icon local that is a Go variable, l_name
	flagVar                 // a flag of the IR
	joinVar                 // a join's function
	posVar                  // &pos when a site that restores it is invoked, pos_site
	stepVar                 // a site's stepper, step_site
	xVar                    // the variable that a reversible assignment sets, x_site
	oldVar                  // and its old value, old_site
	outVar                  // why the code after an invocation is not to go on (see exit)
)

func tmpOf(n int) goVar                       { return goVar{kind: tmpVar, n: n} }
func localOf(name string) goVar               { return goVar{kind: localVar, id: name} }
func siteVar(kind varKind, site string) goVar { return goVar{kind: kind, id: site} }

// String returns the Go name of v.
func (v goVar) String() string {
	switch v.kind {
	case tmpVar:
		return fmt.Sprintf("tmp%d", v.n) // (as the IR names it)
	case localVar:
		return "l_" + v.id
	case flagVar, joinVar:
		return v.id // (as the IR names it)
	case posVar:
		return "pos_" + v.id
	case stepVar:
		return "step_" + v.id
	case xVar:
		return "x_" + v.id
	case oldVar:
		return "old_" + v.id
	case outVar:
		return "out"
	}
	panic("fastirgo: a Go variable of no kind")
}

// isVariable says whether v holds an Icon value that the code may keep
// from one instruction to another: a temporary or a local.
func (v goVar) isVariable() bool { return v.kind == tmpVar || v.kind == localVar }

// isKept says whether v is what a site that is resumed in place keeps
// while it waits.
func (v goVar) isKept() bool {
	switch v.kind {
	case posVar, stepVar, xVar, oldVar:
		return true
	}
	return false
}

// compareVars orders Go variables for their declarations.
func compareVars(a, b goVar) int {
	return cmp.Or(cmp.Compare(a.kind, b.kind), cmp.Compare(a.n, b.n), cmp.Compare(a.id, b.id))
}

// goType returns the Go type of v.
func (p *procedure) goType(v goVar) string {
	switch v.kind {
	case posVar:
		return "int"
	case stepVar:
		return "func() (rt.V, bool)"
	case flagVar:
		return "bool"
	case joinVar:
		if _, ok := p.delivered[v.id]; ok {
			return "func(result rt.V) bool" // (a join that is given a value)
		}
		return "func() bool"
	case outVar:
		return "int"
	}
	return "rt.V"
}

// A held is what a temporary is known to hold (see facts): a value, or
// a variable, which is a Go variable or an element of the frame's
// variables (v), the statics (s) or the globals (g).
type held struct {
	value bool   // a value, not a variable
	cell  string // or the Go of the variable, such as v[2] or l_name
	in    byte   // 'v', 's' or 'g' if it is in one of those, or 0
}

// names returns the Go names of vs, separated by commas.
func names(vs []goVar) string {
	s := ""
	for i, v := range vs {
		if i > 0 {
			s += ", "
		}
		s += v.String()
	}
	return s
}
