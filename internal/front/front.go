// Package front gets the decorated syntax tree of an Icon source file
// from Jcon's translator, jtran.  That is an Icon program, and this
// module has it as gocon translated it (package jtran): it is run as a
// process of its own, since an Icon program has global state and ends by
// leaving.  If $JCONT is set, that jcont is run instead ("jcont -A").
package front

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"gocon/internal/ast"
	"gocon/internal/jtran"
)

// A process that has runJtran in its environment is jtran.  It is this
// program again: whatever imports this package can so be the translator.
const runJtran = "GOCON_RUN_JTRAN"

func init() {
	if os.Getenv(runJtran) != "" {
		os.Unsetenv(runJtran)
		jtran.Main()
		os.Exit(0)
	}
}

// translate returns the command that writes the tree of the file base of
// its directory as out.
func translate(base, out string) (*exec.Cmd, error) {
	if jcont := os.Getenv("JCONT"); jcont != "" {
		return exec.Command(jcont, "-s", "-A", base), nil
	}
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(self, "preproc", base, ":", "yylex", ":", "parse", ":", "ast_sem", ":",
		"ast_json", "-pretty", "-out:"+out)
	cmd.Env = append(os.Environ(), runJtran+"=1")
	return cmd, nil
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

	src, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	// The tree is written beside the source file, so the translator is
	// given a copy in a directory of its own.
	dir, err := os.MkdirTemp("", "gocon")
	if err != nil {
		return nil, nil, err
	}
	defer os.RemoveAll(dir)
	base := filepath.Base(path)
	if err := os.WriteFile(filepath.Join(dir, base), src, 0o644); err != nil {
		return nil, nil, err
	}
	out := strings.TrimSuffix(base, filepath.Ext(base)) + ".json"
	cmd, err := translate(base, out)
	if err != nil {
		return nil, nil, err
	}
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, nil, fmt.Errorf("%s", strings.TrimSpace(string(out)))
	}
	data, err := os.ReadFile(filepath.Join(dir, out))
	if err != nil {
		return nil, nil, err
	}
	f, err := ast.Parse(data)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %v", path, err)
	}
	return f, src, nil
}
