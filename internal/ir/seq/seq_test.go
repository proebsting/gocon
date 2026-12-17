package seq_test

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gocon/internal/icontests"
)

// TestPrograms runs the IR of some programs of icon-tests with seqrun,
// and compares what it writes with what the program wrote when icont
// translated it (see internal/icontests).  The IR is in testdata, as
// name.json: testdata/regen makes it, with icon-in-icon.
func TestPrograms(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "seqrun")
	if out, err := exec.Command("go", "build", "-o", bin, "gocon/internal/ir/seq/seqrun").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	found, _ := filepath.Glob("testdata/*.json")
	if len(found) == 0 {
		t.Fatal("no IR in testdata")
	}
	for _, file := range found {
		ir, err := filepath.Abs(file)
		if err != nil {
			t.Fatal(err)
		}
		name := strings.TrimSuffix(filepath.Base(ir), ".json")
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := icontests.Find(t, name)
			icontests.Compare(t, p.Run(t, p.Prepare(t), bin, ir), p.Want)
		})
	}
}
