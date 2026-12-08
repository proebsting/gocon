// Package gen translates a decorated Icon syntax tree into Go source.
//
// # The translation
//
// A procedure that has no suspend becomes
//
//	func p(a, b rt.V) (rt.V, bool)
//
// where false means that the call failed.  A procedure that suspends
// becomes
//
//	func p(a, b rt.V) iter.Seq[rt.V]
//
// and its callers range over it.  Calls are direct Go calls.
//
// An expression is translated by each, which is given a function k that
// writes the code to run for every result (the continuation).  The code
// that each writes around it follows one rule:
//
//	The code of k runs once for each result.  When it runs off its end,
//	the expression is resumed.  When the expression has no more
//	results, control runs off the end of the whole code.
//
// So an expression that always has one result is a Go expression, one
// that may fail is an if statement around k's code, and a generator is a
// for statement around it; operands nest, and backtracking is the nesting
// of loops.  Failure is never a jump.
//
// A bounded expression (a statement, the control expression of an if) is
// left at its first result: where it is a generator, a break is written
// after k's code.
//
// Go's own break, continue and return leave such nests correctly, so
// Icon's break, next, return, fail and suspend are each one Go statement,
// labeled where the loop it means is not the innermost.
//
// Where an alternation or an if-then-else has a result to pass on, its
// continuation would have to be written once for each branch.  There
// are three ways out of that:
//
//   - If the expression is not resumed (see once), each branch leaves
//     its result in a temporary and the continuation follows.
//   - "suspend e1 | e2" is written as "suspend e1; suspend e2".
//   - Otherwise the expression is made a local function (alt1 :=
//     func(yield ...)) and ranged over.  Nothing may leave such a
//     function by break, next, return, fail or suspend; that is not yet
//     translated.
//
// # What decides the shape
//
// kind says whether an expression, as translated here, has no result, one
// result, at most one, or any number.  It is like the "results" that
// ast_sem records, except that it knows what each called procedure is,
// which ast_sem cannot.
package gen

import (
	"bytes"
	"fmt"
	"go/format"
	"strconv"
	"strings"

	"gocon/internal/ast"
)

// Unsupported reports a part of the language that is not yet translated.
type Unsupported struct {
	Coord *ast.Coord
	What  string
}

func (u *Unsupported) Error() string {
	return fmt.Sprintf("%s: not yet supported: %s", u.Coord, u.What)
}

func unsupported(n *ast.Node, format string, args ...any) {
	panic(&Unsupported{n.Coord, fmt.Sprintf(format, args...)})
}

type kind int

const (
	kNone  kind = iota // never produces a result
	kOne               // exactly one
	kMaybe             // at most one
	kMulti             // any number
)

// A val is a Go expression for an Icon value.  An atom is a literal, a
// variable or a temporary: it can be written anywhere, any number of
// times.  Anything else is a call, which is written exactly once, in the
// order of evaluation.
type val struct {
	s    string
	atom bool
}

var null = val{"nil", true}

func call(fn string, args ...val) val {
	ss := make([]string, len(args))
	for i, a := range args {
		ss[i] = a.s
	}
	return val{fn + "(" + strings.Join(ss, ", ") + ")", false}
}

// A goLoop is a for statement that is open in the code being written.
type goLoop struct {
	line  int // index in gen.lines of its header
	label string
}

// An iconLoop says what break and next mean for a loop of the program.
type iconLoop struct {
	every bool    // every or suspend
	mark  int     // every: the index in gen.loops of its first Go loop
	loop  *goLoop // the Go loop to continue for next; for the others, also to break
}

type proc struct {
	node      *ast.Node
	name      string
	goName    string
	generator bool
}

var builtins = map[string]string{
	"write":  "rt.Write",
	"writes": "rt.Writes",
}

var arith = map[string]string{
	"+": "rt.Add", "-": "rt.Sub", "*": "rt.Mul", "/": "rt.Div", "%": "rt.Mod",
	"||": "rt.Cat",
}

// The comparisons, and how the result is taken from the right operand.
var compare = map[string]struct{ fn, conv string }{
	"<": {"rt.Lt", "rt.Num"}, "<=": {"rt.Le", "rt.Num"}, ">": {"rt.Gt", "rt.Num"},
	">=": {"rt.Ge", "rt.Num"}, "=": {"rt.Eq", "rt.Num"}, "~=": {"rt.Ne", "rt.Num"},
	"<<": {"rt.SLt", "rt.Str"}, "<<=": {"rt.SLe", "rt.Str"}, ">>": {"rt.SGt", "rt.Str"},
	">>=": {"rt.SGe", "rt.Str"}, "==": {"rt.SEq", "rt.Str"}, "~==": {"rt.SNe", "rt.Str"},
	"===": {"rt.Same", ""}, "~===": {"rt.Differ", ""},
}

type gen struct {
	file    *ast.File
	src     []string // the lines of the source file, for comments
	procs   map[string]*proc
	globals map[string]bool

	// the procedure being translated
	cur       *proc
	lines     []string
	term      bool // the last line written was a return, break or continue
	loops     []*goLoop
	icon      map[int]*iconLoop
	targeted  map[int]bool // loops that some break or next names
	once      map[*ast.Node]bool
	targets   map[*ast.Node]string // generators whose results are assigned to a variable
	kinds     map[*ast.Node]kind
	commented map[int]bool
	ntmp      int
	nflag     int
	nlabel    int
	nalt      int
}

