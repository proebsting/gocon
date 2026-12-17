package goconc

import (
	"fmt"
	"regexp"
	"strings"

	"gocon/internal/frontend/ast"
)

// Error conversion.  In a program that mentions &error, an operation
// that can raise a run-time error must be able to fail instead.  The
// operations are calls of the run-time system, which raise an error by a
// Go panic, so each such call is put in a function that one of rt.Try,
// rt.Try2, rt.TryIs, rt.TryDo and rt.TrySeq calls and recovers from.
//
// The rest of the translator knows nothing of this, but that such an
// operation can fail (kind), and so resume its operands (mark).  It is done in two places that everything
// goes through: each, which gives the result of an expression to its
// continuation, and p, which writes a line.

// canRaise reports whether n is an operation that can raise an error.
func canRaise(n *ast.Node) bool {
	switch n.Type {
	case "Binop":
		return n.Op != "&"
	case "Unop", "Call", "Field", "Sectionop", "ToBy", "Scan":
		return true
	}
	return false
}

// resumesOnError reports whether an error in n, when it has the results of
// its parts, resumes the last of them.  An assignment to a variable that
// is named raises none, nor does e1 ? e2 once e2 has a result.
func resumesOnError(n *ast.Node) bool {
	switch {
	case n.Type == "Binop" && n.Op == ":=":
		return n.Left.Type != "Ident"
	case n.Type == "Scan":
		return n.Op != "?"
	}
	return canRaise(n)
}

// bounded returns the parts of n that the language never resumes, whatever
// n is part of.
func bounded(n *ast.Node) []*ast.Node {
	switch n.Type {
	case "ProcBody":
		return n.NexprList
	case "Compound":
		if len(n.ExprList) > 0 {
			return n.ExprList[:len(n.ExprList)-1]
		}
	case "Initial", "Not", "Return", "Repeat", "If", "Case":
		return []*ast.Node{n.Expr}
	case "While", "Until":
		return []*ast.Node{n.Expr, n.Body}
	case "Every", "Suspend":
		return []*ast.Node{n.Body}
	}
	return nil
}

// safe has the functions of the run-time system that raise no error.
var safe = map[string]bool{
	"Ref": true, "Deref": true, "NewList": true, "NewCset": true, "BigInt": true,
	"Try": true, "Try2": true, "TryIs": true, "TryDo": true, "TrySeq": true,
	"Enter": true, "Result": true, "Create": true, "Constructor": true, "Func": true,
	"NewProc": true, "Reassigned": true, "Current": true, "Source": true,
	"ErrorNumber": true, "ErrorText": true, "ErrorValue": true, "ErrorClear": true,
	"Features": true, "Variable": true, "Named": true, "TryOf": true,
}

// typed has the type of the result of the calls that do not give an
// Icon value, by how the call begins.
var typed = map[string]string{"rt.Limit(": "int", "rt.Scan(": "*rt.ScanEnv"}

var rtCall = regexp.MustCompile(`\brt\.(\w+)\(`)

// risky reports whether the Go code s calls something of the run-time
// system that can raise an error.
func risky(s string) bool {
	for _, m := range rtCall.FindAllStringSubmatch(s, -1) {
		if !safe[m[1]] {
			return true
		}
	}
	return false
}

// guard returns the continuation k of n, changed so that a result that
// is an operation not yet done is done first, where it can fail, and so
// that the blocks that error conversion opens in k are closed where k
// ends.
func (g *gen) guard(n *ast.Node, k func(val)) func(val) {
	return func(v val) {
		mark := len(g.pending)
		if !v.lv && risky(v.s) {
			if g.want(n) || g.mode(n) != mValue {
				t := g.tmp()
				g.write(fmt.Sprintf("if %s, ok := rt.Try(func() rt.V { return %s }); ok {", t, v.s))
				v = val{s: t, atom: true}
			} else {
				g.write(fmt.Sprintf("if rt.TryDo(func() { %s }) {", v.s))
				v = null
			}
			g.pending = append(g.pending, g.depth)
		}
		k(v)
		g.closeTo(mark)()
	}
}

