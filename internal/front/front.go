// Package front gets the decorated syntax tree of an Icon source file by
// running Jcon's translator, "jcont -A".
package front

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"gocon/internal/ast"
)

// Jcont returns the jcont command to run: $JCONT if it is set, and
// otherwise the jcont of the search path.
func Jcont() (string, error) {
	if s := os.Getenv("JCONT"); s != "" {
		return s, nil
	}
	s, err := exec.LookPath("jcont")
	if err != nil {
		return "", fmt.Errorf("jcont not found: put Jcon's bin directory in the search path or set JCONT")
	}
	return s, nil
}

// Tree returns the tree of the file at path and the file's text.  A path
// that ends in .json is taken to be a tree that jcont -A has already
// written; the text is then that of the source file it names, if that is
// beside it, and otherwise nil.
func Tree(path string) (*ast.File, []byte, error) {
	if strings.HasSuffix(path, ".json") {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, nil, err
		}
		f, err := ast.Parse(data)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %v", path, err)
		}
		src, _ := os.ReadFile(filepath.Join(filepath.Dir(path), f.SourceFile))
		return f, src, nil
	}

	jcont, err := Jcont()
	if err != nil {
		return nil, nil, err
	}
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	// jcont writes the tree beside the source file, so it is given a
	// copy in a directory of its own.
	dir, err := os.MkdirTemp("", "gocon")
	if err != nil {
		return nil, nil, err
	}
	defer os.RemoveAll(dir)
	base := filepath.Base(path)
	if err := os.WriteFile(filepath.Join(dir, base), src, 0o644); err != nil {
		return nil, nil, err
	}
	cmd := exec.Command(jcont, "-s", "-A", base)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, nil, fmt.Errorf("%s", strings.TrimSpace(string(out)))
	}
	data, err := os.ReadFile(filepath.Join(dir, strings.TrimSuffix(base, filepath.Ext(base))+".json"))
	if err != nil {
		return nil, nil, err
	}
	f, err := ast.Parse(data)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %v", path, err)
	}
	return f, src, nil
}
