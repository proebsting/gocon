package interp

// Ucode makes a variable of everything that can be one: "var" pushes a
// variable, and x[i] and r.f are variables too, since the code is the
// same whether the program then assigns to them or only wants their
// values.  The operation that takes the operand finds its value then.
//
// Most often the value is all that is wanted, and to make the variable
// of x[i] or r.f allocates.  So when a procedure has been linked, its
// code is scanned for the operations that make a variable whose value
// is all that is used, and each is changed to the operation that gives
// the value.
//
// The scan is of one stretch of code at a time, with no control in it.
// From an operation that makes a variable, it follows the code and
// counts what is put on the stack above the variable, until it comes to
// the operation that takes the variable off.  If that operation would
// take the value of that operand anyway, the change is made.  If the
// scan first comes to anything it does not know to be harmless, it
// gives up, and the code stays as it was.
//
// What is harmless between the two is only what cannot change the value
// of a variable and cannot be resumed: Icon finds the value of an
// operand when the operation is carried out, not when the operand is
// evaluated, so that x + (x := 1) is 2, and a generator in between may
// be resumed after the variable has been assigned to.  A call is not
// harmless, and neither is a call taken to want the values of its
// arguments, though all but name(v) do: what is called is not known
// until the program runs.

// An effect says what an operation does to the stack: how many values
// it takes off and how many it puts on.
type effect struct{ pops, pushes int }

var effects = map[op]effect{
	opConst: {0, 1}, opPnull: {0, 1}, opPush1: {0, 1}, opPushn1: {0, 1},
	opLocal: {0, 1}, opStatic: {0, 1}, opGlobal: {0, 1},
	opLocalValue: {0, 1}, opStaticValue: {0, 1}, opGlobalValue: {0, 1},
	opLine: {0, 0}, opFile: {0, 0}, opPop: {1, 0},

	opPlus: {3, 1}, opMinus: {3, 1}, opMult: {3, 1}, opDiv: {3, 1}, opMod: {3, 1}, opPower: {3, 1},
	opCat: {3, 1}, opLconcat: {3, 1}, opDiff: {3, 1}, opInter: {3, 1}, opUnions: {3, 1},
	opNumlt: {3, 1}, opNumle: {3, 1}, opNumgt: {3, 1}, opNumge: {3, 1}, opNumeq: {3, 1}, opNumne: {3, 1},
	opLexlt: {3, 1}, opLexle: {3, 1}, opLexgt: {3, 1}, opLexge: {3, 1}, opLexeq: {3, 1}, opLexne: {3, 1},
	opEqv: {3, 1}, opNeqv: {3, 1},
	opNeg: {2, 1}, opNumber: {2, 1}, opSize: {2, 1}, opCompl: {2, 1}, opValue: {2, 1},
	opNonnull: {2, 1}, opNull: {2, 1},
	opSubsc: {3, 1}, opSubscValue: {3, 1}, opSect: {4, 1}, opField: {2, 1}, opFieldValue: {2, 1},

	// These end a scan, but may be what takes the variable off.
	opAsgn: {3, 1}, opRasgn: {3, 1}, opToby: {4, 1}, opTabmat: {2, 1}, opRefresh: {2, 1},
	opBscan: {1, 1}, opLimit: {1, 1},
}

// harmless has the operations that may be between one that makes a
// variable and the one that takes it off.
var harmless = map[op]bool{
	opConst: true, opPnull: true, opPush1: true, opPushn1: true, opLocal: true, opStatic: true,
	opGlobal: true, opLocalValue: true, opStaticValue: true, opGlobalValue: true, opLine: true,
	opFile: true, opPop: true,
	opPlus: true, opMinus: true, opMult: true, opDiv: true, opMod: true, opPower: true, opCat: true,
	opLconcat: true, opDiff: true, opInter: true, opUnions: true, opNumlt: true, opNumle: true,
	opNumgt: true, opNumge: true, opNumeq: true, opNumne: true, opLexlt: true, opLexle: true,
	opLexgt: true, opLexge: true, opLexeq: true, opLexne: true, opEqv: true, opNeqv: true, opNeg: true,
	opNumber: true, opSize: true, opCompl: true, opValue: true, opNonnull: true, opNull: true,
	opSubsc: true, opSubscValue: true, opSect: true, opField: true, opFieldValue: true, opLlist: true,
}

// effectOf returns the effect of an instruction, if it is known.
func effectOf(in instr) (effect, bool) {
	switch in.op {
	case opLlist:
		return effect{in.n + 1, 1}, true
	case opInvoke:
		if in.n >= 0 {
			return effect{in.n + 1, 1}, true
		}
	}
	e, ok := effects[in.op]
	return e, ok
}

// wantsValue reports whether an instruction that takes k operands off
// the stack uses only the value of the one that is the pos'th from the
// top.
func wantsValue(in instr, pos int) bool {
	switch in.op {
	case opPlus, opMinus, opMult, opDiv, opMod, opPower, opCat, opLconcat, opDiff, opInter, opUnions,
		opNumlt, opNumle, opNumgt, opNumge, opNumeq, opNumne,
		opLexlt, opLexle, opLexgt, opLexge, opLexeq, opLexne, opEqv, opNeqv:
		return pos <= 2
	case opNeg, opNumber, opSize, opCompl, opValue, opRefresh, opTabmat, opField, opFieldValue,
		opPop, opBscan, opLimit:
		return pos == 1
	case opAsgn, opRasgn: // the value that is assigned, and not what it is assigned to
		return pos == 1
	case opSubsc, opSubscValue: // i of x[i], and not x
		return pos == 1
	case opSect:
		return pos <= 2
	case opToby:
		return pos <= 3
	case opLlist:
		return pos <= in.n
	case opInvoke: // what is called, and not its arguments
		return pos == in.n+1
	}
	return false
}

// valueForms has, for each operation that makes a variable, the one
// that gives the value.
var valueForms = map[op]op{
	opLocal: opLocalValue, opStatic: opStaticValue, opGlobal: opGlobalValue,
	opSubsc: opSubscValue, opField: opFieldValue,
}

// shortcuts changes the code from the instruction at from to the end:
// see above.
func (p *Program) shortcuts(from int) {
	code := p.code
	for k := from; k < len(code); k++ {
		value, ok := valueForms[code[k].op]
		if !ok {
			continue
		}
		above := 0 // what is on the stack above the variable
		for j := k + 1; j < len(code); j++ {
			e, known := effectOf(code[j])
			if !known {
				break
			}
			if e.pops > above { // this takes the variable off
				if wantsValue(code[j], above+1) {
					code[k].op = value
				}
				break
			}
			if !harmless[code[j].op] {
				break
			}
			above += e.pushes - e.pops
		}
	}
}
