// Package sandbox translates and runs Icon programs that are text in
// memory, any number of them in one process, and reports what it finds
// as data.  It is what a page in a browser needs of gocon (see web): the
// translator and the interpreter with no file, no other process, and no
// end of the process when a program ends.
package sandbox

import (
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"gocon/internal/front"
	"gocon/internal/interp"
	"gocon/internal/ucode"
	"gocon/rt"

	"gocon/ext"
)

// A Problem is something wrong with a program, or doubtful in it.
type Problem struct {
	Line    int    `json:"line"` // in the source, or 0 if it is not of a line
	Message string `json:"message"`
	Warning bool   `json:"warning"` // the program can still be run
}

// A Checked is what Check found.
type Checked struct {
	Problems []Problem `json:"problems"`
	// Ucode is the program translated, if nothing stops it from being
	// run: U1 and U2 as "icont -c" writes them.
	OK     bool   `json:"ok"`
	U1, U2 string `json:"-"`
}

// name is what the one source file of a program is called.
const name = "program.icn"

// where finds the line in a message of the translator, which is
// "File f; Line n # message".
var where = regexp.MustCompile(`^File [^;]*; Line (\d+) # (.*)$`)

// Check translates the program whose text is source, and links it to
// see that it can be: it reports the errors, and the identifiers that
// are declared nowhere, which are warnings.  The program may use the
// functions and keywords of the extensions with.
func Check(source string, with ...*ext.Package) Checked {
	var c Checked
	u, err := front.Translate(front.Input{Path: name, Text: []byte(source + "\n")})
	if err != nil {
		for _, line := range strings.Split(err.Error(), "\n") {
			if m := where.FindStringSubmatch(line); m != nil {
				n, _ := strconv.Atoi(m[1])
				c.Problems = append(c.Problems, Problem{Line: n, Message: m[2]})
			} else if line != "" {
				c.Problems = append(c.Problems, Problem{Message: line})
			}
		}
		return c
	}
	if links := u.Links(); len(links) > 0 {
		c.Problems = append(c.Problems, Problem{Message: fmt.Sprintf("link %s: there are no files to link here", strings.Join(links, ", "))})
		return c
	}
	p, err := interp.Link(name, []ucode.File{u}, with...)
	if err != nil {
		c.Problems = append(c.Problems, Problem{Message: strings.TrimPrefix(err.Error(), name+": ")})
		return c
	}
	p.Unlink()
	for _, line := range p.Undeclared {
		c.Problems = append(c.Problems, Problem{Message: strings.TrimPrefix(line, name+": "), Warning: true})
	}
	c.OK, c.U1, c.U2 = true, string(u.U1), string(u.U2)
	return c
}

// A Run is a program to run, as Check translated it, and what it is
// given.
type Run struct {
	U1, U2 string
	Args   []string
	Input  string    // what &input reads
	Output io.Writer // where &output goes, as it is written
	Errout io.Writer // where &errout goes
	Trace  int       // what &trace is when the program begins

	// Extensions are the extensions that the program has: they are in
	// this process, since there may be no other (see package ext).
	Extensions []*ext.Package
}

// An Ended says how a program ended.
type Ended struct {
	Status int `json:"status"` // 0, or what exit(i) gave, or 1 after stop(), or 2 after an error
	// the run-time error that ended it, if one did
	Error     string `json:"error,omitempty"` // "Run-time error 102: numeric expected"
	Line      int    `json:"line,omitempty"`
	Traceback string `json:"traceback,omitempty"`
}

var errorLine = regexp.MustCompile(`Line (\d+)`)

// Do links the program and runs it, and returns when it has ended.
func (r Run) Do() Ended {
	p, err := interp.Link(strings.TrimSuffix(name, ".icn"), []ucode.File{{Name: name, U1: []byte(r.U1), U2: []byte(r.U2)}}, r.Extensions...)
	if err != nil {
		fmt.Fprintln(r.Errout, err)
		return Ended{Status: 1}
	}
	defer p.Unlink()
	e := &rt.Embedded{
		Args:   r.Args,
		Files:  map[string][]byte{},
		Input:  strings.NewReader(r.Input),
		Output: r.Output,
		Errout: r.Errout,
	}
	status := e.Run(func() {
		rt.Trace = rt.Int(r.Trace)
		p.Run(r.Args)
	})
	end := Ended{Status: status}
	if e.Error != nil {
		end.Error = fmt.Sprintf("Run-time error %d: %s", e.Error.Num, e.Error.Msg)
		if m := errorLine.FindStringSubmatch(e.Error.Where); m != nil {
			end.Line, _ = strconv.Atoi(m[1])
		}
		end.Traceback = strings.TrimSpace(e.Error.Trace)
	}
	return end
}
