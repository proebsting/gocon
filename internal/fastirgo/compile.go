package fastirgo

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/format"
	"maps"
	"slices"
	"strconv"
	"strings"

	"gocon/rt"
)

// Compile returns the Go of the program whose IR is in files, which
// "jcont -fd -i" wrote; name is what &progname is to be.  The Go is
// package main, and imports gocon/rt and gocon/internal/fastirgo/run, so it
// is built inside gocon's module.
func Compile(name string, files ...string) ([]byte, error) {
	var docs []jDoc
	for _, file := range files {
		d, err := read(file)
		if err != nil {
			return nil, err
		}
		docs = append(docs, d)
	}
	c := &compiler{index: map[string]int{}, lits: map[string]string{},
		declared: map[string]string{}, suspends: map[string]bool{}}

	// The declarations first, so that a procedure knows which of the
	// names it uses are global.
	for _, d := range docs {
		for _, dc := range d.Declarations {
			switch dc.Type {
			case "Global":
				for _, n := range dc.NameList {
					c.global(n)
					c.declared[n] = "global"
				}
			case "Record":
				fields := ""
				for _, f := range dc.FieldList {
					fields += ", " + strconv.Quote(f)
				}
				c.inits = append(c.inits, fmt.Sprintf("globals[%d] = rt.Constructor(rt.NewRecordType(%q%s))",
					c.global(dc.Name), dc.Name, fields))
				c.declared[dc.Name] = "record"
			case "Function":
				c.global(dc.Name)
				c.declared[dc.Name] = "procedure"
				c.suspends[dc.Name] = len(dc.Suspends) > 0 && string(dc.Suspends) != "null"
			}
		}
	}
	c.uses(docs)
	for _, d := range docs {
		for _, dc := range d.Declarations {
			if dc.Type == "Function" {
				if err := c.procedure(dc); err != nil {
					return nil, err
				}
			}
		}
	}
	return c.program(name)
}

// A compiler has what is known of the program so far, and its code.
type compiler struct {
	names []string       // the globals
	index map[string]int // of each global, by name
	inits []string       // what main does to give globals their values

	lits    map[string]string // the literals made once: name, by Go
	litList []string          // their declarations, in order

	procs []string     // of the procedures, the Go names
	code  bytes.Buffer // of the procedures

	// What the program uses that costs every procedure something
	frames  bool // display, variable or name: the locals are in the frame, where these find them
	errConv bool // &error: an operation that can raise an error is written so that it can fail

	// What is known of the globals that name procedures (see fixed)
	other    map[string]bool   // the globals used other than to be called
	declared map[string]string // what each global is declared as: "procedure", "record" or "global"
	suspends map[string]bool   // the procedures that may have more than one result
}

// uses finds whether the program may call display, variable or name,
// or use &dump, or mention &error, and which globals are fixed (see
// compiler).
func (c *compiler) uses(docs []jDoc) {
	reach := map[string]bool{"display": true, "variable": true, "name": true}
	c.other = map[string]bool{}
	for _, d := range docs {
		for _, dc := range d.Declarations {
			if dc.Type != "Function" {
				continue
			}
			declared := slices.Concat(dc.ParamList, dc.LocalList, dc.StaticList)
			p := &procedure{d: dc}
			p.load()
			for k, in := range p.insns {
				switch in.Type {
				case "Var":
					if slices.Contains(declared, in.Name) {
						break // (not the global)
					}
					_, global := c.index[in.Name]
					if reach[in.Name] && !global {
						c.frames = true
					}
					if in.Rval == nil && !p.calledOnly(k) {
						c.other[in.Name] = true
					}
				case "StrLit": // (what may be called by its name)
					if reach[literalBytes(in.Val)] {
						c.frames = true
					}
				case "Key":
					switch in.Name {
					case "dump":
						c.frames = true
					case "error":
						c.errConv = true
					}
				}
			}
		}
	}
}

// fixed reports whether the global name names a procedure, a record
// constructor or a function of the run-time system, and keeps it: the
// program never assigns it, nor uses it other than to call it.
func (c *compiler) fixed(name string) bool {
	_, function := rt.Function(name)
	kind := c.declared[name]
	return !c.other[name] && !c.frames && (kind == "procedure" || kind == "record" || kind == "" && function)
}

// calledOnly reports whether the variable that the instruction k puts
// in its temporary is only called: whatever reads the temporary before
// it is set again calls it.
func (p *procedure) calledOnly(k int) bool {
	t := p.insns[k].Lhs
	if t == nil {
		return true
	}
	if p.preds == nil {
		p.preds = p.predecessors()
	}
	next := make([][]int, len(p.preds))
	for j, from := range p.preds {
		for _, i := range from {
			next[i] = append(next[i], j)
		}
	}
	seen := map[int]bool{}
	work := slices.Clone(next[k])
	for len(work) > 0 {
		j := work[len(work)-1]
		work = work[:len(work)-1]
		if seen[j] || j >= len(p.insns) {
			continue
		}
		seen[j] = true
		in := &p.insns[j]
		reads := p.readNames(in)
		if in.Type == "Call" && in.Fn.Name == t.Name {
			reads = p.readNames(&jInsn{ArgList: in.ArgList}) // (what it calls is not one)
		}
		if slices.Contains(reads, t.Name) {
			return false
		}
		if in.Lhs == nil || in.Lhs.Name != t.Name {
			work = append(work, next[j]...)
		}
	}
	return true
}

// global returns the index of the global variable called name, which it
// makes if there is none.
func (c *compiler) global(name string) int {
	i, ok := c.index[name]
	if !ok {
		i = len(c.names)
		c.index[name] = i
		c.names = append(c.names, name)
	}
	return i
}

// literal returns the name of a package variable whose value is the Go
// expr, which is evaluated once.
func (c *compiler) literal(expr string) string {
	name, ok := c.lits[expr]
	if !ok {
		name = fmt.Sprintf("lit%d", len(c.lits))
		c.lits[expr] = name
		c.litList = append(c.litList, fmt.Sprintf("%s = %s", name, expr))
	}
	return name
}

// program returns the Go of the whole program.
func (c *compiler) program(name string) ([]byte, error) {
	var b bytes.Buffer
	fmt.Fprintf(&b, "// Code generated by fastirgo from Jcon's IR. DO NOT EDIT.\n\npackage main\n\n")
	fmt.Fprintf(&b, "import (\n\"os\"\n\n\"gocon/internal/fastirgo/run\"\n\"gocon/rt\"\n)\n\n")
	fmt.Fprintf(&b, "// the global variables, which are\n")
	for i, n := range c.names {
		fmt.Fprintf(&b, "//\t%d\t%s\n", i, n)
	}
	fmt.Fprintf(&b, "var globals = make([]rt.V, %d)\n\n", len(c.names))
	fmt.Fprintf(&b, "var program = &run.Program{\nName: %q,\nNames: %#v,\nGlobals: globals,\nProcs: []*run.Proc{%s},\n}\n\n",
		name, c.names, strings.Join(c.procs, ", "))
	if len(c.litList) > 0 {
		fmt.Fprintf(&b, "// the literals that are made once\nvar (\n%s\n)\n\n", strings.Join(c.litList, "\n"))
	}
	fmt.Fprintf(&b, "func main() {\n%s\nprogram.Run(os.Args[1:])\n}\n\n", strings.Join(c.inits, "\n"))
	b.Write(c.code.Bytes())
	src, err := format.Source(b.Bytes())
	if err != nil {
		return b.Bytes(), fmt.Errorf("the Go made is wrong: %v", err)
	}
	return src, nil
}

// A procedure is what is known of one as it is compiled.
type procedure struct {
	d       jDecl
	names   []string        // the variables in the frame: the parameters, and perhaps the locals
	local   map[string]int  // their index, by name
	goLocal map[string]bool // the locals that are Go variables (l_name)
	static  map[string]int  //
	insns   []jInsn         // the instructions of all the chunks
	chunk   []int           // where the chunk of each instruction begins
	labels  map[string]int  // the first instruction of each chunk
	labelAt map[int]string  // and the reverse
	resumed map[string]bool // the sites that are resumed

	ntmps int // the temporaries are numbered below this

	// What each temporary is known to hold at each instruction (see
	// facts): the Go of the variable it is (such as v[2], a local), or
	// "value" if it is a value and not a variable.  It is known from the
	// instructions before, in the same chunk, which have been carried out
	// if the instruction is, and Jcon's IR does not change a temporary
	// that is still to be read.  known is that of the instruction being
	// compiled.
	knownAt []map[int]string
	known   map[int]string
	vars    map[int]string  // the Go of each Var, by instruction
	cells   map[int]string  // the variable of each Var
	varsIn  map[int]byte    // and where it is (see variable)
	cellIn  map[string]byte // where each variable is, by its Go

	// What the code reads (see read), as it is first written; the code
	// is written again, final, without what sets a temporary that it
	// never reads
	wasRead map[int]map[int]bool // by function
	readBy  []map[int]bool       // by function, the temporaries it has that are read (see readIn)
	final   bool
	ops     map[int]operator // the operator of each OpFunction and Key
	errConv bool             // (the compiler's: see it)

	// The Go functions of the code (see functions.go)
	fn    []int // the function of each instruction, or -1 if nothing goes to it
	funcs []*function
	cur   int // the function being compiled

	// How each site that is resumed is resumed (see modes)
	mode map[string]byte
	// The temporary whose value each join is given (see deliveries)
	delivered map[string]int
	preds     [][]int // the instructions that may come before each
	reached   []bool  // the instructions that may be carried out (see reach)
}

