package front

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// A UFile is one source file of a program as ucode, the code of Icon's
// virtual machine: U1 has the procedures and U2 the declarations, as
// "icont -c" writes them to name.u1 and name.u2.
type UFile struct {
	Name   string // the source file
	U1, U2 []byte
}

// Ucode returns the ucode of the program whose main file is at path: of
// that file, and then of each file that the program links, found as
// Tree finds them.  Jcon's translator writes it.
func Ucode(path string) ([]UFile, error) {
	abs, _ := filepath.Abs(path)
	seen := map[string]bool{abs: true}
	todo := []string{path}
	var files []UFile
	for len(todo) > 0 {
		file := todo[0]
		todo = todo[1:]
		u, err := ucodeOf(file)
		if err != nil {
			return nil, err
		}
		files = append(files, u)
		for _, line := range strings.Split(string(u.U2), "\n") {
			name, ok := strings.CutPrefix(line, "link\t")
			if !ok {
				continue
			}
			name = strings.TrimSuffix(name, ".u1")
			linked := findLinked(name, append([]string{filepath.Dir(file)}, linkDirs(path)...))
			if linked == "" {
				return nil, fmt.Errorf("%s: cannot find %s.icn to link", file, name)
			}
			abs, _ := filepath.Abs(linked)
			if !seen[abs] {
				seen[abs] = true
				todo = append(todo, linked)
			}
		}
	}
	return files, nil
}

// linkDirs returns where the files that a program links are looked for,
// after the directory of the file that links them.
func linkDirs(main string) []string {
	dirs := []string{filepath.Dir(main), "."}
	for _, v := range []string{"IPATH", "LPATH"} {
		dirs = append(dirs, strings.FieldsFunc(os.Getenv(v), func(r rune) bool { return r == ' ' || r == ':' })...)
	}
	return dirs
}

// ucodeOf translates one file.
func ucodeOf(path string) (UFile, error) {
	u := UFile{Name: path}
	src, err := os.ReadFile(path)
	if err != nil {
		return u, err
	}
	self, err := os.Executable()
	if err != nil {
		return u, err
	}
	// The translator runs in a directory of its own: see treeOf.
	dir, err := os.MkdirTemp("", "gocon")
	if err != nil {
		return u, err
	}
	defer os.RemoveAll(dir)
	base := filepath.Base(path)
	if err := os.WriteFile(filepath.Join(dir, base), src, 0o644); err != nil {
		return u, err
	}
	cmd := exec.Command(self, "preproc", base, ":", "yylex", ":", "parse", ":", "ast_sem", ":",
		"u_gen_File", "-out:out")
	cmd.Dir = dir
	here, _ := os.Getwd()
	there, _ := filepath.Abs(filepath.Dir(path))
	paths := append([]string{here, there}, strings.FieldsFunc(os.Getenv("LPATH"), func(r rune) bool { return r == ' ' || r == ':' })...)
	cmd.Env = append(os.Environ(), runJtran+"=1", "PATHSEP=:", "LPATH="+strings.Join(paths, ":"))
	if out, err := cmd.CombinedOutput(); err != nil {
		return u, fmt.Errorf("%s", strings.TrimSpace(string(out)))
	}
	if u.U1, err = os.ReadFile(filepath.Join(dir, "out.u1")); err != nil {
		return u, err
	}
	u.U2, err = os.ReadFile(filepath.Join(dir, "out.u2"))
	return u, err
}
