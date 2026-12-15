package interp_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gocon/internal/interp"
	"gocon/internal/ucode"
)

// commands builds the commands named and returns the directory they
// are in.
func commands(t *testing.T, names ...string) string {
	bin := t.TempDir()
	for _, name := range names {
		if out, err := exec.Command("go", "build", "-o", filepath.Join(bin, name), "gocon/cmd/"+name).CombinedOutput(); err != nil {
			t.Fatalf("go build: %v\n%s", err, out)
		}
	}
	return bin
}

// TestPrograms has gocont translate and link the Icon programs of the
// directory test, runs what it makes, which goconx carries out, and
// compares what they write with what icont's translation wrote
// (name.std): the tests of the translator to Go, with the interpreter
// in place of the Go.  It then does the same for the programs of
// testdata (../../test/newstd makes their name.std too).
func TestPrograms(t *testing.T) {
	bin := commands(t, "gocont", "goconx")
	made := t.TempDir()
	// testdata has programs for what the interpreter does and the Go
	// that gocon writes does not.
	var sources []string
	for _, where := range []string{"../../test", "testdata"} {
		dir, err := filepath.Abs(where)
		if err != nil {
			t.Fatal(err)
		}
		found, _ := filepath.Glob(filepath.Join(dir, "*.icn"))
		if len(found) == 0 {
			t.Fatalf("no programs in %s", where)
		}
		sources = append(sources, found...)
	}
	for _, source := range sources {
		dir := filepath.Dir(source)
		name := strings.TrimSuffix(filepath.Base(source), ".icn")
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			// name.std1 is the standard output alone (see ../../test)
			want, err := os.ReadFile(filepath.Join(dir, name+".std1"))
			stdoutOnly := err == nil
			if !stdoutOnly {
				want, err = os.ReadFile(filepath.Join(dir, name+".std"))
			}
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			program := filepath.Join(made, name)
			link := exec.Command(filepath.Join(bin, "gocont"), "-s", "-o", program, name+".icn")
			link.Dir = dir
			if out, err := link.CombinedOutput(); err != nil {
				t.Fatalf("gocont: %v\n%s", err, out)
			}
			cmd := exec.CommandContext(ctx, program)
			cmd.Dir = dir
			if in, err := os.Open(filepath.Join(dir, name+".dat")); err == nil {
				defer in.Close()
				cmd.Stdin = in
			}
			var got []byte
			if stdoutOnly {
				got, _ = cmd.Output()
			} else {
				got, _ = cmd.CombinedOutput() // (a program may end with an error: that is in name.std)
			}
			if ctx.Err() != nil {
				t.Fatal("it did not end in a minute")
			}
			if !bytes.Equal(got, want) {
				t.Errorf("what it wrote is not %s.std:\n%s", name, firstDifference(got, want))
			}
		})
	}
}

// firstDifference shows the first lines of got and want that differ.
func firstDifference(got, want []byte) string {
	g, w := strings.Split(string(got), "\n"), strings.Split(string(want), "\n")
	for i := 0; i < len(g) || i < len(w); i++ {
		var a, b string
		if i < len(g) {
			a = g[i]
		}
		if i < len(w) {
			b = w[i]
		}
		if a != b {
			return fmt.Sprintf("line %d\n got: %s\nwant: %s", i+1, a, b)
		}
	}
	return ""
}

// TestStoredUcode reads and links the ucode of icon-in-icon's translator that
// internal/jtran has, which is there so that the interpreter can be the
// translator (see internal/jtran/regen).
func TestStoredUcode(t *testing.T) {
	u, err := ucode.ReadPair("../jtran/jtran.u1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := interp.Link("jtran", []ucode.File{u}); err != nil {
		t.Fatal(err)
	}
}

