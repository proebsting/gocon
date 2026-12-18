package fastwalk

import (
	"fmt"
	"iter"
	"strconv"
	"strings"

	"gocon/internal/frontend/ast"
	"gocon/rt"
)

// A builder makes the expressions of a procedure from its syntax tree.
type builder struct {
	prog    *Program
	p       *proc
	locals  map[string]int   // the parameters and locals, by name
	statics map[string]*rt.V //
	loops   map[int]expr     // the loops made so far, by node, for break and next
	now     bool             // the next node made is fetched at once: see operands
}

// procedure makes the procedure that d declares.
func (prog *Program) procedure(d *ast.Node) (p *proc, err error) {
	p = &proc{prog: prog, name: d.Ident.Name, nparams: len(d.ParamList), end: d.EndCoord}
	p.varargs = len(d.Accumulate) > 0 && string(d.Accumulate) != "null"
	b := &builder{prog: prog, p: p, locals: map[string]int{}, statics: map[string]*rt.V{}, loops: map[int]expr{}}
	for _, id := range d.ParamList {
		b.local(id.Name)
	}
	for _, l := range d.LocalsList {
		for _, id := range l.IdList {
			if l.Type == "Statics" {
				v := new(rt.V)
				b.statics[id.Name] = v
				p.statics = append(p.statics, v)
				p.snames = append(p.snames, id.Name)
			} else {
				b.local(id.Name)
			}
		}
	}

	// What the builder cannot make is reported as an error of the
	// program, with where it is.
	defer func() {
		if r := recover(); r != nil {
			u, ok := r.(unsupported)
			if !ok {
				panic(r)
			}
			err = u
		}
	}()
	if code := d.Code; code != nil {
		if code.Init != nil {
			p.initial = b.expr(code.Init.Expr)
		}
		if code.Body != nil {
			for _, s := range code.Body.NexprList {
				p.body = append(p.body, b.expr(s))
			}
		}
	}
	arity := p.nparams
	if p.varargs {
		arity = -p.nparams
	}
	p.value = rt.NewProcOf(p.name, arity, p, p.results)
	return p, nil
}

// local returns the index of the local variable called name, which it
// makes if there is none.
func (b *builder) local(name string) int {
	i, ok := b.locals[name]
	if !ok {
		i = len(b.p.names)
		b.locals[name] = i
		b.p.names = append(b.p.names, name)
	}
	return i
}

// unsupported is what the builder cannot make.
type unsupported struct {
	at   *ast.Coord
	what string
}

func (u unsupported) Error() string {
	return fmt.Sprintf("File %s; Line %d: %s is not supported", u.at.File, u.at.Line, u.what)
}

// expr makes the expression of n, which may be nil: an omitted
// expression, which is &null.  An operation of singles is a single.
func (b *builder) expr(n *ast.Node) expr { return singly(b.make(n)) }