// Generate returns the Go source of the program whose tree is f.  src is
// the text of the Icon source file, or nil; it is used only for comments.
func Generate(f *ast.File, src []byte) (out []byte, err error) {
	defer func() {
		if r := recover(); r != nil {
			u, ok := r.(*Unsupported)
			if !ok {
				panic(r)
			}
			err = u
		}
	}()
	g := &gen{file: f, procs: map[string]*proc{}, globals: map[string]bool{}}
	if src != nil {
		g.src = strings.Split(string(src), "\n")
	}

	var order []*proc
	for _, d := range f.Declarations {
		switch d.Type {
		case "ProcDecl":
			p := &proc{node: d, name: d.Ident.Name, goName: mangle(d.Ident.Name)}
			if d.Sem != nil {
				for _, e := range d.Sem.Escapes {
					if e == "suspend" {
						p.generator = true
					}
				}
			}
			g.procs[p.name] = p
			order = append(order, p)
		case "Global":
			for _, id := range d.IdList {
				g.globals[id.Name] = true
			}
		default:
			unsupported(d, "a %s declaration", strings.ToLower(d.Type))
		}
	}

	var body bytes.Buffer
	usesIter := false
	for _, d := range f.Declarations {
		if d.Type == "Global" {
			for _, id := range d.IdList {
				if g.procs[id.Name] == nil {
					fmt.Fprintf(&body, "var %s rt.V\n", mangle(id.Name))
				}
			}
		}
	}
	for _, p := range order {
		usesIter = usesIter || p.generator
		body.WriteString("\n")
		body.WriteString(g.procedure(p))
	}
	m := g.procs["main"]
	if m == nil {
		return nil, fmt.Errorf("%s: no main procedure", f.SourceFile)
	}
	args := strings.TrimSuffix(strings.Repeat("nil, ", len(m.node.ParamList)), ", ")
	if m.generator {
		fmt.Fprintf(&body, "\nfunc main() {\nrt.Run(func() {\nfor range %s(%s) {\nbreak\n}\n})\n}\n", m.goName, args)
	} else {
		fmt.Fprintf(&body, "\nfunc main() {\nrt.Run(func() { %s(%s) })\n}\n", m.goName, args)
	}

	var b bytes.Buffer
	fmt.Fprintf(&b, "// Code generated by gocon from %s. DO NOT EDIT.\n\npackage main\n\n", f.SourceFile)
	if usesIter {
		b.WriteString("import (\n\"iter\"\n\n\"gocon/rt\"\n)\n\n")
	} else {
		b.WriteString("import \"gocon/rt\"\n\n")
	}
	b.Write(body.Bytes())
	formatted, ferr := format.Source(b.Bytes())
	if ferr != nil {
		return b.Bytes(), fmt.Errorf("the generated code is not valid Go (a bug in gocon): %v", ferr)
	}
	return formatted, nil
}

// ---- names

var reserved = map[string]bool{}

func init() {
	for _, s := range strings.Fields(`
		break case chan const continue default defer else fallthrough for
		func go goto if import interface map package range return select
		struct switch type var
		any bool byte comparable complex64 complex128 error float32 float64
		int int8 int16 int32 int64 rune string uint uint8 uint16 uint32
		uint64 uintptr true false iota nil append cap clear close complex
		copy delete imag len make max min new panic print println real
		recover
		main init rt iter yield ok`) {
		reserved[s] = true
	}
}

// mangle returns the Go name of an Icon name.  It is the same name unless
// that would be a word of Go's or a name this translator makes up; then
// an underscore is added.
func mangle(name string) string {
	if reserved[name] || strings.HasSuffix(name, "_") || madeUp(name) {
		return name + "_"
	}
	return name
}

// madeUp reports whether name looks like t1, ok1, L1 or alt1.
func madeUp(name string) bool {
	for _, prefix := range []string{"t", "ok", "L", "alt"} {
		if rest, found := strings.CutPrefix(name, prefix); found && rest != "" &&
			strings.Trim(rest, "0123456789") == "" {
			return true
		}
	}
	return false
}

// variable returns the Go name of the variable that the identifier n
// refers to; ok is false if it is not a variable.
func (g *gen) variable(n *ast.Node) (name string, ok bool) {
	if n.Type != "Ident" || n.Sem == nil {
		return "", false
	}
	switch n.Sem.Scope {
	case "parameter", "local":
		return mangle(n.Name), true
	case "static":
		unsupported(n, "static variables")
	case "global":
		if n.Sem.GlobalKind == "variable" {
			return mangle(n.Name), true
		}
	case "undeclared":
		// With one source file, a name that is declared nowhere is a
		// function or a local.
		if builtins[n.Name] == "" {
			return mangle(n.Name), true
		}
	}
	return "", false
}

func (g *gen) assignable(n *ast.Node) string {
	n = unparen(n)
	name, ok := g.variable(n)
	if !ok {
		if n.Type == "Ident" {
			unsupported(n, "assignment to %s, which is not a variable", n.Name)
		}
		unsupported(n, "assignment to anything but a named variable")
	}
	return name
}

// ---- writing code

func (g *gen) p(format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	g.lines = append(g.lines, line)
	g.term = strings.HasPrefix(line, "return") || strings.HasPrefix(line, "break") ||
		strings.HasPrefix(line, "continue")
}

func (g *gen) tmp() string {
	g.ntmp++
	return fmt.Sprintf("t%d", g.ntmp)
}

func (g *gen) flag() string {
	g.nflag++
	return fmt.Sprintf("ok%d", g.nflag)
}

func (g *gen) openLoop(header string) *goLoop {
	l := &goLoop{line: len(g.lines)}
	g.p("%s", header)
	g.loops = append(g.loops, l)
	return l
}