// read returns the Go of the temporary n, which the code reads.
func (p *procedure) read(n int) string {
	if p.wasRead[p.cur] == nil {
		p.wasRead[p.cur] = map[int]bool{}
	}
	p.wasRead[p.cur][n] = true
	return p.t(n)
}

// isRead says whether the code of the function being compiled may read
// the temporary n, as it has it.  Until the code is written final, it
// may.
func (p *procedure) isRead(n int) bool {
	return !p.final || p.readBy[p.cur][n]
}

// readIn says whether the code reads the temporary n of the function i:
// its own, which only it has (see place), or that of its world.
func (p *procedure) readIn(i, n int) bool {
	if slices.Contains(p.funcs[i].locals, p.t(n)) {
		return p.wasRead[i][n]
	}
	for j, f := range p.funcs {
		if f.world == p.funcs[i].world && p.wasRead[j][n] {
			return true
		}
	}
	return false
}

// dest returns the temporary that the instruction k sets, or -1 if none
// or if the code never reads it.
func (p *procedure) dest(k int) int {
	if t := p.tmp(p.insns[k].Lhs); t >= 0 && p.isRead(t) {
		return t
	}
	return -1
}

// mentions notes that the code of the function being compiled names the
// frame's variables (v), the statics (s) or the globals (g), as in is,
// for its world to declare them.
func (p *procedure) mentions(in byte) {
	if in != 0 {
		p.funcs[p.funcs[p.cur].world].names[in] = true
	}
}

// tmp returns the number of the temporary t, which is the IR's: t3 is
// tmp3.
func (p *procedure) tmp(t *jTmp) int {
	if t == nil {
		return -1
	}
	n, err := strconv.Atoi(strings.TrimPrefix(t.Name, "tmp"))
	if err != nil || n < 0 {
		panic("fastirgo: a temporary called " + t.Name)
	}
	p.ntmps = max(p.ntmps, n+1)
	return n
}

// t returns the Go of the temporary n, a Go variable.
func (p *procedure) t(n int) string {
	return fmt.Sprintf("tmp%d", n) // (as the IR names it)
}

func numbered(m map[string]int, id string) int {
	i, ok := m[id]
	if !ok {
		i = len(m)
		m[id] = i
	}
	return i
}

func (p *procedure) label(l *jLabel) int {
	if l == nil {
		return -1
	}
	return p.labels[l.Value]
}

// load puts the instructions of the procedure's chunks in p.insns, and
// notes its labels and the sites that are resumed.
func (p *procedure) load() {
	p.labels, p.labelAt, p.resumed = map[string]int{}, map[int]string{}, map[string]bool{}
	for _, ch := range p.d.CodeList {
		p.labels[ch.Label.Value] = len(p.insns)
		p.labelAt[len(p.insns)] = ch.Label.Value
		start := len(p.insns)
		for _, in := range ch.InsnList {
			if in.Type == "ResumeSite" {
				p.resumed[in.Site.ID] = true
			}
			p.insns = append(p.insns, in)
			p.chunk = append(p.chunk, start)
		}
	}
}

// procedure compiles the procedure d: the Go function that is its code,
// and the run.Proc that has it.
func (c *compiler) procedure(d jDecl) (err error) {
	p := &procedure{
		d: d, local: map[string]int{}, goLocal: map[string]bool{}, static: map[string]int{},
		labels: map[string]int{}, labelAt: map[int]string{}, resumed: map[string]bool{},
		vars: map[int]string{}, cells: map[int]string{}, varsIn: map[int]byte{}, cellIn: map[string]byte{}, ops: map[int]operator{},
		wasRead: map[int]map[int]bool{},
		mode:    map[string]byte{}, errConv: c.errConv,
	}
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("procedure %s: %v", d.Name, r)
		}
	}()
	p.names = append(p.names, d.ParamList...)
	if c.frames {
		p.names = append(p.names, d.LocalList...)
	} else {
		for _, n := range d.LocalList {
			p.goLocal[n] = true
		}
	}
	for i, n := range p.names {
		p.local[n] = i
	}
	for i, n := range d.StaticList {
		p.static[n] = i
	}
	p.load()
	p.keepVariables()
	c.modes(p)
	c.facts(p)
	if err := p.functions(); err != nil {
		return fmt.Errorf("procedure %s: %v", d.Name, err)
	}
	if err := p.arrivals(); err != nil {
		return fmt.Errorf("procedure %s: %v", d.Name, err)
	}
	p.deliveries()
	p.reach()
	p.place()

	// The instructions as the run-time system has them, for errors and
	// tracing
	var table bytes.Buffer
	for k := range p.insns {
		table.WriteString(p.insn(k) + ",\n")
	}

	name := d.Name
	c.procs = append(c.procs, "proc_"+name)
	w := &c.code
	params := strings.Join(d.ParamList, ", ")
	if d.Accumulate != nil {
		params += "[]"
	}
	fmt.Fprintf(w, "// ---- procedure %s(%s)\n\n", name, params)
	fmt.Fprintf(w, "var proc_%s = &run.Proc{\n", name)
	fmt.Fprintf(w, "Name: %q, Params: %d, Varargs: %v,\n", name, len(d.ParamList), d.Accumulate != nil)
	fmt.Fprintf(w, "Names: %#v,\n", p.names)
	if len(d.StaticList) > 0 {
		fmt.Fprintf(w, "Statics: make([]rt.V, %d), Snames: %#v,\n", len(d.StaticList), d.StaticList)
	}
	maxArgs := 0
	for _, in := range p.insns {
		if in.Type == "Call" {
			maxArgs = max(maxArgs, len(in.ArgList))
		}
	}
	fmt.Fprintf(w, "Temps: %d, MaxArgs: %d, Suspends: %v,\n", p.ntmps, maxArgs, len(d.Suspends) > 0 && string(d.Suspends) != "null")
	fmt.Fprintf(w, "Insns: insns_%s,\n}\n\n", name)
	// (Its Code is set apart, since the code may call the procedure.)
	fmt.Fprintf(w, "func init() { proc_%s.Code = code_%s }\n\n", name, name)
	c.function(p, 0) // (to learn what the code reads)
	p.final = true
	// (The temporaries that no code reads are not declared.)
	tmp := map[string]int{}
	for n := range p.ntmps {
		tmp[p.t(n)] = n
	}
	p.readBy = make([]map[int]bool, len(p.funcs))
	keep := make([]func(string) bool, len(p.funcs))
	for i := range p.funcs {
		p.readBy[i] = map[int]bool{}
		for n := range p.ntmps {
			p.readBy[i][n] = p.readIn(i, n)
		}
		keep[i] = func(id string) bool {
			n, isTmp := tmp[id]
			return !isTmp || p.readBy[i][n]
		}
	}
	for i, f := range p.funcs {
		f.names = map[byte]bool{}
		f.copies = slices.DeleteFunc(f.copies, func(id string) bool { return !keep[i](id) })
		f.shared = slices.DeleteFunc(f.shared, func(id string) bool { return !keep[i](id) })
		f.locals = slices.DeleteFunc(f.locals, func(id string) bool { return !keep[i](id) })
	}
	fmt.Fprintf(w, "func code_%s(f *run.Frame, yield func(rt.V) bool) {\n%s}\n\n", name, c.function(p, 0))
	fmt.Fprintf(w, "var insns_%s = []run.Insn{\n%s}\n\n", name, table.String())
	return nil
}

// facts learns from the IR, before any code is written, what the code
// of each instruction rests on: the operator of each operation, the Go of
// each variable, and what each temporary is known to hold (see learn).
func (c *compiler) facts(p *procedure) {
	none := func(int) string { return "" }
	p.knownAt = make([]map[int]string, len(p.insns))
	for k := range p.insns {
		in := &p.insns[k]
		if k == p.chunk[k] {
			p.known = map[int]string{}
		}
		switch in.Type {
		case "Var":
			p.vars[k], p.cells[k], p.varsIn[k] = p.variable(c, in.Name, in.Rval != nil)
			p.cellIn[p.cells[k]] = p.varsIn[k]
		case "Key":
			p.ops[k] = keyword(in.Name, "", 0, rt.HasKeyword(in.Name))
		case "OpFunction":
			p.ops[k], _ = op(in.Fn.Name, in.Fn.Arity, in.Fn.Rval != nil, make([]int, len(in.ArgList)), k, none, none)
		}
		p.knownAt[k] = maps.Clone(p.known)
		p.learn(k)
	}
}

