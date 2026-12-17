package seq

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"unicode/utf8"

	"gocon/rt"
)

// The IR as JSON: see ir_json.icn in icon-in-icon's tran directory.  One struct
// has the fields of all the instructions; each has some of them.
type (
	jDoc struct {
		Format       string
		Revision     int
		Declarations []jDecl
	}
	jDecl struct {
		Type       string
		Name       string
		NameList   []string // Global
		FieldList  []string // Record
		ParamList  []string
		Accumulate *int
		LocalList  []string
		StaticList []string
		CodeList   []jChunk
		CodeStart  *jLabel
		Suspends   json.RawMessage // not null if the procedure may suspend
	}
	jChunk struct {
		Label    jLabel
		InsnList []jInsn
	}
	jLabel struct{ Value string }
	jTmp   struct{ Name string }
	jID    struct{ ID string }
	jCoord struct {
		File string
		Line int
	}
	jFn struct { // a Tmp for a Call, an Operator for an OpFunction
		Type  string
		Name  string
		Arity int
		Rval  *string
	}
	jJoin struct {
		ID           string
		SuccessLabel jLabel
	}
	jInsn struct {
		Type                                   string
		Coord                                  *jCoord
		Lhs                                    *jTmp
		Name                                   string
		Val                                    json.RawMessage
		FailLabel                              *jLabel
		Site                                   *jID
		Fn                                     *jFn
		ArgList, ValueList                     []jTmp
		TargetLabel, StartLabel, CoexpLabel    *jLabel
		ResumeLabel, ThenLabel, ElseLabel      *jLabel
		Join                                   *jJoin
		Flag                                   *jID
		SiteList                               []jID
		Expr, Value, Rhs, Target, Subject, Pos *jTmp
		Field                                  string
		Rval                                   *string // of a Var: see below
	}
)

// Load reads the IR of the files and makes a program of them, the
// main procedure being in one of them.  Name is what &progname is to be.
func Load(name string, files ...string) (*Program, error) {
	rt.SetProgname(rt.Str(name))
	var docs []jDoc
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		var d jDoc
		if err := json.Unmarshal(data, &d); err != nil {
			return nil, fmt.Errorf("%s: %v", file, err)
		}
		if d.Format != "icon-ir" {
			return nil, fmt.Errorf("%s: not icon-in-icon's IR", file)
		}
		if d.Revision < 1 { // which added rval and suspends
			return nil, fmt.Errorf("%s: written by an iconf older than revision 1 of the IR", file)
		}
		docs = append(docs, d)
	}

	p := &Program{index: map[string]int{}}
	// The declarations first, so that a procedure knows which of the
	// names it uses are global.
	var records []jDecl
	for _, d := range docs {
		for _, dc := range d.Declarations {
			switch dc.Type {
			case "Global":
				for _, n := range dc.NameList {
					p.global(n)
				}
			case "Record":
				p.global(dc.Name)
				records = append(records, dc)
			case "Function":
				p.global(dc.Name)
			}
		}
	}
	for _, r := range records {
		p.globals[p.index[r.Name]] = rt.Constructor(rt.NewRecordType(r.Name, r.FieldList...))
	}
	for _, d := range docs {
		for _, dc := range d.Declarations {
			if dc.Type == "Function" {
				if err := p.procedure(dc); err != nil {
					return nil, err
				}
			}
		}
	}
	m, ok := p.index["main"]
	if ok {
		if callee, _ := rt.Callee(p.globals[m], 0); callee != nil {
			p.main, _ = callee.Impl().(*proc)
		}
	}
	if p.main == nil {
		return nil, fmt.Errorf("no main procedure")
	}

	// The run-time system is told of the globals, for display and
	// variable, and that a procedure's name means what its variable has.
	var plain []string
	var vars []*rt.V
	for i, name := range p.names {
		if p.globals[i].IsNull() {
			plain = append(plain, name)
			vars = append(vars, &p.globals[i])
		} else {
			rt.Reassigned(name, &p.globals[i])
		}
	}
	rt.Globals(strings.Join(plain, " "), vars...)
	return p, nil
}

// global returns the index of the global variable called name, which it
// makes if there is none.
func (p *Program) global(name string) int {
	i, ok := p.index[name]
	if !ok {
		i = len(p.globals)
		p.index[name] = i
		p.globals = append(p.globals, rt.Null)
		p.names = append(p.names, name)
	}
	return i
}

