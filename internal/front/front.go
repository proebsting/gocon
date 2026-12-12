// Package front gets the decorated syntax tree of an Icon source file,
// or its ucode, from Jcon's translator, jtran.  That is an Icon program,
// and this module has it as gocon translated it (package jtran).  It is
// run inside this process, with the source file and what it writes in
// memory (rt.Embed).
//
// It need not be: if $JTRAN is set, that is a command to run as the
// translator, and if $JCONT is set, that jcont is run for a tree
// ("jcont -A").  The translator is then a process of its own, given a
// copy of the source file in a directory of its own.  That is what makes
// it possible to have this module with no translator in it, or with
// one that is wrong, and make the translator again (see
// internal/jtran/regen).
package front

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"gocon/internal/ast"
	"gocon/internal/jtran"
	"gocon/rt"

	"gocon/ext"
	"sort"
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

// An Input is a source file.  Path names it, and Text is its text, if
// that is not what is in the file: the text may have come from standard
// input, or be a program that a command was given as an argument.
type Input struct {
	Path string
	Text []byte
}

// File is the Input for the source file at path.
func File(path string) Input { return Input{Path: path} }

func (in Input) text() ([]byte, error) {
	if in.Text != nil {
		return in.Text, nil
	}
	return os.ReadFile(in.Path)
}

// analysis is the translator's phases from the preprocessor's lines to
// the decorated tree.
var analysis = []string{":", "yylex", ":", "parse", ":", "ast_sem", ":"}

// translated has the translator preprocess the source file in and do
// the phases that args name, and returns the files it wrote, by name,
// and what it wrote to its output.  The file is known to the translator
// by the last part of its path.
func translated(in Input, args ...string) (files map[string][]byte, said []byte, err error) {
	src, err := in.text()
	if err != nil {
		return nil, nil, err
	}
	path := in.Path
	base := filepath.Base(path)
	// (-icon: the predefined symbols are those of the features in
	// &features, which are gocon's, as Icon defines them; otherwise they
	// would be a fixed list of Jcon's)
	args = append([]string{"preproc", base, "-icon"}, args...)

	// The translator does not see the directory of the source file, so
	// $include must be told where the files are: the current directory
	// and that of the source.
	here, _ := os.Getwd()
	there, _ := filepath.Abs(filepath.Dir(path))
	dirs := append([]string{here, there}, strings.FieldsFunc(os.Getenv("LPATH"), func(r rune) bool { return r == ' ' || r == ':' })...)
	lpath := strings.Join(dirs, ":")

	words := strings.Fields(os.Getenv("JTRAN"))
	if jcont := os.Getenv("JCONT"); jcont != "" && slices.Contains(args, "ast_json") {
		words, args = []string{jcont, "-s", "-A"}, []string{base}
	}
	// The extensions of the Icon system add their features, as graphics.
	for _, path := range ext.System() {
		if p, err := ext.Load(path); err == nil {
			for _, f := range p.Features {
				rt.Feature(f)
			}
		}
	}
	if len(words) == 0 {
		// inside this process
		files := map[string][]byte{base: src}
		defer setenv("LPATH", lpath)()
		defer setenv("PATHSEP", ":")()
		status, said := rt.Embed(jtran.Main, args, files)
		if status != 0 {
			return nil, nil, fmt.Errorf("%s", strings.TrimSpace(string(said)))
		}
		return files, said, nil
	}

	// as a process, in a directory of its own
	dir, err := os.MkdirTemp("", "gocon")
	if err != nil {
		return nil, nil, err
	}
	defer os.RemoveAll(dir)
	if err := os.WriteFile(filepath.Join(dir, base), src, 0o644); err != nil {
		return nil, nil, err
	}
	cmd := exec.Command(words[0], append(words[1:], args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "PATHSEP=:", "LPATH="+lpath)
	said, err = cmd.CombinedOutput()
	if err != nil {
		return nil, nil, fmt.Errorf("%s", strings.TrimSpace(string(said)))
	}
	files = map[string][]byte{}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if data, err := os.ReadFile(filepath.Join(dir, e.Name())); err == nil {
			files[e.Name()] = data
		}
	}
	return files, said, nil
}

