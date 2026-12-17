package goconc

import (
	"regexp"
	"strings"
)

// tidy takes out of the lines of a function what Go or go vet would
// refuse, and what the translator cannot easily know of as it writes:
// the code after a return, break or continue, which is never reached
// (Icon allows it, as in "return x; fail"), and the temporaries that
// nothing uses.
//
// ends says that control does not reach the end of the lines.
func tidy(lines []string) (out []string, ends bool) {
	var all []string
	for _, l := range lines {
		all = append(all, strings.Split(l, "\n")...)
	}
	out, ends, _ = block(all, "")
	return unused(out), ends
}

// code returns a line without its indentation and its comment.
func code(line string) string {
	if strings.HasPrefix(strings.TrimSpace(line), "//") {
		return ""
	}
	if i := strings.Index(line, " // "); i >= 0 && !strings.Contains(line[i:], `"`) {
		line = line[:i]
	}
	return strings.TrimSpace(line)
}

func leaves(c string) bool {
	return c == "return" || c == "continue" || strings.HasPrefix(c, "return ") ||
		strings.HasPrefix(c, "break ") || strings.HasPrefix(c, "continue ")
}

var labelLine = regexp.MustCompile(`^(L[0-9]+):$`)

// block does that for a list of statements.  ends says that control does
// not go on to what follows the list, and breaks that the list has a
// break that leaves the loop or switch that it is in, or one that names
// the label that is given.
func block(lines []string, label string) (out []string, ends, breaks bool) {
	next := ""
	for i := 0; i < len(lines); i++ {
		c := code(lines[i])
		if m := labelLine.FindStringSubmatch(c); m != nil {
			next = m[1]
			out = append(out, lines[i])
			continue
		}
		own := next
		next = ""
		if !strings.HasSuffix(c, "{") {
			out = append(out, lines[i])
			if c == "break" || label != "" && c == "break "+label {
				return out, false, true
			}
			if leaves(c) {
				return out, true, breaks
			}
			continue
		}
		// a statement with blocks: find them, to the "}" that ends it
		var heads []string
		var headAt []int
		var bodies [][]string
		start, depth := i, 0
		for ; i < len(lines); i++ {
			c := code(lines[i])
			if strings.HasPrefix(c, "}") {
				depth--
				if depth == 0 {
					bodies = append(bodies, lines[start+1:i])
					if !strings.HasSuffix(c, "{") {
						break
					}
					start = i
				}
			}
			if strings.HasSuffix(c, "{") {
				if depth == 0 {
					heads = append(heads, c)
					headAt = append(headAt, i)
				}
				depth++
			}
		}
		if len(bodies) < len(heads) {
			// (the braces do not match: leave the rest as it is)
			return append(out, lines[headAt[0]:]...), false, breaks
		}
		closer := ""
		if i < len(lines) {
			closer = lines[i]
		}
		head := heads[0]
		isFunc := strings.Contains(head, "func(")
		isFor := strings.HasPrefix(head, "for ")
		isSwitch := strings.HasPrefix(head, "switch ")
		all, any := true, false
		for k, body := range bodies {
			out = append(out, lines[headAt[k]])
			var b []string
			var e, br bool
			switch {
			case isSwitch:
				b, e, br = clauses(body, label)
			case isFor || isFunc:
				b, e, br = block(body, own)
			default:
				b, e, br = block(body, label)
			}
			out = append(out, b...)
			all = all && e
			any = any || br
		}
		if closer != "" {
			out = append(out, closer)
		}
		if own != "" {
			// a break that names it, however deep
			for _, l := range lines[headAt[0]:min(i+1, len(lines))] {
				any = any || code(l) == "break "+own
			}
		}
		switch {
		case isFunc:
		case isFor:
			if head == "for {" && !any {
				return out, true, breaks // it is never left but by a return
			}
		case isSwitch:
			if all && !any {
				return out, true, breaks
			}
		default:
			breaks = breaks || any
			// if ... else: both must leave
			if all && len(heads) > 1 && heads[len(heads)-1] == "} else {" {
				return out, true, breaks
			}
		}
	}
	return out, false, breaks
}

// clauses does that for the body of a switch: it ends if it has a default
// and each of its clauses ends.
func clauses(lines []string, label string) (out []string, ends, breaks bool) {
	ends = true
	hasDefault := false
	for i := 0; i < len(lines); {
		out = append(out, lines[i]) // case or default
		hasDefault = hasDefault || code(lines[i]) == "default:"
		j, depth := i+1, 0
		for ; j < len(lines); j++ {
			c := code(lines[j])
			if depth == 0 && (strings.HasPrefix(c, "case ") || c == "default:") {
				break
			}
			if strings.HasPrefix(c, "}") {
				depth--
			}
			if strings.HasSuffix(c, "{") {
				depth++
			}
		}
		b, e, br := block(lines[i+1:j], label)
		out = append(out, b...)
		ends = ends && e
		breaks = breaks || br
		i = j
	}
	return out, ends && hasDefault, breaks
}

var (
	temp    = regexp.MustCompile(`\bt[0-9]+\b`)
	ifTemp  = regexp.MustCompile(`^(\s*if )t[0-9]+(, ok := .*)$`)
	forTemp = regexp.MustCompile(`^(\s*for )t[0-9]+ := (range .*)$`)
	setTemp = regexp.MustCompile(`^(\s*)t[0-9]+ := (.*)$`)
	varTemp = regexp.MustCompile(`^\s*var t[0-9]+ rt\.V$`)
)

func unused(lines []string) []string {
	// the labels that no break or continue names
	named := map[string]bool{}
	for _, l := range lines {
		if f := strings.Fields(code(l)); len(f) == 2 && (f[0] == "break" || f[0] == "continue") {
			named[f[1]] = true
		}
	}
	var kept []string
	for _, l := range lines {
		if m := labelLine.FindStringSubmatch(code(l)); m != nil && !named[m[1]] {
			continue
		}
		kept = append(kept, l)
	}
	lines = kept
	for range 3 {
		count := map[string]int{}
		for _, l := range lines {
			if strings.HasPrefix(strings.TrimSpace(l), "//") {
				continue
			}
			for _, t := range temp.FindAllString(l, -1) {
				count[t]++
			}
		}
		changed := false
		var out []string
		for _, l := range lines {
			if !strings.HasPrefix(strings.TrimSpace(l), "//") {
				if ts := temp.FindAllString(l, -1); len(ts) > 0 && count[ts[0]] == 1 {
					switch {
					case ifTemp.MatchString(l):
						l, changed = ifTemp.ReplaceAllString(l, "${1}_$2"), true
					case forTemp.MatchString(l):
						l, changed = forTemp.ReplaceAllString(l, "$1$2"), true
					case setTemp.MatchString(l):
						l, changed = setTemp.ReplaceAllString(l, "${1}_ = $2"), true
					case varTemp.MatchString(l):
						changed = true
						continue
					}
				}
			}
			out = append(out, l)
		}
		lines = out
		if !changed {
			break
		}
	}
	return lines
}