func (b *builder) make(n *ast.Node) expr {
	// fetch says that n gives a value only, not a variable: see operands
	fetch := b.now && n != nil && n.Sem != nil && n.Sem.UsedAs == "value"
	b.now = false
	if n == nil {
		return &constant{rt.Null}
	}
	at := n.Coord
	switch n.Type {
	case "Empty", "NoOp":
		return &constant{rt.Null}

	case "Intlit":
		lit := strings.Trim(string(n.Int), `"`)
		if i, err := strconv.Atoi(lit); err == nil {
			return &constant{rt.Int(i)}
		}
		return &constant{rt.BigInt(lit)}

	case "Reallit":
		return &constant{rt.Real(realLiteral(n))}

	case "Stringlit":
		return &constant{rt.Str(bytesOf(n.Str))}

	case "Csetlit":
		return &constant{rt.NewCset(bytesOf(n.Str))}

	case "Ident":
		return b.ident(n)

	case "Key":
		return keyword(n.Name, at.File, at.Line)

	case "Unop":
		return b.unop(n, fetch)

	case "Binop":
		return b.binop(n, fetch)

	case "Sectionop":
		op := sections[n.Op]
		if fetch {
			op = sectionValues[n.Op]
		}
		return &operation{
			at:       at,
			operands: b.operands([]*ast.Node{n.Val, n.Left, n.Right}, false, true, true),
			op:       func(a []rt.V) (rt.V, bool) { return op(a[0], rt.Deref(a[1]), rt.Deref(a[2])) },
			show:     shower(n.Op),
		}

	case "ToBy":
		by := n.ByExpr
		if by == nil {
			by = &ast.Node{Type: "Intlit", Int: []byte("1")}
		}
		return &generator{
			at:       at,
			operands: b.operands([]*ast.Node{n.FromExpr, n.ToExpr, by}, true, true, true),
			op: func(a []rt.V) iter.Seq[rt.V] {
				return rt.ToBy(rt.Deref(a[0]), rt.Deref(a[1]), rt.Deref(a[2]))
			},
			show: shower("to"),
		}

	case "Field":
		name := n.Field.Name
		get := rt.FieldVar
		if fetch {
			get = rt.Field
		}
		return &unary{
			at:      at,
			operand: b.operands([]*ast.Node{n.Expr}, true)[0],
			op:      func(r rt.V) (rt.V, bool) { return get(rt.Deref(r), name), true },
			show:    func(r ...rt.V) string { return "{" + rt.TraceImage(rt.Deref(r[0])) + " . field}" }, // (as Icon shows it)
		}

	case "ListConstructor":
		return &operation{
			at:       at,
			operands: b.operands(n.ExprList, all(len(n.ExprList))...),
			op:       func(a []rt.V) (rt.V, bool) { return rt.NewList(derefs(a)...), true },
		}

	case "Call":
		return b.call(n)

	case "Alt":
		return &alternation{b.exprs(n.EList)}

	case "RepAlt":
		return &repeated{b.expr(n.Expr)}

	case "Limitation":
		return &limitation{at: at, limit: b.operands([]*ast.Node{n.Limit}, true)[0], expr: b.expr(n.Expr)}

	case "Not":
		return &not{b.expr(n.Expr)}

	case "If":
		e := &ifThen{cond: b.expr(n.Expr), then: b.expr(n.ThenExpr)}
		if n.ElseExpr != nil {
			e.els = b.expr(n.ElseExpr)
		}
		return e

	case "Case":
		e := &caseOf{expr: b.operands([]*ast.Node{n.Expr}, true)[0]}
		for _, c := range n.ClauseList {
			e.clauses = append(e.clauses, clause{b.expr(c.Expr), b.expr(c.Body)})
		}
		if n.Dflt != nil {
			e.dflt = b.expr(n.Dflt)
		}
		return e

	case "Compound":
		if len(n.ExprList) == 0 {
			return &constant{rt.Null}
		}
		es := b.exprs(n.ExprList)
		return &compound{stmts: es[:len(es)-1], last: es[len(es)-1]}

	case "Mutual":
		if len(n.ExprList) == 1 { // (e)
			return b.expr(n.ExprList[0])
		}
		if len(n.ExprList) == 0 { // ()
			return &constant{rt.Null}
		}
		return &conjunction{b.exprs(n.ExprList)}

	case "Scan":
		subject := b.operands([]*ast.Node{n.Expr}, n.Op == "?")[0]
		return &scan{at: at, subject: subject, body: b.expr(n.Body), assign: n.Op == "?:="}

	case "Create":
		return &create{at: at, expr: b.expr(n.Expr)}

	case "Every":
		e := &every{}
		b.loops[n.ID] = e
		e.control, e.body = b.expr(n.Expr), b.optional(n.Body)
		return e

	case "While", "Until":
		e := &while{until: n.Type == "Until"}
		b.loops[n.ID] = e
		e.control, e.body = b.expr(n.Expr), b.optional(n.Body)
		return e

	case "Repeat":
		e := &repeat{}
		b.loops[n.ID] = e
		e.body = b.expr(n.Expr)
		return e

	case "Suspend":
		b.p.suspends = true
		e := &suspend{at: at}
		b.loops[n.ID] = e
		e.value, e.body = b.expr(n.Expr), b.optional(n.Body)
		return e

	case "Break":
		e := &brk{loop: b.target(n)}
		if n.Expr != nil && !n.Expr.Empty() {
			e.value = b.expr(n.Expr)
		}
		return e

	case "Next":
		switch b.target(n).(type) {
		case *every, *suspend:
			if n.Sem.Within == "control" {
				return failure{} // in the control expression, as &fail
			}
		}
		return &next{loop: b.target(n)}

	case "Return":
		e := &ret{at: at}
		if n.Expr != nil && !n.Expr.Empty() {
			e.value = b.expr(n.Expr)
		}
		return e

	case "Fail":
		return &ret{at: at, fail: true}
	}
	panic(unsupported{at, "the expression " + n.Type})
}