// Preprocess returns the source file in as the preprocessor leaves it.
func Preprocess(in Input) ([]byte, error) {
	_, said, err := translated(in, ":", "stdout")
	return said, err
}

// setenv sets a variable of the environment, and returns what puts it
// back as it was.
func setenv(name, value string) (restore func()) {
	old, was := os.LookupEnv(name)
	os.Setenv(name, value)
	return func() {
		if was {
			os.Setenv(name, old)
		} else {
			os.Unsetenv(name)
		}
	}
}

// Tree returns the tree of the program whose main file is at path, and
// that file's text.  The declarations of the files in more, of the
// files that the program links, and of those that they link, follow its
// own: a file called name
// is name.icn in the directory of the file that links it, the directory
// of the main file, the current directory or a directory of $IPATH or
// $LPATH.  What a file left undeclared, and another declares, is made a
// reference to that global.
//
// A path that ends in .json is taken to be a tree that jcont -A has
// already written; the text is then that of the source file it names, if
// that is beside it, and otherwise nil.
func Tree(path string, more ...string) (*ast.File, []byte, error) {
	f, src, err := treeOf(path)
	if err != nil {
		return nil, nil, err
	}
	f.Sources = map[string][]byte{}
	abs, _ := filepath.Abs(path)
	seen := map[string]bool{abs: true}
	dirs := []string{filepath.Dir(path), "."}
	for _, v := range []string{"IPATH", "LPATH"} {
		dirs = append(dirs, strings.FieldsFunc(os.Getenv(v), func(r rune) bool { return r == ' ' || r == ':' })...)
	}
	type pending struct {
		decl *ast.Node
		dir  string
	}
	var todo []pending
	var manifests []string // of the extensions that are linked
	add := func(decls []*ast.Node, dir string) {
		for _, d := range decls {
			if d.Type == "Link" {
				todo = append(todo, pending{d, dir})
			}
		}
	}
	add(f.Declarations, filepath.Dir(path))
	include := func(file string) error {
		abs, _ := filepath.Abs(file)
		if seen[abs] {
			return nil
		}
		seen[abs] = true
		lf, lsrc, err := treeOf(file)
		if err != nil {
			return err
		}
		f.Sources[lf.SourceFile] = lsrc
		f.Declarations = append(f.Declarations, lf.Declarations...)
		add(lf.Declarations, filepath.Dir(file))
		return nil
	}
	for _, file := range more {
		if err := include(file); err != nil {
			return nil, nil, err
		}
	}
	for len(todo) > 0 {
		p := todo[0]
		todo = todo[1:]
		for _, name := range p.decl.LinkFiles {
			from := append([]string{p.dir}, dirs...)
			file := findLinked(name, from)
			if file == "" {
				if manifest := ext.Find(name, append(from, ext.Dirs()...)); manifest != "" {
					manifests = append(manifests, manifest)
					continue
				}
				return nil, nil, fmt.Errorf("%s: cannot find %s.icn to link", p.decl.Coord, name)
			}
			if err := include(file); err != nil {
				return nil, nil, err
			}
		}
	}
	if err := redeclared(f); err != nil {
		return nil, nil, err
	}
	resolve(f)
	if err := extend(f, manifests); err != nil {
		return nil, nil, err
	}
	return f, src, nil
}

