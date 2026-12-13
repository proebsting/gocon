package fastwalk_test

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

// TestPrograms runs the Icon programs that gocon's other tests have, with
// fastwalkrun, and compares what each writes with what it wrote when icont
// translated it (name.std): those of gocon's test directory, and of the
// tests of its two other interpreters, which are of tracing and of
// run-time errors.
func TestPrograms(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "fastwalkrun")
	if out, err := exec.Command("go", "build", "-o", bin, "gocon/internal/fastwalk/fastwalkrun").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	// Where this interpreter is known to differ from Icon: for "f ! l"
	// it gives the line of the "!", and Icon the line before; it writes
	// no termination dump; and name(s[i]) is not the name of a part of
	// the variable s.
	differs := map[string]bool{"applybad": true, "dumpend": true, "dumperror": true, "errupto": true, "namevalue": true}
	n := 0
	for dir, label := range map[string]string{"../../test": "test", "../interp/testdata": "interp", "../seq/testdata": "seq"} {
		sources, _ := filepath.Glob(filepath.Join(dir, "*.icn"))
		for _, source := range sources {
			name := strings.TrimSuffix(filepath.Base(source), ".icn")
			// name.std1 is the standard output alone (see ../../test)
			want, err := os.ReadFile(filepath.Join(dir, name+".std1"))
			stdoutOnly := err == nil
			if !stdoutOnly {
				want, err = os.ReadFile(filepath.Join(dir, name+".std"))
			}
			if err != nil || differs[name] {
				continue
			}
			n++
			t.Run(label+"/"+name, func(t *testing.T) { run(t, bin, dir, name, want, stdoutOnly) })
		}
	}
	if n == 0 {
		t.Fatal("no programs")
	}
}

// run runs dir/name.icn with the interpreter bin, and compares what it
// writes with want: its standard output, if stdoutOnly, or that and its
// standard error.
func run(t *testing.T, bin, dir, name string, want []byte, stdoutOnly bool) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, name+".icn")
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
		t.Errorf("it wrote\n%s\nand icont's wrote\n%s", got, want)
	}
}
