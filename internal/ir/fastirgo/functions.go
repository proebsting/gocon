package fastirgo

import (
	"fmt"
	"slices"
	"strings"

	"gocon/internal/ir"
)

// The Go functions of a procedure's code.  An invocation that may be
// resumed is given a closure, which runs the code that uses each result:
// from just after the invocation (or after one of its ResumeSites) to a
// ResumeSite, where the closure returns true, for the next result, or to
// a Cut that names the site, or the end of the call, where it returns
// false.  The success code of a join is a function, which each Deliver
// to it calls: from the join's success label to its ResumeJoin, where
// it returns true, for the Deliver to go on at its resume label, or to
// a Cut that names the join.  A co-expression's code is a function too.
//
// Which function an instruction is in is found by following the code
// from its beginning, with the functions that are under way, innermost
// last: an invocation that is resumed begins its closure, a Deliver its
// join's function, and a ResumeSite, ResumeJoin or Cut ends some.  The
// IR is such that each instruction is in one function (see "What cuts
// and joins are for" in internal/ir/seq/DESIGN.md), which this checks.

// A function is one Go function of a procedure's code.
type function struct {
	kind byte   // 'P' the procedure's, 'S' a site's closure, 'J' a join's, 'C' a co-expression's
	id   string // the site or join, or the label of the co-expression
	at   int    // the instruction that invokes the site, or creates the co-expression

	world   int   // the procedure's function, or the co-expression's, that this is part of
	entries []int // where a run of it may begin
	cutTo   []int // the Cuts that end a function inside this one and go on in it

	targets map[int]bool  // the instructions in it that a goto goes to
	names   map[byte]bool // what of v, s and g its world's code names (see mentions)

	// Where its Go variables are declared (see place)
	locals []goVar // in it
	shared []goVar // at its top, if it is a world's, for all the functions of the world
	copies []goVar // at its top, if it is a co-expression's, as copies of its creator's
}

