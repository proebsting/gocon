// Package goconc translates a decorated Icon syntax tree into Go source.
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
// continuation would have to be written once for each branch.  The ways
// out of that:
//
//   - If the expression is not resumed (see once), each branch leaves
//     its result in a temporary and the continuation follows.
//   - "suspend e1 | e2" is written as "suspend e1; suspend e2".
//   - A case expression is a Go switch, whose branches are treated as
//     those of an if-then-else are.
//   - Otherwise the expression is made a local function (alt1 :=
//     func(yield ...)) and ranged over.  A break, next, return, fail or
//     suspend inside a local function sets a variable that says where
//     to go and returns from the function; the code after the loop over
//     the function goes there (see closure).
//
// # Programs that pay for what they use
//
// A program that mentions &error has each operation that can raise a
// run-time error written so that it can fail instead (guard.go).  A
// program that calls display or variable keeps a frame for each call,
// and one that uses &level counts its calls.  Other programs have none
// of this.
//
// Last, tidy (tidy.go) takes out of each function the code that is never
// reached and the temporaries that nothing uses.
//
// # Variables
//
// A named variable is a Go variable, and its name is written where its
// value is wanted, as late as Go evaluates it; that gives Icon's late
// dereferencing.  Any other variable (l[i], r.f, !x, the result of a
// procedure) is an rt.Var held in an rt.V, made only where the
// expression is used as a variable.  mode says where that is; where an
// expression is used for its value, the value is fetched directly
// (rt.Index and not rt.IndexVar).  A procedure's results are
// dereferenced by its caller, and only if the procedure can return a
// variable at all (mayVar).
//
// # What decides the shape
//
// kind says whether an expression, as translated here, has no result, one
// result, at most one, or any number.  It is like the "results" that
// ast_sem records, except that it knows what each called procedure is,
// which ast_sem cannot.
package goconc

import (
	"bytes"
	"fmt"
	"go/format"
	"maps"
	"slices"
	"strconv"
	"strings"

	"gocon/internal/frontend/ast"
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
	lv   bool   // the name of a Go variable that is an Icon variable
	heap bool   // lv: the variable is a global or a static
	icon string // lv: the variable's name in the Icon program
}

var null = val{s: "rt.Null", atom: true}

// intLit and strLit are the values of an integer and a string of Go.
func intLit(n string) val { return val{s: "rt.Int(" + n + ")", atom: true} }
func strLit(s string) val { return val{s: "rt.Str(" + strconv.Quote(s) + ")", atom: true} }

func call(fn string, args ...val) val {
	ss := make([]string, len(args))
	for i, a := range args {
		ss[i] = a.s
	}
	return val{s: fn + "(" + strings.Join(ss, ", ") + ")"}
}

// A mode says what the result of an expression is used as.
type mode int

const (
	mValue mode = iota // its value
	mVar               // a variable: it is assigned to
	mName              // a variable whose name is asked for
	mRet               // the result of the procedure: a variable, unless it is a local
)

// A goLoop is a for statement that is open in the code being written.
//
// A switch statement is kept in the same list, because Go's break means
// the switch when it is inside one.
type goLoop struct {
	line  int // index in gen.lines of its header
	label string
	sw    bool // a switch statement
	// "for {" that no break leaves: what follows it is never reached
	forever bool
}

// An iconLoop says what break and next mean for a loop of the program.
type iconLoop struct {
	depth int     // the number of local functions it is inside
	every bool    // every or suspend
	mark  int     // every: the index in gen.loops of its first Go loop
	loop  *goLoop // the Go loop to continue for next; for the others, also to break
}

// A closure is a local iterator function that is being written.  To
// leave it for somewhere outside, as break, next, return, fail and
// suspend may, the code inside sets a variable to say where to and
// returns; the code after the loop that ranges over the function then
// goes there.
type closure struct {
	line  int      // index in gen.lines of its header
	n     int      // its number
	exits []func() // what writes each way out, in the code after the loop
	res   bool     // it has a variable for the value of a return
	yield string   // the name of its yield function
}

type proc struct {
	node      *ast.Node
	name      string
	goName    string
	generator bool
	mayVar    bool        // a result can be a variable
	asValue   bool        // it is used as a value, and not only called
	variadic  bool        // the last parameter is a list of the arguments that are left
	results   []*ast.Node // the expressions of its return and suspend
}

// A function of the run-time system.  arity is the number of arguments
// of the Go function, or -1 if it takes any number.
//
// undo is for a matching function, which moves &pos and, if it is
// resumed, puts it back and fails: it names the generator that does
// that.  Where the call is not resumed, fn is called instead.
type builtin struct {
	fn    string
	kind  kind
	arity int
	undo  string
}

var builtins = map[string]builtin{
	"write":   {"rt.Write", kOne, -1, ""},
	"writes":  {"rt.Writes", kOne, -1, ""},
	"stop":    {"rt.Stop", kOne, -1, ""},
	"read":    {"rt.Read", kMaybe, 1, ""},
	"image":   {"rt.ImageOf", kOne, 1, ""},
	"type":    {"rt.Type", kOne, 1, ""},
	"integer": {"rt.Integer", kMaybe, 1, ""},
	"numeric": {"rt.Numeric", kMaybe, 1, ""},
	"string":  {"rt.String", kMaybe, 1, ""},
	"list":    {"rt.ListOf", kOne, 2, ""},
	"put":     {"rt.Put", kOne, -1, ""},
	"push":    {"rt.Push", kOne, -1, ""},
	"get":     {"rt.Get", kMaybe, 1, ""},
	"pop":     {"rt.Get", kMaybe, 1, ""},
	"pull":    {"rt.Pull", kMaybe, 1, ""},
	"table":   {"rt.TableOf", kOne, 1, ""},
	"set":     {"rt.SetOf", kOne, 1, ""},
	"insert":  {"rt.Insert", kOne, 3, ""},
	"delete":  {"rt.Delete", kOne, 2, ""},
	"member":  {"rt.Member", kMaybe, 2, ""},
	"key":     {"rt.Key", kMulti, 1, ""},
	"seq":     {"rt.Seq", kMulti, 2, ""},

	"cset":    {"rt.CsetOf", kMaybe, 1, ""},
	"left":    {"rt.Left", kOne, 3, ""},
	"right":   {"rt.Right", kOne, 3, ""},
	"center":  {"rt.Center", kOne, 3, ""},
	"trim":    {"rt.Trim", kOne, 2, ""},
	"map":     {"rt.Map", kOne, 3, ""},
	"repl":    {"rt.Repl", kOne, 2, ""},
	"reverse": {"rt.Reverse", kOne, 1, ""},
	"char":    {"rt.Char", kOne, 1, ""},
	"ord":     {"rt.Ord", kOne, 1, ""},

	// the optional s, i, j are passed only if they are written
	"find":  {"rt.Find", kMulti, -1, ""},
	"upto":  {"rt.Upto", kMulti, -1, ""},
	"many":  {"rt.Many", kMaybe, -1, ""},
	"any":   {"rt.Any", kMaybe, -1, ""},
	"match": {"rt.Match", kMaybe, -1, ""},
	"tab":   {"rt.Tab", kMaybe, 1, "rt.TabGen"},
	"move":  {"rt.Move", kMaybe, 1, "rt.MoveGen"},
	"pos":   {"rt.PosIs", kMaybe, 1, ""},

	"sort": {"rt.Sort", kOne, 2, ""},
	"real": {"rt.RealOf", kMaybe, 1, ""},
	"abs":  {"rt.Abs", kOne, 1, ""},

	"copy":     {"rt.Copy", kOne, 1, ""},
	"bal":      {"rt.Bal", kMulti, -1, ""},
	"function": {"rt.Functions", kMulti, 0, ""},
	"entab":    {"rt.Entab", kOne, -1, ""},
	"detab":    {"rt.Detab", kOne, -1, ""},

	"open":   {"rt.Open", kMaybe, -1, ""},
	"close":  {"rt.Close", kOne, 1, ""},
	"flush":  {"rt.Flush", kOne, 1, ""},
	"reads":  {"rt.Reads", kMaybe, 2, ""},
	"seek":   {"rt.Seek", kMaybe, 2, ""},
	"where":  {"rt.Where", kMaybe, 1, ""},
	"remove": {"rt.Remove", kMaybe, 1, ""},
	"rename": {"rt.Rename", kMaybe, 2, ""},
	"getenv": {"rt.Getenv", kMaybe, 1, ""},
	"chdir":  {"rt.Chdir", kMaybe, 1, ""},
	"getch":  {"rt.Getch", kMaybe, 0, ""},
	"getche": {"rt.Getche", kMaybe, 0, ""},
	"kbhit":  {"rt.Kbhit", kMaybe, 0, ""},
	"exit":   {"rt.Exit", kOne, 1, ""},

	"system":     {"rt.System", kOne, 1, ""},
	"name":       {"rt.Name", kOne, 1, ""},
	"delay":      {"rt.Delay", kOne, 1, ""},
	"errorclear": {"rt.ErrorClear", kOne, 0, ""},
	"variable":   {"rt.Variable", kMaybe, 1, ""},
	"display":    {"rt.Display", kOne, 2, ""},
	"runerr":     {"rt.Runerr", kOne, 2, ""},
	"sortf":      {"rt.Sortf", kOne, 2, ""},
	"serial":     {"rt.Serial", kMaybe, 1, ""},
	"collect":    {"rt.Collect", kOne, 2, ""},

	"proc":   {"rt.ProcOf", kMaybe, 2, ""},
	"args":   {"rt.ArgsOf", kOne, 1, ""},
	"iand":   {"rt.Iand", kOne, 2, ""},
	"ior":    {"rt.Ior", kOne, 2, ""},
	"ixor":   {"rt.Ixor", kOne, 2, ""},
	"icom":   {"rt.Icom", kOne, 1, ""},
	"ishift": {"rt.Ishift", kOne, 2, ""},
	"sqrt":   {"rt.Sqrt", kOne, 1, ""},
	"exp":    {"rt.Exp", kOne, 1, ""},
	"log":    {"rt.Log", kOne, 2, ""},
	"sin":    {"rt.Sin", kOne, 1, ""},
	"cos":    {"rt.Cos", kOne, 1, ""},
	"tan":    {"rt.Tan", kOne, 1, ""},
	"asin":   {"rt.Asin", kOne, 1, ""},
	"acos":   {"rt.Acos", kOne, 1, ""},
	"atan":   {"rt.Atan", kOne, 2, ""},
	"dtor":   {"rt.Dtor", kOne, 1, ""},
	"rtod":   {"rt.Rtod", kOne, 1, ""},
}

// iconFunctions has the names of the functions of Icon.  A name that is
// declared nowhere is one of these or a local variable.
var iconFunctions = map[string]bool{}

func init() {
	for _, f := range strings.Fields(`abs acos any args asin atan bal callout center char chdir delay
		close collect copy cos cset delete detab display dtor entab errorclear exit exp find
		flush function get getch getche getenv iand icom image insert integer ior ishift ixor
		kbhit key left list log many map match member move name numeric open ord pop
		pos proc pull push put read reads real remove rename repl reverse right rtod runerr
		seek seq serial set sin sort sortf sqrt stop string system tab table tan trim type
		upto variable where write writes`) {
		iconFunctions[f] = true
	}
	for name := range builtins {
		if !iconFunctions[name] {
			panic(name + " is not a function of Icon")
		}
	}
}

// The keywords that are values or Go variables.  Those of keywordSet can
// be assigned to: rt has SetX for the assignment and XVar for the
// keyword as a variable.
var keywords = map[string]string{
	"null": "rt.Null", "subject": "rt.Subject", "pos": "rt.Pos", "random": "rt.Random",
	"error": "rt.Errors",
	"trace": "rt.Trace", "current": "rt.Current()", "source": "rt.Source()", "main": "rt.MainCo",
	"digits": "rt.Digits", "lcase": "rt.Lcase", "ucase": "rt.Ucase",
	"letters": "rt.Letters", "ascii": "rt.Ascii", "cset": "rt.AllChars",
	"e": "rt.E", "pi": "rt.Pi", "phi": "rt.Phi", "level": "rt.Level",
	"input": "rt.Input", "output": "rt.Output", "errout": "rt.Errout",
	"progname": "rt.Progname", "dump": "rt.Dump",
	// the events of a window
	"lpress": "rt.Int(-1)", "mpress": "rt.Int(-2)", "rpress": "rt.Int(-3)", "lrelease": "rt.Int(-4)",
	"mrelease": "rt.Int(-5)", "rrelease": "rt.Int(-6)", "ldrag": "rt.Int(-7)", "mdrag": "rt.Int(-8)",
	"rdrag": "rt.Int(-9)", "resize": "rt.Int(-10)", "version": "rt.Version", "host": "rt.Host()",
	"date": "rt.Date()", "clock": "rt.Clock()", "dateline": "rt.Dateline()", "time": "rt.Time()",
}

// The keywords that rt has as a value of Go, and what makes an Icon value
// of each.
var keywordGo = map[string]string{"subject": "rt.Str", "pos": "rt.Int", "random": "rt.Int", "level": "rt.Int"}

// keyword returns the value of the keyword called name, or "".
func keyword(name string) string {
	s := keywords[name]
	if conv := keywordGo[name]; conv != "" {
		return conv + "(" + s + ")"
	}
	return s
}

var keywordSet = map[string]bool{"subject": true, "pos": true, "random": true, "trace": true, "error": true,
	"dump": true, "progname": true}

func isPos(n *ast.Node) bool {
	n = unparen(n)
	return n != nil && n.Type == "Key" && n.Name == "pos"
}