// TestCommands tries the commands as Icon's are used.
func TestCommands(t *testing.T) {
	bin := commands(t, "gocon", "gocont", "goconx")
	dir := t.TempDir()
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("p.icn", "link q\nprocedure main(args)\n   n := twice(args[1])\n   write(n)\nend\n")
	write("q.icn", "$define TWO 2\nprocedure twice(x)\n   return TWO * x\nend\n")
	run := func(want string, stdin string, command string, args ...string) {
		t.Helper()
		if !strings.Contains(command, "/") {
			command = filepath.Join(bin, command)
		}
		cmd := exec.Command(command, args...)
		cmd.Dir = dir
		cmd.Stdin = strings.NewReader(stdin)
		cmd.Env = append(os.Environ(), "TRACE=")
		got, _ := cmd.CombinedOutput()
		if string(got) != want {
			t.Errorf("%s %s wrote\n%s\nand not\n%s", filepath.Base(command), strings.Join(args, " "), got, want)
		}
	}
	undeclared := "p.icn: \"n\": undeclared identifier, procedure main\n"

	// gocon, as icon
	run(undeclared+"10\n", "", "gocon", "p.icn", "5")
	run("14\n", "procedure main(a)\n write(2 * a[1])\nend\n", "gocon", "-", "7")
	run("3\n", "", "gocon", "-P", "procedure main(); write(3); end")

	// gocont, as icont, and what it makes
	run("Translating:\np.icn:\n  main\nNo errors\nLinking:\n", "", "gocont", "p")
	run("8\n", "", "./p", "4")
	run("8\n", "", "goconx", "p", "4")
	run(undeclared+"6\n", "", "gocont", "-s", "-u", "-o", "other", "p.icn", "-x", "3")
	run("6\n", "", "./other", "3")
	run("#line 0 \"q.icn\"\n\nprocedure twice(x)\n   return 2 * x\nend\n", "", "gocont", "-E", "q.icn")
	run("             :    0  main(list_1 = [\"1\"])\np.icn        :    3  | twice(\"1\")\nq.icn        :    3  | twice returned 2\n2\np.icn        :    5  main failed\n",
		"", "gocont", "-s", "-t", "p", "-x", "1")

	// ucode: the files are left, and are a program again
	run("", "", "gocont", "-s", "-c", "p", "q")
	os.Remove(filepath.Join(dir, "q.icn"))
	run("4\n", "", "goconx", "p.u1", "2")
	run("4\n", "", "gocont", "-s", "-o", "fromucode", "p.u", "-x", "2")

	// an error in a file: the others are still translated
	write("bad.icn", "procedure main()\n   write(1 +)\nend\n")
	run("Translating:\nbad.icn:\nFile bad.icn; Line 2 # \")\": invalid argument\np.icn:\n  main\n1 error\n", "", "gocont", "bad", "p")
}

// TestExtension runs the program that tests extensions (ext/extest)
// with the extension as a helper, which the Icon system has: its
// manifest and its command are in the directory ext beside the
// commands.  The interpreter runs the program, and then the program
// that gocont keeps, from another directory, and then the Go that
// goconc writes.
func TestExtension(t *testing.T) {
	bin := commands(t, "gocon", "gocont", "goconx", "goconc")
	dir := filepath.Join(bin, "ext")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	helper := filepath.Join(dir, "extest-helper")
	if out, err := exec.Command("go", "build", "-o", helper, "gocon/ext/extest/extest-helper").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	manifest, err := exec.Command(helper, "-manifest").Output()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "extest.ext"), manifest, 0o644); err != nil {
		t.Fatal(err)
	}
	source, _ := filepath.Abs("../../ext/extest/extest.icn")
	want, err := os.ReadFile(strings.TrimSuffix(source, ".icn") + ".std")
	if err != nil {
		t.Fatal(err)
	}
	made := t.TempDir()
	check := func(what string, cmd *exec.Cmd) {
		t.Helper()
		cmd.Dir = made
		cmd.Env = append(os.Environ(), "GOCONEXT=")
		got, err := cmd.CombinedOutput()
		if err != nil || string(got) != string(want) {
			t.Errorf("%s: %v\n%s", what, err, got)
		}
	}
	check("gocon", exec.Command(filepath.Join(bin, "gocon"), source))

	program := filepath.Join(made, "extest")
	if out, err := exec.Command(filepath.Join(bin, "gocont"), "-s", "-o", program, source).CombinedOutput(); err != nil {
		t.Fatalf("gocont: %v\n%s", err, out)
	}
	check("gocont", exec.Command(program))

	// (the Go is made here, where it is in the module)
	code := filepath.Join("testdata", "extest_made")
	os.RemoveAll(code)
	if err := os.Mkdir(code, 0o755); err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(code)
	if out, err := exec.Command(filepath.Join(bin, "goconc"), "-o", filepath.Join(code, "main.go"), source).CombinedOutput(); err != nil {
		t.Fatalf("goconc: %v\n%s", err, out)
	}
	built := filepath.Join(made, "extest-go")
	if out, err := exec.Command("go", "build", "-o", built, "./"+code).CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	check("goconc", exec.Command(built))
}