// learn notes what the instruction k leaves in the temporary it sets.
func (p *procedure) learn(k int) {
	in := &p.insns[k]
	if in.Type == "ScanSwap" {
		delete(p.known, p.tmp(in.Subject))
		delete(p.known, p.tmp(in.Pos))
	}
	if in.Lhs == nil {
		return
	}
	lhs := p.tmp(in.Lhs)
	what := ""
	switch in.Type {
	case "Var":
		what = "value"
		if in.Rval == nil {
			what = p.cells[k]
		}
	case "IntLit", "RealLit", "StrLit", "CsetLit", "Deref", "MakeList", "Create":
		what = "value"
	case "Move":
		what = p.known[p.tmp(in.Rhs)]
	case "OpFunction":
		switch o := p.ops[k]; {
		case o.kind == "test" && o.ab != "", o.kind == "value" && in.Fn.Name != "&": // (a comparison's result is a value)
			what = "value"
		case o.kind == "assign": // x := v is x
			what = p.known[p.tmp(&in.ArgList[0])]
		}
	}
	delete(p.known, lhs)
	if what != "" {
		p.known[lhs] = what
	}
}

// value returns the Go of the value of the temporary t, as an operation
// that dereferences it has it.
func (p *procedure) value(t int) string {
	switch what := p.known[t]; what {
	case "":
		return "run.Deref(" + p.read(t) + ")"
	case "value":
		return p.read(t)
	default:
		p.mentions(p.cellIn[what])
		return what // the variable, which is dereferenced so
	}
}

// assign returns the Go of the assignment of v to the variable in the
// temporary x: a store, if the variable is known.
func (p *procedure) assign(x int, v string) string {
	if what := p.known[x]; what != "" && what != "value" {
		p.mentions(p.cellIn[what])
		return fmt.Sprintf("%s = %s\n", what, v)
	}
	return ""
}

// jump returns the Go that goes to the instruction pc, which is in the
// function being compiled.
func (p *procedure) jump(pc int) string {
	pc = p.past(pc)
	if p.fn[pc] != p.cur {
		panic(fmt.Sprintf("a jump from function %d to %d, at instruction %d", p.cur, p.fn[pc], pc))
	}
	p.funcs[p.cur].targets[pc] = true
	return fmt.Sprintf("goto L%d\n", pc)
}

// past returns where the code at pc goes on, past any instructions
// that only go on elsewhere: gotos, and the ResumeSites of sites that
// have one result at most, which fail.  A jump to pc goes there.
func (p *procedure) past(pc int) int {
	for n := 0; pc >= 0 && pc < len(p.insns) && n < len(p.insns); n++ {
		in := &p.insns[pc]
		to := -1
		switch {
		case in.Type == "Goto":
			to = p.label(in.TargetLabel)
		case in.Type == "ResumeSite" && p.mode[in.Site.ID] == '1':
			to = p.failure(pc)
		}
		if to < 0 || p.fn[to] != p.fn[pc] {
			break
		}
		pc = to
	}
	return pc
}

// reach finds the instructions that the code of each function may carry
// out: from where it begins, as jumps go (see past) or as the code falls
// through to the next instruction of a chunk.
func (p *procedure) reach() {
	p.reached = make([]bool, len(p.insns))
	var work []int
	for _, f := range p.funcs {
		work = append(work, p.past(f.entries[0]))
	}
	for len(work) > 0 {
		k := work[len(work)-1]
		work = work[:len(work)-1]
		if k < 0 || k >= len(p.insns) || p.reached[k] {
			continue
		}
		p.reached[k] = true
		for _, e := range p.flow(p.fn[k], k, -1) {
			if e.to == k+1 && p.chunk[k+1] != k+1 {
				work = append(work, e.to) // (it falls through)
			} else {
				work = append(work, p.past(e.to))
			}
		}
	}
}

// leave returns the Go that ends this function, when what it called has
// ended because of a Cut further out, or because the call is over.
func (p *procedure) leave() string {
	switch p.funcs[p.cur].kind {
	case 'P':
		return "return\n"
	case 'C':
		return "return\n"
	}
	return "return false\n"
}

// exit returns the Go that ends the call (or the co-expression).
func (p *procedure) exit() string {
	switch p.funcs[p.cur].kind {
	case 'P', 'C':
		return p.leave()
	}
	if !p.outRead(p.funcs[p.cur].world) {
		return "return false\n"
	}
	return "out = run.Exit\nreturn false\n"
}

// outRead says whether the code of the world w reads out: after an
// invocation that is resumed, to learn whether its closure has stopped
// it, and after one or a Deliver that a Cut may end, to learn where the
// code goes on.
func (p *procedure) outRead(w int) bool {
	for k, ok := range p.reached {
		if !ok || p.fn[k] < 0 || p.funcs[p.fn[k]].world != w {
			continue
		}
		in := &p.insns[k]
		invokes := p.isResumed(in) && in.Type != "ResumeSite"
		if invokes || in.Type == "Deliver" && len(p.funcs[p.fn[k]].cutTo) > 0 {
			return true
		}
	}
	return false
}

// after returns the Go that follows a call of a closure or a join's
// function that may have ended because of a Cut or the end of the call:
// it goes on here, if it is a Cut that ends in this function, and
// otherwise leaves it.
func (p *procedure) after() string {
	s := ""
	if cuts := p.funcs[p.cur].cutTo; len(cuts) > 0 {
		s += "switch out {\n"
		for _, c := range cuts {
			s += fmt.Sprintf("case %d:\nout = run.None\n%s", c, p.jump(c+1))
		}
		s += "}\n"
	}
	return s + p.leave()
}

// invokeEach returns the Go of the instruction k, an invocation that is
// resumed: call, which is given the closure that takes each result, and
// what follows.
func (p *procedure) invokeEach(c *compiler, k int, call string) string {
	in := &p.insns[k]
	s := fmt.Sprintf("%sfunc(result rt.V) bool {\n%s})\n", call, c.function(p, p.siteFn(in.Site.ID)))
	if c.errConv {
		s = "run.TryDo(func() {\n" + s + "})\n"
	}
	// When it has no more results, the code goes on at the failure label
	// of its ResumeSites, which is the same for all (see arrivals).
	fail := p.failure(k)
	if rs := p.resumesOf(in.Site.ID); len(rs) > 0 {
		fail = p.failure(rs[0])
	}
	s += "if out == run.None { // no more results\n" + p.jump(fail) + "}\n"
	return s + p.after()
}

// resumedAt says whether a ResumeSite of site may be carried out.
func (p *procedure) resumedAt(site string) bool {
	return slices.ContainsFunc(p.resumesOf(site), func(r int) bool { return p.reached[r] })
}

// siteFn returns the function that is the closure of site.
func (p *procedure) siteFn(site string) int {
	return slices.IndexFunc(p.funcs, func(f *function) bool { return f.kind == 'S' && f.id == site })
}

// spill returns the Go that puts the instruction k's operands in the
// frame, where the support code finds them: a call's, and those of an
// instruction that may fail with an error, which a traceback shows.
func (p *procedure) spill(k int) string {
	s := ""
	for _, n := range p.operands(k) {
		s += fmt.Sprintf("f.TraceOperands[%d] = %s\n", n, p.read(n))
	}
	return s
}

// operands returns the temporaries that the run.Insn of k has, which the
// support code may look at.
func (p *procedure) operands(k int) []int {
	in := &p.insns[k]
	var args []int
	switch in.Type {
	case "OpFunction":
		for i := range in.ArgList {
			args = append(args, p.tmp(&in.ArgList[i]))
		}
	case "Call":
		args = append(args, p.tmp(&jTmp{in.Fn.Name}))
		for i := range in.ArgList {
			args = append(args, p.tmp(&in.ArgList[i]))
		}
	case "Field":
		args = append(args, p.tmp(in.Expr))
	}
	return args
}

// keepVariables notes which Vars may fetch the variable's value, as rval
// says, but for the left operand of x @ c, which Jcon's IR generator
// marks rval: the value transmitted is x's, but icont shows the variable
// in a traceback, (variable = 5) @ c.  So rval is dropped from the Var of
// the chunk that last put something in its temporary.
func (p *procedure) keepVariables() {
	for k := range p.insns {
		in := &p.insns[k]
		if in.Type != "OpFunction" || in.Fn.Name != "@" || in.Fn.Arity != 2 {
			continue
		}
		x := in.ArgList[1].Name // (the operands are c, x)
		for j := k - 1; j >= p.chunk[k]; j-- {
			if lhs := p.insns[j].Lhs; lhs != nil && lhs.Name == x {
				if p.insns[j].Type == "Var" {
					p.insns[j].Rval = nil
				}
				break
			}
		}
	}
}

// insn returns the run.Insn of the instruction k.
func (p *procedure) insn(k int) string {
	in := &p.insns[k]
	s := "{"
	if in.Coord != nil {
		s += fmt.Sprintf("File: %q, Line: %d, ", in.Coord.File, in.Coord.Line)
	}
	switch in.Type {
	case "OpFunction":
		s += fmt.Sprintf("Op: %q, ", in.Fn.Name)
	case "Call":
		s += `Op: "call", `
	case "Field":
		s += `Op: "field", `
	}
	if args := p.operands(k); args != nil {
		s += fmt.Sprintf("Operands: %s, ", ints(args))
	}
	return strings.TrimSuffix(s, ", ") + "}"
}