// isExchange reports whether op is one of the operators whose two
// operands are both variables.
func isExchange(op string) bool { return op == ":=:" || op == "<->" }

// callable reports whether the identifier n names a procedure, a record
// constructor or a function: what a call may call directly.
func (g *gen) callable(n *ast.Node) bool {
	if n.Sem == nil {
		return false
	}
	return n.Sem.Scope == "global" && (n.Sem.GlobalKind == "procedure" || n.Sem.GlobalKind == "record") ||
		n.Sem.Scope == "undeclared" && builtins[n.Name].fn != ""
}

// isAssignment reports whether op assigns to its left operand, as := and
// +:= do.  The reversible assignment <- is one of these.
func isAssignment(op string) bool {
	if op == "@:=" {
		return true // x @:= y is x := x @ y
	}
	if op == ":=" || op == "<-" || op == "&:=" {
		return true // x &:= y is x := y, since x is a variable and so succeeds
	}
	base, found := strings.CutSuffix(op, ":=")
	return found && (arith[base] != "" || compare[base].fn != "")
}

// cmpAssign returns the comparison of an operator such as <:=, which
// assigns the right operand if the comparison succeeds.
func cmpAssign(op string) (comparison, bool) {
	base, found := strings.CutSuffix(op, ":=")
	c, ok := compare[base]
	return c, found && ok
}

// result returns the result of the comparison c of a with b: b, as the
// comparison converts it.
func (c comparison) result(a, b val) val {
	switch {
	case c.conv == "" || isLiteral(b.s, c.conv) && (c.conv == "rt.StrOf" || isLiteral(a.s, c.conv)):
		return b
	case c.conv == "rt.Num":
		// the right operand becomes real if the left one is
		return call("rt.Coerced", a, b)
	}
	return call(c.conv, b)
}

var arith = map[string]string{
	"+": "rt.Add", "-": "rt.Sub", "*": "rt.Mul", "/": "rt.Div", "%": "rt.Mod",
	"||": "rt.Cat", "++": "rt.Union", "--": "rt.Diff", "**": "rt.Inter", "^": "rt.Pow",
	"|||": "rt.LCat",
}

// The comparisons, and how the result is taken from the right operand.
type comparison struct{ fn, conv string }

var compare = map[string]comparison{
	"<": {"rt.Lt", "rt.Num"}, "<=": {"rt.Le", "rt.Num"}, ">": {"rt.Gt", "rt.Num"},
	">=": {"rt.Ge", "rt.Num"}, "=": {"rt.Eq", "rt.Num"}, "~=": {"rt.Ne", "rt.Num"},
	"<<": {"rt.SLt", "rt.StrOf"}, "<<=": {"rt.SLe", "rt.StrOf"}, ">>": {"rt.SGt", "rt.StrOf"},
	">>=": {"rt.SGe", "rt.StrOf"}, "==": {"rt.SEq", "rt.StrOf"}, "~==": {"rt.SNe", "rt.StrOf"},
	"===": {"rt.Same", ""}, "~===": {"rt.Differ", ""},
}

type gen struct {
	file    *ast.File
	src     map[string][]string // the lines of the source files, by name
	procs   map[string]*proc
	globals map[string]bool
	extKeys map[string]bool // the keywords that extensions have, and whether each can be assigned
	records map[string]bool

	// the procedure being translated
	cur       *proc
	eachLine  bool // each operation sets rt.Line (see stmt)
	lineSet   int  // the line that setLine last stored,
	lineSetAt int  // and len(g.lines) after it
	profile   bool // the program is profiled: see visit
	sites     int  // the sites it has so far
	lines     []string
	term      bool // the last line written was a return, break or continue
	loops     []*goLoop
	late      map[*ast.Node]bool // see findLate
	closures  []*closure         // the local functions that the code being written is inside
	icon      map[int]*iconLoop
	targeted  map[int]bool                            // loops that some break or next names
	breakVals map[int][]*ast.Node                     // the operands of the breaks that leave each loop
	brk       map[int]func(e *ast.Node, leave func()) // what writes "break e" for each loop
	plain     map[int]bool                            // loops that a break with no operand leaves
	ctlBreak  map[int]bool                            // loops that a break in their control expression leaves
	once      map[*ast.Node]bool
	modes     map[*ast.Node]mode
	nodes     map[int]*ast.Node // by node_id
	scans     map[int]string    // the Go variable of each scanning expression, by node_id
	nscan     int
	targets   map[*ast.Node]string // generators whose results are assigned to a variable
	kinds     map[*ast.Node]kind
	commented map[int]bool
	ntmp      int
	nflag     int
	nlabel    int
	nalt      int

	// The program calls something that is not a named procedure, or
	// looks one up by name, so every procedure must be there as a value.
	dynamic bool

	// The procedures and functions that the program may assign to.  Such a
	// name is a variable, and a call of it is a call of its value.
	reassigned map[string]bool

	// The program mentions &error, so an operation that can raise an
	// error is written so that it can fail instead (see guard.go).
	// pending counts the blocks that this has opened and that are to be
	// closed where the continuation that they are in ends.
	errConv bool
	pending []int // for each, the depth of the code inside it
	depth   int   // the number of blocks that are open

	// The program calls display or variable, so each procedure keeps a
	// frame with its variables; frameArgs has the arguments of rt.Enter
	// for the procedure that is being written.
	usesFrames  bool
	frameArgs   string
	frameLocals []string        // its parameters and locals
	usedFuncs   map[string]bool // the functions that the program mentions
	usesIter    bool            // the code names the package iter
}

// Generate returns the Go source of the program whose tree is f.  src is
// the text of the Icon source file, or nil; it is used only for comments.
func Generate(f *ast.File, src []byte) (out []byte, err error) {
	return GeneratePackage(f, src, "main")
}

