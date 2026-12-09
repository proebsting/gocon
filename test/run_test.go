// Package test runs the Icon programs of this directory through gocon
// and compares what they write with what icont's translation wrote
// (name.std, made by ./newstd).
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
	if os.Getenv("JCONT") == "" {
		if sibling, err := filepath.Abs("../../jcon/bin/jcont"); err == nil {
			if _, err := os.Stat(sibling); err == nil {
				os.Setenv("JCONT", sibling)
			}
		}
	}
	if _, err := front.Jcont(); err != nil {
		t.Skip(err)
	}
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
			want, err := os.ReadFile(name + ".std")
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
			got, err := cmd.CombinedOutput()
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