func (g *gen) closeLoop() {
	g.loops = g.loops[:len(g.loops)-1]
	g.p("}")
}

func (g *gen) innermost() *goLoop {
	if len(g.loops) == 0 {
		return nil
	}
	return g.loops[len(g.loops)-1]
}

// jump writes a break or continue of the Go loop l, with a label if l is
// not the innermost loop.
func (g *gen) jump(word string, l *goLoop) {
	if l == g.innermost() {
		g.p("%s", word)
		return
	}
	if l.label == "" {
		g.nlabel++
		l.label = fmt.Sprintf("L%d", g.nlabel)
		g.lines[l.line] = l.label + ":\n" + g.lines[l.line]
	}
	g.p("%s %s", word, l.label)
}

// effect writes v as a statement if evaluating it does anything.
func (g *gen) effect(v val) {
	if !v.atom {
		g.p("%s", v.s)
	}
}

// atomize gives v a temporary if it is not an atom.
func (g *gen) atomize(v val) val {
	if v.atom {
		return v
	}
	t := g.tmp()
	g.p("%s := %s", t, v.s)
	return val{t, true}
}

func (g *gen) want(n *ast.Node) bool {
	return n.Sem != nil && n.Sem.Needs == "value"
}

func (g *gen) comment(n *ast.Node) {
	if n.Coord == nil || n.Coord.File != g.file.SourceFile {
		return
	}
	ln := n.Coord.Line
	if ln < 1 || ln > len(g.src) || g.commented[ln] {
		return
	}
	g.commented[ln] = true
	g.lines = append(g.lines, "// "+strings.TrimSpace(g.src[ln-1]))
}

// ---- procedures

func (g *gen) procedure(p *proc) string {
	n := p.node
	g.cur = p
	g.lines = nil
	g.term = false
	g.loops = nil
	g.icon = map[int]*iconLoop{}
	g.targeted = map[int]bool{}
	g.once = map[*ast.Node]bool{}
	g.targets = map[*ast.Node]string{}
	g.kinds = map[*ast.Node]kind{}
	g.commented = map[int]bool{}
	g.ntmp, g.nflag, g.nlabel, g.nalt = 0, 0, 0, 0

	if len(n.Accumulate) > 0 && string(n.Accumulate) != "null" {
		unsupported(n, "a variable number of parameters")
	}
	if n.Code.Init != nil && n.Code.Init.Expr != nil {
		unsupported(n.Code.Init, "initial")
	}

	declared := map[string]bool{}
	var params, iconParams, locals []string
	for _, id := range n.ParamList {
		declared[id.Name] = true
		params = append(params, mangle(id.Name))
		iconParams = append(iconParams, id.Name)
	}
	for _, l := range n.LocalsList {
		if l.Type != "Locals" {
			unsupported(l, "static variables")
		}
		for _, id := range l.IdList {
			if !declared[id.Name] {
				declared[id.Name] = true
				locals = append(locals, id.Name)
			}
		}
	}

	// Find the names that are declared nowhere, the variables that are
	// never read (Go refuses those), and the loops that a break or next
	// names.
	reads := map[string]int{}
	var walk func(n, parent *ast.Node)
	walk = func(n, parent *ast.Node) {
		switch n.Type {
		case "Ident":
			if parent.Type == "Call" && parent.Fn == n {
				break
			}
			if _, ok := g.variable(n); !ok {
				break
			}
			if !declared[n.Name] && n.Sem.Scope == "undeclared" {
				declared[n.Name] = true
				locals = append(locals, n.Name)
			}
			target := parent.Type == "Binop" && parent.Op == ":=" && unparen(parent.Left) == n
			if !target && g.want(n) {
				reads[n.Name]++
			}
		case "Break", "Next":
			if n.Sem != nil && n.Sem.TargetLoop != nil {
				g.targeted[n.Sem.TargetLoop.ID] = true
			}
		}
		for _, c := range n.Children() {
			walk(c, n)
		}
	}
	walk(n.Code.Body, n.Code)
	g.mark(n.Code.Body, false)

	for _, s := range n.Code.Body.NexprList {
		g.stmt(s)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "// procedure %s(%s)\n", p.name, strings.Join(iconParams, ", "))
	sig := ""
	if len(params) > 0 {
		sig = strings.Join(params, ", ") + " rt.V"
	}
	if p.generator {
		fmt.Fprintf(&b, "func %s(%s) iter.Seq[rt.V] {\nreturn func(yield func(rt.V) bool) {\n", p.goName, sig)
	} else {
		fmt.Fprintf(&b, "func %s(%s) (rt.V, bool) {\n", p.goName, sig)
	}
	if len(locals) > 0 {
		names := make([]string, len(locals))
		for i, l := range locals {
			names[i] = mangle(l)
		}
		fmt.Fprintf(&b, "var %s rt.V\n", strings.Join(names, ", "))
		for _, l := range locals {
			if reads[l] == 0 {
				fmt.Fprintf(&b, "_ = %s // never read\n", mangle(l))
			}
		}
	}
	for _, l := range g.lines {
		b.WriteString(l)
		b.WriteString("\n")
	}
	if p.generator {
		b.WriteString("}\n}\n")
	} else {
		if !g.term {
			b.WriteString("return nil, false\n")
		}
		b.WriteString("}\n")
	}
	return b.String()
}

