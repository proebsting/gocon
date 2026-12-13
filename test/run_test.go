// Package test runs the Icon programs of this directory through gocon
// and compares what they write with what icont's translation wrote
// (name.std, made by ./newstd), and does the same for the programs of
// goconx's tests (../internal/interp/testdata).  For a program that has
// name.std1 in place of name.std, only its standard output is compared:
// what it writes to &errout is not what the test is of.
//
// It needs Jcon's translator: jcont in the search path, $JCONT, or a
// jcon directory beside this repository.
package test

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

	"gocon/internal/front"
	"gocon/internal/gen"
)

func TestPrograms(t *testing.T) {
	// The programs of this directory, and those of goconx's tests, which
	// are of tracing, the messages of run-time errors and the
	// termination dump.
	dirs := map[string]string{".": "", "../internal/interp/testdata": "interp-"}
	// Where a translated program is known to differ from Icon, but for
	// the traceback's operation (see withoutOperation): for "f ! l" Icon
	// gives the line before.
	differs := map[string]bool{"interp-applybad": true}
	// The generated programs import gocon/rt, so they are built inside
	// the module; Go ignores a directory whose name begins with "_".
	build, err := filepath.Abs("_build")
	if err != nil {
		t.Fatal(err)
	}
	os.RemoveAll(build)
	n := 0
	for srcDir, prefix := range dirs {
		sources, _ := filepath.Glob(filepath.Join(srcDir, "*.icn"))
		for _, source := range sources {
			name := strings.TrimSuffix(filepath.Base(source), ".icn")
			if differs[prefix+name] {
				continue
			}
			n++
			t.Run(prefix+name, func(t *testing.T) {
				t.Parallel()
				translateAndRun(t, srcDir, name, filepath.Join(build, prefix+name))
			})
		}
	}
	if n == 0 {
		t.Fatal("no programs")
	}
}

// translateAndRun translates srcDir/name.icn, builds it in dir, runs it
// in srcDir, and compares what it writes with what it is to write.
func translateAndRun(t *testing.T, srcDir, name, dir string) {
	base := filepath.Join(srcDir, name)
	want, stdoutOnly, err := expected(base)
	if err != nil {
		t.Fatal(err)
	}
	want = withoutOperation(want)
	tree, src, err := front.Tree(base + ".icn")
	if err != nil {
		t.Fatal(err)
	}
	code, err := gen.Generate(tree, src)
	if mkerr := os.MkdirAll(dir, 0o755); mkerr != nil {
		t.Fatal(mkerr)
	}
	if code != nil {
		os.WriteFile(filepath.Join(dir, "main.go"), code, 0o644)
	}
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, name)
	if out, err := exec.Command("go", "build", "-o", exe, dir).CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	if out, err := exec.Command("go", "vet", dir).CombinedOutput(); err != nil {
		t.Logf("go vet: %s", out)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe)
	cmd.Dir = srcDir
	if in, err := os.Open(base + ".dat"); err == nil {
		defer in.Close()
		cmd.Stdin = in
	}
	// The exit status is not compared: a program may end with stop.
	var got []byte
	if stdoutOnly {
		got, err = cmd.Output()
	} else {
		got, err = cmd.CombinedOutput()
	}
	if !bytes.Equal(got, want) {
		if err != nil {
			t.Errorf("run: %v", err)
		}
		os.WriteFile(filepath.Join(dir, name+".out"), got, 0o644)
		t.Errorf("output differs from %s.std; see %s\n%s", base, dir, got)
	}
}