func ints(a []int) string {
	s := make([]string, len(a))
	for i, n := range a {
		s[i] = strconv.Itoa(n)
	}
	return "[]int{" + strings.Join(s, ", ") + "}"
}

// instruction returns the Go of the instruction k.
func (c *compiler) instruction(p *procedure, k int) (string, error) {
	in := &p.insns[k]
	lhs := p.dest(k)
	t := func(x *jTmp) string { return p.read(p.tmp(x)) }
	set := func(expr string) string { // the result is expr
		if lhs < 0 {
			return ""
		}
		return fmt.Sprintf("%s = %s\n", p.t(lhs), expr)
	}
	at := fmt.Sprintf("f.TraceAt = %d\n", k) // for an error

	switch in.Type {
	case "Goto":
		return p.jump(p.label(in.TargetLabel)), nil
	case "Var":
		if lhs >= 0 {
			p.mentions(p.varsIn[k])
		}
		return set(p.vars[k]), nil
	case "Key":
		file, line := "", 0
		if in.Coord != nil {
			file, line = in.Coord.File, in.Coord.Line
		}
		o := keyword(in.Name, file, line, rt.HasKeyword(in.Name))
		p.ops[k] = o
		return c.operation(p, k, o)
	case "IntLit":
		lit := string(in.Val)
		v, ok := rt.Numeric(rt.Str(lit))
		if !ok {
			return "", fmt.Errorf("integer %s", lit)
		}
		if n, ok := rt.AsInt(v); ok && strconv.Itoa(n) == lit {
			return set(fmt.Sprintf("rt.Int(%d)", n)), nil
		}
		return set(c.literal(call("run.Number", strconv.Quote(lit)))), nil
	case "RealLit":
		var lit string
		json.Unmarshal(in.Val, &lit)
		if _, ok := rt.RealOf(rt.Str(lit)); !ok {
			return "", fmt.Errorf("real %s", lit)
		}
		return set(c.literal(call("run.Real", strconv.Quote(lit)))), nil
	case "StrLit":
		return set(call("rt.Str", strconv.Quote(literalBytes(in.Val)))), nil
	case "CsetLit":
		return set(c.literal(call("rt.NewCset", strconv.Quote(literalBytes(in.Val))))), nil
	case "Move":
		return set(t(in.Rhs)), nil
	case "Deref":
		return set(p.value(p.tmp(in.Value))), nil
	case "Assign":
		if store := p.assign(p.tmp(in.Target), p.value(p.tmp(in.Value))); store != "" {
			return store, nil
		}
		assign := call("rt.Assign", t(in.Target), p.value(p.tmp(in.Value)))
		if c.errConv {
			return at + "run.TryIs(func() bool { return " + assign + " })\n", nil
		}
		return at + assign + "\n", nil
	case "MakeList":
		elems := make([]string, len(in.ValueList))
		for i := range in.ValueList {
			elems[i] = p.value(p.tmp(&in.ValueList[i]))
		}
		return at + set(call("rt.NewList", elems...)), nil
	case "Field":
		field := call("rt.FieldVar", p.value(p.tmp(in.Expr)), strconv.Quote(in.Field))
		if c.errConv {
			return at + p.maybe(k, "run.Try(func() rt.V { return "+field+" })"), nil
		}
		if lhs < 0 && in.Lhs != nil {
			return at + field + "\n", nil // (for an error)
		}
		return at + set(field), nil
	case "OpFunction":
		args := make([]int, len(in.ArgList))
		for i := range in.ArgList {
			args[i] = p.tmp(&in.ArgList[i])
		}
		o, err := op(in.Fn.Name, in.Fn.Arity, in.Fn.Rval != nil, args, k, p.read, p.value)
		if err != nil {
			return "", err
		}
		p.ops[k] = o
		return c.operation(p, k, o)
	case "Call":
		p.tmp(&jTmp{in.Fn.Name})
		for i := range in.ArgList {
			p.tmp(&in.ArgList[i])
		}
		// The arguments go in f.Args: to a procedure of the program, which
		// the variable always has, their values; otherwise as they are,
		// since some functions want the variables (see run.Frame.callee).
		args := ""
		name := p.callee(k)
		known := name != "" && c.fixed(name) && c.declared[name] == "procedure"
		for i := range in.ArgList {
			a := p.tmp(&in.ArgList[i])
			if known {
				args += fmt.Sprintf("f.Args[%d] = %s\n", i, p.value(a))
			} else {
				args += fmt.Sprintf("f.Args[%d] = %s\n", i, p.read(a))
			}
		}
		fn := p.value(p.tmp(&jTmp{in.Fn.Name}))
		if known {
			if p.isResumed(in) {
				return at + args + p.invokeEach(c, k, fmt.Sprintf("proc_%s.Each(f, %d, %d, ", name, k, len(in.ArgList))), nil
			}
			return at + args + c.first(p, k, fmt.Sprintf("proc_%s.Call1(f, %d, %d)", name, k, len(in.ArgList))), nil
		}
		if p.isResumed(in) {
			return at + args + p.invokeEach(c, k, fmt.Sprintf("f.CallEach(%d, %s, %d, ", k, fn, len(in.ArgList))), nil
		}
		switch p.siteMode(in) {
		case 'U':
			if p.resumedAt(in.Site.ID) { // (for it to restore)
				args += fmt.Sprintf("pos_%s = rt.Pos\n", in.Site.ID)
			}
		case 'T':
			return at + args + fmt.Sprintf("step_%s = f.Stepper(%d, %s, %d)\n", in.Site.ID, k, fn, len(in.ArgList)) +
				c.first(p, k, fmt.Sprintf("step_%s()", in.Site.ID)), nil
		}
		return at + args + c.first(p, k, fmt.Sprintf("f.Call1(%d, %s, %d)", k, fn, len(in.ArgList))), nil

	case "ResumeSite":
		return c.resumeSite(p, k), nil
	case "Cut":
		if p.fn[k+1] == p.cur {
			return "", nil // (it ends nothing that is under way)
		}
		return fmt.Sprintf("out = %d\nreturn false\n", k), nil
	case "EnterInit":
		return fmt.Sprintf("if f.P.Inited {\n%s}\nf.P.Inited = true\n", p.jump(p.label(in.StartLabel))), nil
	case "Deliver":
		value := ""
		if t, ok := p.delivered[in.Join.ID]; ok {
			value = p.read(t)
		}
		return fmt.Sprintf("if %s(%s) {\n%s}\n", in.Join.ID, value, p.jump(p.label(in.ResumeLabel))) +
			p.after(), nil
	case "ResumeJoin":
		return "return true\n", nil
	case "ClearFlag":
		return in.Flag.ID + " = false\n", nil
	case "SetFlag":
		return in.Flag.ID + " = true\n", nil
	case "GotoIf":
		return fmt.Sprintf("if %s {\n%s}\n", in.Flag.ID, p.jump(p.label(in.ThenLabel))) +
			p.jump(p.label(in.ElseLabel)), nil

	case "Succeed":
		yield := "yield" // (the consumer of the call's results, which its caller gave)
		if p.funcs[p.funcs[p.cur].world].kind == 'C' {
			yield = "f.Yield" // (a co-expression's own)
		}
		if in.ResumeLabel == nil { // return: the last result
			return at + fmt.Sprintf("f.TraceReturn()\n%s(%s)\n", yield, t(in.Expr)) + p.exit(), nil
		}
		return at + fmt.Sprintf("if !%s(%s) {\n%s}\n", yield, t(in.Expr), p.exit()) +
			p.jump(p.label(in.ResumeLabel)), nil
	case "Fail":
		if p.funcs[p.cur].kind == 'P' {
			return fmt.Sprintf("f.TraceFail(%d)\nreturn\n", k), nil
		}
		return fmt.Sprintf("f.TraceFail(%d)\n", k) + p.exit(), nil
	case "Create":
		co := slices.IndexFunc(p.funcs, func(f *function) bool { return f.kind == 'C' && f.at == k })
		values := "nil" // what it copies
		if copies := p.funcs[co].copies; len(copies) > 0 {
			values = "[]rt.V{" + strings.Join(copies, ", ") + "}"
		}
		create := fmt.Sprintf("f.Create(%d, %s, func(f *run.Frame, vars []rt.V) {\n%s})", k, values, c.function(p, co))
		if lhs < 0 {
			return create + "\n", nil
		}
		return set(create), nil
	case "CoRet":
		return at + fmt.Sprintf("if !f.CoRet(%d, %s) {\n%s}\n", k, t(in.Value), p.exit()) +
			p.jump(p.label(in.ResumeLabel)), nil
	case "CoFail":
		return fmt.Sprintf("f.TraceCoFail(%d)\n", k) + p.exit(), nil
	case "ScanSwap":
		return fmt.Sprintf("run.ScanSwap(&%s, &%s)\n", t(in.Subject), t(in.Pos)), nil
	case "Unreachable":
		return "panic(\"fastirgo: unreachable code reached\")\n", nil
	}
	return "", fmt.Errorf("instruction %s is not known", in.Type)
}

