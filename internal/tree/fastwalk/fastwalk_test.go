package fastwalk_test

import (
	"os/exec"
	"path/filepath"
	"testing"

	"gocon/internal/icontests"
)

// TestPrograms runs the programs of icon-tests (see internal/icontests)
// with fastwalkrun, and compares what each writes with what it wrote when
// icont translated it.
func TestPrograms(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "fastwalkrun")
	if out, err := exec.Command("go", "build", "-o", bin, "gocon/internal/tree/fastwalk/fastwalkrun").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	// Where this interpreter is known to differ from Icon.
	differs := map[string]string{
		"icon/arizona/ilib":  "the elements of a set are in another order",
		"icon/arizona/kwds":  "&progname is the path it is run by, and &regions is not Arizona's",
		"jcon/emptyexp":      "{} and () follow the book, as icon-in-icon reads them, and not icont",
		"language/namevalue": "name(s[i]) is not the name of a part of the variable s",
		"messages/applybad":  `for "f ! l" it gives the line of the "!", and Icon the line before`,
		"messages/dumpend":   "it writes no termination dump",
		"messages/dumperror": "it writes no termination dump",
		"messages/errupto":   "the error has no file and line",
		"messages/tracing":   "a call that begins a line of a longer expression is traced with its own line",
	}
	for _, p := range icontests.Programs(t, icontests.Groups...) {
		t.Run(p.Group+"/"+p.Name, func(t *testing.T) {
			if why, ok := differs[p.Group+"/"+p.Name]; ok {
				t.Skip(why)
			}
			t.Parallel()
			icontests.Compare(t, p.Run(t, p.Prepare(t), bin, p.Name+".icn"), p.Want)
		})
	}
}