// extend finds the extensions that the program uses: those whose
// manifests it links, and those of the Icon system that have a
// function or a keyword that the program names.  A function of an
// extension that the program names, and does not declare, is made a
// global variable of the program, which has the function when the
// program begins.
func extend(f *ast.File, linked []string) error {
	var funcs, keys = map[string]bool{}, map[string]bool{} // the names the program leaves undeclared
	var idents []*ast.Node
	var walk func(n *ast.Node)
	walk = func(n *ast.Node) {
		switch {
		case n.Type == "Ident" && n.Sem != nil && n.Sem.Scope == "undeclared":
			funcs[n.Name] = true
			idents = append(idents, n)
		case n.Type == "Key":
			keys[n.Name] = true
		}
		for _, c := range n.Children() {
			walk(c)
		}
	}
	for _, d := range f.Declarations {
		walk(d)
	}
	have := map[string]bool{}
	global := &ast.Node{Type: "Global"}
	for i, path := range append(linked, ext.System()...) {
		p, err := ext.Load(path)
		if err != nil {
			return err
		}
		if have[p.Name] {
			continue
		}
		for _, feature := range p.Features {
			if !slices.Contains(f.Features, feature) {
				f.Features = append(f.Features, feature)
			}
		}
		path, _ = filepath.Abs(path)
		x := ast.Extension{Name: p.Name, Manifest: path, Keywords: map[string]bool{}}
		used := i < len(linked)
		for name := range p.Funcs {
			if funcs[name] {
				x.Funcs = append(x.Funcs, name)
				global.IdList = append(global.IdList, &ast.Node{Type: "Ident", Name: name})
				funcs[name] = false
				used = true
			}
		}
		for name, k := range p.Keywords {
			x.Keywords[name] = k.Set != nil
			used = used || keys[name]
		}
		if used {
			have[p.Name] = true
			sort.Strings(x.Funcs)
			f.Extensions = append(f.Extensions, x)
		}
	}
	if len(global.IdList) == 0 {
		return nil
	}
	f.Declarations = append(f.Declarations, global)
	for _, n := range idents {
		if !funcs[n.Name] { // (false now for the ones that were found)
			n.Sem.Scope, n.Sem.GlobalKind = "global", "variable"
		}
	}
	return nil
}

// redeclared reports a procedure or record that the program declares
// twice, as two files that are linked may: Icon's linker refuses that.
func redeclared(f *ast.File) error {
	first := map[string]*ast.Node{}
	for _, d := range f.Declarations {
		if d.Type != "ProcDecl" && d.Type != "Record" {
			continue
		}
		name := d.Ident.Name
		if was := first[name]; was != nil {
			return fmt.Errorf("%s: %q: inconsistent redeclaration (it is also declared at %s)", d.Coord, name, was.Coord)
		}
		first[name] = d
	}
	return nil
}

// findLinked returns the path of the file that "link name" names.
func findLinked(name string, dirs []string) string {
	name = strings.TrimSuffix(name, ".icn") + ".icn"
	if filepath.IsAbs(name) {
		dirs = []string{""}
	}
	for _, dir := range dirs {
		file := filepath.Join(dir, name)
		if info, err := os.Stat(file); err == nil && !info.IsDir() {
			return file
		}
	}
	return ""
}

// resolve makes each identifier that its own file does not declare, and
// another file declares as a global, a reference to that global.
func resolve(f *ast.File) {
	kinds := map[string]string{}
	for _, d := range f.Declarations {
		switch d.Type {
		case "ProcDecl":
			kinds[d.Ident.Name] = "procedure"
		case "Record":
			kinds[d.Ident.Name] = "record"
		}
	}
	for _, d := range f.Declarations {
		if d.Type == "Global" {
			for _, id := range d.IdList {
				if kinds[id.Name] == "" {
					kinds[id.Name] = "variable"
				}
			}
		}
	}
	var walk func(n *ast.Node)
	walk = func(n *ast.Node) {
		if n.Type == "Ident" && n.Sem != nil && kinds[n.Name] != "" &&
			(n.Sem.Scope == "undeclared" || n.Sem.Scope == "global") {
			// (a file may declare global what another file makes a procedure)
			n.Sem.Scope, n.Sem.GlobalKind = "global", kinds[n.Name]
		}
		for _, c := range n.Children() {
			walk(c)
		}
	}
	for _, d := range f.Declarations {
		walk(d)
	}
}

// treeOf returns the tree of the one file at path and the file's text.
func treeOf(path string) (*ast.File, []byte, error) {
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
	out := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)) + ".json"
	files, _, err := translated(Input{path, src}, append(analysis[:len(analysis):len(analysis)], "ast_json", "-pretty", "-out:"+out)...)
	if err != nil {
		return nil, nil, err
	}
	data, ok := files[out]
	if !ok {
		return nil, nil, fmt.Errorf("%s: the translator wrote no tree", path)
	}
	f, err := ast.Parse(data)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %v", path, err)
	}
	return f, src, nil
}
