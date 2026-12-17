// Package icontests gives gocon's tests the programs of icon-tests, a
// repository of tests for any implementation of Icon: Icon programs, and
// what each writes under icont.  It is the directory beside gocon's, or
// the one that $ICON_TESTS names.
//
// The programs are in groups (see correctness/README.md there): those
// that Groups names are the ones gocon's tests run.
package icontests

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Groups are the groups of programs that gocon's tests run: all of
// icon-tests' correctness suite but the programs that are not run.
var Groups = []string{"language", "jcon", "messages", "icon", "icon/arizona"}

// A Program is an Icon program, and what it is to write.
type Program struct {
	Group, Name string
	Args        []string // the arguments of its main procedure
	Want        []byte   // its standard output and standard error

	dir string // where it is kept
}

// root returns the directory of icon-tests.  It is an error for it not to
// be there, since a test that tried nothing would seem to have passed.
func root(t testing.TB) string {
	t.Helper()
	dir := os.Getenv("ICON_TESTS")
	if dir == "" {
		dir = filepath.Join(module(t), "..", "icon-tests")
	}
	if _, err := os.Stat(filepath.Join(dir, "correctness")); err != nil {
		t.Fatalf("the test programs are not there: put the repository icon-tests beside gocon, or name it in $ICON_TESTS (%v)", err)
	}
	return dir
}

// module returns the directory of gocon's module, which has the current
// directory in it.
func module(t testing.TB) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		up := filepath.Dir(dir)
		if up == dir {
			t.Fatal("no go.mod above the current directory")
		}
		dir = up
	}
}

// Programs returns the programs of the groups named.
func Programs(t testing.TB, groups ...string) []Program {
	t.Helper()
	var programs []Program
	for _, group := range groups {
		programs = append(programs, Load(t, group, filepath.Join(root(t), "correctness", group))...)
	}
	return programs
}

// Load returns the programs of the directory dir, name.icn with name.std
// beside it, as a group of that name.
func Load(t testing.TB, group, dir string) []Program {
	t.Helper()
	dir, err := filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}
	sources, _ := filepath.Glob(filepath.Join(dir, "*.icn"))
	if len(sources) == 0 {
		t.Fatalf("no programs in %s", dir)
	}
	var programs []Program
	for _, source := range sources {
		p := Program{Group: group, Name: strings.TrimSuffix(filepath.Base(source), ".icn"), dir: dir}
		if p.Want, err = os.ReadFile(filepath.Join(dir, p.Name+".std")); err != nil {
			t.Fatal(err)
		}
		for _, line := range p.lines(t, "#= args ") {
			p.Args = strings.Fields(line)
		}
		programs = append(programs, p)
	}
	return programs
}

// Find returns the program called name, which is in one of the groups.
func Find(t testing.TB, name string) Program {
	t.Helper()
	for _, group := range Groups {
		for _, p := range Programs(t, group) {
			if p.Name == name {
				return p
			}
		}
	}
	t.Fatalf("no program %s in icon-tests", name)
	return Program{}
}

// lines returns the rest of each line of the program that begins with
// prefix.
func (p Program) lines(t testing.TB, prefix string) (rest []string) {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(p.dir, p.Name+".icn"))
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.Lines(string(text)) {
		if after, ok := strings.CutPrefix(line, prefix); ok {
			rest = append(rest, strings.TrimSpace(after))
		}
	}
	return rest
}

// Prepare makes a directory for the program to be translated and run in,
// with its files, the modules that it links and the files that it reads,
// and returns it.
func (p Program) Prepare(t testing.TB) string {
	t.Helper()
	made := t.TempDir()
	copyFile := func(from, to string) {
		data, err := os.ReadFile(from)
		if err == nil {
			err = os.WriteFile(filepath.Join(made, to), data, 0o644)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	files, _ := filepath.Glob(filepath.Join(p.dir, p.Name+".*"))
	for _, file := range files {
		copyFile(file, filepath.Base(file))
	}
	// gocon links source, so a module ("#= library") is only copied, as a
	// file of data ("#= file") is.
	for _, line := range append(p.lines(t, "#= library "), p.lines(t, "#= file ")...) {
		if f := strings.Fields(line); len(f) == 2 {
			copyFile(filepath.Join(p.dir, f[0]), f[1])
		}
	}
	return made
}

// Run runs a command that carries out the program, in dir, which Prepare
// made, with the program's arguments after args.  It returns what the
// command wrote.  The status is not looked at: many of the programs end
// with a run-time error, which is in what they write.
func (p Program) Run(t testing.TB, dir, command string, args ...string) []byte {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, command, append(args, p.Args...)...)
	cmd.Dir = dir
	if in, err := os.Open(filepath.Join(dir, p.Name+".dat")); err == nil {
		defer in.Close()
		cmd.Stdin = in
	}
	got, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		t.Fatal("it did not end in a minute")
	}
	if _, ended := err.(*exec.ExitError); err != nil && !ended {
		t.Fatal(err)
	}
	return got
}

// Compare reports an error if got is not want, with the first line that
// differs.
func Compare(t testing.TB, got, want []byte) {
	t.Helper()
	if bytes.Equal(got, want) {
		return
	}
	g, w := strings.Split(string(got), "\n"), strings.Split(string(want), "\n")
	for i := range max(len(g), len(w)) {
		var a, b string
		if i < len(g) {
			a = g[i]
		}
		if i < len(w) {
			b = w[i]
		}
		if a != b || i >= len(g) || i >= len(w) {
			t.Errorf("what it wrote is not what icont's wrote, from line %d\n got: %s\nwant: %s", i+1, a, b)
			return
		}
	}
}