// closeTo returns a function that closes the blocks that error conversion
// has opened, down to the first mark of them.
func (g *gen) closeTo(mark int) func() {
	return func() {
		for len(g.pending) > mark {
			g.pending = g.pending[:len(g.pending)-1]
			g.depth--
			g.lines = append(g.lines, "}")
			g.term = false
		}
	}
}

// guarded writes line as error conversion has it.
func (g *gen) guarded(line string) {
	line, opens := g.guardLine(line)
	for _, l := range strings.Split(line, "\n") {
		g.write(l)
	}
	if opens {
		g.pending = append(g.pending, g.depth)
	}
}

// write adds a line to the code, and keeps count of the open blocks.  A
// line that closes a block is for a block that the translator opened: the
// blocks that error conversion has opened inside that one are closed
// first.
func (g *gen) write(line string) {
	code := line
	if i := strings.Index(code, " // "); i >= 0 && !strings.Contains(code[i:], `"`) {
		code = code[:i]
	}
	code = strings.TrimSpace(code)
	if strings.HasPrefix(code, "}") {
		for len(g.pending) > 0 && g.pending[len(g.pending)-1] == g.depth {
			g.pending = g.pending[:len(g.pending)-1]
			g.depth--
			g.lines = append(g.lines, "}")
		}
		g.depth--
	}
	g.lines = append(g.lines, line)
	if strings.HasSuffix(code, "{") {
		g.depth++
	}
}

var (
	ifOK    = regexp.MustCompile(`^if (\w+), ok := (rt\.\w+\(.*\)); ok \{$`)
	forIn   = regexp.MustCompile(`^for (.*)range (rt\.\w+\(.*\)) \{$`)
	ifIs    = regexp.MustCompile(`^if (!?)(rt\.\w+\(.*\)) \{$`)
	doIt    = regexp.MustCompile(`^rt\.\w+\(.*\)$`)
	assigns = regexp.MustCompile(`^(\S+) (:?=) (.+[^{])$`)
)

// guardLine returns line, changed if it does an operation that can raise
// an error.  Where the line has no block of its own to leave on failure,
// one is opened, and the second result says so.
func (g *gen) guardLine(line string) (string, bool) {
	if !risky(line) || strings.HasPrefix(line, "//") {
		return line, false
	}
	comment := ""
	if i := strings.LastIndex(line, " // "); i >= 0 && !strings.Contains(line[i:], `"`) {
		line, comment = line[:i], line[i:]
	}
	if m := ifOK.FindStringSubmatch(line); m != nil {
		return fmt.Sprintf("if %s, ok := rt.Try2(func() (rt.V, bool) { return %s }); ok {%s", m[1], m[2], comment), false
	}
	if m := forIn.FindStringSubmatch(line); m != nil {
		g.usesIter = true
		return fmt.Sprintf("for %srange rt.TrySeq(func() iter.Seq[rt.V] { return %s }) {%s", m[1], m[2], comment), false
	}
	if m := ifIs.FindStringSubmatch(line); m != nil {
		return fmt.Sprintf("if %srt.TryIs(func() bool { return %s }) {%s", m[1], m[2], comment), false
	}
	if doIt.MatchString(line) {
		return fmt.Sprintf("if rt.TryDo(func() { %s }) {%s", line, comment), true
	}
	if m := assigns.FindStringSubmatch(line); m != nil && !strings.Contains(m[1], "(") {
		if m[1] == "_" {
			return fmt.Sprintf("if rt.TryDo(func() { _ = %s }) {%s", m[3], comment), true
		}
		try, typ := "rt.Try", "rt.V"
		for prefix, t := range typed {
			if strings.HasPrefix(m[3], prefix) {
				try, typ = "rt.TryOf", t
			}
		}
		t := g.tmp()
		return fmt.Sprintf("if %s, ok := %s(func() %s { return %s }); ok {%s\n%s %s %s", t, try, typ, m[3], comment, m[1], m[2], t), true
	}
	return line + comment, false
}