// isResumed reports whether in is an invocation that is resumed, and
// is given a closure for its results.
func (p *procedure) isResumed(in *jInsn) bool {
	return in.Site != nil && p.resumed[in.Site.ID] && p.mode[in.Site.ID] == 'N'
}

// modes decides how each site that is resumed is resumed, from what its
// invocation is known to be:
//
//	'N'  it is given a closure, which runs the code that uses each result
//	'1'  it has one result at most, and its ResumeSite fails
//	'U'  tab, move or =s: its ResumeSite puts &pos back, and fails
//	'R'  x <- v: its ResumeSite gives x back its value, and fails
//	'T'  find or upto: its ResumeSite steps to the next result
//
// Only the first nests; the others go on in the same function.
func (c *compiler) modes(p *procedure) {
	none := func(int) string { return "" }
	for k := range p.insns {
		in := &p.insns[k]
		if in.Site == nil || !p.resumed[in.Site.ID] || in.Type == "ResumeSite" {
			continue
		}
		mode := byte('N')
		var o operator
		switch in.Type {
		case "OpFunction":
			o, _ = op(in.Fn.Name, in.Fn.Arity, in.Fn.Rval != nil, make([]int, len(in.ArgList)), k, none, none)
		case "Key":
			o = keyword(in.Name, "", 0, rt.HasKeyword(in.Name))
		case "Call":
			switch name := p.callee(k); {
			case name == "" || !c.fixed(name):
			case c.declared[name] == "procedure":
				if !c.suspends[name] {
					mode = '1'
				}
			case c.declared[name] == "record":
				mode = '1'
			case name == "tab" || name == "move":
				mode = 'U'
			case name == "find" || name == "upto":
				mode = 'T'
			default:
				fn, _ := rt.Function(name)
				if q, _ := rt.Callee(fn, len(in.ArgList)); q != nil && q.Single() {
					mode = '1'
				}
			}
		}
		switch o.kind {
		case "value", "maybe", "test", "do", "assign", "fail":
			mode = '1'
		case "match":
			mode = 'U'
		}
		if in.Type == "OpFunction" && in.Fn.Name == "<-" && in.Fn.Arity == 2 {
			mode = 'R'
		}
		p.mode[in.Site.ID] = mode
	}
}

// callee returns the name of the global that the Call k calls, if
// every way to k puts the same global's variable in the temporary it
// calls.
func (p *procedure) callee(k int) string {
	fn := p.insns[k].Fn.Name
	if p.preds == nil {
		p.preds = p.predecessors()
	}
	name := ""
	seen := map[int]bool{}
	work := slices.Clone(p.preds[k])
	for len(work) > 0 {
		j := work[len(work)-1]
		work = work[:len(work)-1]
		if seen[j] {
			continue
		}
		seen[j] = true
		in := &p.insns[j]
		if in.Lhs == nil || in.Lhs.Name != fn {
			if j == p.label(p.d.CodeStart) {
				return "" // (it may be set nowhere)
			}
			work = append(work, p.preds[j]...)
			continue
		}
		_, local := p.local[in.Name]
		_, static := p.static[in.Name]
		if in.Type != "Var" || local || static || p.goLocal[in.Name] || name != "" && name != in.Name {
			return ""
		}
		name = in.Name
	}
	return name
}

// predecessors returns, for each instruction, those that may come just
// before it.
func (p *procedure) predecessors() [][]int {
	preds := make([][]int, len(p.insns)+1)
	edge := func(from, to int) {
		if to >= 0 {
			preds[to] = append(preds[to], from)
		}
	}
	resumes := map[string][]int{} // where each join's Delivers go on
	for k := range p.insns {
		if in := &p.insns[k]; in.Type == "Deliver" {
			resumes[in.Join.ID] = append(resumes[in.Join.ID], p.label(in.ResumeLabel))
		}
	}
	for k := range p.insns {
		in := &p.insns[k]
		switch in.Type {
		case "Goto":
			edge(k, p.label(in.TargetLabel))
		case "GotoIf":
			edge(k, p.label(in.ThenLabel))
			edge(k, p.label(in.ElseLabel))
		case "Deliver":
			edge(k, p.label(&in.Join.SuccessLabel))
		case "ResumeJoin":
			for _, r := range resumes[in.Join.ID] {
				edge(k, r)
			}
		case "Succeed", "CoRet":
			edge(k, p.label(in.ResumeLabel))
		case "Fail", "CoFail", "Unreachable":
		case "Create":
			edge(k, p.label(in.CoexpLabel))
			edge(k, k+1)
		case "EnterInit":
			edge(k, p.label(in.StartLabel))
			edge(k, k+1)
		default:
			edge(k, k+1)
			edge(k, p.label(in.FailLabel))
		}
	}
	return preds
}

// reversible returns the Go of the instruction k, x <- v, which is done
// in place: if its site is resumed, what x had is kept, for its
// ResumeSite to give back.
func (c *compiler) reversible(p *procedure, k int) string {
	in := &p.insns[k]
	x, v := p.read(p.tmp(&in.ArgList[0])), p.value(p.tmp(&in.ArgList[1]))
	assign := fmt.Sprintf("run.Reversible(%s, %s)", x, v)
	if c.errConv {
		assign = "run.Try2(func() (rt.V, bool) { return " + assign + " })"
	}
	old, keep, set := "_", "", ""
	if p.siteMode(in) == 'R' && p.resumedAt(in.Site.ID) {
		old = "old"
		keep = fmt.Sprintf("x_%s = %s\n", in.Site.ID, x)
		set = fmt.Sprintf("old_%s = old\n", in.Site.ID)
	}
	if lhs := p.dest(k); lhs >= 0 { // (the result is the variable)
		set += fmt.Sprintf("%s = %s\n", p.t(lhs), x)
	}
	if set == "" {
		return fmt.Sprintf("if _, ok := %s; !ok {\n%s}\n", assign, p.jump(p.failure(k)))
	}
	return keep + fmt.Sprintf("if %s, ok := %s; ok {\n%s} else {\n%s}\n", old, assign, set, p.jump(p.failure(k)))
}

// siteMode returns how the site of the invocation in is resumed, or 0
// if it is not.
func (p *procedure) siteMode(in *jInsn) byte {
	if in.Site == nil || !p.resumed[in.Site.ID] {
		return 0
	}
	return p.mode[in.Site.ID]
}

// resumeSite returns the Go of the ResumeSite k.
func (c *compiler) resumeSite(p *procedure, k int) string {
	in := &p.insns[k]
	switch p.mode[in.Site.ID] {
	case '1':
		return p.jump(p.failure(k))
	case 'U':
		return fmt.Sprintf("rt.Pos = pos_%s\n", in.Site.ID) + p.jump(p.failure(k))
	case 'R':
		return fmt.Sprintf("rt.Assign(x_%s, old_%s)\n", in.Site.ID, in.Site.ID) + p.jump(p.failure(k))
	case 'T':
		inv := slices.IndexFunc(p.insns, func(j jInsn) bool {
			return j.Type == "Call" && j.Site != nil && j.Site.ID == in.Site.ID
		})
		return fmt.Sprintf("f.TraceAt = %d\n", inv) + c.first(p, k, fmt.Sprintf("step_%s()", in.Site.ID))
	}
	return fmt.Sprintf("f.TraceAt = %d // under way again\nreturn true // the next result, please\n", p.funcs[p.cur].at)
}

// maybe returns the Go that puts the result of expr, which may have
// none, in the instruction k's temporary, or goes to its failure label.
func (p *procedure) maybe(k int, expr string) string {
	lhs := p.dest(k)
	if lhs < 0 {
		return fmt.Sprintf("if _, ok := %s; !ok {\n%s}\n", expr, p.jump(p.failure(k)))
	}
	return fmt.Sprintf("if r, ok := %s; ok {\n%s = r\n} else {\n%s}\n", expr, p.t(lhs), p.jump(p.failure(k)))
}

// first is maybe for an invocation that is never resumed, which in a
// program that mentions &error may fail with an error.
func (c *compiler) first(p *procedure, k int, expr string) string {
	if c.errConv {
		expr = "run.Try2(func() (rt.V, bool) { return " + expr + " })"
	}
	return p.maybe(k, expr)
}