// TestProfile translates the programs of goconx's test of profiling
// (../internal/interp/testdata/profile) to be profiled, as "goconc -p"
// does, runs them with $ICONPROFILE, and compares the number of visits
// to each line with icont's (profile/visits and profile/wide.visits).
// The ticks of the timer, which depend on the machine, are not compared.
func TestProfile(t *testing.T) {
	dir, err := filepath.Abs("../internal/interp/testdata/profile")
	if err != nil {
		t.Fatal(err)
	}
	build, err := filepath.Abs("_build/profile")
	if err != nil {
		t.Fatal(err)
	}
	for _, program := range []struct{ main, visits string }{{"main", "visits"}, {"wide", "wide.visits"}} {
		t.Run(program.main, func(t *testing.T) {
			want, err := os.ReadFile(filepath.Join(dir, program.visits))
			if err != nil {
				t.Fatal(err)
			}
			tree, src, err := front.Tree(filepath.Join(dir, program.main+".icn"))
			if err != nil {
				t.Fatal(err)
			}
			tree.Profile = true
			code, err := gen.Generate(tree, src)
			if err != nil {
				t.Fatal(err)
			}
			out := filepath.Join(build, program.main)
			if err := os.MkdirAll(out, 0o755); err != nil {
				t.Fatal(err)
			}
			os.WriteFile(filepath.Join(out, "main.go"), code, 0o644)
			exe := filepath.Join(out, program.main)
			if out, err := exec.Command("go", "build", "-o", exe, out).CombinedOutput(); err != nil {
				t.Fatalf("go build: %v\n%s", err, out)
			}
			profile := exe + ".prof"
			cmd := exec.Command(exe)
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "ICONPROFILE="+profile)
			cmd.Run() // (main.icn ends with a run-time error)
			data, err := os.ReadFile(profile)
			if err != nil {
				t.Fatal(err)
			}
			var visits strings.Builder
			for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
				f := strings.Fields(line)
				if len(f) != 4 {
					t.Fatalf("a line of the profile is not ticks, visits, file and line: %q", line)
				}
				fmt.Fprintf(&visits, "%s %s %s\n", f[1], f[2], f[3])
			}
			if visits.String() != string(want) {
				t.Errorf("the visits are not those of %s:\n%s", program.visits, visits.String())
			}
		})
	}
}

// withoutOperation returns the output of Icon, out, without the last line
// of each traceback in it, the operation that raised the error, as
// "{1 + &null} from line 3 in a.icn": a translated program does not write
// that line (see doc/DIFFERENCES.md).
func withoutOperation(out []byte) []byte {
	lines := strings.SplitAfter(string(out), "\n")
	var kept []string
	for i := 0; i < len(lines); i++ {
		kept = append(kept, lines[i])
		if lines[i] != "Traceback:\n" {
			continue
		}
		// the calls, and then the operation, up to a blank line or the end
		j := i + 1
		for j < len(lines) && lines[j] != "\n" && lines[j] != "" {
			j++
		}
		if j-1 > i+1 { // (the operation is there, after the calls)
			kept = append(kept, lines[i+1:j-1]...)
		}
		i = j - 1
	}
	return []byte(strings.Join(kept, ""))
}

// expected returns what the program name is to write: name.std, or
// name.std1, which is its standard output alone.
func expected(name string) (want []byte, stdoutOnly bool, err error) {
	if want, err := os.ReadFile(name + ".std1"); err == nil {
		return want, true, nil
	}
	want, err = os.ReadFile(name + ".std")
	return want, false, err
}

// TestFeatures translates features.icn with the extensions of graphics/
// as those of the Icon system: one of them adds the feature graphics,
// which the program is to see though it does not use the extension.
func TestFeatures(t *testing.T) {
	extensions, err := filepath.Abs("graphics")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOCONEXT", extensions)
	want, err := os.ReadFile(filepath.Join("graphics", "features.std"))
	if err != nil {
		t.Fatal(err)
	}
	tree, src, err := front.Tree("features.icn")
	if err != nil {
		t.Fatal(err)
	}
	code, err := gen.Generate(tree, src)
	if err != nil {
		t.Fatal(err)
	}
	dir, err := filepath.Abs(filepath.Join("_build", "features-graphics"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "main.go"), code, 0o644)
	exe := filepath.Join(dir, "features")
	if out, err := exec.Command("go", "build", "-o", exe, dir).CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	got, err := exec.Command(exe).CombinedOutput()
	if err != nil {
		t.Errorf("run: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("output differs from graphics/features.std:\n%s", got)
	}
}
