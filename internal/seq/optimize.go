package seq

import "math/big"

// What is done to the code of a procedure when it is loaded, beyond
// straighten: a variable whose value is all that is wanted is fetched as
// a value, and not as a variable that is dereferenced later.
//
// "Var x" puts the variable x in a temporary, and the operation that
// uses it dereferences it when it is carried out, as Icon requires: in
// "x + f()", f may change x.  But in "x + 1", nothing between the Var and
// the "+" can change x, and if nothing else reads the temporary, Var can
// put x's value there.  That is done when
//
//   - only instructions that change nothing come between the Var and the
//     instruction that uses the temporary;
//   - that instruction wants the operand's value (valued); and
//   - the temporary is not read again afterwards (it is dead: see live).

// valueVars makes such Vars fetch values.
func valueVars(code []insn, njoins, ntmps int) {
	live := liveness(code, njoins, ntmps)
	for pc := range code {
		in := &code[pc]
		var op opcode
		switch in.op {
		case opLocal:
			op = opLocalValue
		case opStatic:
			op = opStaticValue
		case opGlobal:
			op = opGlobalValue
		default:
			continue
		}
		tmp := in.lhs
		// the instruction that uses it
		q := in.next
		for q >= 0 && q < len(code) && changesNothing(code[q].op) && code[q].lhs != tmp {
			q = code[q].next
		}
		if q < 0 || q >= len(code) || !valued(&code[q], tmp) {
			continue
		}
		u := &code[q]
		if u.fail >= 0 && live[u.fail].Bit(tmp) != 0 {
			continue
		}
		if u.lhs != tmp && u.next >= 0 && u.next < len(code) && live[u.next].Bit(tmp) != 0 {
			continue
		}
		in.op = op
	}
}

// changesNothing reports whether an instruction changes no variable
// and does nothing else that is seen: what it does is put a variable or
// a constant in a temporary.
func changesNothing(op opcode) bool {
	switch op {
	case opLocal, opStatic, opGlobal, opLocalValue, opStaticValue, opGlobalValue, opConst:
		return true
	}
	return false
}

// valued reports whether in reads the temporary tmp only for its value.
func valued(in *insn, tmp int) bool {
	lo, hi := 0, 0 // in.args[lo:hi] are the operands it dereferences
	switch in.op {
	case opBinary, opCompare, opMakeList, opMatch:
		hi = len(in.args)
	case opAssignOp:
		lo, hi = 1, 2
	case opCall, opField: // a call's function (its arguments may be variables, for name())
		hi = 1
	case opSimple, opGen:
		if in.values {
			hi = len(in.args)
		}
	}
	found := false
	for i, a := range in.args {
		if a == tmp {
			if i < lo || i >= hi {
				return false
			}
			found = true
		}
	}
	return found
}

// liveness returns, for each instruction, the temporaries that may be
// read from there on before they are written: those live where it
// begins.  The control flow is all in the instructions, but for
// ResumeJoin, which goes on at the resumeLabel of any Deliver to its
// join.  An instruction that fails, or whose error &error makes a
// failure, writes nothing.
func liveness(code []insn, njoins, ntmps int) []*big.Int {
	resumes := make([][]int, njoins) // where each join goes on
	for _, in := range code {
		if in.op == opDeliver {
			resumes[in.n] = append(resumes[in.n], in.other)
		}
	}
	live := make([]*big.Int, len(code))
	for i := range live {
		live[i] = new(big.Int)
	}
	at := func(pc int) *big.Int {
		if pc < 0 || pc >= len(code) {
			return new(big.Int)
		}
		return live[pc]
	}
	for changed := true; changed; {
		changed = false
		for pc := len(code) - 1; pc >= 0; pc-- {
			in := &code[pc]
			out := new(big.Int)
			// where it goes having done what it does
			var done []int
			switch in.op {
			case opGoto, opDeliver:
				done = []int{in.target}
			case opGotoIf:
				done = []int{in.target, in.other}
			case opResumeJoin:
				done = resumes[in.n]
			case opSucceed, opCoRet:
				if in.target >= 0 {
					done = []int{in.target}
				}
			case opFail, opCoFail, opUnreachable:
			case opEnterInit:
				done = []int{in.next, in.target}
			case opCreate: // the co-expression has a copy of the temporaries
				done = []int{in.next, in.target}
			default:
				done = []int{in.next}
			}
			for _, d := range done {
				out.Or(out, at(d))
			}
			if in.lhs >= 0 {
				out.SetBit(out, in.lhs, 0)
			}
			// where it goes failing, having written nothing
			if in.fail >= 0 {
				out.Or(out, at(in.fail))
			}
			if in.op == opCreate {
				out.Or(out, at(in.target))
			}
			for _, a := range in.args {
				out.SetBit(out, a, 1)
			}
			if out.Cmp(live[pc]) != 0 {
				live[pc] = out
				changed = true
			}
		}
	}
	return live
}
