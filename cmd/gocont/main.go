// Gocont translates and links an Icon program, as Icon's icont does.
//
//	gocont [option ...] file ... [-x arg ...]
//
// A file whose name ends in .icn is an Icon source file, and the .icn
// may be left off; "-" is standard input.  A name that ends in .u, .u1
// or .u2 is both files of a pair of ucode files.  The files are made
// one program, with the files they link, which is written to a file
// named as the first file is, without its suffix.  That file can be
// executed: goconx runs it.  After -x the program is also run, with the
// arguments that follow.
//
// The options are icont's:
//
//	-c       stop when the source files are translated, and leave
//	         their ucode, name.u1 and name.u2
//	-o file  write the program to file
//	-s       say nothing of the translating and linking
//	-t       have &trace be -1 when the program begins
//	-u       report identifiers that are declared nowhere
//	-v i     say more or less: 0 is -s
//	-E       write what the preprocessor leaves of the source files to
//	         standard output, and do no more
//	-N       do not put the place of goconx in the program
//	-V       say what version this is
//	-f s     (all procedures are kept, so strings can always call them)
//	-p       have $ICONPROFILE, when the program runs, name a file for a
//	         profile of it; this is so if $ICONPROFILE is set now
//
// icon-in-icon's translator, which is inside gocont, makes the ucode (see
// internal/frontend/front), and package goconx links it.
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gocon/internal/frontend/front"
	"gocon/internal/getopt"
	"gocon/internal/ucode"
	"gocon/internal/ucode/goconx"
	"gocon/rt"
)

func usage() {
	fmt.Fprintln(os.Stderr, "usage: gocont [-cstuENV] [-f s] [-o ofile] [-v i] file ... [-x args]")
	os.Exit(2)
}

func quit(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "gocont: "+format+"\n", args...)
	os.Exit(1)
}

func main() {
	opts, rest, err := getopt.Parse(os.Args[1:], "ce:f:o:pstuv:ENV")
	if err != nil {
		fmt.Fprintln(os.Stderr, "gocont:", err)
		usage()
	}
	var compileOnly, undeclared, preprocess, noPath bool
	var out string
	verbose, trace := 1, 0
	profile := false
	for _, o := range opts {
		switch o.Letter {
		case 'c':
			compileOnly = true
		case 'e':
			f, err := os.Create(o.Operand)
			if err != nil {
				quit("%v", err)
			}
			os.Stderr = f
		case 'f':
		case 'o':
			out = o.Operand
		case 'p':
			profile = true
		case 's':
			verbose = 0
		case 't':
			trace = -1
		case 'u':
			undeclared = true
		case 'v':
			if verbose, err = strconv.Atoi(o.Operand); err != nil {
				quit("bad operand to -v option: %s", o.Operand)
			}
		case 'E':
			preprocess = true
		case 'N':
			noPath = true
		case 'V':
			fmt.Fprintln(os.Stderr, rt.StringOf(rt.Version))
			if len(rest) == 0 {
				os.Exit(0)
			}
		}
	}
	report := func(s string) {
		if verbose > 0 {
			fmt.Fprintln(os.Stderr, s)
		}
	}

	// the files, and what follows -x
	var sources []front.Input // to translate
	var files []ucode.File    // of the program, in the order given
	var places []int          // where in files each of sources goes
	var args []string
	execute := false
	for i, a := range rest {
		if a == "-x" {
			execute, args = true, rest[i+1:]
			break
		}
		switch {
		case a == "-":
			text, err := io.ReadAll(os.Stdin)
			if err != nil {
				quit("%v", err)
			}
			sources = append(sources, front.Input{Path: "stdin", Text: text})
		case ucode.IsPair(a):
			u, err := ucode.ReadPair(a)
			if err != nil {
				quit("%v", err)
			}
			files = append(files, u)
			continue
		case filepath.Ext(a) == "":
			sources = append(sources, front.File(a+".icn"))
		case filepath.Ext(a) == ".icn":
			sources = append(sources, front.File(a))
		default:
			quit("bad argument %s", a)
		}
		places = append(places, len(files))
		files = append(files, ucode.File{})
	}
	if len(files) == 0 {
		usage()
	}

	if preprocess {
		for _, in := range sources {
			text, err := front.Preprocess(in)
			if err != nil {
				quit("%v", err)
			}
			os.Stdout.Write(text)
		}
		return
	}

	// Translate.
	if len(sources) > 0 {
		report("Translating:")
		errors := 0
		for i, in := range sources {
			report(in.Path + ":")
			u, err := front.Translate(in)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				errors++
				continue
			}
			for _, name := range u.Procedures() {
				report("  " + name)
			}
			files[places[i]] = u
			if compileOnly {
				if err := u.WritePair(stem(in.Path)); err != nil {
					quit("%v", err)
				}
			}
		}
		switch errors {
		case 0:
			report("No errors")
		case 1:
			report("1 error")
			os.Exit(1)
		default:
			report(fmt.Sprintf("%d errors", errors))
			os.Exit(1)
		}
	}
	if compileOnly {
		return
	}

	// Link.
	report("Linking:")
	if out == "" {
		out = stem(files[0].Name)
	}
	files, err = front.Linked(files)
	if err != nil {
		quit("%v", err)
	}
	prog := &ucode.Program{Files: files, Trace: trace, Profile: profile || os.Getenv("ICONPROFILE") != ""}
	linked, err := goconx.Link(out, files)
	if err != nil {
		quit("%v", err)
	}
	if undeclared {
		for _, line := range linked.Undeclared {
			fmt.Fprintln(os.Stderr, line)
		}
	}
	interpreter := ""
	if self, err := os.Executable(); err == nil && !noPath {
		interpreter = filepath.Join(filepath.Dir(self), "goconx")
	}
	if err := os.WriteFile(out, prog.Bytes(interpreter), 0o777); err != nil {
		quit("%v", err)
	}
	if info, err := os.Stat(out); err == nil && info.Mode().IsRegular() {
		os.Chmod(out, info.Mode()|0o111) // (the file may have been there, and not executable)
	}

	if execute {
		report("Executing:")
		goconx.Exec(out, prog, args, false)
	}
}

// stem returns the name of the file that is made from the file at
// path: the last part of the path, without its suffix.
func stem(path string) string {
	base := filepath.Base(path)
	return strings.TrimSuffix(base, filepath.Ext(base))
}
