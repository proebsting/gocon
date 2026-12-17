package front

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, dir, name, text string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// A procedure that two linked files declare is an error, as it is to
// Icon's linker; a global that another file makes a procedure is not.
func TestRedeclared(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "lib.icn", "procedure main()\nend\nprocedure helper()\nend\n")
	prog := write(t, dir, "prog.icn", "link lib\nprocedure main()\n   helper()\nend\n")
	_, _, err := Tree(prog)
	if err == nil || !strings.Contains(err.Error(), `"main": inconsistent redeclaration`) {
		t.Errorf("two declarations of main: got %v", err)
	}

	write(t, dir, "lib2.icn", "procedure helper()\nend\n")
	prog = write(t, dir, "prog2.icn", "link lib2\nglobal helper\nprocedure main()\n   helper()\nend\n")
	if _, _, err := Tree(prog); err != nil {
		t.Errorf("a global that a linked file makes a procedure: %v", err)
	}
}