// mark finds the expressions that are never resumed and records them in
// g.once.  ast_sem says where an expression is bounded by its context;
// from there it follows for the part of an expression that is evaluated
// last, if what is done with its result cannot fail: once is true for n
// if that holds for the expression that n is part of.
func (g *gen) mark(n *ast.Node, once bool) {
	if n.Sem != nil && n.Sem.Boundedness == "bounded" {
		once = true
	}
	g.once[n] = once
	last := map[*ast.Node]bool{}
	if once {
		switch n.Type {
		case "Binop":
			_, augmented := strings.CutSuffix(n.Op, ":=")
			if n.Op == "&" || arith[n.Op] != "" || augmented && compare[strings.TrimSuffix(n.Op, ":=")].fn == "" {
				last[n.Right] = true
			}
		case "Unop":
			if n.Op == "-" || n.Op == "+" || n.Op == "*" {
				last[n.Operand] = true
			}
		case "Mutual", "Compound":
			if len(n.ExprList) > 0 {
				last[n.ExprList[len(n.ExprList)-1]] = true
			}
		case "If":
			last[n.ThenExpr], last[n.ElseExpr] = true, true
		case "Alt":
			for _, e := range n.EList {
				last[e] = true
			}
		case "Call":
			if g.builtin(n.Fn) != "" && n.Args != nil && len(n.Args.ExprList) > 0 {
				last[n.Args.ExprList[len(n.Args.ExprList)-1]] = true
			}
		}
	}
	for _, c := range n.Children() {
		if c.Type == "Arglist" {
			for _, a := range c.ExprList {
				if a != nil {
					g.mark(a, last[a])
				}
			}
			continue
		}
		g.mark(c, last[c])
	}
}

// ---- kinds

func seq(ks ...kind) kind {
	out := kOne
	for _, k := range ks {
		if k == kNone {
			return kNone
		}
		out = max(out, k)
	}
	return out
}

// join is the kind of an expression that is one of two.
func join(a, b kind) kind {
	switch {
	case a == b:
		return a
	case a == kMulti || b == kMulti:
		return kMulti
	}
	return kMaybe
}

// unparen returns what is inside the parentheses of (e), which the tree
// records as a mutual evaluation of one expression.
func unparen(n *ast.Node) *ast.Node {
	for n != nil && n.Type == "Mutual" && len(n.ExprList) == 1 && n.ExprList[0] != nil {
		n = n.ExprList[0]
	}
	return n
}

func (g *gen) kind(n *ast.Node) kind {
	n = unparen(n)
	if n == nil {
		return kOne
	}
	if k, ok := g.kinds[n]; ok {
		return k
	}
	k := g.kind1(n)
	g.kinds[n] = k
	return k
}