// GeneratePackage is Generate, but the Go source is that of the package
// called pkg.  If that is not main, the program is run by calling the
// package's function Main.
func GeneratePackage(f *ast.File, src []byte, pkg string) (out []byte, err error) {
	defer func() {
		if r := recover(); r != nil {
			u, ok := r.(*Unsupported)
			if !ok {
				panic(r)
			}
			err = u
		}
	}()
	g := &gen{file: f, profile: f.Profile, procs: map[string]*proc{}, globals: map[string]bool{}, records: map[string]bool{}, src: map[string][]string{}, usedFuncs: map[string]bool{}}
	// The extensions that the program uses.  It is given them as it
	// begins, and the functions of theirs that it names are then the
	// values of global variables.
	g.extKeys = map[string]bool{}
	var extensions strings.Builder
	for _, feature := range f.Features {
		fmt.Fprintf(&extensions, "rt.Feature(%q)\n", feature)
	}
	for _, x := range f.Extensions {
		fmt.Fprintf(&extensions, "rt.Extension(%q, %q)\n", x.Name, x.Manifest)
		for _, name := range x.Funcs {
			fmt.Fprintf(&extensions, "%s = rt.Func(%q)\n", mangle(name), name)
		}
		maps.Copy(g.extKeys, x.Keywords)
	}
	if src != nil {
		g.src[f.SourceFile] = strings.Split(string(src), "\n")
	}
	for name, text := range f.Sources {
		g.src[name] = strings.Split(string(text), "\n")
	}

	// A procedure, record constructor or function is called directly
	// only if its name can never be given another value.  A name can be
	// assigned to wherever it is a variable, as in "every (p | q) := 1",
	// so a name counts as assigned to if it is anywhere but where only
	// its value is had: as what a call calls, an argument of a call, the
	// left operand of "!", or an element of a list.  Every name counts
	// if the program calls variable, which finds the variable of a name
	// given as a string.
	g.reassigned = map[string]bool{}
	called := map[string]bool{}      // the names that are had only as values
	byName := false                  // the program calls variable
	argLists := map[*ast.Node]bool{} // the arguments of the calls
	var find func(n *ast.Node)
	find = func(n *ast.Node) {
		if n.Type == "Call" && n.Args != nil && n.Args.Type != "CoexpList" {
			argLists[n.Args] = true
		}
		for _, c := range n.Children() {
			if c.Type == "Ident" && g.callable(c) {
				valueOnly := n.Type == "Call" && c == n.Fn || argLists[n] ||
					n.Type == "Binop" && n.Op == "!" && c == n.Left || n.Type == "ListConstructor"
				if valueOnly {
					called[c.Name] = true
				} else {
					g.reassigned[c.Name] = true
				}
			}
			if c.Type == "Ident" && c.Sem != nil && c.Sem.Scope == "undeclared" && c.Name == "variable" {
				byName = true
			}
			find(c)
		}
	}
	for _, d := range f.Declarations {
		if d.Type == "ProcDecl" {
			find(d.Code)
		}
	}
	if byName {
		maps.Copy(g.reassigned, called)
	}

	var order []*proc
	for _, d := range f.Declarations {
		switch d.Type {
		case "ProcDecl":
			p := &proc{node: d, name: d.Ident.Name, goName: mangle(d.Ident.Name)}
			p.variadic = len(d.Accumulate) > 0 && string(d.Accumulate) != "null"
			var find func(n *ast.Node)
			find = func(n *ast.Node) {
				g.errConv = g.errConv || n.Type == "Key" && n.Name == "error"
				if n.Type == "Key" && n.Name == "dump" {
					// the termination dump shows what display does
					g.dynamic = true
					g.usesFrames = true
				}
				if n.Type == "Ident" && n.Sem != nil && n.Sem.Scope == "undeclared" {
					switch n.Name {
					case "proc":
						g.dynamic = true // the procedures can be asked for by name
					case "display", "variable":
						g.dynamic = true
						g.usesFrames = true
					}
					if iconFunctions[n.Name] {
						g.usedFuncs[n.Name] = true
					}
				}
				for _, c := range n.Children() {
					find(c)
				}
			}
			find(d.Code)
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
		case "Record":
			g.records[d.Ident.Name] = true
		case "Invocable":
			g.dynamic = true
		case "Link":
			// front.Tree has added the declarations of the files
		default:
			unsupported(d, "a %s declaration", strings.ToLower(d.Type))
		}
	}

	// Find the procedures that can return a variable.  One can if it
	// returns the result of another that can, so this is repeated until
	// nothing changes.
	for _, p := range order {
		var find func(n *ast.Node)
		find = func(n *ast.Node) {
			if (n.Type == "Return" || n.Type == "Suspend") && n.Expr != nil {
				p.results = append(p.results, n.Expr)
			}
			for _, c := range n.Children() {
				find(c)
			}
		}
		find(p.node.Code)
	}
	for changed := true; changed; {
		changed = false
		for _, p := range order {
			for _, e := range p.results {
				if !p.mayVar && g.canBeVar(e) {
					p.mayVar, changed = true, true
				}
			}
		}
	}

	var body bytes.Buffer
	for _, d := range f.Declarations {
		if d.Type == "Record" {
			fields := ""
			for _, id := range d.IdList {
				fields += ", " + strconv.Quote(id.Name)
			}
			fmt.Fprintf(&body, "var %s = rt.NewRecordType(%q%s)\n", mangle(d.Ident.Name), d.Ident.Name, fields)
		}
	}
	declaredVar := map[string]bool{}
	for _, d := range f.Declarations {
		if d.Type == "Global" {
			for _, id := range d.IdList {
				if g.procs[id.Name] == nil && !declaredVar[id.Name] {
					declaredVar[id.Name] = true
					fmt.Fprintf(&body, "var %s rt.V\n", mangle(id.Name))
				}
			}
		}
	}
	for _, p := range order {
		g.usesIter = g.usesIter || p.generator
		body.WriteString("\n")
		body.WriteString(g.procedure(p))
	}
	// The procedures that are values.  They are assigned when the program
	// starts: Go does not let the initial value of a variable refer to a
	// function that refers to the variable.
	var values, inits []string
	for _, p := range order {
		if !p.asValue && !g.dynamic && !g.reassigned[p.name] {
			continue
		}
		args := make([]string, len(p.node.ParamList))
		for i := range args {
			args[i] = fmt.Sprintf("a[%d]", i)
		}
		arity := len(args)
		if p.variadic {
			args[arity-1] = fmt.Sprintf("rt.NewList(a[%d:]...)", arity-1)
			arity = -arity
		}
		param := "a []rt.V"
		if len(args) == 0 {
			param = "[]rt.V"
		}
		c := fmt.Sprintf("%s(%s)", p.goName, strings.Join(args, ", "))
		if !p.generator {
			c = "rt.Result(" + c + ")"
		}
		values = append(values, g.procValue(p))
		inits = append(inits, fmt.Sprintf("%s = rt.NewProc(%q, %d, func(%s) iter.Seq[rt.V] { return %s })",
			g.procValue(p), p.name, arity, param, c))
		if g.reassigned[p.name] {
			inits = append(inits, fmt.Sprintf("rt.Reassigned(%q, &%s)", p.name, g.procValue(p)))
		}
	}
	if g.usesFrames {
		var names, vars []string
		for _, name := range slices.Sorted(maps.Keys(declaredVar)) {
			names = append(names, name)
			vars = append(vars, ", &"+mangle(name))
		}
		inits = append(inits, fmt.Sprintf("rt.Globals(%q%s)", strings.Join(names, " "), strings.Join(vars, "")),
			fmt.Sprintf("rt.Uses(%q)", strings.Join(slices.Sorted(maps.Keys(g.usedFuncs)), " ")))
	}
	if len(values) > 0 {
		g.usesIter = true
		fmt.Fprintf(&body, "\n// The procedures as values.\nvar %s rt.V\n\nfunc init() {\n%s\n}\n",
			strings.Join(values, ", "), strings.Join(inits, "\n"))
	}
	// The functions and record constructors that the program may assign
	// to are variables too, which variable finds by name.
	var named []string
	for _, name := range slices.Sorted(maps.Keys(g.reassigned)) {
		switch {
		case g.records[name]:
			fmt.Fprintf(&body, "var ctor_%s = rt.Constructor(%s) // the program may assign to it\n", name, mangle(name))
			named = append(named, fmt.Sprintf("rt.Reassigned(%q, &ctor_%s)", name, name))
		case g.procs[name] == nil:
			fmt.Fprintf(&body, "var fn_%s = rt.Func(%q) // the program may assign to it\n", name, name)
			named = append(named, fmt.Sprintf("rt.Reassigned(%q, &fn_%s)", name, name))
		}
	}
	if len(named) > 0 {
		fmt.Fprintf(&body, "\nfunc init() {\n%s\n}\n", strings.Join(named, "\n"))
	}
	// A program with no procedure main is built, and stops when it starts
	// with run-time error 117, as in Icon.
	m := g.procs["main"]
	extensions.WriteString("rt.Traces = true // (it traces its co-expressions)\n")
	if g.profile {
		fmt.Fprintf(&extensions, "rt.StartProfile(%d) // (goconc -p)\n", g.sites)
	}
	if g.usesFrames {
		extensions.WriteString("rt.Dumps = true // (the calls have frames, for the termination dump)\n")
	}
	entry := "main"
	if pkg != "main" {
		entry = "Main"
	}
	// main is given the list of the command's arguments
	args := ""
	if m != nil && len(m.node.ParamList) > 0 {
		args = "rt.Args()" + strings.Repeat(", nil", len(m.node.ParamList)-1)
	}
	switch {
	case m == nil:
		fmt.Fprintf(&body, "\nfunc %s() {\n%srt.Run(rt.MissingMain)\n}\n", entry, &extensions)
	case m.generator:
		fmt.Fprintf(&body, "\nfunc %s() {\n%srt.Run(func() {\nfor range %s(%s) {\nbreak\n}\n})\n}\n", entry, &extensions, m.goName, args)
	default:
		fmt.Fprintf(&body, "\nfunc %s() {\n%srt.Run(func() { %s(%s) })\n}\n", entry, &extensions, m.goName, args)
	}

	var b bytes.Buffer
	fmt.Fprintf(&b, "// Code generated by gocon from %s. DO NOT EDIT.\n\npackage %s\n\n", f.SourceFile, pkg)
	if g.usesIter {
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

// madeUp reports whether name looks like t1, ok1, L1, alt1 or scan1.
func madeUp(name string) bool {
	for _, prefix := range []string{"t", "ok", "L", "alt", "scan"} {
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
		return g.cur.goName + "_" + n.Name, true
	case "global":
		if n.Sem.GlobalKind == "variable" {
			return mangle(n.Name), true
		}
		if n.Sem.GlobalKind == "procedure" && g.reassigned[n.Name] {
			return g.procValue(g.procs[n.Name]), true
		}
		if n.Sem.GlobalKind == "record" && g.reassigned[n.Name] {
			return "ctor_" + n.Name, true
		}
	case "undeclared":
		if g.reassigned[n.Name] {
			return "fn_" + n.Name, true
		}
		// A name that no file of the program declares (front.Tree has
		// seen to the others) is a function or a local.
		if !iconFunctions[n.Name] {
			return mangle(n.Name), true
		}
	}
	return "", false
}

// procValue returns the name of the Go variable that has the procedure
// p as a value.
func (g *gen) procValue(p *proc) string {
	name := "proc_" + p.goName
	for g.procs[name] != nil || g.globals[name] || g.records[name] {
		name += "_"
	}
	return name
}

func isLocal(n *ast.Node) bool {
	return n.Sem != nil && n.Sem.Scope != "global" && n.Sem.Scope != "static" &&
		!(n.Sem.Scope == "undeclared" && iconFunctions[n.Name])
}

// canBeVar reports whether a result of n, which is the expression of a
// return or suspend, can be a variable.  A local is not one there: Icon
// dereferences it, since it is about to go away.
func (g *gen) canBeVar(n *ast.Node) bool {
	n = unparen(n)
	if n == nil {
		return false
	}
	switch n.Type {
	case "Ident":
		return n.Sem != nil && (n.Sem.Scope == "static" || n.Sem.Scope == "global" && n.Sem.GlobalKind == "variable")
	case "Field":
		return true
	case "Sectionop":
		return g.canBeVar(n.Val)
	case "Binop":
		switch {
		case n.Op == "[]":
			return true
		case n.Op == "&":
			return g.canBeVar(n.Right)
		case isAssignment(n.Op), isExchange(n.Op):
			return g.canBeVar(n.Left)
		}
	case "Case":
		for _, c := range n.ClauseList {
			if g.canBeVar(c.Body) {
				return true
			}
		}
		return g.canBeVar(n.Dflt)
	case "Unop":
		switch n.Op {
		case "!", "?":
			return true
		case "/", `\`:
			return g.canBeVar(n.Operand)
		}
	case "If":
		return g.canBeVar(n.ThenExpr) || g.canBeVar(n.ElseExpr)
	case "Alt":
		for _, e := range n.EList {
			if g.canBeVar(e) {
				return true
			}
		}
	case "Compound", "Mutual":
		if len(n.ExprList) > 0 {
			return g.canBeVar(n.ExprList[len(n.ExprList)-1])
		}
	case "Call":
		if p := g.userProc(n.Fn); p != nil {
			return p.mayVar
		}
		return g.isDynamic(n) || g.builtin(n.Fn).fn == "rt.Variable"
	}
	return false
}

// isDynamic reports whether the call n calls a value, and not a
// procedure, function or record constructor by its name.
func (g *gen) isDynamic(n *ast.Node) bool {
	fn := n.Fn
	if g.userProc(fn) != nil || g.record(fn) != "" {
		return false
	}
	return !(fn.Type == "Ident" && fn.Sem != nil && fn.Sem.Scope == "undeclared" && iconFunctions[fn.Name]) ||
		g.reassigned[fn.Name]
}

// setMode records in g.modes what the result of n, and of everything in
// it, is used as.
func (g *gen) setMode(n *ast.Node, m mode) {
	g.modes[n] = m
	child := map[*ast.Node]mode{}
	switch n.Type {
	case "Binop":
		switch {
		case isAssignment(n.Op):
			child[n.Left] = mVar
		case isExchange(n.Op):
			child[n.Left], child[n.Right] = mVar, mVar
		case n.Op == "&":
			child[n.Right] = m
		case n.Op == "[]":
			child[n.Left] = m
		}
	case "Sectionop":
		child[n.Val] = m
	case "Scan":
		if n.Op == "?:=" {
			child[n.Expr] = mVar
		}
	case "Unop":
		switch n.Op {
		case "!", "?", "/", `\`:
			child[n.Operand] = m
		}
	case "Mutual", "Compound":
		if len(n.ExprList) > 0 {
			child[n.ExprList[len(n.ExprList)-1]] = m
		}
	case "If":
		child[n.ThenExpr], child[n.ElseExpr] = m, m
	case "Alt":
		for _, e := range n.EList {
			child[e] = m
		}
	case "Return", "Suspend":
		if n.Expr != nil && g.canBeVar(n.Expr) {
			child[n.Expr] = mRet
		}
	}
	for _, c := range n.Children() {
		if c.Type == "Arglist" {
			m := mValue
			if fn := n.Fn; fn != nil && fn.Type == "Ident" && fn.Name == "name" && !g.isDynamic(n) {
				m = mName // name(v) is given the variable
			}
			for i, a := range c.ExprList {
				if a != nil {
					if i == 0 && n.Fn != nil && g.isDynamic(n) {
						g.setMode(a, mName) // what is called may be name (see call)
					} else if n.Fn != nil && g.isDynamic(n) {
						g.setMode(a, mVar) // or an assignment
					} else {
						g.setMode(a, m)
					}
				}
			}
			continue
		}
		g.setMode(c, child[c])
	}
}

func (g *gen) mode(n *ast.Node) mode { return g.modes[unparen(n)] }

// findLate finds the expressions with branches (if, case, alternation),
// and the subscripts, sections and field references, that are an
// operand of an operation with a later operand that may assign.  Icon
// fetches the value of a variable when the operation has all its
// operands, so if such an expression's result is a variable, it is
// passed on as a reference and its value is fetched where it is used.
//
// A later operand that is a generator counts as one that may assign:
// it may be resumed after something that follows the operation has
// assigned, as in "every write(a[i] + (1 to 2) + (a[i] +:= 100))", and
// the operation is then done again with the value that a[i] has by
// then.
func (g *gen) findLate(n *ast.Node) {
	var ops []*ast.Node
	switch n.Type {
	case "Binop":
		if n.Op != "&" && !isAssignment(n.Op) && !isExchange(n.Op) {
			ops = []*ast.Node{n.Left, n.Right}
		}
	case "Call":
		if n.Args != nil {
			ops = n.Args.ExprList
		}
	case "ListConstructor":
		ops = n.ExprList
	case "Sectionop":
		ops = []*ast.Node{n.Val, n.Left, n.Right}
	}
	for i, x := range ops {
		x = unparen(x)
		if x == nil {
			continue
		}
		switch x.Type {
		case "If", "Alt", "Case", "Field", "Sectionop":
		case "Binop":
			if x.Op != "[]" {
				continue
			}
		default:
			continue
		}
		for _, later := range ops[i+1:] {
			if later != nil && (mayAssign(later) || g.kind(later) == kMulti) {
				g.late[x] = true
			}
		}
	}
	for _, c := range n.Children() {
		g.findLate(c)
	}
}

// mayAssign reports whether evaluating n may assign to a variable.
func mayAssign(n *ast.Node) bool {
	switch n.Type {
	case "Call":
		return true
	case "Binop":
		if isAssignment(n.Op) || isExchange(n.Op) {
			return true
		}
	case "Scan":
		if n.Op == "?:=" {
			return true
		}
	}
	for _, c := range n.Children() {
		if mayAssign(c) {
			return true
		}
	}
	return false
}

// lateMode is the mode of n, but that of a variable if n passes on a
// reference (see findLate).
func (g *gen) lateMode(n *ast.Node) mode {
	if m := g.mode(n); m != mValue || !g.late[unparen(n)] {
		return m
	}
	return mVar
}

// fetched returns the result v of n as it is used: if n passes on a
// reference (see findLate), its value.
func (g *gen) fetched(n *ast.Node, v val) val {
	if g.late[unparen(n)] && g.mode(n) == mValue && v.s != "rt.Null" {
		return val{s: "rt.Deref(" + v.s + ")", atom: true}
	}
	return v
}

// box makes v, a result of n, fit to be stored or passed on.  Nothing is
// done unless v is the name of a variable and n is used as a variable:
// then it becomes a reference to that variable.
func (g *gen) box(n *ast.Node, v val) val {
	if !v.lv {
		return v
	}
	if g.late[unparen(n)] && g.mode(n) == mValue {
		return val{s: "rt.Ref(&" + v.s + ")"}
	}
	switch g.mode(n) {
	case mVar:
		return val{s: "rt.Ref(&" + v.s + ")"}
	case mName:
		if v.icon != "" {
			return val{s: fmt.Sprintf("rt.Named(&%s, %q)", v.s, v.icon)}
		}
		return val{s: "rt.Ref(&" + v.s + ")"}
	case mRet:
		if v.heap {
			return val{s: "rt.Ref(&" + v.s + ")"}
		}
	}
	return val{s: v.s, atom: true}
}

// byAddress returns the name of the variable base if x[i] or !x, used in
// mode m, is to be given the variable's address and not its value: that
// is what lets an assignment to a character change a string variable.
func (g *gen) byAddress(base *ast.Node, m mode) (string, bool) {
	base = unparen(base)
	if m == mValue || m == mName || base.Type != "Ident" || m == mRet && isLocal(base) {
		return "", false // (for name, the variable is given with its name: see named)
	}
	return g.variable(base)
}

// named returns v, the result of base, as the variable with its name if
// base is a variable and the name of a part of it is asked for, as in
// name(s[2]), which is "s[2:3]".
func (g *gen) named(v val, m mode) val {
	if m == mName && v.lv && v.icon != "" {
		return val{s: fmt.Sprintf("rt.Named(&%s, %q)", v.s, v.icon), atom: true}
	}
	return v
}

// ---- writing code

func (g *gen) p(format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	if g.errConv {
		g.guarded(line)
	} else {
		g.lines = append(g.lines, line)
	}
	g.term = strings.HasPrefix(line, "return") || strings.HasPrefix(line, "break") ||
		strings.HasPrefix(line, "continue")
}

// setLine writes the store of line in rt.Line, unless the code that
// comes just before is that store.
func (g *gen) setLine(line int) {
	if !g.errConv && g.lineSetAt == len(g.lines) && g.lineSet == line {
		return
	}
	g.p("rt.Line = %d", line)
	g.lineSet, g.lineSetAt = line, len(g.lines)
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
	l := &goLoop{line: len(g.lines), forever: header == "for {"}
	g.p("%s", header)
	g.loops = append(g.loops, l)
	return l
}

func (g *gen) closeLoop() {
	l := g.loops[len(g.loops)-1]
	g.loops = g.loops[:len(g.loops)-1]
	g.p("}")
	g.term = l.forever
}

func (g *gen) openSwitch(header string) {
	g.openLoop(header).sw = true
}

// innermost returns the innermost open loop.
func (g *gen) innermost() *goLoop {
	for i := len(g.loops) - 1; i >= 0; i-- {
		if !g.loops[i].sw {
			return g.loops[i]
		}
	}
	return nil
}

// jump writes a break or continue of the Go loop l, with a label if l is
// not the innermost loop.
func (g *gen) jump(word string, l *goLoop) {
	plain := l == g.innermost()
	if word == "break" {
		plain = l == g.loops[len(g.loops)-1]
		l.forever = false
	}
	if plain {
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
	return val{s: t, atom: true}
}

func (g *gen) want(n *ast.Node) bool {
	return n.Sem != nil && n.Sem.Needs == "value"
}

func (g *gen) comment(n *ast.Node) {
	if n.Coord == nil {
		return
	}
	src, ln := g.src[n.Coord.File], n.Coord.Line
	if ln < 1 || ln > len(src) || g.commented[ln] {
		return
	}
	g.commented[ln] = true
	g.lines = append(g.lines, "// "+strings.ToValidUTF8(strings.TrimSpace(src[ln-1]), "?"))
}

// ---- procedures

func (g *gen) procedure(p *proc) string {
	n := p.node
	g.cur = p
	g.lines = nil
	g.term = false
	g.loops = nil
	g.closures = nil
	g.icon = map[int]*iconLoop{}
	g.targeted = map[int]bool{}
	g.breakVals = map[int][]*ast.Node{}
	g.brk = map[int]func(*ast.Node, func()){}
	g.plain = map[int]bool{}
	g.ctlBreak = map[int]bool{}
	g.once = map[*ast.Node]bool{}
	g.modes = map[*ast.Node]mode{}
	g.nodes = map[int]*ast.Node{}
	g.scans = map[int]string{}
	g.nscan = 0
	g.targets = map[*ast.Node]string{}
	g.kinds = map[*ast.Node]kind{}
	g.commented = map[int]bool{}
	g.ntmp, g.nflag, g.nlabel, g.nalt = 0, 0, 0, 0
	g.pending, g.depth = nil, 0

	declared := map[string]bool{}
	var params, iconParams, locals, statics []string
	for _, id := range n.ParamList {
		declared[id.Name] = true
		params = append(params, mangle(id.Name))
		iconParams = append(iconParams, id.Name)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "var %s_info = &rt.ProcInfo{File: %q, Name: %q}\n", p.goName, n.Coord.File, p.name)
	for _, l := range n.LocalsList {
		for _, id := range l.IdList {
			if declared[id.Name] {
				continue
			}
			declared[id.Name] = true
			if l.Type == "Statics" {
				statics = append(statics, id.Name)
				fmt.Fprintf(&b, "var %s_%s rt.V // static %s\n", p.goName, id.Name, id.Name)
			} else {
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
		g.nodes[n.ID] = n
		switch n.Type {
		case "Ident":
			if parent.Type == "Call" && parent.Fn == n && !g.isDynamic(parent) {
				break
			}
			if _, ok := g.variable(n); !ok {
				break
			}
			if !declared[n.Name] && n.Sem.Scope == "undeclared" && !iconFunctions[n.Name] {
				declared[n.Name] = true
				locals = append(locals, n.Name)
			}
			target := parent.Type == "Binop" && parent.Op == ":=" && unparen(parent.Left) == n
			if !target && g.want(n) {
				reads[n.Name]++
			}
		case "Break", "Next":
			if n.Sem != nil && n.Sem.TargetLoop != nil {
				id := n.Sem.TargetLoop.ID
				g.targeted[id] = true
				if n.Type == "Break" {
					if n.Sem.Within == "control" {
						g.ctlBreak[id] = true
					}
					if n.Expr != nil && !n.Expr.Empty() {
						g.breakVals[id] = append(g.breakVals[id], n.Expr)
					} else {
						g.plain[id] = true
					}
				}
			}
		}
		for _, c := range n.Children() {
			walk(c, n)
		}
	}
	walk(n.Code, n)
	g.mark(n.Code, false)
	g.setMode(n.Code, mValue)
	g.late = map[*ast.Node]bool{}
	g.findLate(n.Code)
	if g.usesFrames {
		// the variables in the order display shows them
		names := slices.Concat(iconParams, locals, statics)
		g.frameArgs = fmt.Sprintf("%q, %q", p.name, strings.Join(names, " "))
		g.frameLocals = nil
		for _, name := range slices.Concat(iconParams, locals) {
			g.frameArgs += ", &" + mangle(name)
			g.frameLocals = append(g.frameLocals, mangle(name))
		}
		for _, name := range statics {
			g.frameArgs += fmt.Sprintf(", &%s_%s", p.goName, name)
		}
	}

	if init := n.Code.Init; init != nil && init.Expr != nil {
		// initial is done once it is entered, however it is left
		started := p.goName + "_started"
		fmt.Fprintf(&b, "var %s bool // the initial clause has been entered\n", started)
		g.p("if !%s {", started)
		g.p("%s = true", started)
		g.stmt(init.Expr)
		g.p("}")
	}
	for _, s := range n.Code.Body.NexprList {
		g.stmt(s)
	}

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
			if reads[l] == 0 && !g.usesFrames {
				fmt.Fprintf(&b, "_ = %s // never read\n", mangle(l))
			}
		}
	}
	// (before the call, so that an error finds the frame, for the dump)
	if g.usesFrames {
		fmt.Fprintf(&b, "frame_ := rt.Enter(%s)\ndefer frame_.Leave()\n", g.frameArgs)
	}
	// the call: for &level, &trace, and the place of a run-time error
	// and the traceback (see rt.Activation)
	args := ""
	if len(params) > 0 {
		args = ", " + strings.Join(params, ", ")
	}
	fmt.Fprintf(&b, "call_ := rt.Begin(%s_info%s)\n", p.goName, args)
	fmt.Fprintf(&b, "defer func() { call_.Leave(recover()%s) }()\n", args)
	if p.generator {
		b.WriteString("yield = call_.Yield(yield)\n")
	}
	b.WriteString(g.siteVisit(n.Coord.File, n.Coord.Line))
	lines, ends := tidy(g.lines)
	for _, l := range lines {
		b.WriteString(l)
		b.WriteString("\n")
	}
	// the end of the procedure, which fails
	if !ends {
		fmt.Fprintf(&b, "rt.Line = %d\n", n.EndCoord.Line)
		b.WriteString(g.siteVisit(n.Coord.File, n.EndCoord.Line))
		if p.generator {
			b.WriteString("call_.Fail()\n")
		} else {
			b.WriteString("return call_.Fail()\n")
		}
	}
	if p.generator {
		b.WriteString("}\n}\n")
	} else {
		b.WriteString("}\n")
	}
	return b.String()
}

// mark finds the expressions that are never resumed and records them in
// g.once.  ast_sem says where an expression is bounded by its context;
// from there it follows for the part of an expression that is evaluated
// last, if what is done with its result cannot fail: once is true for n
// if that holds for the expression that n is part of.
//
// ast_sem takes it that a run-time error ends the program.  Where &error
// may make it a failure, which resumes the operands, bounded (guard.go)
// says which parts are bounded.
func (g *gen) mark(n *ast.Node, once bool) {
	last := map[*ast.Node]bool{}
	if g.errConv {
		for _, c := range bounded(n) {
			last[c] = true
		}
	} else if n.Sem != nil && n.Sem.Boundedness == "bounded" {
		once = true
	}
	g.once[n] = once
	if once && !(g.errConv && resumesOnError(n)) {
		switch n.Type {
		case "Binop":
			_, augmented := strings.CutSuffix(n.Op, ":=")
			if n.Op == "&" || n.Op == "<-" || arith[n.Op] != "" || augmented && compare[strings.TrimSuffix(n.Op, ":=")].fn == "" {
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
		case "Scan":
			last[n.Body] = true
		case "RepAlt", "Limitation":
			last[n.Expr] = true
		case "Case":
			for _, c := range n.ClauseList {
				last[c] = true
			}
			last[n.Dflt] = true
		case "Cclause":
			last[n.Body] = true // once: the case expression is not resumed
		case "If":
			last[n.ThenExpr], last[n.ElseExpr] = true, true
		case "Alt":
			for _, e := range n.EList {
				last[e] = true
			}
		case "Call":
			if g.builtin(n.Fn).kind == kOne && n.Args != nil && n.Args.Type != "CoexpList" && len(n.Args.ExprList) > 0 {
				last[n.Args.ExprList[len(n.Args.ExprList)-1]] = true
			}
		}
	}
	if n.Type == "Break" && n.Expr != nil && n.Sem != nil && n.Sem.TargetLoop != nil {
		// its operand is the result of the loop
		last[n.Expr] = g.once[g.nodes[n.Sem.TargetLoop.ID]]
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
// oneLine returns the line that all of n is on, if it is all on one (0
// if it has none).
func oneLine(n *ast.Node) (int, bool) {
	line, one := 0, true
	var walk func(n *ast.Node)
	walk = func(n *ast.Node) {
		if n == nil || !one {
			return
		}
		if n.Coord != nil && n.Coord.Line > 0 {
			if line != 0 && n.Coord.Line != line {
				one = false
			}
			line = n.Coord.Line
		}
		for _, c := range n.Children() {
			walk(c)
		}
	}
	walk(n)
	return line, one
}

// lineOf sets rt.Line to the line of n, where each operation sets it.
func (g *gen) lineOf(n *ast.Node) {
	if g.eachLine && n.Coord != nil {
		g.setLine(n.Coord.Line)
	}
}

// at writes what is done just before the operation op, after its
// operands, ns, which may be nil: rt.Line is set back to op's line if an
// operand set it to another, and if the program is profiled, op's site
// is visited, as Icon notes the place of an operation there.
func (g *gen) at(op *ast.Node, ns ...*ast.Node) {
	if op == nil || op.Coord == nil {
		return
	}
	if g.eachLine {
		for _, operand := range ns {
			if operand == nil {
				continue
			}
			if line, ok := oneLine(operand); !ok || line != 0 && line != op.Coord.Line {
				g.setLine(op.Coord.Line)
				break
			}
		}
	}
	g.visit(op)
}

// visit writes a visit to the site of n, if the program is profiled (see
// rt.Visit).
func (g *gen) visit(n *ast.Node) {
	if n.Coord != nil {
		if v := g.siteVisit(n.Coord.File, n.Coord.Line); v != "" {
			g.p("%s", strings.TrimSuffix(v, "\n"))
		}
	}
}

// siteVisit returns the line of Go that visits a new site of the line in
// the file, if the program is profiled, and otherwise "".
func (g *gen) siteVisit(file string, line int) string {
	if !g.profile {
		return ""
	}
	g.sites++
	return fmt.Sprintf("rt.Visit(%d, %q, %d)\n", g.sites-1, file, line)
}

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
	if g.errConv && k == kOne && canRaise(n) {
		k = kMaybe
	}
	g.kinds[n] = k
	return k
}

func (g *gen) kind1(n *ast.Node) kind {
	switch n.Type {
	case "Key":
		if assignable, ok := g.extKeys[n.Name]; ok { // an extension has it
			if assignable {
				return kOne
			}
			return kMaybe
		}
		switch n.Name {
		case "fail", "window", "interval", "x", "y", "row", "col", "control", "meta", "shift":
			return kNone // (the last nine for want of a window)
		}
		switch n.Name {
		case "features", "collections", "regions", "storage", "allocated", "errornumber", "errortext", "errorvalue":
			return kMulti
		}
	case "RepAlt":
		k := g.kind(n.Expr)
		switch {
		case k == kMulti && g.once[n]:
			return kMaybe
		case k == kNone || g.once[n]:
			return k
		}
		return kMulti
	case "Limitation":
		k := g.kind(n.Expr)
		if k == kOne || k == kMulti && g.once[n] {
			k = kMaybe // the limit may be 0
		}
		return seq(g.kind(n.Limit), k)
	case "Unop":
		switch n.Op {
		case `\`, "/", "?", "@":
			return seq(g.kind(n.Operand), kMaybe)
		case "!":
			return seq(g.kind(n.Operand), kMulti)
		case "=":
			if g.once[n] {
				return seq(g.kind(n.Operand), kMaybe)
			}
			return seq(g.kind(n.Operand), kMulti)
		}
		return g.kind(n.Operand)
	case "Scan":
		k := g.kind(n.Body)
		if k == kMulti && g.once[n] {
			k = kMaybe
		}
		return seq(g.kind(n.Expr), k)
	case "Binop":
		if _, ok := compare[n.Op]; ok || n.Op == "[]" {
			return seq(g.kind(n.Left), g.kind(n.Right), kMaybe)
		}
		if _, ok := cmpAssign(n.Op); ok || n.Op == "@:=" {
			return seq(g.kind(n.Left), g.kind(n.Right), kMaybe)
		}
		if n.Op == "!" {
			return seq(g.kind(n.Left), g.kind(n.Right), kMulti)
		}
		if n.Op == "@" {
			return seq(g.kind(n.Left), g.kind(n.Right), kMaybe)
		}
		if left := unparen(n.Left); isAssignment(n.Op) && left.Type == "Key" && left.Name == "pos" {
			return seq(g.kind(n.Right), kMaybe)
		}
		if (n.Op == "<-" || n.Op == "<->") && !g.once[n] {
			return seq(g.kind(n.Left), g.kind(n.Right), kMulti) // it undoes what it did
		}
		if isExchange(n.Op) && (isPos(n.Left) || isPos(n.Right)) {
			return seq(g.kind(n.Left), g.kind(n.Right), kMaybe)
		}
		return seq(g.kind(n.Left), g.kind(n.Right))
	case "Field":
		return g.kind(n.Expr)
	case "Sectionop":
		return seq(g.kind(n.Val), g.kind(n.Left), g.kind(n.Right), kMaybe)
	case "ListConstructor":
		ks := []kind{}
		for _, e := range n.ExprList {
			ks = append(ks, g.kind(e))
		}
		return seq(ks...)
	case "Call":
		ks := []kind{}
		if n.Args != nil && n.Args.Type == "CoexpList" {
			return kMulti
		}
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
		} else if b := g.builtin(n.Fn); b.fn != "" {
			ks = append(ks, g.builtinKind(n, b))
		} else if g.isDynamic(n) {
			ks = append(ks, g.kind(n.Fn), kMulti)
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
			// The condition fails, or control leaves from inside it.
			if n.ElseExpr == nil {
				return kNone
			}
			k := g.kind(n.ElseExpr)
			if k == kMulti && g.once[n] {
				return kMaybe
			}
			return k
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
	case "Case":
		if g.kind(n.Expr) == kNone {
			return kNone
		}
		k := kNone // of a value that no clause selects
		if n.Dflt != nil {
			k = g.kind(n.Dflt)
		}
		for _, c := range n.ClauseList {
			k = join(k, g.kind(c.Body))
		}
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
	case "Every", "While", "Until", "Repeat":
		// The results are those of the operand of the break that leaves it.
		k := kNone
		if g.plain[n.ID] {
			k = kMaybe // "break" is "break &null"
		}
		for _, e := range g.breakVals[n.ID] {
			if ke := g.kind(e); ke != kNone {
				k = join(k, join(kNone, ke))
			}
		}
		if k == kMulti && g.once[n] {
			return kMaybe
		}
		return k
	case "Suspend", "Return", "Fail", "Break", "Next":
		return kNone
	}
	return kOne
}

func (g *gen) userProc(fn *ast.Node) *proc {
	if fn != nil && fn.Type == "Ident" && fn.Sem != nil &&
		fn.Sem.Scope == "global" && fn.Sem.GlobalKind == "procedure" && !g.reassigned[fn.Name] {
		return g.procs[fn.Name]
	}
	return nil
}

func (g *gen) builtin(fn *ast.Node) builtin {
	if fn != nil && fn.Type == "Ident" && fn.Sem != nil && fn.Sem.Scope == "undeclared" && !g.reassigned[fn.Name] {
		return builtins[fn.Name]
	}
	return builtin{}
}

// builtinKind is the kind of the call n of the function b.
func (g *gen) builtinKind(n *ast.Node, b builtin) kind {
	if b.undo != "" && !g.once[n] {
		return kMulti
	}
	return b.kind
}

// record returns the Go name of the record type whose constructor fn is.
func (g *gen) record(fn *ast.Node) string {
	if fn != nil && fn.Type == "Ident" && fn.Sem != nil &&
		fn.Sem.Scope == "global" && fn.Sem.GlobalKind == "record" && !g.reassigned[fn.Name] {
		return mangle(fn.Name)
	}
	return ""
}

// fit makes the argument list v the length that the function takes:
// Icon passes null for an argument that is not there and drops one that
// has no parameter, after evaluating it.
func (g *gen) fit(v []val, arity int) []val {
	if arity < 0 {
		return v
	}
	for len(v) > arity {
		g.effect(v[len(v)-1])
		v = v[:len(v)-1]
	}
	for len(v) < arity {
		v = append(v, null)
	}
	return v
}

// ---- expressions that are Go expressions

// simple returns the Go expression for n if it can be written as one,
// with no statements: n always has exactly one result.
func (g *gen) simple(n *ast.Node) (val, bool) {
	n = unparen(n)
	switch n.Type {
	case "Empty", "NoOp":
		return null, true
	case "Ident":
		if name, ok := g.variable(n); ok {
			return val{s: name, atom: true, lv: true, heap: !isLocal(n), icon: n.Name}, true
		}
		// a procedure, record constructor or function as a value
		if p := g.userProc(n); p != nil {
			p.asValue = true
			return val{s: g.procValue(p), atom: true}, true
		}
		if r := g.record(n); r != "" {
			return val{s: "rt.Constructor(" + r + ")", atom: true}, true
		}
		if g.builtin(n).fn != "" {
			return val{s: fmt.Sprintf("rt.Func(%q)", n.Name), atom: true}, true
		}
	case "Intlit":
		if _, err := strconv.Atoi(string(n.Int)); err != nil {
			// a large integer
			return val{s: fmt.Sprintf("rt.BigInt(%q)", strings.Trim(string(n.Int), `"`)), atom: true}, true
		}
		return intLit(string(n.Int)), true
	case "Reallit":
		return val{s: "rt.Real(" + realLiteral(n) + ")", atom: true}, true
	case "Stringlit":
		return strLit(bytesOf(n.Str)), true
	case "Field":
		if g.lateMode(n) != mValue || g.profile { // (a profile visits it)
			break
		}
		if r, ok := g.simple(n.Expr); ok {
			return val{s: fmt.Sprintf("rt.Field(%s, %q)", r.s, n.Field.Name)}, true
		}
	case "ListConstructor":
		if args, ok := g.simples(n.ExprList); ok && !g.profile { // (a profile visits it)
			return call("rt.NewList", args...), true
		}
	case "Csetlit":
		return val{s: "rt.NewCset(" + strconv.Quote(bytesOf(n.Str)) + ")", atom: true}, true
	case "Key":
		if assignable, ok := g.extKeys[n.Name]; ok { // an extension has it
			if !assignable {
				return val{}, false
			}
			if g.mode(n) != mValue {
				return val{s: fmt.Sprintf("rt.KeywordVar(%q)", n.Name)}, true
			}
			return val{s: fmt.Sprintf("rt.Deref(rt.KeywordVar(%q))", n.Name)}, true
		}
		if g.mode(n) != mValue && keywordSet[n.Name] {
			// as a variable
			return val{s: keywords[n.Name] + "Var", atom: true}, true
		}
		if s := keyword(n.Name); s != "" {
			return val{s: s, atom: true}, true
		}
		if n.Coord != nil {
			switch n.Name {
			case "line":
				return intLit(strconv.Itoa(n.Coord.Line)), true
			case "file":
				return strLit(n.Coord.File), true
			}
		}
	case "Unop":
		fn := map[string]string{"-": "rt.Neg", "+": "rt.Num", "*": "rt.Size", "~": "rt.Compl"}[n.Op]
		if fn == "" {
			break
		}
		if a, ok := g.simple(n.Operand); ok {
			if t := unparen(n.Operand).Type; n.Op == "-" && (t == "Intlit" || t == "Reallit") {
				// a negative literal
				if conv, lit, ok := strings.Cut(a.s, "("); ok && (conv == "rt.Int" || conv == "rt.Real") {
					return val{s: conv + "(-" + lit, atom: true}, true
				}
			}
			if !g.profile { // (a profile visits it)
				return call(fn, a), true
			}
		}
	case "Binop":
		fn := arith[n.Op]
		if fn == "" {
			break
		}
		a, ok1 := g.simple(n.Left)
		b, ok2 := g.simple(n.Right)
		if ok1 && ok2 && !g.profile { // (a profile visits it)
			return call(fn, a, b), true
		}
	case "Call":
		if name, ok := g.nameOf(n); ok {
			return name, true
		}
		if n.Args == nil || n.Args.Type == "CoexpList" {
			break
		}
		args, ok := g.simples(n.Args.ExprList)
		if !ok || g.profile { // (a profile visits it)
			break
		}
		if r := g.record(n.Fn); r != "" {
			return call("rt.NewRecord", append([]val{{s: r, atom: true}}, args...)...), true
		}
		if b := g.builtin(n.Fn); b.kind == kOne && (b.arity < 0 || len(args) <= b.arity) {
			return call(b.fn, g.fit(args, b.arity)...), true
		}
	}
	return val{}, false
}

// simples is simple for a list of expressions; a nil one is null.
func (g *gen) simples(ns []*ast.Node) ([]val, bool) {
	var out []val
	for _, e := range ns {
		if e == nil {
			out = append(out, null)
			continue
		}
		a, ok := g.simple(e)
		if !ok {
			return nil, false
		}
		out = append(out, a)
	}
	return out, true
}

// realLiteral returns the Go literal for a real literal: the text of the
// source where Go reads it as the same number, since that keeps every
// digit.
func realLiteral(n *ast.Node) string {
	s := n.SourceText
	if _, err := strconv.ParseFloat(s, 64); err != nil || strings.Trim(s, "0123456789.eE+-") != "" {
		s = string(n.Real)
	}
	if !strings.ContainsAny(s, ".eE") {
		s += ".0"
	}
	return s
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
	if g.profile {
		return cond{}, false // (a profile visits each operation, as a statement)
	}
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
					return cond{a.s + ".IsNull()", 3}, true
				}
				return cond{"!" + a.s + ".IsNull()", 3}, true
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
func (g *gen) operands(op *ast.Node, ns []*ast.Node, k func([]val)) {
	vals := make([]val, len(ns))
	var step func(i int)
	step = func(i int) {
		if i == len(ns) {
			g.at(op, ns...)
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
	if n == nil {
		k(null) // an empty expression, as after the last ";" of { e; }
		return
	}
	if g.errConv {
		k = g.guard(n, k)
	}
	if v, ok := g.simple(n); ok {
		k(v)
		return
	}
	if g.eachLine && n.Coord != nil {
		g.setLine(n.Coord.Line)
	}
	switch n.Type {
	case "Ident":
		unsupported(n, "the function %s", n.Name)

	case "Key":
		if _, ok := g.extKeys[n.Name]; ok { // an extension has it, and it may fail
			t := g.tmp()
			g.p("if %s, ok := rt.KeywordValue(%q); ok {", t, n.Name)
			k(val{s: t, atom: true})
			g.p("}")
			return
		}
		switch n.Name {
		case "fail", "window", "interval", "x", "y", "row", "col", "control", "meta", "shift":
		case "features":
			g.rangeOver(n, "rt.Features()", k)
		case "collections", "regions", "storage", "allocated":
			g.rangeOver(n, "rt."+strings.ToUpper(n.Name[:1])+n.Name[1:]+"()", k)
		case "errornumber", "errortext", "errorvalue":
			g.rangeOver(n, "rt.Error"+strings.ToUpper(n.Name[5:6])+n.Name[6:]+"()", k)
		default:
			unsupported(n, "&%s", n.Name)
		}

	case "Create":
		k(g.create(n))

	case "RepAlt":
		// |e: e again and again, until it has no result at all
		if g.once[n] {
			g.bounded(n.Expr, k) // only its first result is used
			return
		}
		l := g.openLoop("for {")
		l.forever = false
		f := g.flag()
		g.p("%s := false", f)
		g.each(n.Expr, func(v val) {
			g.p("%s = true", f)
			k(v)
		})
		g.p("if !%s {", f)
		g.p("break")
		g.p("}")
		g.closeLoop()

	case "Limitation":
		// e \ n: the limit is evaluated first
		g.each(n.Limit, func(limit val) {
			g.at(n, n.Limit)
			left := g.tmp()
			g.p("%s := rt.Limit(%s) // the results still allowed", left, limit.s)
			g.p("if %s > 0 {", left)
			if g.once[n] {
				g.bounded(n.Expr, k) // only its first result is used
				g.p("}")
				return
			}
			mark := len(g.loops)
			g.each(n.Expr, func(v val) {
				k(v)
				if len(g.loops) > mark && !g.term {
					g.p("%s--", left)
					g.p("if %s == 0 {", left)
					g.jump("break", g.loops[mark])
					g.p("}")
				}
			})
			g.p("}")
		})

	case "Unop":
		g.each(n.Operand, func(a val) {
			g.at(n, n.Operand)
			switch n.Op {
			case "-":
				k(call("rt.Neg", a))
			case "+":
				k(call("rt.Num", a))
			case "*":
				k(call("rt.Size", a))
			case "~":
				k(call("rt.Compl", a))
			case "^":
				k(call("rt.Refresh", a))
			case "@":
				g.maybe(n, call("rt.Activate", a).s, k)
			case ".":
				// the value, now
				if g.want(n) {
					k(g.atomize(val{s: a.s}))
				} else {
					k(null)
				}
			case "=":
				if g.once[n] {
					g.maybe(n, call("rt.TabMatch", a).s, k)
				} else {
					g.rangeOver(n, call("rt.TabMatchGen", a).s, k)
				}
			case `\`, "/":
				// The result is the operand: a variable, if it is one.
				a = g.atomize(a)
				test := a.s
				if !a.lv && g.mode(n) != mValue {
					test = "rt.Deref(" + a.s + ")"
				}
				if n.Op == "/" {
					g.p("if %s.IsNull() {", test)
				} else {
					g.p("if !%s.IsNull() {", test)
				}
				k(a)
				g.p("}")
			case "?":
				if g.mode(n) == mValue {
					g.maybe(n, call("rt.Rand", a).s, k)
				} else if name, ok := g.byAddress(n.Operand, g.mode(n)); ok {
					g.maybe(n, "rt.RandVar(&"+name+")", k)
				} else {
					g.maybe(n, call("rt.RandOf", g.named(a, g.mode(n))).s, k)
				}
			case "!":
				if g.mode(n) == mValue {
					g.rangeOver(n, call("rt.Bang", a).s, k)
				} else if name, ok := g.byAddress(n.Operand, g.mode(n)); ok {
					g.rangeOver(n, "rt.BangVar(&"+name+")", k)
				} else {
					g.rangeOver(n, call("rt.BangOf", g.named(a, g.mode(n))).s, k)
				}
			default:
				unsupported(n, "the operator %s", n.Op)
			}
		})

	case "Binop":
		g.binop(n, k)

	case "Call":
		g.call(n, k)

	case "ToBy":
		g.operands(n, []*ast.Node{n.FromExpr, n.ToExpr, n.ByExpr}, func(v []val) {
			if g.countLoop(n, v, k) {
				return
			}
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
				if !ok || g.errConv && risky(v.s) {
					// (an alternative that can raise an error is one
					// that can fail)
					parts = nil
					break
				}
				parts = append(parts, "yield("+g.box(n, v).s+")")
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

	case "Field":
		g.each(n.Expr, func(r val) {
			g.at(n, n.Expr)
			if g.lateMode(n) == mValue {
				k(val{s: fmt.Sprintf("rt.Field(%s, %q)", r.s, n.Field.Name)})
				return
			}
			v := val{s: fmt.Sprintf("rt.FieldVar(%s, %q)", r.s, n.Field.Name)}
			if g.late[n] {
				v = g.atomize(v) // the variable is found now, and its value later
			}
			k(g.fetched(n, v))
		})

	case "ListConstructor":
		g.operands(n, n.ExprList, func(v []val) { k(call("rt.NewList", v...)) })

	case "Sectionop":
		g.section(n, k)

	case "Scan":
		g.scan(n, k)

	case "Case":
		g.caseExpr(n, k)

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
		if len(n.ExprList) == 0 {
			k(null) // ()
			return
		}
		var step func(i int)
		step = func(i int) {
			if i == len(n.ExprList)-1 {
				g.each(n.ExprList[i], k) // null, if it is omitted
				return
			}
			if n.ExprList[i] == nil {
				step(i + 1)
				return
			}
			g.each(n.ExprList[i], func(v val) {
				g.effect(v)
				step(i + 1)
			})
		}
		step(0)

	case "Every", "Suspend":
		g.loopExpr(n, k, false, func() { g.every(n) })
	case "While", "Until", "Repeat":
		g.loopExpr(n, k, false, func() { g.while(n) })
	case "Return":
		g.ret(n)
	case "Fail":
		g.endScans(g.scansAround(n, nil))
		g.visit(n)
		g.returnFail()
	case "Break", "Next":
		g.exit(n)

	default:
		unsupported(n, "%s", describe(n))
	}
}

func describe(n *ast.Node) string {
	names := map[string]string{}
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
		k(val{s: name, atom: true, lv: true})
	} else if g.want(n) {
		t := g.tmp()
		g.openLoop(fmt.Sprintf("for %s := range %s {", t, seq))
		k(val{s: t, atom: true})
	} else {
		g.openLoop(fmt.Sprintf("for range %s {", seq))
		k(null)
	}
	g.closeLoop()
}

// goInt returns the value v as an int of Go, if it is known to be one
// that is not near the largest: an integer literal, or the size of
// something.  lit is its value if it is a literal.
func (g *gen) goInt(v val) (s string, lit int, isLit, ok bool) {
	if digits, found := strings.CutPrefix(v.s, "rt.Int("); found {
		n, err := strconv.Atoi(strings.TrimSuffix(digits, ")"))
		if err == nil && n > -1<<40 && n < 1<<40 {
			return strconv.Itoa(n), n, true, true
		}
	}
	if x, found := strings.CutPrefix(v.s, "rt.Size("); found && !g.errConv {
		return "rt.Len(" + x, 0, false, true
	}
	return "", 0, false, false
}

// countLoop writes "i to j by k", whose operands are v, as a counting
// loop of Go, if it can: the bounds are known to be integers, and the
// increment is a literal.  Otherwise the loop is over rt.To, which finds
// out what its operands are as the program runs.
func (g *gen) countLoop(n *ast.Node, v []val, k func(val)) bool {
	lo, _, _, ok1 := g.goInt(v[0])
	hi, _, hiLit, ok2 := g.goInt(v[1])
	by := 1
	if n.ByExpr != nil {
		_, n, isLit, ok := g.goInt(v[2])
		if !ok || !isLit || n == 0 {
			return false
		}
		by = n
	}
	if !ok1 || !ok2 {
		return false
	}
	i := g.tmp()
	init, limit := fmt.Sprintf("%s := %s", i, lo), hi
	if !hiLit {
		// the limit is found once
		limit = g.tmp()
		init = fmt.Sprintf("%s, %s := %s, %s", i, limit, lo, hi)
	}
	var cond, step string
	switch {
	case by == 1:
		cond, step = "<=", i+"++"
	case by == -1:
		cond, step = ">=", i+"--"
	case by > 0:
		cond, step = "<=", fmt.Sprintf("%s += %d", i, by)
	default:
		cond, step = ">=", fmt.Sprintf("%s -= %d", i, -by)
	}
	g.openLoop(fmt.Sprintf("for %s; %s %s %s; %s {", init, i, cond, limit, step))
	if name, ok := g.targets[n]; ok {
		// x := i to j: the loop assigns to x
		g.p("%s = rt.Int(%s)", name, i)
		k(val{s: name, atom: true, lv: true})
	} else {
		k(val{s: "rt.Int(" + i + ")", atom: true})
	}
	g.closeLoop()
	return true
}

// local makes the expression n a local iterator function, whose body is
// written by body, and ranges over it.  body is given the continuation
// that yields a result.
func (g *gen) local(n *ast.Node, k func(val), body func(yield func(val))) {
	g.nalt++
	c := &closure{line: len(g.lines), n: g.nalt, yield: "yield"}
	if n.Sem != nil && slices.Contains(n.Sem.Escapes, "suspend") {
		// "yield" is the procedure's, which a suspend inside calls
		c.yield = fmt.Sprintf("yield%d", c.n)
	}
	name := fmt.Sprintf("alt%d", c.n)
	g.p("%s := func(%s func(rt.V) bool) {", name, c.yield)
	saved := g.loops
	g.loops = nil
	g.closures = append(g.closures, c)
	body(func(v val) {
		v = g.box(n, v)
		g.p("if !%s(%s) {", c.yield, v.s)
		g.p("return")
		g.p("}")
	})
	g.closures = g.closures[:len(g.closures)-1]
	g.loops = saved
	g.p("}")
	g.rangeOver(n, name, func(t val) { k(g.fetched(n, t)) })
	for i, exit := range c.exits {
		g.p("if esc%d == %d {", c.n, i+1)
		exit()
		g.p("}")
	}
}

// escape writes the code that leaves the innermost local function for
// somewhere outside it; after writes the rest of the way, and is called
// when the code after the function is written.
func (g *gen) escape(after func()) {
	c := g.closures[len(g.closures)-1]
	if len(c.exits) == 0 {
		g.lines[c.line] = fmt.Sprintf("esc%d := 0 // where to go after alt%d, if it is left\n", c.n, c.n) + g.lines[c.line]
	}
	c.exits = append(c.exits, after)
	g.p("esc%d = %d", c.n, len(c.exits))
	g.p("return")
}

// returnValue writes the return of v from the procedure, and returnFail
// its failure.  The scanning expressions have been ended.
func (g *gen) returnValue(v val) {
	switch {
	case len(g.closures) > 0:
		c := g.closures[len(g.closures)-1]
		res := fmt.Sprintf("res%d", c.n)
		if !c.res {
			c.res = true
			g.lines[c.line] = fmt.Sprintf("var %s rt.V // the value of a return inside alt%d\n", res, c.n) + g.lines[c.line]
		}
		g.p("%s = %s", res, v.s)
		g.escape(func() { g.returnValue(val{s: res, atom: true}) })
	case g.cur.generator:
		g.p("call_.Return(%s)", v.s)
		g.p("yield(%s)", v.s)
		g.p("return")
	default:
		g.p("return call_.Return(%s)", v.s)
	}
}

func (g *gen) returnFail() {
	switch {
	case len(g.closures) > 0:
		g.escape(g.returnFail)
	case g.cur.generator:
		g.p("call_.Fail()")
		g.p("return")
	default:
		g.p("return call_.Fail()")
	}
}

func (g *gen) binop(n *ast.Node, k func(val)) {
	op := n.Op
	pair := []*ast.Node{n.Left, n.Right}
	if isExchange(op) || op == "<-" && !g.once[n] {
		g.reversible(n, k)
		return
	}
	if isAssignment(op) {
		g.assign(n, k)
		return
	}
	if op == "[]" {
		m := g.lateMode(n)
		result := func(fn, base string, i val) {
			if g.want(n) || m != mValue {
				t := g.tmp()
				g.p("if %s, ok := %s(%s, %s); ok {", t, fn, base, i.s)
				k(g.fetched(n, val{s: t, atom: true}))
			} else {
				g.p("if _, ok := %s(%s, %s); ok {", fn, base, i.s)
				k(null)
			}
			g.p("}")
		}
		if name, ok := g.byAddress(n.Left, m); ok {
			g.operands(n, []*ast.Node{n.Right}, func(v []val) { result("rt.IndexVar", "&"+name, v[0]) })
			return
		}
		g.operands(n, pair, func(v []val) {
			if m == mValue {
				result("rt.Index", v[0].s, v[1])
			} else {
				result("rt.IndexOf", g.named(v[0], m).s, v[1])
			}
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
		g.operands(n, pair, func(v []val) { k(call(fn, v...)) })
		return
	}
	if op == "@" {
		g.operands(n, pair, func(v []val) { g.maybe(n, call("rt.Transmit", v...).s, k) })
		return
	}
	if op == "!" {
		g.dynamic = true
		g.operands(n, pair, func(v []val) { g.dynamicCall(n, call("rt.Apply", v...).s, k) })
		return
	}
	if c, ok := compare[op]; ok {
		g.operands(n, pair, func(v []val) {
			a, b := v[0], v[1]
			if g.want(n) {
				a, b = g.atomize(a), g.atomize(b)
			}
			g.p("if %s {", call(c.fn, a, b).s)
			if g.want(n) {
				k(c.result(a, b))
			} else {
				k(null)
			}
			g.p("}")
		})
		return
	}
	unsupported(n, "the operator %s", op)
}

// assign writes x := e and x op:= e.
func (g *gen) assign(n *ast.Node, k func(val)) {
	fn := arith[strings.TrimSuffix(n.Op, ":=")] // "" for := and for <-
	cmp, isCmp := cmpAssign(n.Op)
	if left := unparen(n.Left); left.Type == "Key" && g.kind(left) == kNone {
		return // a keyword that always fails, as &window without graphics
	} else if left.Type == "Key" && !g.extKeys[left.Name] {
		cur := val{s: keyword(left.Name), atom: true}
		set := "rt.Set" + strings.TrimPrefix(keywords[left.Name], "rt.")
		if !keywordSet[left.Name] || isCmp {
			unsupported(n, "assignment to &%s with %s", left.Name, n.Op)
		}
		g.each(n.Right, func(v val) {
			g.at(n, n.Right)
			if fn != "" {
				v = call(fn, cur, v)
			}
			if left.Name != "pos" {
				g.p("%s(%s)", set, v.s)
				k(cur)
				return
			}
			g.p("if rt.SetPos(%s) {", v.s)
			k(cur)
			g.p("}")
		})
		return
	} else if left.Type == "Ident" {
		if _, ok := g.variable(left); !ok {
			unsupported(n, "assignment to %s, which is not a variable", left.Name)
		}
		if fn == "" && !isCmp && n.Op != "@:=" {
			name, _ := g.variable(left)
			g.targets[unparen(n.Right)] = name
		}
	}
	g.each(n.Left, func(x val) {
		// x is the name of a variable or an rt.Var
		x = g.atomize(x)
		g.each(n.Right, func(v val) {
			g.at(n, n.Left, n.Right)
			old := x
			if !x.lv {
				old = call("rt.Deref", x)
			}
			switch {
			case n.Op == "@:=":
				t := g.tmp()
				g.p("if %s, ok := rt.Transmit(%s, %s); ok {", t, old.s, v.s)
				g.store(n, x, val{s: t, atom: true}, k)
				g.p("}")
				return
			case isCmp:
				// x <:= y assigns y if x < y
				v = g.atomize(v)
				g.p("if %s {", call(cmp.fn, old, v).s)
				g.store(n, x, cmp.result(old, v), k)
				g.p("}")
				return
			case fn != "":
				v = call(fn, old, v)
			}
			g.store(n, x, v, k)
		})
	})
}

// store writes the assignment of v to x, which is the name of a variable
// or an rt.Var, and passes on the result of n, the assignment.
func (g *gen) store(n *ast.Node, x, v val, k func(val)) {
	switch {
	case !x.lv:
		g.p("rt.Assign(%s, %s)", x.s, v.s)
	case v.s != x.s:
		g.p("%s = %s", x.s, v.s)
	}
	switch {
	case x.lv || g.mode(n) != mValue:
		k(x)
	case g.want(n):
		k(call("rt.Deref", x))
	default:
		k(null)
	}
}

// scan writes "s ? e" and "x ?:= e", which is "x := (x ? e)".
func (g *gen) scan(n *ast.Node, k func(val)) {
	switch n.Op {
	case "?":
		g.each(n.Expr, func(s val) { g.scanWith(n, s, g.want(n), k) })
	case "?:=":
		g.each(n.Expr, func(x val) {
			x = g.atomize(x)
			s := x
			if !x.lv {
				s = call("rt.Deref", x)
			}
			g.scanWith(n, s, true, func(v val) { g.store(n, x, v, k) })
		})
	default:
		unsupported(n, "the operator %s", n.Op)
	}
}

// scanWith writes the scanning expression n for the subject s; want is
// whether the result of the body is used.
func (g *gen) scanWith(n *ast.Node, s val, want bool, k func(val)) {
	{
		g.nscan++
		name := fmt.Sprintf("scan%d", g.nscan)
		g.scans[n.ID] = name
		g.at(n, n.Expr)
		g.p("%s := rt.Scan(%s)", name, s.s)
		bk := g.kind(n.Body)
		switch {
		case !want && n.Sem != nil && n.Sem.Needs == "nothing" && (n.Op != "?" || g.kind(n.Expr) != kMulti):
			// a statement (but if the subject is a generator, a body
			// that fails resumes it)
			g.bounded(n.Body, g.effect)
			if !g.term {
				g.p("%s.End()", name)
				k(null)
			}
		case g.once[n] || bk != kMulti:
			// There is at most one result.  It is kept while the
			// scan is ended, and then passed on.
			result := null
			if want {
				result = val{s: g.tmp(), atom: true}
				g.p("var %s rt.V", result.s)
			}
			f := ""
			if bk != kOne {
				f = g.flag()
				g.p("%s := false", f)
			}
			g.bounded(n.Body, func(v val) {
				if want {
					g.p("%s = %s", result.s, v.s)
				} else {
					g.effect(v)
				}
				if f != "" {
					g.p("%s = true", f)
				}
			})
			if g.term {
				return
			}
			g.p("%s.End()", name)
			if f == "" {
				k(result)
				return
			}
			g.p("if %s {", f)
			k(result)
			g.p("}")
		default:
			// For each result the outer subject comes back, and
			// the inner one returns if the scan is resumed.
			g.each(n.Body, func(v val) {
				if want {
					v = g.atomize(v)
				} else {
					g.effect(v)
					v = null
				}
				g.p("%s.Swap()", name)
				k(v)
				if !g.term {
					g.p("%s.Swap()", name)
				}
			})
			g.p("%s.End()", name)
		}
	}
}

// scansAround returns the Go variables of the scanning expressions that
// n is inside, innermost first, out to but not including the one that
// stop refers to.
func (g *gen) scansAround(n *ast.Node, stop *ast.Ref) []string {
	var out []string
	if n.Sem == nil {
		return nil
	}
	for ref := n.Sem.EnclosingScan; ref != nil && (stop == nil || ref.ID != stop.ID); {
		if name := g.scans[ref.ID]; name != "" {
			out = append(out, name)
		}
		scan := g.nodes[ref.ID]
		if scan == nil || scan.Sem == nil {
			break
		}
		ref = scan.Sem.EnclosingScan
	}
	return out
}

// endScans writes the end of each of the scanning expressions that
// control is about to leave.
func (g *gen) endScans(names []string) {
	for _, name := range names {
		g.p("%s.End()", name)
	}
}

// reversible writes x :=: y, x <-> y and, where it may be resumed, x <- e.
// An assignment that may be resumed is a generator in the run-time
// system, which undoes the assignment if it is resumed.
func (g *gen) reversible(n *ast.Node, k func(val)) {
	asVar := func(v val) string {
		if v.lv {
			return "rt.Ref(&" + v.s + ")"
		}
		return v.s
	}
	// The result is the left operand, as a variable.
	result := func(x val) val {
		switch {
		case x.lv || g.mode(n) != mValue:
			return x
		case g.want(n):
			return val{s: "rt.Deref(" + x.s + ")", atom: true}
		}
		return null
	}
	g.each(n.Left, func(x val) {
		x = g.atomize(x)
		g.each(n.Right, func(y val) {
			switch {
			case n.Op == "<-":
				g.openLoop(fmt.Sprintf("for range rt.RevAssign(%s, %s) {", asVar(x), y.s))
			case n.Op == "<->" && !g.once[n]:
				g.openLoop(fmt.Sprintf("for range rt.RevSwap(%s, %s) {", asVar(x), asVar(y)))
			case x.lv && y.lv:
				g.p("%s, %s = %s, %s", x.s, y.s, y.s, x.s)
				k(result(x))
				return
			case g.kind(n) == kOne:
				g.p("rt.Swap(%s, %s)", asVar(x), asVar(y))
				k(result(x))
				return
			default:
				// an exchange with &pos can fail
				g.p("if rt.Swap(%s, %s) {", asVar(x), asVar(y))
				k(result(x))
				g.p("}")
				return
			}
			k(result(x))
			g.closeLoop()
		})
	})
}

// caseValues returns the values that the expression of a case clause
// selects, if they can be the cases of a Go switch: it is a simple
// expression, or an alternation of them.
func (g *gen) caseValues(n *ast.Node) ([]string, bool) {
	n = unparen(n)
	if n.Type == "Alt" {
		var out []string
		for _, e := range n.EList {
			vs, ok := g.caseValues(e)
			if !ok {
				return nil, false
			}
			out = append(out, vs...)
		}
		return out, true
	}
	v, ok := g.simple(n)
	return []string{v.s}, ok
}

// caseCore writes the selection of a clause of the case expression n;
// the body of each clause is written by branch.
//
// Go's switch tries the cases in order, so the case expression is a
// switch whose cases compare with rt.Same, which is Icon's ===, if the
// values to select by are simple.  If not, the number of the clause is
// found first, and the switch is on that.
func (g *gen) caseCore(n *ast.Node, branch func(*ast.Node)) {
	g.bounded(n.Expr, func(x val) {
		var cases [][]string
		plain := true
		for _, c := range n.ClauseList {
			vs, ok := g.caseValues(c.Expr)
			plain = plain && ok && !g.profile // (a profile visits each clause)
			cases = append(cases, vs)
		}
		x = g.atomize(x)
		if plain {
			for _, vs := range cases {
				for i, v := range vs {
					vs[i] = fmt.Sprintf("rt.Same(%s, %s)", x.s, v)
				}
			}
			g.openSwitch("switch {")
		} else {
			sel := g.tmp()
			g.p("%s := 0 // the clause selected", sel)
			for i, c := range n.ClauseList {
				if i > 0 {
					g.p("if %s == 0 {", sel)
				}
				mark := len(g.loops)
				g.each(c.Expr, func(v val) {
					g.visit(c)
					g.p("if rt.Same(%s, %s) {", x.s, v.s)
					g.p("%s = %d", sel, i+1)
					if len(g.loops) > mark {
						g.jump("break", g.loops[mark])
					}
					g.p("}")
				})
				if i > 0 {
					g.p("}")
				}
				cases[i] = []string{strconv.Itoa(i + 1)}
			}
			g.openSwitch("switch " + sel + " {")
		}
		for i, c := range n.ClauseList {
			g.p("case %s:", strings.Join(cases[i], ", "))
			branch(c.Body)
		}
		if n.Dflt != nil {
			g.p("default:")
			branch(n.Dflt)
		}
		g.closeLoop()
	})
}

// caseExpr is each for a case expression whose result may be used.
func (g *gen) caseExpr(n *ast.Node, k func(val)) {
	switch g.kind(n) {
	case kNone:
		g.caseCore(n, g.stmt)
	case kMulti:
		g.local(n, k, func(yield func(val)) {
			g.caseCore(n, func(b *ast.Node) { g.each(b, yield) })
		})
	default:
		g.merge(n, k, func(branch func(*ast.Node)) { g.caseCore(n, branch) })
	}
}

// merge writes an expression that has branches and at most one result,
// with the code of k once, after it: each branch leaves its result in a
// temporary.  core writes the expression, given what writes a branch.
func (g *gen) merge(n *ast.Node, k func(val), core func(branch func(*ast.Node))) {
	result := null
	if g.want(n) {
		result = val{s: g.tmp(), atom: true}
		g.p("var %s rt.V", result.s)
	}
	f := ""
	if g.kind(n) == kMaybe {
		f = g.flag()
		g.p("%s := false", f)
	}
	core(func(b *ast.Node) {
		g.bounded(b, func(v val) {
			if g.want(n) {
				g.p("%s = %s", result.s, g.box(n, v).s)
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
		k(g.fetched(n, result))
		g.p("}")
	} else {
		k(g.fetched(n, result))
	}
}

// section writes x[i:j], x[i+:n] and x[i-:n].
func (g *gen) section(n *ast.Node, k func(val)) {
	m := g.lateMode(n)
	result := func(fn, base string, v []val) {
		i, j := v[0], v[1]
		switch n.Op {
		case "[+:]":
			fn = strings.Replace(fn, "Section", "SectionLen", 1)
		case "[-:]":
			fn = strings.Replace(fn, "Section", "SectionLen", 1)
			j = call("rt.Neg", j)
		}
		t := "_"
		if g.want(n) || m != mValue {
			t = g.tmp()
		}
		g.p("if %s, ok := %s(%s, %s, %s); ok {", t, fn, base, i.s, j.s)
		if t == "_" {
			k(null)
		} else {
			k(g.fetched(n, val{s: t, atom: true}))
		}
		g.p("}")
	}
	if name, ok := g.byAddress(n.Val, m); ok {
		g.operands(n, []*ast.Node{n.Left, n.Right}, func(v []val) { result("rt.SectionVar", "&"+name, v) })
		return
	}
	g.operands(n, []*ast.Node{n.Val, n.Left, n.Right}, func(v []val) {
		if m == mValue {
			result("rt.Section", v[0].s, v[1:])
		} else {
			result("rt.SectionOf", g.named(v[0], m).s, v[1:])
		}
	})
}

// isLiteral reports whether the Go expression s is a literal of the type
// that conv converts to, so that the conversion is not needed.
func isLiteral(s, conv string) bool {
	if conv == "rt.StrOf" {
		return strings.HasPrefix(s, `rt.Str("`)
	}
	lit, ok := strings.CutPrefix(s, "rt.Int(")
	_, err := strconv.Atoi(strings.TrimSuffix(lit, ")"))
	return ok && err == nil
}

func (g *gen) call(n *ast.Node, k func(val)) {
	var args []*ast.Node
	if n.Args != nil {
		args = n.Args.ExprList
	}
	if name, ok := g.nameOf(n); ok {
		k(name)
		return
	}
	if n.Args != nil && n.Args.Type == "CoexpList" {
		// p{e1, e2}: the argument is a list of co-expressions
		creates := make([]val, len(args))
		for i, e := range args {
			creates[i] = g.createOf(n, e, true)
		}
		list := g.atomize(call("rt.NewList", creates...))
		g.dynamic = true
		g.each(n.Fn, func(f val) {
			if p := g.userProc(n.Fn); p != nil {
				p.asValue = true
				f = val{s: g.procValue(p), atom: true}
			}
			g.dynamicCall(n, call("rt.Call", f, list).s, k)
		})
		return
	}
	if r := g.record(n.Fn); r != "" {
		g.operands(n, args, func(v []val) {
			k(call("rt.NewRecord", append([]val{{s: r, atom: true}}, v...)...))
		})
		return
	}
	if b := g.builtin(n.Fn); b.fn == "rt.Variable" && len(args) == 1 {
		// the result is a variable, whose value may be what is wanted
		g.each(args[0], func(v val) {
			if g.mode(n) == mValue && !g.want(n) {
				g.p("if _, ok := rt.Variable(%s); ok {", v.s)
				k(null)
				g.p("}")
				return
			}
			t := g.tmp()
			g.p("if %s, ok := rt.Variable(%s); ok {", t, v.s)
			if g.mode(n) == mValue {
				k(val{s: "rt.Deref(" + t + ")", atom: true})
			} else {
				k(val{s: t, atom: true})
			}
			g.p("}")
		})
		return
	}
	if b := g.builtin(n.Fn); b.fn != "" {
		g.operands(n, args, func(v []val) {
			v = g.fit(v, b.arity)
			switch g.builtinKind(n, b) {
			case kOne:
				k(call(b.fn, v...))
			case kMaybe:
				g.maybe(n, call(b.fn, v...).s, k)
			default:
				fn := b.fn
				if b.undo != "" {
					fn = b.undo
				}
				g.rangeOver(n, call(fn, v...).s, k)
			}
		})
		return
	}
	p := g.userProc(n.Fn)
	if p == nil {
		if !g.isDynamic(n) {
			unsupported(n, "the function %s", n.Fn.Name)
		}
		g.dynamic = true
		g.operands(n, append([]*ast.Node{n.Fn}, args...), func(v []val) {
			// What is called may be name or an assignment, which are
			// given their arguments as variables (see setMode).  The
			// others are given their values by rt.Call.  If the first
			// is an identifier, it is passed with its name, for name.
			name := ""
			if len(args) > 0 && v[1].lv {
				name = v[1].icon
			}
			for i := 1; i < len(v); i++ {
				if v[i].lv {
					v[i] = val{s: "rt.Ref(&" + v[i].s + ")", atom: true}
				}
			}
			if name != "" {
				named := append([]val{v[0], {s: fmt.Sprintf("%q", name), atom: true}}, v[1:]...)
				g.dynamicCall(n, call("rt.CallNamed", named...).s, k)
				return
			}
			g.dynamicCall(n, call("rt.Call", v...).s, k)
		})
		return
	}
	g.operands(n, args, func(v []val) {
		if p.variadic {
			// the last parameter is a list of the arguments from there on
			fixed := len(p.node.ParamList) - 1
			v = g.fit(v, max(len(v), fixed))
			v = append(v[:fixed:fixed], call("rt.NewList", v[fixed:]...))
		}
		c := call(p.goName, g.fit(v, len(p.node.ParamList))...).s
		// The result may be a variable, and its value may be wanted.
		// Icon fetches it late, when the operation that uses it has
		// all its operands (after "f() + g()" has called g), so the
		// rt.Deref is written where the value is used.
		result := func(t val) {
			if p.mayVar && g.mode(n) == mValue {
				t = val{s: "rt.Deref(" + t.s + ")", atom: true}
			}
			k(t)
		}
		switch {
		case p.generator:
			if p.mayVar {
				delete(g.targets, n)
			}
			g.rangeOver(n, c, result)
		case g.want(n) || g.mode(n) != mValue:
			t := g.tmp()
			g.p("if %s, ok := %s; ok {", t, c)
			result(val{s: t, atom: true})
			g.p("}")
		default:
			g.ifOK(c, k)
		}
	})
}

// create writes "create e" and returns the co-expression.
//
// The expression is a function that returns an iterator.  It has its
// own copies of the local variables that it uses, which the function is
// given the values of.
func (g *gen) create(n *ast.Node) val {
	if n.Sem != nil && len(n.Sem.Escapes) > 0 {
		unsupported(n, "%s inside a co-expression", strings.Join(n.Sem.Escapes, ", "))
	}
	return g.createOf(n, n.Expr, g.want(n))
}

// nameOf returns the result of the call n if it is name(v) for a variable
// v that the program names.
func (g *gen) nameOf(n *ast.Node) (val, bool) {
	fn := n.Fn
	if fn.Type != "Ident" || fn.Name != "name" || g.isDynamic(n) || n.Args == nil || len(n.Args.ExprList) != 1 {
		return val{}, false
	}
	a := unparen(n.Args.ExprList[0])
	if a == nil || a.Type != "Ident" {
		return val{}, false
	}
	return strLit(a.Name), true
}

// createOf writes the co-expression of the expression e, which is the
// operand of the create n or one of the expressions of p{...}.
func (g *gen) createOf(n, e *ast.Node, want bool) val {
	n = &ast.Node{Type: "Create", Expr: e, Coord: n.Coord}
	// the locals it uses, and how often it reads each
	var names []string
	reads := map[string]int{}
	var find func(e, parent *ast.Node)
	find = func(e, parent *ast.Node) {
		if name, ok := g.variable(e); ok && isLocal(e) {
			if _, seen := reads[name]; !seen {
				names = append(names, name)
				reads[name] = 0
			}
			if !(parent.Type == "Binop" && parent.Op == ":=" && unparen(parent.Left) == e) {
				reads[name]++
			}
		}
		for _, c := range e.Children() {
			find(c, e)
		}
	}
	find(n.Expr, n)
	if g.usesFrames {
		// display shows the co-expression's copy of every local
		for _, name := range g.frameLocals {
			if _, seen := reads[name]; !seen {
				names = append(names, name)
				reads[name] = 1
			}
		}
	}

	t, def := "_", "="
	if want {
		t, def = g.tmp(), ":="
	}
	if len(names) == 0 {
		g.p("%s %s rt.Create(nil, func([]rt.V) iter.Seq[rt.V] {", t, def)
	} else {
		g.p("%s %s rt.Create([]rt.V{%s}, func(v []rt.V) iter.Seq[rt.V] {", t, def, strings.Join(names, ", "))
		from := make([]string, len(names))
		for i := range names {
			from[i] = fmt.Sprintf("v[%d]", i)
		}
		g.p("%s := %s // its own copies", strings.Join(names, ", "), strings.Join(from, ", "))
		for _, name := range names {
			if reads[name] == 0 {
				g.p("_ = %s // never read", name)
			}
		}
	}
	g.p("return func(yield func(rt.V) bool) {")
	if g.usesFrames {
		g.p("defer rt.Enter(%s).Leave()", g.frameArgs)
	}
	saved := g.loops
	g.loops = nil
	g.each(n.Expr, func(v val) {
		g.p("if !yield(%s) {", g.box(n.Expr, v).s)
		g.p("return")
		g.p("}")
	})
	g.loops = saved
	g.p("}")
	g.p("})")
	g.usesIter = true
	if t == "_" {
		return null
	}
	return val{s: t, atom: true}
}

// dynamicCall writes the call c of a value, for the expression n.  The
// results are a sequence, and any of them may be a variable.
func (g *gen) dynamicCall(n *ast.Node, c string, k func(val)) {
	delete(g.targets, n)
	g.rangeOver(n, c, func(t val) {
		if g.want(n) && g.mode(n) == mValue {
			t = val{s: "rt.Deref(" + t.s + ")", atom: true}
		}
		k(t)
	})
}

// maybe writes the call c, which returns a value and whether it
// succeeded, with the code of k for its success.
func (g *gen) maybe(n *ast.Node, c string, k func(val)) {
	if !g.want(n) && g.mode(n) == mValue {
		g.ifOK(c, k)
		return
	}
	t := g.tmp()
	g.p("if %s, ok := %s; ok {", t, c)
	k(val{s: t, atom: true})
	g.p("}")
}

// ifOK writes a call that may fail and whose result is not used, with
// the code of k for its success.  If there is no such code, the call is
// all there is.
func (g *gen) ifOK(c string, k func(val)) {
	g.p("if _, ok := %s; ok {", c)
	start := len(g.lines)
	k(null)
	if len(g.lines) == start {
		g.lines[start-1] = c
		return
	}
	g.p("}")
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
	switch unparen(list[0]).Type {
	case "Break", "Next", "Return", "Fail":
		g.each(list[0], g.effect) // control leaves: the rest is never reached
		return
	}
	result := null
	if g.want(n) {
		result = val{s: g.tmp(), atom: true}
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
				g.p("%s = %s", result.s, g.box(n, v).s)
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
		k(g.fetched(n, result))
		return
	}
	g.p("if %s {", f)
	k(g.fetched(n, result))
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
			// it fails, unless control leaves from inside it
			g.each(n.Expr, g.effect)
			if !g.term && n.ElseExpr != nil {
				branch(n.ElseExpr)
			}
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
		g.lineSetAt = -1 // (what is just before is not what it was)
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
		g.merge(n, k, func(branch func(*ast.Node)) { g.ifCore(n, branch) })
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
	if g.errConv {
		// what error conversion opens in a statement is closed at its end
		defer g.closeTo(len(g.pending))
	}
	// rt.Line is the line of what the program does, for a run-time
	// error and &trace.  If the statement is all on one line, that is
	// set as it begins; otherwise each operation sets it (see each and
	// operands).  A statement inside this one does as it needs.
	defer func(saved bool) { g.eachLine = saved }(g.eachLine)
	if line, ok := oneLine(n); ok {
		if line > 0 && n.Type != "Compound" {
			g.setLine(line)
		}
		g.eachLine = false
	} else {
		g.eachLine = true
	}
	switch n.Type {
	case "Empty", "NoOp":
	case "Compound":
		for _, e := range n.ExprList {
			g.stmt(e)
		}
	case "If":
		g.ifCore(n, g.stmt)
	case "Case":
		g.caseCore(n, g.stmt)
	case "Every":
		g.loopExpr(n, nil, true, func() { g.every(n) })
	case "While", "Until", "Repeat":
		g.loopExpr(n, nil, true, func() { g.while(n) })
	default:
		g.bounded(n, g.effect)
	}
}

// every writes "every e do body" and "suspend e do body".
func (g *gen) every(n *ast.Node) {
	info := &iconLoop{every: true, mark: len(g.loops), depth: len(g.closures)}
	g.icon[n.ID] = info
	// A break or next needs a Go loop to act on.  If the control
	// expression is not a generator there is none, so one is made.
	once := g.targeted[n.ID] && (n.Expr == nil || g.kind(n.Expr) != kMulti || g.ctlBreak[n.ID])
	if once {
		g.openLoop("for range 1 {")
	}
	k := func(v val) {
		if n.Type == "Suspend" {
			// While the caller runs, the subject is the one outside
			// every scanning expression that the suspend is in.
			scans := g.scansAround(n, nil)
			v = g.box(n.Expr, v)
			if len(scans) > 0 {
				v = g.atomize(v)
			}
			for _, name := range scans {
				g.p("%s.Swap()", name)
			}
			g.lineOf(n) // (its own, though its operand may be on another)
			g.visit(n)
			if g.usesFrames {
				g.p("frame_.Out() // while the caller runs")
			}
			g.p("if !yield(%s) {", v.s)
			if g.usesFrames {
				g.p("frame_.In()")
			}
			g.returnFail() // the caller wants no more
			g.p("}")
			if g.usesFrames {
				g.p("frame_.In()")
			}
			for i := len(scans) - 1; i >= 0; i-- {
				g.p("%s.Swap()", scans[i])
			}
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
	info := &iconLoop{depth: len(g.closures)}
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
		info.loop.forever = false
	}
	g.stmt(n.Body)
	g.closeLoop()
}

func (g *gen) ret(n *ast.Node) {
	scans := g.scansAround(n, nil)
	// leave writes the return of the value v; the value is found before
	// the scanning expressions are ended.
	leave := func(v val) {
		v = g.box(n.Expr, v)
		if len(scans) > 0 {
			v = g.atomize(v)
		}
		g.endScans(scans)
		g.lineOf(n) // (its own, though its operand may be on another)
		g.visit(n)
		g.returnValue(v)
	}
	if n.Expr == nil {
		leave(null)
		return
	}
	g.bounded(n.Expr, leave)
	if g.term {
		return
	}
	g.endScans(scans)
	g.returnFail()
}

// loopExpr writes a loop, which loop does, with what is needed for a
// "break e" that leaves it: the results of e are those of the loop.
// stmt says that the loop is a statement, whose result is not used.
//
// If the loop can have several results it is a local iterator function,
// and "break e" yields the results of e and returns.  Otherwise the
// result is left in a temporary for the code after the loop.
func (g *gen) loopExpr(n *ast.Node, k func(val), stmt bool, loop func()) {
	if len(g.breakVals[n.ID]) == 0 && (stmt || !g.plain[n.ID]) {
		loop()
		return
	}
	switch kind := g.kind(n); {
	case stmt || kind == kNone:
		g.brk[n.ID] = func(e *ast.Node, leave func()) {
			g.each(e, func(v val) {
				g.effect(v)
				leave()
			})
			leave()
		}
		loop()
	case kind == kMulti:
		g.local(n, k, func(yield func(val)) {
			g.brk[n.ID] = func(e *ast.Node, leave func()) {
				g.each(e, yield)
				if !g.term {
					g.p("return")
				}
			}
			loop()
		})
	default:
		result := null
		if g.want(n) {
			result = val{s: g.tmp(), atom: true}
			g.p("var %s rt.V", result.s)
		}
		f := g.flag()
		g.p("%s := false", f)
		g.brk[n.ID] = func(e *ast.Node, leave func()) {
			g.each(e, func(v val) {
				if g.want(n) {
					g.p("%s = %s", result.s, g.box(n, v).s)
				} else {
					g.effect(v)
				}
				g.p("%s = true", f)
				leave()
			})
			leave()
		}
		loop()
		g.p("if %s {", f)
		k(result)
		g.p("}")
	}
}

// exit writes break and next.
func (g *gen) exit(n *ast.Node) {
	info := g.icon[n.Sem.TargetLoop.ID]
	if info == nil {
		panic(fmt.Sprintf("%s: %s has no loop", n.Coord, n.Type))
	}
	if n.Type == "Next" && info.every && n.Sem.Within == "control" {
		return // as &fail: there is no result, so the expression is resumed
	}
	if info.depth < len(g.closures) {
		// The loop is outside the local function that this is in.
		g.endScans(g.scansAround(n, g.nodes[n.Sem.TargetLoop.ID].Sem.EnclosingScan))
		g.escape(func() { g.exit(n) })
		return
	}
	if n.Type == "Next" {
		g.endScans(g.scansAround(n, g.nodes[n.Sem.TargetLoop.ID].Sem.EnclosingScan))
		g.jump("continue", info.loop)
		return
	}
	g.endScans(g.scansAround(n, g.nodes[n.Sem.TargetLoop.ID].Sem.EnclosingScan))
	leave := func() {
		if g.term {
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
	// The operand is evaluated outside the loop, as far as Icon is
	// concerned, and its results are those of the loop.  With no
	// operand the result is null.
	operand := n.Expr
	if operand.Empty() {
		operand = nil
	}
	write := g.brk[n.Sem.TargetLoop.ID]
	switch {
	case write != nil:
		write(operand, leave)
	case operand != nil:
		unsupported(n, "break with an operand, out of %s", strings.ToLower(g.nodes[n.Sem.TargetLoop.ID].Type))
	default:
		leave()
	}
}

// Undeclared returns a line, as Icon's linker writes it, for each
// identifier of the program that is declared nowhere and is not a
// function, and so is a local variable of the procedure it is in.
func Undeclared(f *ast.File) []string {
	var lines []string
	for _, d := range f.Declarations {
		if d.Type != "ProcDecl" {
			continue
		}
		seen := map[string]bool{}
		var walk func(n *ast.Node)
		walk = func(n *ast.Node) {
			if n.Type == "Ident" && n.Sem != nil && n.Sem.Scope == "undeclared" && !iconFunctions[n.Name] && !seen[n.Name] {
				seen[n.Name] = true
				file := f.SourceFile
				if n.Coord != nil {
					file = n.Coord.File
				}
				lines = append(lines, fmt.Sprintf("%s: %q: undeclared identifier, procedure %s", file, n.Name, d.Ident.Name))
			}
			for _, c := range n.Children() {
				walk(c)
			}
		}
		walk(d)
	}
	return lines
}
