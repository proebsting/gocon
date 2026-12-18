// Package arch_test makes the architecture documents, so that a change to
// the source that leaves a document quoting or naming what is no longer
// there fails the tests.  It is skipped where Typst is not installed.
package arch_test

import (
	"os/exec"
	"testing"
)

func TestDocuments(t *testing.T) {
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst is not installed")
	}
	if out, err := exec.Command("./build").CombinedOutput(); err != nil {
		t.Fatalf("doc/arch/build: %v\n%s", err, out)
	}
}