func (g *gen) kind1(n *ast.Node) kind {
	switch n.Type {
	case "Key":
		if n.Name == "fail" {
			return kNone
		}
	case "Unop":
		if n.Op == `\` || n.Op == "/" {
			return seq(g.kind(n.Operand), kMaybe)
		}
		return g.kind(n.Operand)
	case "Binop":
		if _, ok := compare[n.Op]; ok {
			return seq(g.kind(n.Left), g.kind(n.Right), kMaybe)
		}
		return seq(g.kind(n.Left), g.kind(n.Right))
	case "Call":
		ks := []kind{}
		if n.Args != nil {
			for _, a := range n.Args.ExprList {
				ks = append(ks, g.kind(a))
			}
		}
		if p := g.userProc(n.Fn); p != nil {
			if p.generator {
				ks = append(ks, kMulti)
			} else {
				ks = append(ks, kMaybe)
			}
		}
		return seq(ks...)
	case "ToBy":
		return seq(g.kind(n.FromExpr), g.kind(n.ToExpr), g.kind(n.ByExpr), kMulti)
	case "Alt":
		k := kNone
		for _, e := range n.EList {
			switch ke := g.kind(e); {
			case ke == kNone:
			case !g.once[n]:
				return kMulti
			case ke == kOne:
				return kOne // the first result is this one, if not an earlier one
			default:
				k = kMaybe
			}
		}
		return k
	case "If":
		if g.kind(n.Expr) == kNone {
			return kNone
		}
		if n.ElseExpr == nil {
			if g.kind(n.ThenExpr) == kNone {
				return kNone
			}
			if g.once[n] {
				return kMaybe
			}
			return seq(g.kind(n.ThenExpr), kMaybe)
		}
		k := join(g.kind(n.ThenExpr), g.kind(n.ElseExpr))
		if k == kMulti && g.once[n] {
			return kMaybe
		}
		return k
	case "Not":
		return kMaybe
	case "Compound":
		if len(n.ExprList) == 0 {
			return kOne
		}
		return g.kind(n.ExprList[len(n.ExprList)-1])
	case "Mutual":
		ks := []kind{}
		for _, e := range n.ExprList {
			ks = append(ks, g.kind(e))
		}
		return seq(ks...)
	case "Every", "Suspend", "While", "Until", "Repeat", "Return", "Fail", "Break", "Next":
		return kNone
	}
	return kOne
}

func (g *gen) userProc(fn *ast.Node) *proc {
	if fn != nil && fn.Type == "Ident" && fn.Sem != nil &&
		fn.Sem.Scope == "global" && fn.Sem.GlobalKind == "procedure" {
		return g.procs[fn.Name]
	}
	return nil
}

func (g *gen) builtin(fn *ast.Node) string {
	if fn != nil && fn.Type == "Ident" && fn.Sem != nil && fn.Sem.Scope == "undeclared" {
		return builtins[fn.Name]
	}
	return ""
}

// ---- expressions that are Go expressions

// simple returns the Go expression for n if it can be written as one,
// with no statements: n always has exactly one result.
func (g *gen) simple(n *ast.Node) (val, bool) {
	n = unparen(n)
	switch n.Type {
	case "NoOp":
		return null, true
	case "Ident":
		if name, ok := g.variable(n); ok {
			return val{name, true}, true
		}
	case "Intlit":
		if _, err := strconv.Atoi(string(n.Int)); err != nil {
			unsupported(n, "the integer %s (large integers)", n.SourceText)
		}
		return val{string(n.Int), true}, true
	case "Stringlit":
		return val{strconv.Quote(bytesOf(n.Str)), true}, true
	case "Key":
		if n.Name == "null" {
			return null, true
		}
	case "Unop":
		fn := map[string]string{"-": "rt.Neg", "+": "rt.Num", "*": "rt.Size"}[n.Op]
		if fn == "" {
			break
		}
		if a, ok := g.simple(n.Operand); ok {
			if n.Op == "-" && unparen(n.Operand).Type == "Intlit" {
				return val{"-" + a.s, true}, true
			}
			return call(fn, a), true
		}
	case "Binop":
		fn := arith[n.Op]
		if fn == "" {
			break
		}
		a, ok1 := g.simple(n.Left)
		b, ok2 := g.simple(n.Right)
		if ok1 && ok2 {
			return call(fn, a, b), true
		}
	case "Call":
		fn := g.builtin(n.Fn)
		if fn == "" {
			break
		}
		var args []val
		for _, e := range n.Args.ExprList {
			if e == nil {
				args = append(args, null)
				continue
			}
			a, ok := g.simple(e)
			if !ok {
				return val{}, false
			}
			args = append(args, a)
		}
		return call(fn, args...), true
	}
	return val{}, false
}

// bytesOf turns a string of the tree, in which each character of the
// Icon string is the code point of the same number, into those bytes.
func bytesOf(s string) string {
	b := make([]byte, 0, len(s))
	for _, r := range s {
		b = append(b, byte(r))
	}
	return string(b)
}

// A cond is a Go expression of type bool.  prec is 3 for a call or a
// name, 2 for a comparison or &&, and 1 for ||.
type cond struct {
	s    string
	prec int
}

func (c cond) not() string {
	if c.prec == 3 {
		return "!" + c.s
	}
	return "!(" + c.s + ")"
}

// boolExpr returns a Go expression that is true if n succeeds, for an n
// whose result is not used and that needs no statements.
func (g *gen) boolExpr(n *ast.Node) (cond, bool) {
	n = unparen(n)
	switch n.Type {
	case "Binop":
		if c, ok := compare[n.Op]; ok {
			a, ok1 := g.simple(n.Left)
			b, ok2 := g.simple(n.Right)
			if ok1 && ok2 {
				return cond{call(c.fn, a, b).s, 3}, true
			}
		}
		if n.Op == "&" {
			a, ok1 := g.boolExpr(n.Left)
			b, ok2 := g.boolExpr(n.Right)
			if ok1 && ok2 {
				if a.prec < 2 {
					a.s = "(" + a.s + ")"
				}
				if b.prec < 2 {
					b.s = "(" + b.s + ")"
				}
				return cond{a.s + " && " + b.s, 2}, true
			}
		}
	case "Alt":
		var parts []string
		for _, e := range n.EList {
			c, ok := g.boolExpr(e)
			if !ok {
				return cond{}, false
			}
			parts = append(parts, c.s)
		}
		return cond{strings.Join(parts, " || "), 1}, true
	case "Not":
		if c, ok := g.boolExpr(n.Expr); ok {
			return cond{c.not(), 3}, true
		}
	case "Unop":
		if n.Op == `\` || n.Op == "/" {
			if a, ok := g.simple(n.Operand); ok && a.atom {
				if n.Op == "/" {
					return cond{a.s + " == nil", 2}, true
				}
				return cond{a.s + " != nil", 2}, true
			}
		}
	}
	return cond{}, false
}

// test writes what it must to find whether n succeeds, and returns the
// Go expression that says so.
func (g *gen) test(n *ast.Node) cond {
	if c, ok := g.boolExpr(n); ok {
		return c
	}
	switch g.kind(n) {
	case kOne:
		g.each(n, g.effect)
		return cond{"true", 3}
	case kNone:
		g.each(n, g.effect)
		return cond{"false", 3}
	}
	f := g.flag()
	g.p("%s := false", f)
	g.bounded(n, func(v val) {
		g.effect(v)
		g.p("%s = true", f)
	})
	return cond{f, 3}
}

// ---- expressions in general

// bounded is each for an expression that is not resumed: after the code
// of k for the first result, control leaves the expression.
func (g *gen) bounded(n *ast.Node, k func(val)) {
	if g.kind(n) != kMulti {
		g.each(n, k)
		return
	}
	mark := len(g.loops)
	g.each(n, func(v val) {
		k(v)
		if !g.term {
			g.jump("break", g.loops[mark])
		}
	})
}

// operands evaluates the expressions ns from left to right and passes
// their values to k.  A nil expression is an omitted argument.
func (g *gen) operands(ns []*ast.Node, k func([]val)) {
	vals := make([]val, len(ns))
	var step func(i int)
	step = func(i int) {
		if i == len(ns) {
			k(append([]val(nil), vals...))
			return
		}
		if ns[i] == nil {
			vals[i] = null
			step(i + 1)
			return
		}
		g.each(ns[i], func(v val) {
			// A call must not be left to be written after the
			// statements of a later operand.
			if !v.atom {
				for _, later := range ns[i+1:] {
					if later != nil {
						if _, ok := g.simple(later); !ok {
							v = g.atomize(v)
							break
						}
					}
				}
			}
			vals[i] = v
			step(i + 1)
		})
	}
	step(0)
}

// each writes the code that evaluates n, with the code of k for each of
// its results.  See the package comment.
func (g *gen) each(n *ast.Node, k func(val)) {
	n = unparen(n)
	if v, ok := g.simple(n); ok {
		k(v)
		return
	}
	switch n.Type {
	case "Ident":
		unsupported(n, "%s used as a value (procedures and functions as values)", n.Name)

	case "Key":
		if n.Name != "fail" {
			unsupported(n, "&%s", n.Name)
		}

	case "Unop":
		g.each(n.Operand, func(a val) {
			switch n.Op {
			case "-":
				k(call("rt.Neg", a))
			case "+":
				k(call("rt.Num", a))
			case "*":
				k(call("rt.Size", a))
			case `\`:
				a = g.atomize(a)
				g.p("if %s != nil {", a.s)
				k(a)
				g.p("}")
			case "/":
				a = g.atomize(a)
				g.p("if %s == nil {", a.s)
				k(null)
				g.p("}")
			default:
				unsupported(n, "the operator %s", n.Op)
			}
		})

	case "Binop":
		g.binop(n, k)

	case "Call":
		g.call(n, k)

	case "ToBy":
		g.operands([]*ast.Node{n.FromExpr, n.ToExpr, n.ByExpr}, func(v []val) {
			if n.ByExpr == nil {
				g.rangeOver(n, call("rt.To", v[0], v[1]).s, k)
			} else {
				g.rangeOver(n, call("rt.ToBy", v...).s, k)
			}
		})

	case "Alt":
		if g.once[n] {
			g.altOnce(n, k)
			return
		}
		g.local(n, k, func(yield func(val)) {
			var parts []string
			for _, e := range n.EList {
				v, ok := g.simple(e)
				if !ok {
					parts = nil
					break
				}
				parts = append(parts, "yield("+v.s+")")
			}
			if parts != nil {
				g.p("_ = %s", strings.Join(parts, " && "))
				return
			}
			for _, e := range n.EList {
				g.each(e, yield)
			}
		})

	case "If":
		g.ifExpr(n, k)

	case "Not":
		c := g.test(n.Expr)
		g.p("if %s {", c.not())
		k(null)
		g.p("}")

	case "Compound":
		if len(n.ExprList) == 0 {
			k(null)
			return
		}
		last := len(n.ExprList) - 1
		for _, e := range n.ExprList[:last] {
			g.stmt(e)
		}
		g.each(n.ExprList[last], k)

	case "Mutual":
		// (e1, e2, ...): the result is that of the last expression
		var step func(i int)
		step = func(i int) {
			if n.ExprList[i] == nil {
				unsupported(n, "an omitted expression in a mutual evaluation")
			}
			if i == len(n.ExprList)-1 {
				g.each(n.ExprList[i], k)
				return
			}
			g.each(n.ExprList[i], func(v val) {
				g.effect(v)
				step(i + 1)
			})
		}
		step(0)

	case "Every", "Suspend":
		g.every(n)
	case "While", "Until", "Repeat":
		g.while(n)
	case "Return":
		g.ret(n)
	case "Fail":
		if g.cur.generator {
			g.p("return")
		} else {
			g.p("return nil, false")
		}
	case "Break", "Next":
		g.exit(n)

	default:
		unsupported(n, "%s", describe(n))
	}
}

func describe(n *ast.Node) string {
	names := map[string]string{
		"Reallit": "real numbers", "Csetlit": "csets", "ListConstructor": "lists",
		"Field": "records", "Scan": "string scanning", "Create": "co-expressions",
		"Case": "case", "Limitation": "limitation (e \\ n)", "RepAlt": "repeated alternation (|e)",
		"Sectionop": "sections", "CoexpList": "p{...}",
	}
	if s := names[n.Type]; s != "" {
		return s
	}
	return n.Type
}

// rangeOver writes a loop over the Go iterator seq, with the code of k
// for each of its values.
func (g *gen) rangeOver(n *ast.Node, seq string, k func(val)) {
	if name, ok := g.targets[n]; ok {
		// x := generator: the loop assigns to x itself
		g.openLoop(fmt.Sprintf("for %s = range %s {", name, seq))
		k(val{name, true})
	} else if g.want(n) {
		t := g.tmp()
		g.openLoop(fmt.Sprintf("for %s := range %s {", t, seq))
		k(val{t, true})
	} else {
		g.openLoop(fmt.Sprintf("for range %s {", seq))
		k(null)
	}
	g.closeLoop()
}

// local makes the expression n a local iterator function, whose body is
// written by body, and ranges over it.  body is given the continuation
// that yields a result.
func (g *gen) local(n *ast.Node, k func(val), body func(yield func(val))) {
	if n.Sem != nil && len(n.Sem.Escapes) > 0 {
		unsupported(n, "%s inside an alternation or a generating if-then-else that has a result",
			strings.Join(n.Sem.Escapes, ", "))
	}
	g.nalt++
	name := fmt.Sprintf("alt%d", g.nalt)
	g.p("%s := func(yield func(rt.V) bool) {", name)
	saved := g.loops
	g.loops = nil
	body(func(v val) {
		g.p("if !yield(%s) {", v.s)
		g.p("return")
		g.p("}")
	})
	g.loops = saved
	g.p("}")
	g.rangeOver(n, name, k)
}

func (g *gen) binop(n *ast.Node, k func(val)) {
	op := n.Op
	pair := []*ast.Node{n.Left, n.Right}
	if op == ":=" {
		name := g.assignable(n.Left)
		g.targets[unparen(n.Right)] = name
		g.each(n.Right, func(v val) {
			if v.s != name {
				g.p("%s = %s", name, v.s)
			}
			k(val{name, true})
		})
		return
	}
	if op == "&" {
		g.each(n.Left, func(a val) {
			g.effect(a)
			g.each(n.Right, k)
		})
		return
	}
	if fn := arith[op]; fn != "" {
		g.operands(pair, func(v []val) { k(call(fn, v...)) })
		return
	}
	if c, ok := compare[op]; ok {
		g.operands(pair, func(v []val) {
			b := v[1]
			if g.want(n) {
				b = g.atomize(b)
			}
			g.p("if %s {", call(c.fn, v[0], b).s)
			switch {
			case !g.want(n):
				k(null)
			case c.conv == "" || isLiteral(b.s, c.conv):
				k(b)
			default:
				k(call(c.conv, b))
			}
			g.p("}")
		})
		return
	}
	if base, found := strings.CutSuffix(op, ":="); found && arith[base] != "" {
		name := g.assignable(n.Left)
		g.each(n.Right, func(v val) {
			g.p("%s = %s", name, call(arith[base], val{name, true}, v).s)
			k(val{name, true})
		})
		return
	}
	unsupported(n, "the operator %s", op)
}

// isLiteral reports whether the Go expression s is a literal of the type
// that conv converts to, so that the conversion is not needed.
func isLiteral(s, conv string) bool {
	if conv == "rt.Str" {
		return strings.HasPrefix(s, `"`)
	}
	_, err := strconv.Atoi(s)
	return err == nil
}