// procedure adds the procedure d to the program.
func (p *Program) procedure(d jDecl) error {
	pr := &proc{name: d.Name, prog: p, nparams: len(d.ParamList), varargs: d.Accumulate != nil}
	pr.suspends = len(d.Suspends) > 0 && string(d.Suspends) != "null"
	pr.names = append(append(pr.names, d.ParamList...), d.LocalList...)
	pr.nstatics = len(d.StaticList)
	pr.statics = make([]rt.V, len(d.StaticList))
	pr.snames = d.StaticList

	local := map[string]int{}
	for i, n := range pr.names {
		local[n] = i
	}
	static := map[string]int{}
	for i, n := range d.StaticList {
		static[n] = i
	}

	// The temporaries, sites, joins and flags are numbered, and each
	// label is the index of its chunk's first instruction.
	tmps := map[string]int{}
	tmp := func(t *jTmp) int {
		if t == nil {
			return -1
		}
		i, ok := tmps[t.Name]
		if !ok {
			i = len(tmps)
			tmps[t.Name] = i
		}
		return i
	}
	numbered := func(m map[string]int, id string) int {
		i, ok := m[id]
		if !ok {
			i = len(m)
			m[id] = i
		}
		return i
	}
	sites, joins, flags := map[string]int{}, map[string]int{}, map[string]int{}
	resumed := map[string]bool{}
	labels := map[string]int{}
	n := 0
	for _, c := range d.CodeList {
		labels[c.Label.Value] = n
		n += len(c.InsnList)
		for _, in := range c.InsnList {
			if in.Type == "ResumeSite" {
				resumed[in.Site.ID] = true
			}
		}
	}
	var missing error
	label := func(l *jLabel) int {
		if l == nil {
			return -1
		}
		at, ok := labels[l.Value]
		if !ok {
			missing = fmt.Errorf("procedure %s: no label %s", d.Name, l.Value)
		}
		return at
	}

	for _, c := range d.CodeList {
		chunk := len(pr.code) // where the chunk begins
		for _, j := range c.InsnList {
			in := insn{lhs: tmp(j.Lhs), fail: label(j.FailLabel), site: -1, target: -1, other: -1}
			if j.Coord != nil {
				in.line, in.file = j.Coord.Line, j.Coord.File
			}
			if j.Site != nil && resumed[j.Site.ID] {
				in.site = numbered(sites, j.Site.ID)
			}
			args := func(ts ...*jTmp) {
				for _, t := range ts {
					in.args = append(in.args, tmp(t))
				}
			}
			for i := range j.ArgList {
				args(&j.ArgList[i])
			}
			for i := range j.ValueList {
				args(&j.ValueList[i])
			}
			switch j.Type {
			case "Goto":
				in.op, in.target = opGoto, label(j.TargetLabel)
			case "Var":
				in.op, in.n = p.variable(pr, j.Name, local, static)
				if j.Rval != nil {
					// The value will do: nothing can change the
					// variable before the one instruction that
					// reads the temporary dereferences it, as
					// icon-in-icon's IR generator promises.
					in.op = valueOf[in.op]
				}
			case "Key":
				p.keyword(&in, j.Name)
			case "IntLit":
				v, ok := rt.Numeric(rt.Str(string(j.Val)))
				if !ok {
					return fmt.Errorf("procedure %s: integer %s", d.Name, j.Val)
				}
				in.op, in.val = opConst, v
			case "RealLit":
				var s string
				json.Unmarshal(j.Val, &s)
				v, ok := rt.RealOf(rt.Str(s))
				if !ok {
					return fmt.Errorf("procedure %s: real %s", d.Name, s)
				}
				in.op, in.val = opConst, v
			case "StrLit":
				in.op, in.val = opConst, rt.Str(bytes(j.Val))
			case "CsetLit":
				in.op, in.val = opConst, rt.NewCset(bytes(j.Val))
			case "Move":
				in.op = opMove
				args(j.Rhs)
			case "Deref":
				in.op = opDeref
				args(j.Value)
			case "Assign":
				in.op = opAssign
				args(j.Target, j.Value)
			case "MakeList":
				in.op = opMakeList
			case "Field":
				in.op, in.name = opField, j.Field
				args(j.Expr)
			case "OpFunction":
				in.name = j.Fn.Name // (for the traceback)
				if err := operator(&in, j.Fn.Name, j.Fn.Arity, j.Fn.Rval != nil); err != nil {
					return fmt.Errorf("procedure %s: %v", d.Name, err)
				}
				if j.Fn.Name == "@" && j.Fn.Arity == 2 {
					keepVariable(pr.code[chunk:], in.args[1]) // (the operands are c, x)
				}
			case "Call":
				in.op = opCall
				in.args = append([]int{tmp(&jTmp{j.Fn.Name})}, in.args...)
			case "ResumeSite":
				in.op, in.n = opResume, numbered(sites, j.Site.ID)
			case "EnterInit":
				in.op, in.target = opEnterInit, label(j.StartLabel)
			case "Deliver":
				in.op, in.n = opDeliver, numbered(joins, j.Join.ID)
				in.target, in.other = label(&j.Join.SuccessLabel), label(j.ResumeLabel)
			case "ResumeJoin":
				in.op, in.n = opResumeJoin, numbered(joins, j.Join.ID)
			case "Cut":
				in.op = opCut
				for _, s := range j.SiteList {
					if resumed[s.ID] {
						in.cut = append(in.cut, numbered(sites, s.ID))
					}
				}
			case "ClearFlag":
				in.op, in.n = opClearFlag, numbered(flags, j.Flag.ID)
			case "SetFlag":
				in.op, in.n = opSetFlag, numbered(flags, j.Flag.ID)
			case "GotoIf":
				in.op, in.n = opGotoIf, numbered(flags, j.Flag.ID)
				in.target, in.other = label(j.ThenLabel), label(j.ElseLabel)
			case "Succeed":
				in.op, in.target = opSucceed, label(j.ResumeLabel)
				args(j.Expr)
			case "Fail":
				in.op = opFail
			case "Create":
				in.op, in.target = opCreate, label(j.CoexpLabel)
			case "CoRet":
				in.op, in.target = opCoRet, label(j.ResumeLabel)
				args(j.Value)
			case "CoFail":
				in.op = opCoFail
			case "ScanSwap":
				in.op = opScanSwap
				args(j.Subject, j.Pos)
			case "Unreachable":
				in.op = opUnreachable
			default:
				return fmt.Errorf("procedure %s: instruction %s is not known", d.Name, j.Type)
			}
			pr.code = append(pr.code, in)
		}
	}
	if missing != nil {
		return missing
	}
	pr.start = label(d.CodeStart)
	pr.start = straighten(pr.code, pr.start)
	pr.ntmps, pr.nsites, pr.njoins, pr.nflags = len(tmps), len(sites), len(joins), len(flags)
	pr.nvars = len(pr.names)

	arity := pr.nparams
	if pr.varargs {
		arity = -pr.nparams
	}
	pr.value = rt.NewProcOf(pr.name, arity, pr, pr.results)
	p.globals[p.global(pr.name)] = pr.value
	return missing
}