// operation returns the Go of the instruction k, an operator or a
// keyword that is o.
func (c *compiler) operation(p *procedure, k int, o operator) (string, error) {
	in := &p.insns[k]
	lhs := p.dest(k)
	fail := p.failure(k)
	failing := func() string { return p.jump(fail) } // (a label is made only if it is gone to)
	at := fmt.Sprintf("f.TraceAt = %d\n", k)
	resumed := p.isResumed(in)

	if in.Type == "OpFunction" && in.Fn.Name == "<-" && in.Fn.Arity == 2 && !resumed {
		return at + c.reversible(p, k), nil
	}
	var code string
	switch o.kind {
	case "value":
		switch {
		case c.errConv && lhs < 0:
			code = fmt.Sprintf("if _, ok := run.Try(func() rt.V { return %s }); !ok {\n%s}\n", o.expr, failing())
		case c.errConv:
			code = p.maybe(k, "run.Try(func() rt.V { return "+o.expr+" })")
		case lhs < 0 && o.pure: // (nothing to do)
		case lhs < 0: // (for an error)
			code = o.expr + "\n"
		default:
			code = fmt.Sprintf("%s = %s\n", p.t(lhs), o.expr)
		}
	case "maybe":
		if c.errConv {
			code = p.maybe(k, "run.Try2(func() (rt.V, bool) { return "+o.expr+" })")
		} else {
			code = p.maybe(k, o.expr)
		}
	case "test":
		test := o.expr
		if c.errConv {
			test = "run.TryIs(func() bool { return " + test + " })"
		}
		ab := ""
		if o.ab != "" {
			ab = "a, b := " + o.ab + "; "
		}
		if lhs < 0 || p.t(lhs) == o.result { // (nothing to set)
			not := "!(" + test + ")"
			if strings.HasPrefix(test, "!") {
				not = test[1:] // (a test written as !f(...))
			}
			code = fmt.Sprintf("if %s%s {\n%s}\n", ab, not, failing())
		} else {
			code = fmt.Sprintf("if %s%s {\n%s = %s\n} else {\n%s}\n", ab, test, p.t(lhs), o.result, failing())
		}
	case "do":
		if c.errConv {
			code = fmt.Sprintf("if !run.TryIs(func() bool { %s; return true }) {\n%s}\n", o.expr, failing())
		} else {
			code = o.expr + "\n"
		}
		if lhs >= 0 && p.t(lhs) != o.result {
			code += fmt.Sprintf("%s = %s\n", p.t(lhs), o.result)
		}
	case "assign":
		x, y := p.tmp(&in.ArgList[0]), p.tmp(&in.ArgList[1])
		set := ""
		if lhs >= 0 {
			set = fmt.Sprintf("%s = %s\n", p.t(lhs), p.read(x))
		}
		if store := p.assign(x, p.value(y)); store != "" {
			code = store + set
			at = ""
		} else {
			assign := fmt.Sprintf("rt.Assign(%s, %s)", p.read(x), p.value(y))
			if c.errConv {
				assign = "run.TryIs(func() bool { return " + assign + " })"
			}
			code = fmt.Sprintf("if !%s {\n%s}\n", assign, failing()) + set
		}
	case "fail":
		return failing(), nil
	case "gen":
		if resumed {
			return at + p.invokeEach(c, k, fmt.Sprintf("f.Each(%d, %s, ", k, o.expr)), nil
		}
		return at + c.first(p, k, fmt.Sprintf("f.First(%d, %s)", k, o.expr)), nil
	case "toby":
		if resumed {
			return at + p.invokeEach(c, k, fmt.Sprintf("run.ToBy(%s, ", o.expr)), nil
		}
		return at + c.first(p, k, fmt.Sprintf("f.First(%d, rt.ToBy(%s))", k, o.expr)), nil
	case "match":
		if resumed {
			return at + p.invokeEach(c, k, fmt.Sprintf("run.Match(rt.TabMatch, %s, ", o.expr)), nil
		}
		save := ""
		if p.siteMode(in) == 'U' && p.resumedAt(in.Site.ID) {
			save = fmt.Sprintf("pos_%s = rt.Pos\n", in.Site.ID)
		}
		return at + save + c.first(p, k, fmt.Sprintf("run.Match1(rt.TabMatch, %s)", o.expr)), nil
	default:
		return "", fmt.Errorf("no kind of operator %s", o.kind)
	}
	if resumed { // its one result goes to the closure
		result := "rt.Null"
		if lhs >= 0 {
			result = p.read(lhs)
		}
		code += p.invokeEach(c, k, fmt.Sprintf("run.Once(%s, ", result))
	}
	return at + code, nil
}

// variable returns the Go of the variable name, or of its value: a
// parameter (or, in a program that calls display or variable, a local)
// in the frame, a local that is a Go variable (which a name that is
// declared nowhere is, unless it is a function), a static or a global.
//
// It returns too the Go of the variable itself, such as v[2], and
// which of the frame's variables (v), the statics (s) and the globals
// (g) it is in, or 0 if none.
func (p *procedure) variable(c *compiler, name string, value bool) (string, string, byte) {
	in := byte(0)
	of := func(cell, ref string) (string, string, byte) {
		if value {
			return cell, cell, in
		}
		return fmt.Sprintf("%s(&%s)", ref, cell), cell, in
	}
	if i, ok := p.local[name]; ok {
		in = 'v'
		return of(fmt.Sprintf("v[%d]", i), "rt.Local")
	}
	if p.goLocal[name] {
		return of("l_"+name, "rt.Local")
	}
	if i, ok := p.static[name]; ok {
		in = 's'
		return of(fmt.Sprintf("s[%d]", i), "rt.Ref")
	}
	if i, ok := c.index[name]; ok {
		in = 'g'
		return of(fmt.Sprintf("g[%d]", i), "rt.Ref")
	}
	if _, ok := rt.Function(name); ok {
		i := c.global(name)
		c.inits = append(c.inits, fmt.Sprintf("globals[%d] = run.Function(%q)", i, name))
		in = 'g'
		return of(fmt.Sprintf("g[%d]", i), "rt.Ref")
	}
	if c.frames {
		p.local[name] = len(p.names)
		p.names = append(p.names, name)
	} else {
		p.goLocal[name] = true
	}
	return p.variable(c, name, value)
}

// ---- putting the functions together

// head returns the Go with which the function f begins: where it goes
// first.  A site's closure is given each result as its parameter, and
// goes on where the invocation does (see arrivals).
func (p *procedure) head(f *function) string {
	p.cur = slices.Index(p.funcs, f)
	s := ""
	switch f.kind {
	case 'S':
		if lhs := p.dest(f.at); lhs >= 0 {
			s = fmt.Sprintf("%s = result\n", p.t(lhs))
		}
	case 'J':
		if t, ok := p.delivered[f.id]; ok && p.isRead(t) {
			s = fmt.Sprintf("%s = result\n", p.t(t))
		}
	}
	return s + p.jump(f.entries[0])
}

// deliveries finds the value each join is given: the temporary that
// every way to each of its Delivers set last, if that is one and the
// join's code reads it.  A join is then a function of that value, as a
// closure is of a generator's result.  (In all the IR we have, a join
// reads none of what its Delivers set differently.)
func (p *procedure) deliveries() {
	if p.preds == nil {
		p.preds = p.predecessors()
	}
	last := map[string]map[int]bool{} // by join
	for k := range p.insns {
		in := &p.insns[k]
		if in.Type != "Deliver" {
			continue
		}
		if last[in.Join.ID] == nil {
			last[in.Join.ID] = map[int]bool{}
		}
		seen := map[int]bool{}
		work := slices.Clone(p.preds[k])
		if len(work) == 0 {
			last[in.Join.ID][-1] = true
		}
		for len(work) > 0 {
			j := work[len(work)-1]
			work = work[:len(work)-1]
			switch {
			case seen[j]:
			case p.insns[j].Lhs != nil:
				last[in.Join.ID][p.tmp(p.insns[j].Lhs)] = true
			case len(p.preds[j]) == 0:
				last[in.Join.ID][-1] = true // (none is set)
			default:
				work = append(work, p.preds[j]...)
			}
			seen[j] = true
		}
	}
	p.delivered = map[string]int{}
	for id, ts := range last {
		if len(ts) != 1 {
			continue
		}
		j := slices.IndexFunc(p.funcs, func(f *function) bool { return f.kind == 'J' && f.id == id })
		for t := range ts {
			for k := range p.insns {
				if t >= 0 && p.fn[k] == j && slices.Contains(p.reads(&p.insns[k]), t) {
					p.delivered[id] = t
				}
			}
		}
	}
}

// arrivals checks what the closures assume of the IR: every result of a
// site that is resumed goes to the same temporary and goes on at the
// same instruction, whether it comes from the invocation or from one of
// its ResumeSites; and every ResumeSite of a site fails to the same
// place when there are no more.  So the code that uses the results, the
// generator's consumer, is one function.
func (p *procedure) arrivals() error {
	for _, f := range p.funcs {
		if f.kind != 'S' {
			continue
		}
		at := &p.insns[f.at]
		rs := p.resumesOf(f.id)
		for _, r := range rs {
			in := &p.insns[r]
			same := p.goesOn(r+1) == p.goesOn(f.at+1) && p.failure(r) == p.failure(rs[0]) &&
				(in.Lhs == nil) == (at.Lhs == nil) && (in.Lhs == nil || in.Lhs.Name == at.Lhs.Name)
			if !same {
				return fmt.Errorf("the results of %s do not all go to the same code, at instruction %d", f.id, r)
			}
		}
	}
	return nil
}

// goesOn returns the instruction that k comes to, past any gotos.
func (p *procedure) goesOn(k int) int {
	for n := 0; k < len(p.insns) && p.insns[k].Type == "Goto" && n < len(p.insns); n++ {
		k = p.label(p.insns[k].TargetLabel)
	}
	return k
}

