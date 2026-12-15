package fastirgo

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gocon/internal/icontests"
)

// TestPrograms compiles the IR of each program of package seq's tests
// (../seq/testdata/name.json) to Go, builds them all, runs each, and
// compares what it writes with what the program wrote when icont
// translated it (see internal/icontests).  The Go is in _build, which is inside
// gocon's module, as it must be.
func TestPrograms(t *testing.T) {
	const testdata = "../seq/testdata"
	found, _ := filepath.Glob(filepath.Join(testdata, "*.json"))
	if len(found) == 0 {
		t.Fatal("no programs in " + testdata)
	}
	build := filepath.Join("_build", "test")
	os.RemoveAll(build)
	var names []string
	for _, ir := range found {
		name := strings.TrimSuffix(filepath.Base(ir), ".json")
		src, err := Compile(name, ir)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		dir := filepath.Join(build, name)
		os.MkdirAll(dir, 0o755)
		if err := os.WriteFile(filepath.Join(dir, "main.go"), src, 0o644); err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	bin := t.TempDir()
	if out, err := exec.Command("go", "build", "-o", bin+"/", "./"+build+"/...").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := icontests.Find(t, name)
			program, err := filepath.Abs(filepath.Join(bin, name))
			if err != nil {
				t.Fatal(err)
			}
			icontests.Compare(t, p.Run(t, p.Prepare(t), program), p.Want)
		})
	}
}