// operands makes the operands ns of an operation, which dereferences
// those that deref says.  Such an operand's value may be fetched at once,
// and not its variable made, if only its value is wanted (as icon-in-icon's
// analysis says) and only literals, identifiers and keywords are
// evaluated after it: nothing can then change the variable before the
// operation dereferences it.  (This is the rule by which icon-in-icon's IR
// generator sets "rval" on a Var.)  b.now says so to the operand, which
// make reads.
func (b *builder) operands(ns []*ast.Node, deref ...bool) []expr {
	es := make([]expr, len(ns))
	for i, n := range ns {
		b.now = deref[i] && plain(ns[i+1:])
		es[i] = b.expr(n)
	}
	b.now = false
	return es
}

// plain reports whether ns are all literals, identifiers and keywords,
// whose evaluation changes nothing.
func plain(ns []*ast.Node) bool {
	for _, n := range ns {
		if n == nil { // omitted, which is &null
			continue
		}
		switch n.Type {
		case "Intlit", "Reallit", "Stringlit", "Csetlit", "Ident", "Key", "NoOp", "Empty":
		default:
			return false
		}
	}
	return true
}

// all returns n trues.
func all(n int) []bool {
	t := make([]bool, n)
	for i := range t {
		t[i] = true
	}
	return t
}

// exprs makes the expressions of ns.
func (b *builder) exprs(ns []*ast.Node) []expr {
	es := make([]expr, len(ns))
	for i, n := range ns {
		es[i] = b.expr(n)
	}
	return es
}

// optional makes the expression of n, or returns nil if there is none,
// as for the body of a loop.
func (b *builder) optional(n *ast.Node) expr {
	if n == nil || n.Empty() {
		return nil
	}
	return b.expr(n)
}

// target returns the loop that the break or next n leaves.
func (b *builder) target(n *ast.Node) expr {
	if n.Sem != nil && n.Sem.TargetLoop != nil {
		if loop := b.loops[n.Sem.TargetLoop.ID]; loop != nil {
			return loop
		}
	}
	panic(unsupported{n.Coord, strings.ToLower(n.Type) + " outside a loop"})
}

// ident makes an identifier, which is a variable: a local, a static or a
// global.  A procedure, a record constructor and a function of Icon are
// global variables, whose values they are.  A name that is declared
// nowhere is a local, unless it is a function.
func (b *builder) ident(n *ast.Node) expr {
	switch n.Sem.Scope {
	case "parameter", "local":
		return &local{b.locals[n.Name]}
	case "static":
		return &constant{rt.Ref(b.statics[n.Name])}
	case "global":
		return &constant{rt.Ref(b.prog.global(n.Name))}
	}
	if _, ok := rt.Function(n.Name); ok {
		return &constant{rt.Ref(b.prog.global(n.Name))}
	}
	return &local{b.local(n.Name)}
}