// uses returns, for each function, the Go variables it uses, as the IR
// says:
//
//   - the temporaries that its instructions read and set, but that the
//     result of an invocation that is given a closure is set in the
//     closure, and the value given a join in the join;
//   - the Icon locals that are Go variables, which its instructions
//     name;
//   - the flags its instructions set and test, and the joins they
//     deliver to;
//   - what a site that is resumed in place keeps, in the function of
//     its invocation;
//   - out, where the code after an invocation that is resumed, or after
//     a Deliver that a Cut may end, reads it, or such a Cut sets it.
func (p *procedure) uses() []map[string]bool {
	used := make([]map[string]bool, len(p.funcs))
	for i := range used {
		used[i] = map[string]bool{}
	}
	for k := range p.insns {
		in := &p.insns[k]
		if p.fn[k] < 0 || !p.reached[k] {
			continue // (it is never carried out)
		}
		u := used[p.fn[k]]
		for _, t := range p.reads(in) {
			u[p.t(t)] = true
		}
		if lhs := p.tmp(in.Lhs); lhs >= 0 {
			if p.isResumed(in) {
				used[p.siteFn(in.Site.ID)][p.t(lhs)] = true
			} else {
				u[p.t(lhs)] = true
			}
		}
		if in.Type == "Var" && p.goLocal[in.Name] {
			u["l_"+in.Name] = true
		}
		if in.Flag != nil {
			u[in.Flag.ID] = true
		}
		if in.Type == "Deliver" {
			u[in.Join.ID] = true
		}
		// out, if the world reads it
		if w := p.funcs[p.fn[k]].world; p.outRead(w) {
			u["out"] = true
			used[w]["out"] = true
		}
		if in.Site != nil && in.Type != "ResumeSite" {
			switch p.siteMode(in) {
			case 'U':
				if p.resumedAt(in.Site.ID) { // (where it reads it)
					u["pos_"+in.Site.ID] = true
				}
			case 'T':
				u["step_"+in.Site.ID] = true
			case 'R':
				if p.resumedAt(in.Site.ID) {
					u["x_"+in.Site.ID], u["old_"+in.Site.ID] = true, true
				}
			}
		}
	}
	for i, f := range p.funcs {
		if t, ok := p.delivered[f.id]; ok && f.kind == 'J' {
			used[i][p.t(t)] = true
		}
	}
	return used
}

// goType returns the Go type of the Go variable id.
func (p *procedure) goType(id string) string {
	if _, ok := p.delivered[id]; ok {
		return "func(result rt.V) bool" // (a join that is given a value)
	}
	switch {
	case strings.HasPrefix(id, "pos_"):
		return "int"
	case strings.HasPrefix(id, "step_"):
		return "func() (rt.V, bool)"
	case strings.HasPrefix(id, "flag"):
		return "bool"
	case strings.HasPrefix(id, "join"):
		return "func() bool"
	}
	return "rt.V"
}

// place decides where each Go variable is declared.  A temporary or a
// local that one function uses is declared in it, if it is the
// procedure's or a co-expression's, or if it is a temporary that is set,
// in each run of the function, before it is read.  Others are declared
// at the top of the world (see function), which the closures share.  A
// co-expression's world has copies of those of the world it is created
// in that it uses.
func (p *procedure) place() {
	used := p.uses()
	var world func(w int)
	world = func(w int) {
		top := p.funcs[w]
		by := map[string][]int{}
		for i, f := range p.funcs {
			if f.world == w {
				for id := range used[i] {
					by[id] = append(by[id], i)
				}
			}
		}
		var ids []string
		for id := range by {
			ids = append(ids, id)
		}
		slices.Sort(ids)
		for _, id := range ids {
			fs := by[id]
			temp := strings.HasPrefix(id, "tmp")
			variable := temp || strings.HasPrefix(id, "l_")
			// (What a site that is resumed in place keeps is wanted only
			// while it waits, in the function that invokes it.)
			kept := strings.HasPrefix(id, "pos_") || strings.HasPrefix(id, "step_") ||
				strings.HasPrefix(id, "x_") || strings.HasPrefix(id, "old_")
			switch {
			case top.kind == 'C' && variable && p.visible(id, top.at):
				top.copies = append(top.copies, id)
			case kept && len(fs) == 1,
				variable && len(fs) == 1 && (fs[0] == w || temp && p.setFirst(fs[0], id)):
				p.funcs[fs[0]].locals = append(p.funcs[fs[0]].locals, id)
			case temp && !slices.ContainsFunc(fs, func(i int) bool { return !p.setFirstAfter(i, id) }):
				// Each sets it before it reads it, and has its own: they
				// do not pass a value in it.
				for _, i := range fs {
					p.funcs[i].locals = append(p.funcs[i].locals, id)
				}
			default:
				top.shared = append(top.shared, id)
			}
		}
		for i, f := range p.funcs {
			if f.kind == 'C' && p.funcs[p.fn[f.at]].world == w {
				world(i)
			}
		}
	}
	world(0)
}

// visible reports whether the Go variable id is declared where the
// instruction k is, in a function or at the top of its world.
func (p *procedure) visible(id string, k int) bool {
	for i := p.fn[k]; ; {
		f := p.funcs[i]
		if slices.Contains(f.locals, id) || slices.Contains(f.shared, id) || slices.Contains(f.copies, id) {
			return true
		}
		switch f.kind {
		case 'S':
			i = p.fn[f.at]
		case 'J':
			i = f.world
		default:
			return false
		}
	}
}

// setFirst reports whether the temporary id is set, in each run of the
// function i, before it is read there.
func (p *procedure) setFirst(i int, id string) bool {
	return p.setsFirst(i, id, false)
}

// setFirstAfter is as setFirst, and also after each call of another
// function (a closure or a join), which may have set id: so the
// function takes no value from another in id.
func (p *procedure) setFirstAfter(i int, id string) bool {
	return p.setsFirst(i, id, true)
}

func (p *procedure) setsFirst(i int, id string, after bool) bool {
	t, _ := strconv.Atoi(strings.TrimPrefix(id, "tmp"))
	f := p.funcs[i]
	// set[k]: t is surely set when k begins.  It begins true, but at the
	// entries, and is made false where some way to k does not set it.
	set := map[int]bool{}
	for k := range p.insns {
		if p.fn[k] == i {
			set[k] = true
		}
	}
	for j, e := range f.entries {
		from := e - 1
		if j == 0 {
			from = f.at
		}
		switch f.kind {
		case 'S':
			set[e] = p.tmp(p.insns[from].Lhs) == t
		case 'J':
			v, ok := p.delivered[f.id]
			set[e] = ok && v == t && j == 0
		default:
			set[e] = false
		}
	}
	for changed := true; changed; {
		changed = false
		for k := range set {
			in := &p.insns[k]
			calls := after && (in.Type == "Deliver" || p.isResumed(in))
			for _, e := range p.flow(i, k, t) {
				if set[e.to] && !(set[k] && !calls || e.set) {
					set[e.to], changed = false, true
				}
			}
		}
	}
	for k, ok := range set {
		if !ok && slices.Contains(p.reads(&p.insns[k]), t) {
			return false
		}
	}
	return true
}

// An edge is a way from one instruction to another in a function, and
// whether the temporary in question is set on it.
type edge struct {
	to  int
	set bool
}

// flow returns where the code goes from the instruction k, in the
// function i, in the same run of it, and whether t is set on each way.
func (p *procedure) flow(i, k, t int) []edge {
	in := &p.insns[k]
	sets := p.tmp(in.Lhs) == t
	var es []edge
	to := func(pc int, set bool) {
		if pc >= 0 && pc < len(p.insns) && p.fn[pc] == i {
			es = append(es, edge{pc, set})
		}
	}
	cuts := func() {
		for _, c := range p.funcs[i].cutTo {
			to(c+1, false)
		}
	}
	switch in.Type {
	case "Goto":
		to(p.label(in.TargetLabel), false)
	case "GotoIf":
		to(p.label(in.ThenLabel), false)
		to(p.label(in.ElseLabel), false)
	case "EnterInit":
		to(p.label(in.StartLabel), false)
		to(k+1, false)
	case "Call", "OpFunction", "Key":
		if p.isResumed(in) {
			to(p.failure(k), false)
			for _, r := range p.resumesOf(in.Site.ID) {
				to(p.failure(r), false)
			}
			cuts()
		} else {
			if p.continues(k) {
				to(k+1, sets && in.FailLabel != nil)
			}
			if p.mayFail(k) {
				to(p.failure(k), false)
			}
		}
	case "Cut":
		to(k+1, false)
	case "Deliver":
		to(p.label(in.ResumeLabel), false)
		cuts()
	case "Succeed", "CoRet":
		if in.ResumeLabel != nil {
			to(p.label(in.ResumeLabel), false)
		}
	case "ResumeSite":
		if m := p.mode[in.Site.ID]; m != 'N' { // (in the same function)
			if m == 'T' {
				to(k+1, sets)
			}
			to(p.failure(k), false)
		}
	case "ResumeJoin", "Fail", "CoFail", "Unreachable":
	default:
		to(k+1, sets)
		if p.mayFail(k) {
			to(p.failure(k), false)
		}
	}
	return es
}

