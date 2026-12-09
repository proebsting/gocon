package interp

import (
	"fmt"
	"strconv"
	"strings"

	"gocon/rt"
)

// An op is an operation of the machine.
type op uint8

const (
	opNone op = iota

	// the operators: the operands are on the stack, above a place for
	// the result
	opAsgn
	opBang
	opCat
	opCompl
	opDiff
	opDiv
	opEqv
	opInter
	opLconcat
	opLexeq
	opLexge
	opLexgt
	opLexle
	opLexlt
	opLexne
	opMinus
	opMod
	opMult
	opNeg
	opNeqv
	opNonnull
	opNull
	opNumber
	opNumeq
	opNumge
	opNumgt
	opNumle
	opNumlt
	opNumne
	opPlus
	opPower
	opRandom
	opRasgn
	opRefresh
	opRswap
	opSect
	opSize
	opSubsc
	opSwap
	opTabmat
	opToby
	opUnions
	opValue

	// the rest of ucode
	opBscan
	opCcase
	opChfail
	opCoact
	opCofail
	opCoret
	opCreate
	opDup
	opEfail
	opEret
	opEscan
	opEsusp
	opField
	opGoto
	opInit
	opInvoke
	opKeywd
	opLimit
	opLine
	opLlist
	opLsusp
	opMark
	opMark0
	opPfail
	opPnull
	opPop
	opPret
	opPsusp
	opPush1
	opPushn1
	opSdup
	opUnmark

	// what the linker makes of "var", "int", "real", "str", "cset" and
	// "filen", and what only it writes
	opConst
	opLocal
	opStatic
	opGlobal
	opFile
	opQuit
	opInvokeAll

	// what the linker makes of an operation that makes a variable, where
	// only the value is used: see shortcut.go
	opLocalValue
	opStaticValue
	opGlobalValue
	opSubscValue
	opFieldValue
)

// ops has the operations by their names in a ucode file.
var ops = map[string]op{
	"asgn": opAsgn, "bang": opBang, "cat": opCat, "compl": opCompl, "diff": opDiff, "div": opDiv,
	"eqv": opEqv, "inter": opInter, "lconcat": opLconcat, "lexeq": opLexeq, "lexge": opLexge,
	"lexgt": opLexgt, "lexle": opLexle, "lexlt": opLexlt, "lexne": opLexne, "minus": opMinus,
	"mod": opMod, "mult": opMult, "neg": opNeg, "neqv": opNeqv, "nonnull": opNonnull, "null": opNull,
	"number": opNumber, "numeq": opNumeq, "numge": opNumge, "numgt": opNumgt, "numle": opNumle,
	"numlt": opNumlt, "numne": opNumne, "plus": opPlus, "power": opPower, "random": opRandom,
	"rasgn": opRasgn, "refresh": opRefresh, "rswap": opRswap, "sect": opSect, "size": opSize,
	"subsc": opSubsc, "swap": opSwap, "tabmat": opTabmat, "toby": opToby, "unions": opUnions,
	"value": opValue,

	"bscan": opBscan, "ccase": opCcase, "chfail": opChfail, "coact": opCoact, "cofail": opCofail,
	"coret": opCoret, "create": opCreate, "dup": opDup, "efail": opEfail, "eret": opEret,
	"escan": opEscan, "esusp": opEsusp, "field": opField, "goto": opGoto, "init": opInit,
	"invoke": opInvoke, "keywd": opKeywd, "limit": opLimit, "line": opLine, "llist": opLlist,
	"lsusp": opLsusp, "mark": opMark, "mark0": opMark0, "pfail": opPfail, "pnull": opPnull,
	"pop": opPop, "pret": opPret, "psusp": opPsusp, "push1": opPush1, "pushn1": opPushn1,
	"sdup": opSdup, "unmark": opUnmark,
}

// An instr is an operation and its operand: a number, a place in the
// code, or a name.
type instr struct {
	op op
	n  int
	s  string
}

// A unit is a source file as its ucode has it.
type unit struct {
	name    string
	procs   []*uproc
	records []urecord
	globals []uglobal
}

type uproc struct {
	name   string
	locals []ulocal
	consts []rt.V
	code   []uline
}

// The flags of a local say what it is.
const (
	isArgument = 0o1000
	isDynamic  = 0o20
	isStatic   = 0o40
)