// unop makes the operator n of one operand; fetch says that only its
// value is wanted, at once.
func (b *builder) unop(n *ast.Node, fetch bool) expr {
	at := n.Coord
	deref := !takesVar[n.Op] && n.Op != "/" && n.Op != `\` // (which give the operand itself)
	operand := b.operands([]*ast.Node{n.Operand}, deref)[0]
	if n.Op == "@" {
		return &activation{at: at, coexp: operand}
	}
	if op, ok := unaryOps[n.Op]; ok {
		if n.Op == "?" && fetch {
			op = func(x rt.V) (rt.V, bool) { return rt.Rand(rt.Deref(x)) }
		}
		return &unary{at: at, operand: operand, op: op, show: shower(n.Op)}
	}
	if n.Op == "=" {
		return &tabMatch{at: at, operand: operand}
	}
	if op, ok := unaryGens[n.Op]; ok {
		if n.Op == "!" && fetch {
			op = func(x rt.V) iter.Seq[rt.V] { return rt.Bang(rt.Deref(x)) }
		}
		return &generator{
			at:       at,
			operands: []expr{operand},
			op:       func(a []rt.V) iter.Seq[rt.V] { return op(a[0]) },
			show:     shower(n.Op),
		}
	}
	panic(unsupported{at, "the operator " + n.Op})
}

// binop makes the operator n of two operands; fetch says that only its
// value is wanted, at once.
func (b *builder) binop(n *ast.Node, fetch bool) expr {
	at := n.Coord
	derefLeft := !takesVar[n.Op] && !strings.HasSuffix(n.Op, ":=") && n.Op != "&"
	derefRight := n.Op != ":=:" && n.Op != "<->" && n.Op != "&"
	ops := b.operands([]*ast.Node{n.Left, n.Right}, derefLeft, derefRight)
	left, right := ops[0], ops[1]
	switch {
	case n.Op == "&":
		return &conjunction{[]expr{left, right}}
	case n.Op == "@":
		return &activation{at: at, value: left, coexp: right}
	case n.Op == ":=":
		return &assignment{at: at, target: left, value: right, show: shower(":=")}
	case strings.HasSuffix(n.Op, ":=") && n.Op != ":=:":
		// x op:= y, which is x := x op y
		base := strings.TrimSuffix(n.Op, ":=")
		var op func(x, y rt.V) (rt.V, bool)
		switch base {
		case "&":
			op = func(x, y rt.V) (rt.V, bool) { return y, true }
		case "@":
			op = rt.Transmit
		default:
			var ok bool
			if op, ok = binaryOps[base]; !ok {
				panic(unsupported{at, "the operator " + n.Op})
			}
		}
		return &assignment{at: at, target: left, value: right, op: op, show: shower(base)}
	}
	if op, ok := binaryOps[n.Op]; ok {
		if n.Op == "[]" && fetch {
			op = indexValue
		}
		return &binary{at: at, left: left, right: right, op: op, show: shower(n.Op)}
	}
	if op, ok := binaryGens[n.Op]; ok {
		return &generator{
			at:       at,
			operands: []expr{left, right},
			op:       func(a []rt.V) iter.Seq[rt.V] { return op(a[0], a[1]) },
			show:     shower(n.Op),
		}
	}
	panic(unsupported{at, "the operator " + n.Op})
}

// call makes f(e1, e2, ...), and p{e1, e2, ...}, whose argument is a
// list of co-expressions.  An omitted argument is &null.
func (b *builder) call(n *ast.Node) expr {
	e := &call{at: n.Coord, fn: b.expr(n.Fn), once: b.oneResult(n.Fn)}
	if n.Args == nil {
		return e
	}
	if n.Args.Type == "CoexpList" {
		list := &coexpList{}
		for _, a := range n.Args.ExprList {
			list.creates = append(list.creates, &create{at: n.Coord, expr: b.expr(a)})
		}
		e.args = []expr{list}
		return e
	}
	e.args = b.exprs(n.Args.ExprList)
	return e
}

// oneResult reports whether fn, what a call calls, is a procedure,
// record constructor or function whose calls have one result at most,
// and always will be (see oneResult in load.go).
func (b *builder) oneResult(fn *ast.Node) bool {
	if fn == nil || fn.Type != "Ident" || fn.Sem == nil {
		return false
	}
	switch fn.Sem.Scope {
	case "global", "undeclared":
		return b.prog.once[fn.Name]
	}
	return false
}

// realLiteral returns the value of a real literal: as its source text
// has it, where Go reads that so, and otherwise as the tree has it.
func realLiteral(n *ast.Node) float64 {
	if f, err := strconv.ParseFloat(n.SourceText, 64); err == nil && strings.Trim(n.SourceText, "0123456789.eE+-") == "" {
		return f
	}
	f, _ := strconv.ParseFloat(string(n.Real), 64)
	return f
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