// mayFail says whether the code of the instruction k, which is not an
// invocation that is resumed, may go to its failure label.  Some that
// have one cannot fail: a field, or an assignment to what is known to be
// a variable, can only raise an error; and those operations whose
// result is a value always have one, unless &error makes their errors
// failures.
func (p *procedure) mayFail(k int) bool {
	in := &p.insns[k]
	if in.FailLabel == nil || in.Type == "Assign" {
		return false
	}
	if p.errConv {
		return true
	}
	switch in.Type {
	case "Field":
		return false
	case "OpFunction", "Key":
		switch o := p.ops[k]; o.kind {
		case "value", "do":
			return false
		case "assign":
			return !p.stores(k)
		}
	}
	return true
}

// stores says whether the assignment k, x := v, is a store into what x
// is known to be, which cannot fail.
func (p *procedure) stores(k int) bool {
	what := p.knownAt[k][p.tmp(&p.insns[k].ArgList[0])]
	return what != "" && what != "value"
}

// continues says whether the code of the operation or call k, which is not
// resumed, goes on to the next instruction when it has its result: all
// but the operator that only fails.
func (p *procedure) continues(k int) bool {
	in := &p.insns[k]
	return in.Type == "Call" || p.ops[k].kind != "fail"
}

// fallsThrough says whether the code of the instruction k goes on to
// the next instruction, as it is written: those that only go elsewhere,
// and invocations that are resumed, whose code ends as their results
// do, do not.
func (p *procedure) fallsThrough(k int) bool {
	in := &p.insns[k]
	switch in.Type {
	case "Goto", "GotoIf", "Deliver", "Succeed", "CoRet", "ResumeJoin", "Fail", "CoFail", "Unreachable":
		return false
	case "ResumeSite":
		return p.mode[in.Site.ID] == 'T'
	case "Cut":
		return p.fn[k+1] == p.fn[k] // (else it ends the closure)
	case "Call", "OpFunction", "Key":
		return !p.isResumed(in) && p.continues(k)
	}
	return true
}

// tracesOperands says whether the code of the instruction k first puts
// its operands in the frame, for a traceback (see run.Frame.operation):
// a call, a field, and an operation that may raise an error, unless
// the operation puts them there itself when it does.
func (p *procedure) tracesOperands(k int) bool {
	switch p.insns[k].Type {
	case "Call", "Field":
		return true
	case "OpFunction":
		o := p.ops[k]
		return !o.spills && !(o.kind == "assign" && p.stores(k))
	}
	return false
}

// reads returns the temporaries that the instruction in reads.
func (p *procedure) reads(in *jInsn) []int {
	var ts []int
	for _, t := range []*jTmp{in.Rhs, in.Value, in.Target, in.Expr, in.Subject, in.Pos} {
		if t != nil {
			ts = append(ts, p.tmp(t))
		}
	}
	for _, list := range [][]jTmp{in.ArgList, in.ValueList} {
		for i := range list {
			ts = append(ts, p.tmp(&list[i]))
		}
	}
	if in.Type == "Call" {
		ts = append(ts, p.tmp(&jTmp{in.Fn.Name}))
	}
	if in.Type == "Deliver" {
		if t, ok := p.delivered[in.Join.ID]; ok { // (it gives the join its value)
			ts = append(ts, t)
		}
	}
	return ts
}

// readNames returns the names of the temporaries that in reads.
func (p *procedure) readNames(in *jInsn) []string {
	var names []string
	for _, t := range []*jTmp{in.Rhs, in.Value, in.Target, in.Expr, in.Subject, in.Pos} {
		if t != nil {
			names = append(names, t.Name)
		}
	}
	for _, list := range [][]jTmp{in.ArgList, in.ValueList} {
		for _, t := range list {
			names = append(names, t.Name)
		}
	}
	if in.Type == "Call" {
		names = append(names, in.Fn.Name)
	}
	return names
}

// function returns the Go of the body of the function i: its
// declarations, the joins of its world, and the code of each of its
// instructions that may be carried out (see reach), with a label for
// each that a goto goes to.  The function of a closure or of a
// co-expression is written where it is given.
func (c *compiler) function(p *procedure, i int) string {
	cur, known := p.cur, p.known
	defer func() { p.cur, p.known = cur, known }()
	f := p.funcs[i]

	type piece struct {
		k    int
		code string
	}
	var pieces []piece
	for k := range p.insns {
		if p.fn[k] != i || !p.reached[k] {
			continue
		}
		p.cur, p.known = i, p.knownAt[k]
		code, err := c.instruction(p, k)
		if err != nil {
			panic(err)
		}
		if p.tracesOperands(k) {
			code = p.spill(k) + code
		}
		if p.fallsThrough(k) {
			switch {
			case k+1 >= len(p.insns) || p.fn[k+1] != i:
				code += "panic(\"fastirgo: the code ends\")\n"
			case p.chunk[k+1] == k+1:
				code += p.jump(k + 1) // (the next chunk need not follow in this function)
			}
		}
		pieces = append(pieces, piece{k, code})
	}
	p.cur = i
	head := p.head(f)
	var joins strings.Builder // (written before what they name is declared)
	for j, g := range p.funcs {
		if g.kind == 'J' && g.world == i {
			fmt.Fprintf(&joins, "%s = %s {\n%s}\n", g.id, p.goType(g.id), c.function(p, j))
		}
	}

	var b strings.Builder
	decl := func(ids []string) { // a declaration for each type
		var types []string
		for _, id := range ids {
			if t := p.goType(id); !slices.Contains(types, t) {
				types = append(types, t)
			}
		}
		for _, t := range types {
			var of []string
			for _, id := range ids {
				if p.goType(id) == t && id != "out" {
					of = append(of, id)
				}
			}
			if len(of) > 0 {
				fmt.Fprintf(&b, "var %s %s\n", strings.Join(of, ", "), t)
			}
		}
	}
	if f.kind == 'P' || f.kind == 'C' {
		for _, x := range []struct {
			in   byte
			decl string
		}{{'v', "v := f.Vars\n"}, {'s', "s := f.P.Statics\n"}, {'g', "g := globals\n"}} {
			if f.names[x.in] {
				b.WriteString(x.decl)
			}
		}
		if len(f.copies) > 0 {
			vars := make([]string, len(f.copies))
			for j := range vars {
				vars[j] = fmt.Sprintf("vars[%d]", j)
			}
			fmt.Fprintf(&b, "%s := %s // copies\n", strings.Join(f.copies, ", "), strings.Join(vars, ", "))
		}
		if slices.Contains(f.shared, "out") {
			b.WriteString("out := run.None\n")
		}
		decl(f.shared)
		b.WriteString(joins.String())
	}
	decl(f.locals)
	b.WriteString(head)
	for _, pc := range pieces {
		k := pc.k
		if k == p.chunk[k] {
			fmt.Fprintf(&b, "\n// %s:\n", p.labelAt[k])
		}
		fmt.Fprintf(&b, "// %d: %s\n", k, describe(&p.insns[k]))
		if f.targets[k] {
			fmt.Fprintf(&b, "L%d:\n", k)
		}
		b.WriteString(pc.code)
	}
	return b.String()
}

// describe returns the instruction in as a comment shows it.
func describe(in *jInsn) string {
	tmps := func(ts []jTmp) string {
		s := make([]string, len(ts))
		for i, t := range ts {
			s[i] = t.Name
		}
		return strings.Join(s, ", ")
	}
	var s string
	switch in.Type {
	case "Var":
		s = in.Name
		if in.Rval != nil {
			s += " (its value)"
		}
	case "Key":
		s = "&" + in.Name
	case "IntLit", "RealLit", "StrLit", "CsetLit":
		s = string(in.Val)
	case "Move":
		s = in.Rhs.Name
	case "Deref":
		s = "deref " + in.Value.Name
	case "Assign":
		s = "assign " + in.Value.Name + " to " + in.Target.Name
	case "MakeList":
		s = "[" + tmps(in.ValueList) + "]"
	case "Field":
		s = in.Expr.Name + "." + in.Field
	case "OpFunction":
		s = fmt.Sprintf("operator %s(%s)", in.Fn.Name, tmps(in.ArgList))
	case "Call":
		s = fmt.Sprintf("call %s(%s)", in.Fn.Name, tmps(in.ArgList))
	case "Goto":
		s = "goto " + in.TargetLabel.Value
	case "Succeed":
		s = "succeed " + in.Expr.Name
		if in.ResumeLabel != nil {
			s += ", resumed at " + in.ResumeLabel.Value
		}
	default:
		s = in.Type
		if in.Site != nil {
			s += " " + in.Site.ID
		}
		if in.Join != nil {
			s += " " + in.Join.ID
		}
		if in.Flag != nil {
			s += " " + in.Flag.ID
		}
	}
	if in.Lhs != nil {
		s = in.Lhs.Name + " := " + s
	}
	if in.FailLabel != nil {
		s += ", else " + in.FailLabel.Value
	}
	return strings.ReplaceAll(s, "\n", " ")
}
