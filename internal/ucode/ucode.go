// Package ucode has the files that hold ucode, the code of Icon's
// virtual machine: the pair name.u1 and name.u2 that a source file is
// translated to, as "icont -c" writes it, and the executable file that
// gocont makes of a program.
package ucode

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gocon/ext"
)

// A File is one source file of a program as ucode: U1 has the
// procedures and U2 the declarations.
type File struct {
	Name   string // the source file, or the name.u1 that was read
	U1, U2 []byte
}

// IsPair reports whether path names ucode: it ends in .u, .u1 or .u2,
// any of which means both files of a pair.
func IsPair(path string) bool {
	_, ok := base(path)
	return ok
}

func base(path string) (string, bool) {
	for _, suffix := range []string{".u1", ".u2", ".u"} {
		if b, ok := strings.CutSuffix(path, suffix); ok {
			return b, true
		}
	}
	return path, false
}

// ReadPair reads the pair of files that path names.
func ReadPair(path string) (File, error) {
	b, _ := base(path)
	f := File{Name: b + ".u1"}
	var err error
	if f.U1, err = os.ReadFile(b + ".u1"); err != nil {
		return f, err
	}
	f.U2, err = os.ReadFile(b + ".u2")
	return f, err
}

// WritePair writes f as name.u1 and name.u2.
func (f File) WritePair(name string) error {
	if err := os.WriteFile(name+".u1", f.U1, 0o644); err != nil {
		return err
	}
	return os.WriteFile(name+".u2", f.U2, 0o644)
}

// Procedures returns the names of the procedures of f, in order.
func (f File) Procedures() []string {
	var names []string
	for _, line := range strings.Split(string(f.U1), "\n") {
		if name, ok := strings.CutPrefix(line, "proc "); ok {
			names = append(names, name)
		}
	}
	return names
}

// Links returns the names of the files that f links.
func (f File) Links() []string {
	var names []string
	for _, line := range strings.Split(string(f.U2), "\n") {
		if name, ok := strings.CutPrefix(line, "link\t"); ok {
			names = append(names, strings.TrimSuffix(name, ".u1"))
		}
	}
	return names
}

// Linked returns the files of a program, which are those given, with
// the ucode of each file that they link, and that those link, after
// them.
//
// A file that is linked as name is name.u1 and name.u2, as Icon has it,
// in the directory of the file that links it, the current directory or
// a directory of $IPATH (which spaces or colons separate).  If it is
// not there, source is asked for it, if source is not nil: it is given
// the name and the file that links it.  If it has none, but name.ext
// is there, or where the Icon system has its extensions (ext.Dirs),
// then what is linked is the extension whose manifest that is: the
// File has its name, and no ucode.
func Linked(files []File, source func(name, from string) (File, bool, error)) ([]File, error) {
	seen := map[string]bool{}
	note := func(name string) bool {
		abs, _ := filepath.Abs(name)
		was := seen[abs]
		seen[abs] = true
		return was
	}
	for _, f := range files {
		note(f.Name)
	}
	ipath := strings.FieldsFunc(os.Getenv("IPATH"), func(r rune) bool { return r == ' ' || r == ':' })
	for i := 0; i < len(files); i++ { // (files grows)
		from := files[i].Name
	links:
		for _, name := range files[i].Links() {
			dirs := append([]string{filepath.Dir(from), "."}, ipath...)
			for _, dir := range dirs {
				u1 := filepath.Join(dir, name+".u1")
				if _, err := os.Stat(u1); err != nil {
					continue
				}
				if !note(u1) {
					f, err := ReadPair(u1)
					if err != nil {
						return nil, err
					}
					files = append(files, f)
				}
				continue links
			}
			if source != nil {
				f, ok, err := source(name, from)
				if err != nil {
					return nil, err
				}
				if ok {
					if !note(f.Name) {
						files = append(files, f)
					}
					continue
				}
			}
			if manifest := ext.Find(name, append(dirs, ext.Dirs()...)); manifest != "" {
				manifest, _ = filepath.Abs(manifest) // (a program that is kept has it)
				if !note(manifest) {
					files = append(files, File{Name: manifest})
				}
				continue
			}
			return nil, fmt.Errorf("%s: cannot find %s to link", from, name)
		}
	}
	return files, nil
}