type ulocal struct {
	flags int
	name  string
}

// A uline is a line of code: an operation and its operand as text, or a
// label, for which op is "lab".
type uline struct{ op, arg string }

type urecord struct {
	name   string
	fields []string
}

// The flags of a global.
const (
	isProc   = 0o4
	isRecord = 0o10
)

type uglobal struct {
	flags int
	name  string
	nargs int // of a procedure; -n if the n'th takes all the rest
}

// read makes a unit of the text of a .u1 and a .u2 file.
func read(name string, u1, u2 []byte) (*unit, error) {
	u := &unit{name: name}
	bad := func(line string) error { return fmt.Errorf("%s: ucode not understood: %q", name, line) }

	// Ucode names the file ("filen") only where it changes, which is in
	// the first procedure of a file and after "#line".  The machine
	// learns the file as it carries out the code, so each procedure that
	// does not begin by naming the file is made to.
	var p *uproc
	file, named := "", false
	for _, line := range strings.Split(string(u1), "\n") {
		switch {
		case line == "":
		case strings.HasPrefix(line, "proc "):
			p = &uproc{name: line[len("proc "):]}
			u.procs = append(u.procs, p)
			named = false
		case strings.HasPrefix(line, "lab "):
			p.code = append(p.code, uline{"lab", line[len("lab "):]})
		case line[0] == '\t' && p != nil:
			op, arg, _ := strings.Cut(line[1:], "\t")
			switch op {
			case "local":
				f := strings.SplitN(arg, ",", 3)
				if len(f) != 3 {
					return nil, bad(line)
				}
				flags, _ := strconv.ParseInt(f[1], 8, 0)
				p.locals = append(p.locals, ulocal{int(flags), f[2]})
			case "con":
				v, ok := constant(arg)
				if !ok {
					return nil, bad(line)
				}
				p.consts = append(p.consts, v)
			case "declend":
				if !named {
					p.code = append(p.code, uline{"filen", file})
				}
			case "end":
			case "filen":
				file, named = arg, true
				p.code = append(p.code, uline{op, arg})
			default:
				p.code = append(p.code, uline{op, arg})
			}
		default:
			return nil, bad(line)
		}
	}

	lines := strings.Split(string(u2), "\n")
	for i := 0; i < len(lines); i++ {
		word, arg, _ := strings.Cut(lines[i], "\t")
		switch word {
		case "record":
			rname, n, _ := strings.Cut(arg, ",")
			count, _ := strconv.Atoi(n)
			r := urecord{name: rname}
			for ; count > 0 && i+1 < len(lines); count-- {
				i++
				_, field, _ := strings.Cut(lines[i], ",")
				r.fields = append(r.fields, field)
			}
			u.records = append(u.records, r)
		case "global":
			count, _ := strconv.Atoi(arg)
			for ; count > 0 && i+1 < len(lines); count-- {
				i++
				f := strings.Split(strings.TrimPrefix(lines[i], "\t"), ",")
				if len(f) != 4 {
					return nil, bad(lines[i])
				}
				flags, _ := strconv.ParseInt(f[1], 8, 0)
				nargs, _ := strconv.Atoi(f[3])
				u.globals = append(u.globals, uglobal{int(flags), f[2], nargs})
			}
		}
	}
	return u, nil
}

// constant returns the value of a "con" line: after its number come
// flags that say what it is, and then an integer or a real as text, or
// the bytes of a string or a cset in octal.
func constant(arg string) (rt.V, bool) {
	f := strings.Split(arg, ",")
	if len(f) < 3 {
		return rt.Null, false
	}
	switch f[1] {
	case "002000":
		if len(f) != 4 {
			return rt.Null, false
		}
		return rt.Numeric(rt.Str(f[3]))
	case "004000":
		return rt.RealOf(rt.Str(f[2]))
	case "010000", "020000":
		b := make([]byte, 0, len(f)-3)
		for _, o := range f[3:] {
			if o == "" {
				o = "0" // (as the translator writes a zero)
			}
			c, err := strconv.ParseUint(o, 8, 8)
			if err != nil {
				return rt.Null, false
			}
			b = append(b, byte(c))
		}
		if f[1] == "020000" {
			return rt.NewCset(string(b)), true
		}
		return rt.Str(string(b)), true
	}
	return rt.Null, false
}
