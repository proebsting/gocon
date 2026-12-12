// Package test runs the Icon programs of this directory through gocon
// and compares what they write with what icont's translation wrote
// (name.std, made by ./newstd).  For a program that has name.std1 in
// place of name.std, only its standard output is compared: what it
// writes to &errout is not what the test is of (the lines of &trace,
// which a translated program does not write).
//
// It needs Jcon's translator: jcont in the search path, $JCONT, or a
// jcon directory beside this repository.
package test

import (
	"bytes"
	"context"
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
	sources, _ := filepath.Glob("*.icn")
	if len(sources) == 0 {
		t.Fatal("no programs")
	}
	// The generated programs import gocon/rt, so they are built inside
	// the module; Go ignores a directory whose name begins with "_".
	build, err := filepath.Abs("_build")
	if err != nil {
		t.Fatal(err)
	}
	os.RemoveAll(build)
	for _, source := range sources {
		name := strings.TrimSuffix(source, ".icn")
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			want, stdoutOnly, err := expected(name)
			if err != nil {
				t.Fatal(err)
			}
			tree, src, err := front.Tree(source)
			if err != nil {
				t.Fatal(err)
			}
			code, err := gen.Generate(tree, src)
			dir := filepath.Join(build, name)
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
			if in, err := os.Open(name + ".dat"); err == nil {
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
				t.Errorf("output differs from %s.std; see %s\n%s", name, dir, got)
			}
		})
	}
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