// functions finds the function of each instruction (p.fn) and the
// functions (p.funcs).
func (p *procedure) functions() error {
	n := len(p.insns)
	p.fn = make([]int, n)
	for k := range p.fn {
		p.fn[k] = -1
	}
	p.funcs = nil
	type key struct {
		kind byte
		id   string
	}
	index := map[key]int{}
	fn := func(kind byte, id string) int {
		i, ok := index[key{kind, id}]
		if !ok {
			i = len(p.funcs)
			index[key{kind, id}] = i
			p.funcs = append(p.funcs, &function{kind: kind, id: id, at: -1, world: -1, targets: map[int]bool{}, names: map[byte]bool{}})
		}
		return i
	}
	fn('P', "")

	// The functions under way are a chain: the innermost, in the chain
	// of those outside it (none: -1).  Each chain is made once, so that
	// a chain is its number.
	type link struct{ outer, fn int }
	var links []link
	chains := map[link]int{}
	inside := func(outer, f int) int {
		l := link{outer, f}
		c, ok := chains[l]
		if !ok {
			c = len(links)
			chains[l] = c
			links = append(links, l)
		}
		return c
	}

	// A state is an instruction and the functions under way.
	type state struct{ pc, chain int }
	seen := map[state]bool{}
	var work []state
	add := func(pc int, chain int) {
		s := state{pc, chain}
		if !seen[s] {
			seen[s] = true
			work = append(work, s)
		}
	}
	type joinAt struct {
		join  string
		chain int
	}
	delivered := map[joinAt][]int{} // where the Delivers to a join go on
	waiting := map[joinAt][]state{} // the ResumeJoins that have been seen
	var problems []string

	add(p.label(p.d.CodeStart), inside(-1, 0))
	for len(work) > 0 {
		s := work[len(work)-1]
		work = work[:len(work)-1]
		k, chain := s.pc, s.chain
		if k >= n {
			problems = append(problems, "the code ends")
			continue
		}
		top := links[chain].fn
		in := &p.insns[k]
		if p.fn[k] < 0 {
			p.fn[k] = top
		} else if p.fn[k] != top {
			problems = append(problems, fmt.Sprintf("instruction %d is in two functions", k))
		}
		switch in.Type {
		case "Call", "OpFunction", "Key":
			if p.isResumed(in) {
				g := fn('S', in.Site.ID)
				p.funcs[g].at = k
				add(k+1, inside(chain, g))
			} else {
				add(k+1, chain)
			}
			add(p.failure(k), chain)
		case "ResumeSite":
			if m := p.mode[in.Site.ID]; m != 'N' { // (in the same function)
				if m == 'T' {
					add(k+1, chain)
				}
				add(p.failure(k), chain)
				continue
			}
			if p.funcs[top].kind != 'S' || p.funcs[top].id != in.Site.ID {
				problems = append(problems, fmt.Sprintf("instruction %d resumes a site that is not the innermost", k))
				continue
			}
			add(k+1, chain)
			add(p.failure(k), links[chain].outer)
		case "Cut":
			c := chain
			for links[c].outer >= 0 && p.cuts(in, p.funcs[links[c].fn]) {
				c = links[c].outer
			}
			for f := c; f >= 0; f = links[f].outer {
				if p.cuts(in, p.funcs[links[f].fn]) {
					problems = append(problems, fmt.Sprintf("instruction %d cuts what is not innermost", k))
				}
			}
			add(k+1, c)
		case "Deliver":
			at := joinAt{in.Join.ID, chain}
			if r := p.label(in.ResumeLabel); !slices.Contains(delivered[at], r) {
				delivered[at] = append(delivered[at], r)
				for _, w := range waiting[at] {
					delete(seen, w)
					add(w.pc, w.chain)
				}
			}
			add(p.label(&in.Join.SuccessLabel), inside(chain, fn('J', in.Join.ID)))
		case "ResumeJoin":
			if p.funcs[top].kind != 'J' || p.funcs[top].id != in.Join.ID {
				problems = append(problems, fmt.Sprintf("instruction %d resumes a join that is not the innermost", k))
				continue
			}
			outer := links[chain].outer
			at := joinAt{in.Join.ID, outer}
			waiting[at] = append(waiting[at], s)
			for _, r := range delivered[at] {
				add(r, outer)
			}
		case "Goto":
			add(p.label(in.TargetLabel), chain)
		case "GotoIf":
			add(p.label(in.ThenLabel), chain)
			add(p.label(in.ElseLabel), chain)
		case "EnterInit":
			add(p.label(in.StartLabel), chain)
			add(k+1, chain)
		case "Succeed", "CoRet":
			if in.ResumeLabel != nil {
				add(p.label(in.ResumeLabel), chain)
			}
		case "Fail", "CoFail", "Unreachable":
		case "Create":
			l := p.label(in.CoexpLabel)
			c := fn('C', fmt.Sprint(l))
			p.funcs[c].at = k
			add(l, inside(-1, c))
			add(k+1, chain)
		default:
			if in.FailLabel != nil {
				add(p.failure(k), chain)
			}
			add(k+1, chain)
		}
	}
	if len(problems) > 0 {
		slices.Sort(problems)
		return fmt.Errorf("its code is not in the shape of nested functions: %s", strings.Join(slices.Compact(problems), "; "))
	}

	// The world of each function, and where each may begin
	var world func(i int) int
	world = func(i int) int {
		f := p.funcs[i]
		if f.world < 0 {
			switch f.kind {
			case 'P', 'C':
				f.world = i
			case 'S':
				f.world = world(p.fn[f.at])
			case 'J':
				for k := range p.insns {
					if in := &p.insns[k]; in.Type == "Deliver" && in.Join.ID == f.id && p.fn[k] >= 0 {
						f.world = world(p.fn[k])
						break
					}
				}
			}
		}
		return f.world
	}
	for i, f := range p.funcs {
		world(i)
		switch f.kind {
		case 'P':
			f.entries = []int{p.label(p.d.CodeStart)}
		case 'S':
			f.entries = append([]int{f.at + 1}, p.resumesOf(f.id)...)
			for i := 1; i < len(f.entries); i++ {
				f.entries[i]++ // (after the ResumeSite)
			}
		case 'J':
			for k := range p.insns {
				if in := &p.insns[k]; in.Type == "Deliver" && in.Join.ID == f.id {
					f.entries = []int{p.label(&in.Join.SuccessLabel)}
					break
				}
			}
		case 'C':
			f.entries = []int{p.label(p.insns[f.at].CoexpLabel)}
		}
	}
	for k := range p.insns {
		if p.insns[k].Type == "Cut" && p.fn[k] >= 0 && p.fn[k+1] != p.fn[k] {
			f := p.funcs[p.fn[k+1]]
			f.cutTo = append(f.cutTo, k)
		}
	}
	return nil
}

// cuts reports whether the Cut in ends the function f: a site's closure
// or a join's function that it names.
func (p *procedure) cuts(in *ir.Insn, f *function) bool {
	var list []ir.ID
	switch f.kind {
	case 'S':
		list = in.SiteList
	case 'J':
		list = in.JoinList
	}
	return slices.ContainsFunc(list, func(id ir.ID) bool { return id.ID == f.id })
}

// resumesOf returns the ResumeSites of site.
func (p *procedure) resumesOf(site string) []int {
	var r []int
	for k := range p.insns {
		if in := &p.insns[k]; in.Type == "ResumeSite" && in.Site.ID == site && p.fn[k] >= 0 {
			r = append(r, k)
		}
	}
	return r
}

// failure returns where the instruction k goes if it has no result.
func (p *procedure) failure(k int) int {
	if fail := p.label(p.insns[k].FailLabel); fail >= 0 {
		return fail
	}
	return k + 1 // failure goes on where success does
}
