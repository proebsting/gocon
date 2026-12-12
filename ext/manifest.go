package ext

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// A manifest is a file name.ext that says what an extension has, and
// what command is its helper, so that an Icon system can know the names
// without starting the helper:
//
//	gocon extension 1
//	name counter
//	command counter-helper
//	function Counter
//	keyword window assignable
//	feature graphics
//
// The command is looked for in the directory of the manifest, then in
// that of the command that is running, and then as the shell would
// look for it.

// Manifest returns the manifest of the package p, whose helper is the
// command.  A helper writes its own: see Serve.
func Manifest(p *Package, command string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "gocon extension 1\nname %s\ncommand %s\n", p.Name, command)
	for _, name := range names(p.Funcs) {
		fmt.Fprintf(&b, "function %s\n", name)
	}
	for _, name := range names(p.Keywords) {
		if p.Keywords[name].Set != nil {
			fmt.Fprintf(&b, "keyword %s assignable\n", name)
		} else {
			fmt.Fprintf(&b, "keyword %s\n", name)
		}
	}
	for _, f := range p.Features {
		fmt.Fprintf(&b, "feature %s\n", f)
	}
	return b.String()
}

// Load reads the manifest at path and returns the package it tells of.
// The helper is not started until the program uses a function or a
// keyword of it.  If it cannot be started then, or does not have what
// the manifest says, that use is a run-time error.
func Load(path string) (*Package, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if lines[0] != "gocon extension 1" {
		return nil, fmt.Errorf("%s: not the manifest of an extension", path)
	}
	p := &Package{Funcs: map[string]Func{}, Keywords: map[string]Keyword{}}
	command := ""
	var helper *Package
	var failed error
	var once sync.Once
	start := func() (*Package, error) {
		once.Do(func() {
			dirs := []string{filepath.Dir(path)}
			if self, err := os.Executable(); err == nil {
				dirs = append(dirs, filepath.Dir(self))
			}
			for _, dir := range dirs {
				if in := filepath.Join(dir, command); executable(in) {
					command = in
					break
				}
			}
			if helper, failed = Connect(command); failed != nil {
				failed = fmt.Errorf("the extension %s cannot be started: %v", p.Name, failed)
			}
		})
		return helper, failed
	}
	for _, line := range lines[1:] {
		f := strings.Fields(line)
		switch {
		case len(f) == 0 || strings.HasPrefix(f[0], "#"):
		case len(f) == 2 && f[0] == "name":
			p.Name = f[1]
		case len(f) >= 2 && f[0] == "command":
			command = strings.TrimSpace(strings.TrimPrefix(line, "command"))
		case len(f) == 2 && f[0] == "function":
			name := f[1]
			p.Funcs[name] = func(args []Value) ([]Value, error) {
				h, err := start()
				if err != nil {
					return nil, err
				}
				if h.Funcs[name] == nil {
					return nil, fmt.Errorf("the extension %s has no function %s, though %s says so", p.Name, name, path)
				}
				return h.Funcs[name](args)
			}
		case len(f) >= 2 && f[0] == "keyword":
			name := f[1]
			k := Keyword{Get: func() ([]Value, error) {
				h, err := start()
				if err != nil {
					return nil, err
				}
				if h.Keywords[name].Get == nil {
					return nil, fmt.Errorf("the extension %s has no keyword &%s, though %s says so", p.Name, name, path)
				}
				return h.Keywords[name].Get()
			}}
			if len(f) == 3 && f[2] == "assignable" {
				k.Set = func(v Value) error {
					h, err := start()
					if err != nil {
						return err
					}
					if h.Keywords[name].Set == nil {
						return &Error{Number: 111, Message: "variable expected"}
					}
					return h.Keywords[name].Set(v)
				}
			}
			p.Keywords[name] = k
		case len(f) >= 2 && f[0] == "feature":
			p.Features = append(p.Features, strings.Join(f[1:], " "))
		default:
			return nil, fmt.Errorf("%s: not understood: %s", path, line)
		}
	}
	if p.Name == "" || command == "" {
		return nil, fmt.Errorf("%s: no name, or no command", path)
	}
	return p, nil
}

func executable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir() && info.Mode()&0o111 != 0
}

// Find returns the manifest name.ext in the first of the directories
// that has one, or "".
func Find(name string, dirs []string) string {
	for _, dir := range dirs {
		path := filepath.Join(dir, name+".ext")
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path
		}
	}
	return ""
}

// Dirs returns the directories where the extensions of an Icon system
// are: those of $GOCONEXT, which colons separate, and then the
// directory ext beside the command that is running.
func Dirs() []string {
	dirs := filepath.SplitList(os.Getenv("GOCONEXT"))
	if self, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Join(filepath.Dir(self), "ext"))
	}
	return dirs
}

// System returns the manifests of the extensions that are part of the
// Icon system: every name.ext of Dirs.  A program has their functions
// and keywords without asking, as it has Icon's own.
func System() []string {
	var paths []string
	seen := map[string]bool{}
	for _, dir := range Dirs() {
		found, _ := filepath.Glob(filepath.Join(dir, "*.ext"))
		for _, path := range found {
			if base := filepath.Base(path); !seen[base] {
				seen[base] = true
				paths = append(paths, path)
			}
		}
	}
	return paths
}