// A Program is a whole program: the ucode of its files, with those that
// it links, and what it was linked with.
//
// As a file it is executable.  It begins with a shell script, as an
// executable file of Icon does, that runs goconx on the file itself;
// after the script come a line for each setting and each file, and the
// files' ucode.  Icon's file has there the program as its linker left
// it, in binary; this one has the ucode as it was, and goconx links it
// each time it loads it, which takes a hundredth of a second.
type Program struct {
	Files   []File
	Trace   int  // what &trace is when the program begins
	Profile bool // whether $ICONPROFILE names a file for a profile of it
}

// follows is the last line of the script: the program is after it.
const follows = "[executable gocon ucode follows]\n"

// Bytes returns the program as a file.  Goconx is where goconx is, to
// be looked for after $GOCONX and the directory of the file itself and
// before $PATH, or "".
func (p *Program) Bytes(goconx string) []byte {
	var b bytes.Buffer
	// (the script of Icon's linker, but for the names)
	fmt.Fprintf(&b, "#!/bin/sh\nIXBIN=%s\n", goconx)
	b.WriteString("IXLCL=`echo $0 | sed 's=[^/]*$=goconx='`\n\n")
	b.WriteString("[ -n \"$GOCONX\" ] && exec \"$GOCONX\" $0 ${1+\"$@\"}\n")
	b.WriteString("[ -x \"$IXLCL\" ] && exec \"$IXLCL\" $0 ${1+\"$@\"}\n")
	b.WriteString("[ -x \"$IXBIN\" ] && exec \"$IXBIN\" $0 ${1+\"$@\"}\n")
	b.WriteString("exec goconx $0 ${1+\"$@\"}\n\n")
	b.WriteString(follows)
	fmt.Fprintf(&b, "trace %d\n", p.Trace)
	if p.Profile {
		b.WriteString("profile\n")
	}
	for _, f := range p.Files {
		fmt.Fprintf(&b, "file %d %d %s\n", len(f.U1), len(f.U2), f.Name)
		b.Write(f.U1)
		b.Write(f.U2)
	}
	return b.Bytes()
}

// ReadProgram reads the file that Bytes made.
func ReadProgram(path string) (*Program, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	bad := fmt.Errorf("%s: not a program that gocont made", path)
	_, rest, ok := bytes.Cut(data, []byte("\n"+follows))
	if !ok {
		return nil, bad
	}
	p := &Program{}
	for len(rest) > 0 {
		line, after, _ := bytes.Cut(rest, []byte("\n"))
		rest = after
		word, arg, _ := strings.Cut(string(line), " ")
		switch word {
		case "trace":
			if p.Trace, err = strconv.Atoi(arg); err != nil {
				return nil, bad
			}
		case "profile":
			p.Profile = true
		case "file":
			f := strings.SplitN(arg, " ", 3)
			if len(f) != 3 {
				return nil, bad
			}
			n1, err1 := strconv.Atoi(f[0])
			n2, err2 := strconv.Atoi(f[1])
			if err1 != nil || err2 != nil || n1 < 0 || n2 < 0 || n1+n2 > len(rest) {
				return nil, bad
			}
			p.Files = append(p.Files, File{Name: f[2], U1: rest[:n1], U2: rest[n1 : n1+n2]})
			rest = rest[n1+n2:]
		default:
			return nil, bad
		}
	}
	return p, nil
}

// IsExtension reports whether f is the manifest of an extension, and
// not ucode.
func (f File) IsExtension() bool { return strings.HasSuffix(f.Name, ".ext") }