func (g *gen) call(n *ast.Node, k func(val)) {
	var args []*ast.Node
	if n.Args != nil {
		args = n.Args.ExprList
	}
	if fn := g.builtin(n.Fn); fn != "" {
		g.operands(args, func(v []val) { k(call(fn, v...)) })
		return
	}
	p := g.userProc(n.Fn)
	if p == nil {
		if n.Fn.Type == "Ident" {
			unsupported(n, "a call of %s, which is not a procedure of this file or a function that gocon has", n.Fn.Name)
		}
		unsupported(n, "a call of anything but a named procedure")
	}
	g.operands(args, func(v []val) {
		// Icon drops the arguments that have no parameter and passes
		// null for the parameters that have no argument.
		np := len(p.node.ParamList)
		for len(v) > np {
			g.effect(v[len(v)-1])
			v = v[:len(v)-1]
		}
		for len(v) < np {
			v = append(v, null)
		}
		c := call(p.goName, v...).s
		switch {
		case p.generator:
			g.rangeOver(n, c, k)
		case g.want(n):
			t := g.tmp()
			g.p("if %s, ok := %s; ok {", t, c)
			k(val{t, true})
			g.p("}")
		default:
			g.p("if _, ok := %s; ok {", c)
			k(null)
			g.p("}")
		}
	})
}