// keepVariable undoes rval for the Var of code (a chunk so far) that last
// put something in tmp, if there is one.  It is for the left operand of
// x @ c, which icon-in-icon's IR generator marks rval: the value transmitted is
// x's, but icont shows the variable in a traceback, (variable = 5) @ c.
func keepVariable(code []insn, tmp int) {
	for i := len(code) - 1; i >= 0; i-- {
		if code[i].lhs == tmp {
			for v, value := range valueOf {
				if code[i].op == value {
					code[i].op = v
				}
			}
			return
		}
	}
}

// valueOf has, for each instruction that puts a variable in a temporary,
// the one that puts its value there.
var valueOf = map[opcode]opcode{opLocal: opLocalValue, opStatic: opStaticValue, opGlobal: opGlobalValue}

// variable returns what Var name is in pr: a local (which a name that
// is declared nowhere is, unless it is a function), a static or a
// global.
func (p *Program) variable(pr *proc, name string, local, static map[string]int) (opcode, int) {
	if i, ok := local[name]; ok {
		return opLocal, i
	}
	if i, ok := static[name]; ok {
		return opStatic, i
	}
	if i, ok := p.index[name]; ok {
		return opGlobal, i
	}
	if f, ok := rt.Function(name); ok {
		i := p.global(name)
		p.globals[i] = f
		return opGlobal, i
	}
	local[name] = len(pr.names)
	pr.names = append(pr.names, name)
	return opLocal, local[name]
}

// bytes returns the string or cset of a literal, whose characters are
// written in JSON as Unicode's first 256.
func bytes(raw json.RawMessage) string {
	var s string
	json.Unmarshal(raw, &s)
	if utf8.ValidString(s) {
		b := make([]byte, 0, len(s))
		for _, r := range s {
			b = append(b, byte(r))
		}
		return string(b)
	}
	return s
}

// straighten makes each instruction of code go straight to where it
// goes, and not to a Goto: its labels, and next, the instruction that
// follows it, are the Goto's target.  It returns start, so made.
func straighten(code []insn, start int) int {
	final := func(pc int) int {
		for n := 0; pc >= 0 && pc < len(code) && code[pc].op == opGoto && n < len(code); n++ {
			pc = code[pc].target
		}
		return pc
	}
	for i := range code {
		in := &code[i]
		in.next = final(i + 1)
		in.target, in.other, in.fail = final(in.target), final(in.other), final(in.fail)
	}
	return final(start)
}
