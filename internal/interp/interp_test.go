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
)

// TestPrograms runs the Icon programs of the directory test under
// goconx and compares what they write with what icont's translation
// wrote (name.std): the tests of gocon itself, with the interpreter in
// place of the Go that gocon writes.  It then does the same for the
// programs of testdata (../../test/newstd makes their name.std too).
func TestPrograms(t *testing.T) {
	goconx := filepath.Join(t.TempDir(), "goconx")
	if out, err := exec.Command("go", "build", "-o", goconx, "gocon/cmd/goconx").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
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
			want, err := os.ReadFile(filepath.Join(dir, name+".std"))
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			cmd := exec.CommandContext(ctx, goconx, name+".icn")
			cmd.Dir = dir
			if in, err := os.Open(filepath.Join(dir, name+".dat")); err == nil {
				defer in.Close()
				cmd.Stdin = in
			}
			got, _ := cmd.CombinedOutput() // (a program may end with an error: that is in name.std)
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

// TestStoredUcode reads and links the ucode of Jcon's translator that
// internal/jtran has, which is there so that the interpreter can be the
// translator (see internal/jtran/regen).
func TestStoredUcode(t *testing.T) {
	if _, err := interp.Load("../jtran/jtran.u1"); err != nil {
		t.Fatal(err)
	}
}
