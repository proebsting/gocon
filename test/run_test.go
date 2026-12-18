// Package test translates Icon programs to Go, as goconc does, and
// compares what they write with what icont's translation wrote: those of
// icon-tests (see internal/icontests), and those of this directory, which
// are of an Icon without graphics.
package test

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gocon/internal/frontend/front"
	"gocon/internal/icontests"
	"gocon/internal/tree/goconc"
)

func TestPrograms(t *testing.T) {
	// Where a translated program is known to differ from Icon, but for
	// the traceback's operation (see withoutOperation).
	differs := map[string]string{
		"icon/arizona/ilib": "the elements of a set are in another order",
		"icon/arizona/kwds": "&progname is the path it is run by, and &regions is not Arizona's",
		"jcon/emptyexp":     "{} and () follow the book, as icon-in-icon reads them, and not icont",
		"language/byname":   "a bug: a procedure assigned by variable(s) is still called directly",
		"language/callees":  "a bug: a procedure assigned as in (t | u) := gen is still called directly",
		"messages/applybad": `for "f ! l" Icon gives the line before`,
		"messages/errt06":   "the traceback of an error in a co-expression does not begin with main()",
		"messages/errt18":   "an error of the first activation in a co-expression has no file, line or traceback",
		"messages/tracing":  "a call that begins a line of a longer expression is traced with its own line",
	}
	// The generated programs import gocon/rt, so they are built inside
	// the module; Go ignores a directory whose name begins with "_".
	build, err := filepath.Abs("_build")
	if err != nil {
		t.Fatal(err)
	}
	os.RemoveAll(build)
	programs := append(icontests.Programs(t, icontests.Groups...), icontests.Load(t, "gocon", ".")...)
	for _, p := range programs {
		t.Run(p.Group+"/"+p.Name, func(t *testing.T) {
			if why, ok := differs[p.Group+"/"+p.Name]; ok {
				t.Skip(why)
			}
			t.Parallel()
			translateAndRun(t, p, filepath.Join(build, p.Group+"-"+p.Name))
		})
	}
}

// translateAndRun translates the program p, builds it in the directory
// dir, runs it, and compares what it writes with what it is to write.
func translateAndRun(t *testing.T, p icontests.Program, dir string) {
	where := p.Prepare(t)
	tree, src, err := front.Tree(filepath.Join(where, p.Name+".icn"))
	if err != nil {
		t.Fatal(err)
	}
	code, err := goconc.Generate(tree, src)
	if mkerr := os.MkdirAll(dir, 0o755); mkerr != nil {
		t.Fatal(mkerr)
	}
	if code != nil {
		os.WriteFile(filepath.Join(dir, "main.go"), code, 0o644)
	}
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, p.Name)
	if out, err := exec.Command("go", "build", "-o", exe, dir).CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	if out, err := exec.Command("go", "vet", dir).CombinedOutput(); err != nil {
		t.Logf("go vet: %s", out)
	}
	icontests.Compare(t, p.Run(t, where, exe), withoutOperation(p.Want))
}

// TestProfile translates the programs of goconx's test of profiling
// (../internal/ucode/goconx/testdata/profile) to be profiled, as "goconc -p"
// does, runs them with $ICONPROFILE, and compares the number of visits
// to each line with icont's (profile/visits and profile/wide.visits).
// The ticks of the timer, which depend on the machine, are not compared.
func TestProfile(t *testing.T) {
	dir, err := filepath.Abs("../internal/ucode/goconx/testdata/profile")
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
			code, err := goconc.Generate(tree, src)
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
	code, err := goconc.Generate(tree, src)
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