// TestOverflow runs a program whose recursion has no end, in the main
// co-expression and in another, with &error set: the call that is one
// too many is run-time error 301, which ends the program, and the
// traceback has every call.  (Icon's stack has room for fewer calls, so
// what it writes is not this.)
func TestOverflow(t *testing.T) {
	bin := commands(t, "gocon")
	dir := t.TempDir()
	for _, start := range []string{"d(1)", "@create d(1)"} {
		source := filepath.Join(dir, "overflow.icn")
		program := "procedure main()\n   &error := 5\n   " + start + "\nend\n\nprocedure d(n)\n   return d(n + 1)\nend\n"
		if err := os.WriteFile(source, []byte(program), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command(filepath.Join(bin, "gocon"), source).CombinedOutput()
		if err == nil {
			t.Fatalf("%s: it did not end with an error", start)
		}
		got := string(out)
		head := "\nRun-time error 301\nFile overflow.icn; Line 7\nevaluation stack overflow\nTraceback:\nmain()\nd(1) from line 3 in overflow.icn\n"
		tail := "d(9999) from line 7 in overflow.icn\n" // the 10,000th call is the one too many (maxLevel)
		if !strings.HasPrefix(got, head) || !strings.HasSuffix(got, tail) {
			t.Errorf("%s: it wrote\n%.300s\n...\n%s", start, got, got[max(0, len(got)-200):])
		}
	}
}

// TestProfile has gocont link testdata/profile with -p, runs it with
// $ICONPROFILE, and compares the profile with icont's (profile/visits),
// but for the ticks of the timer, which depend on the machine.  It then
// checks that $ICONPROFILE at link time is as -p, and that a program
// linked without either writes no profile.  Last, it does the same with
// profile/wide.icn, whose visits from icont are profile/wide.visits.
func TestProfile(t *testing.T) {
	bin := commands(t, "gocont", "goconx")
	dir, err := filepath.Abs("testdata/profile")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(filepath.Join(dir, "visits"))
	if err != nil {
		t.Fatal(err)
	}
	made := t.TempDir()
	sources := []string{"main.icn", "other.icn"}
	link := func(program string, env []string, opts ...string) {
		args := append(append(append([]string{"-s"}, opts...), "-o", program), sources...)
		cmd := exec.Command(filepath.Join(bin, "gocont"), args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), env...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("gocont: %v\n%s", err, out)
		}
	}
	// run runs the program with $ICONPROFILE naming a file, and returns
	// what it wrote to &errout and the profile, without its ticks.
	run := func(program string) (errout, visits string) {
		profile := program + ".prof"
		var stderr strings.Builder
		cmd := exec.Command(program)
		cmd.Env = append(os.Environ(), "ICONPROFILE="+profile)
		cmd.Stderr = &stderr
		cmd.Run() // (it ends with a run-time error)
		data, err := os.ReadFile(profile)
		if err != nil {
			return stderr.String(), ""
		}
		var b strings.Builder
		for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
			f := strings.Fields(line)
			if len(f) != 4 {
				t.Fatalf("a line of the profile is not ticks, visits, file and line: %q", line)
			}
			fmt.Fprintf(&b, "%s %s %s\n", f[1], f[2], f[3])
		}
		return stderr.String(), b.String()
	}

	program := filepath.Join(made, "p")
	link(program, nil, "-p")
	errout, visits := run(program)
	if note := "[profiling to $ICONPROFILE = " + program + ".prof]\n"; !strings.HasPrefix(errout, note) {
		t.Errorf("&errout does not begin %q:\n%s", note, errout)
	}
	if visits != string(want) {
		t.Errorf("the visits are not those of profile/visits:\n%s", firstDifference([]byte(visits), want))
	}

	program = filepath.Join(made, "env")
	link(program, []string{"ICONPROFILE=" + filepath.Join(made, "at-link-time")})
	if _, visits := run(program); visits != string(want) {
		t.Errorf("$ICONPROFILE at link time is not as -p:\n%s", firstDifference([]byte(visits), want))
	}

	program = filepath.Join(made, "none")
	link(program, []string{"ICONPROFILE="})
	if errout, visits := run(program); visits != "" || strings.Contains(errout, "profiling") {
		t.Errorf("a program linked without -p wrote a profile:\n%s", errout)
	}

	sources = []string{"wide.icn"}
	want, err = os.ReadFile(filepath.Join(dir, "wide.visits"))
	if err != nil {
		t.Fatal(err)
	}
	program = filepath.Join(made, "wide")
	link(program, nil, "-p")
	if _, visits := run(program); visits != string(want) {
		t.Errorf("the visits are not those of profile/wide.visits:\n%s", firstDifference([]byte(visits), want))
	}
}

// TestFeatures runs ../../test/features.icn with the extensions of
// ../../test/graphics as those of the Icon system: one of them adds the
// feature graphics, which the program is to see though it does not use
// the extension.
func TestFeatures(t *testing.T) {
	bin := commands(t, "gocon")
	dir, err := filepath.Abs("../../test")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(filepath.Join(dir, "graphics", "features.std"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(filepath.Join(bin, "gocon"), "features.icn")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOCONEXT="+filepath.Join(dir, "graphics"))
	got, err := cmd.CombinedOutput()
	if err != nil {
		t.Errorf("run: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("what it wrote is not graphics/features.std:\n%s", firstDifference(got, want))
	}
}
