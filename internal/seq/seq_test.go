package seq_test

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

// TestPrograms runs the IR of each program of testdata (name.json) with
// seqrun, and compares what it writes with what the program wrote when
// icont translated it (name.std).  testdata/regen makes both, with
// icon-in-icon and icont; this needs neither.
func TestPrograms(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "seqrun")
	if out, err := exec.Command("go", "build", "-o", bin, "gocon/internal/seq/seqrun").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	found, _ := filepath.Glob("testdata/*.json")
	if len(found) == 0 {
		t.Fatal("no programs in testdata")
	}
	for _, ir := range found {
		name := strings.TrimSuffix(filepath.Base(ir), ".json")
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			want, err := os.ReadFile(filepath.Join("testdata", name+".std"))
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			cmd := exec.CommandContext(ctx, bin, name+".json")
			cmd.Dir = "testdata"
			got, _ := cmd.CombinedOutput() // (a program may end with an error: that is in name.std)
			if ctx.Err() != nil {
				t.Fatal("it did not end in a minute")
			}
			if !bytes.Equal(got, want) {
				t.Errorf("it wrote\n%s\nand icont's wrote\n%s", got, want)
			}
		})
	}
}