// altOnce is each for an alternation that is not resumed: its result is
// the first result of the first alternative that has one.
func (g *gen) altOnce(n *ast.Node, k func(val)) {
	// No alternative after one that always has a result is ever reached.
	list := n.EList
	for i, e := range list {
		if g.kind(e) == kOne {
			list = list[:i+1]
			break
		}
	}
	always := g.kind(n) == kOne
	if len(list) == 1 && always {
		g.each(list[0], k)
		return
	}
	result := null
	if g.want(n) {
		result = val{g.tmp(), true}
		g.p("var %s rt.V", result.s)
	}
	f := g.flag()
	g.p("%s := false", f)
	for i, e := range list {
		if i > 0 {
			g.p("if !%s {", f)
		}
		g.bounded(e, func(v val) {
			if g.want(n) {
				g.p("%s = %s", result.s, v.s)
			} else {
				g.effect(v)
			}
			if !(always && i == len(list)-1) {
				g.p("%s = true", f)
			}
		})
		// After "x | break" there is a result: nothing need be tested.
		if i > 0 && i == len(list)-1 && g.term && g.kind(e) == kNone {
			always = true
		}
		if i > 0 {
			g.p("}")
		}
	}
	if always {
		k(result)
		return
	}
	g.p("if %s {", f)
	k(result)
	g.p("}")
}

// ---- if

// ifCore writes the test of the if-then-else n and its branches, each of
// which is written by branch.
func (g *gen) ifCore(n *ast.Node, branch func(*ast.Node)) {
	c, ok := g.boolExpr(n.Expr)
	if !ok {
		switch g.kind(n.Expr) {
		case kNone:
			g.each(n.Expr, g.effect)
			return
		case kOne:
			g.each(n.Expr, g.effect)
			branch(n.ThenExpr)
			return
		}
		if n.ElseExpr == nil {
			g.bounded(n.Expr, func(v val) {
				g.effect(v)
				branch(n.ThenExpr)
			})
			return
		}
		c = g.test(n.Expr)
	}
	g.p("if %s {", c.s)
	branch(n.ThenExpr)
	term := g.term
	if n.ElseExpr == nil {
		g.p("}")
		return
	}
	g.p("} else {")
	if e := unparen(n.ElseExpr); e.Type == "If" && e.Coord != nil {
		g.commented[e.Coord.Line] = true // it is to become "else if"
	}
	start := len(g.lines)
	branch(n.ElseExpr)
	term = term && g.term
	if isOneIf(g.lines[start:]) {
		g.lines[start-1] = "} else " + g.lines[start]
		g.lines = append(g.lines[:start], g.lines[start+1:]...)
	} else {
		g.p("}")
	}
	g.term = term
}

// isOneIf reports whether the lines are exactly one if statement.
func isOneIf(lines []string) bool {
	if len(lines) < 2 || !strings.HasPrefix(lines[0], "if ") {
		return false
	}
	depth := 0
	for i, l := range lines {
		closes, opens := strings.HasPrefix(l, "}"), strings.HasSuffix(l, "{")
		if closes && !opens {
			depth--
			if depth == 0 {
				return i == len(lines)-1
			}
		}
		if opens && !closes {
			depth++
		}
	}
	return false
}

// ifExpr is each for an if-then-else whose result may be used.
func (g *gen) ifExpr(n *ast.Node, k func(val)) {
	switch g.kind(n) {
	case kNone:
		g.ifCore(n, g.stmt)
	case kMulti:
		g.local(n, k, func(yield func(val)) {
			g.ifCore(n, func(b *ast.Node) { g.each(b, yield) })
		})
	default:
		// The branches leave the result in a temporary, so that the
		// continuation is written once.
		result := null
		if g.want(n) {
			result = val{g.tmp(), true}
			g.p("var %s rt.V", result.s)
		}
		f := ""
		if g.kind(n) == kMaybe {
			f = g.flag()
			g.p("%s := false", f)
		}
		g.ifCore(n, func(b *ast.Node) {
			g.bounded(b, func(v val) {
				if g.want(n) {
					g.p("%s = %s", result.s, v.s)
				} else {
					g.effect(v)
				}
				if f != "" {
					g.p("%s = true", f)
				}
			})
		})
		if f != "" {
			g.p("if %s {", f)
			k(result)
			g.p("}")
		} else {
			k(result)
		}
	}
}

// ---- statements and control

// stmt writes n as a statement: its result is not used and it is not
// resumed.
func (g *gen) stmt(n *ast.Node) {
	if n == nil {
		return
	}
	g.comment(n)
	n = unparen(n)
	switch n.Type {
	case "NoOp":
	case "Compound":
		for _, e := range n.ExprList {
			g.stmt(e)
		}
	case "If":
		g.ifCore(n, g.stmt)
	default:
		g.bounded(n, g.effect)
	}
}

// every writes "every e do body" and "suspend e do body".
func (g *gen) every(n *ast.Node) {
	info := &iconLoop{every: true, mark: len(g.loops)}
	g.icon[n.ID] = info
	// A break or next needs a Go loop to act on.  If the control
	// expression is not a generator there is none, so one is made.
	once := g.targeted[n.ID] && (n.Expr == nil || g.kind(n.Expr) != kMulti)
	if once {
		g.openLoop("for range 1 {")
	}
	k := func(v val) {
		if n.Type == "Suspend" {
			g.p("if !yield(%s) {", v.s)
			g.p("return")
			g.p("}")
		} else {
			g.effect(v)
		}
		info.loop = g.innermost()
		g.stmt(n.Body)
	}
	// "suspend e1 | e2" is "suspend e1; suspend e2": the continuation
	// is small enough to write for each alternative.
	var alternatives func(e *ast.Node)
	alternatives = func(e *ast.Node) {
		if a := unparen(e); a.Type == "Alt" && n.Type == "Suspend" && n.Body == nil {
			for _, b := range a.EList {
				alternatives(b)
			}
			return
		}
		g.each(e, k)
	}
	if n.Expr == nil {
		k(null)
	} else {
		alternatives(n.Expr)
	}
	if once {
		g.closeLoop()
	}
}

// while writes while, until and repeat.
func (g *gen) while(n *ast.Node) {
	info := &iconLoop{}
	g.icon[n.ID] = info
	if n.Type == "Repeat" {
		info.loop = g.openLoop("for {")
		g.stmt(n.Expr)
		g.closeLoop()
		return
	}
	until := n.Type == "Until"
	if c, ok := g.boolExpr(n.Expr); ok {
		s := c.s
		if until {
			s = c.not()
		}
		info.loop = g.openLoop("for " + s + " {")
	} else {
		info.loop = g.openLoop("for {")
		c := g.test(n.Expr)
		s := c.not()
		if until {
			s = c.s
		}
		g.p("if %s {", s)
		g.p("break")
		g.p("}")
	}
	g.stmt(n.Body)
	g.closeLoop()
}

func (g *gen) ret(n *ast.Node) {
	if g.cur.generator {
		if n.Expr == nil {
			g.p("yield(nil)")
			g.p("return")
			return
		}
		g.bounded(n.Expr, func(v val) {
			g.p("yield(%s)", v.s)
			g.p("return")
		})
		if !g.term {
			g.p("return")
		}
		return
	}
	if n.Expr == nil {
		g.p("return nil, true")
		return
	}
	g.bounded(n.Expr, func(v val) { g.p("return %s, true", v.s) })
	if !g.term {
		g.p("return nil, false")
	}
}

// exit writes break and next.
func (g *gen) exit(n *ast.Node) {
	if n.Type == "Break" && n.Expr != nil && n.Expr.Type != "NoOp" {
		unsupported(n, "break with an operand")
	}
	info := g.icon[n.Sem.TargetLoop.ID]
	if info == nil {
		panic(fmt.Sprintf("%s: %s has no loop", n.Coord, n.Type))
	}
	if n.Type == "Next" {
		if info.every && n.Sem.Within == "control" {
			return // as &fail: there is no result, so the expression is resumed
		}
		g.jump("continue", info.loop)
		return
	}
	target := info.loop
	if info.every {
		if len(g.loops) <= info.mark {
			unsupported(n, "break in the control expression of every or suspend, before any generator")
		}
		target = g.loops[info.mark]
	}
	g.jump("break", target)
}
