// Goconc translates an Icon program into Go, as Icon's iconc translated
// one into C.
//
//	goconc [option ...] file ...
//
// It writes the Go source of the program to standard output, or to the
// file that -o names.  The source is package main and imports gocon/rt,
// so it is built inside this module.  The files are made one program,
// with the files they link; the first has the main procedure.  The .icn
// of a name may be left off.
//
// The options are those of Icon's commands, as far as they apply, and
// one more:
//
//	-o file        write the Go source to file
//	-s             say nothing (which is so without it)
//	-u             report identifiers that are declared nowhere
//	-v i           (accepted)
//	-E             write what the preprocessor leaves of the source
//	               files to standard output, and do no more
//	-V             say what version this is
//	-package name  make the source a package of that name, whose
//	               function Main runs the program
//
// There is no -t: a translated program does not trace (see goconx).
//
// The Icon files are parsed by icon-in-icon's translator, which is inside
// goconc (see internal/frontend/front).  A file.json that "iconf -A" wrote may
// be given in place of the first file.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"gocon/internal/frontend/front"
	"gocon/internal/getopt"
	"gocon/internal/tree/goconc"
	"gocon/rt"
)

func usage() {
	fmt.Fprintln(os.Stderr, "usage: goconc [-psuEV] [-o file.go] [-package name] [-v i] file ...")
	os.Exit(2)
}

func quit(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}

func main() {
	// -package is the one option that is a word.
	args := os.Args[1:]
	pkg := "main"
	for i := 0; i < len(args); i++ {
		if args[i] == "-package" && i+1 < len(args) {
			pkg = args[i+1]
			args = append(args[:i:i], args[i+2:]...)
			break
		}
		if len(args[i]) < 2 || args[i][0] != '-' {
			break
		}
	}
	opts, files, err := getopt.Parse(args, "o:psuv:EV")
	if err != nil {
		fmt.Fprintln(os.Stderr, "goconc:", err)
		usage()
	}
	var out string
	var undeclared, preprocess bool
	profile := os.Getenv("ICONPROFILE") != "" // as icont does
	for _, o := range opts {
		switch o.Letter {
		case 'o':
			out = o.Operand
		case 'p':
			profile = true
		case 'u':
			undeclared = true
		case 'E':
			preprocess = true
		case 'V':
			fmt.Fprintln(os.Stderr, rt.StringOf(rt.Version))
			if len(files) == 0 {
				os.Exit(0)
			}
		}
	}
	if len(files) == 0 {
		usage()
	}
	for i, f := range files {
		if filepath.Ext(f) == "" {
			files[i] = f + ".icn"
		}
	}

	if preprocess {
		for _, f := range files {
			text, err := front.Preprocess(front.File(f))
			if err != nil {
				quit(err)
			}
			os.Stdout.Write(text)
		}
		return
	}

	tree, src, err := front.Tree(files[0], files[1:]...)
	if err != nil {
		quit(err)
	}
	tree.Profile = profile
	if undeclared {
		for _, line := range goconc.Undeclared(tree) {
			fmt.Fprintln(os.Stderr, line)
		}
	}
	code, err := goconc.GeneratePackage(tree, src, pkg)
	if err != nil {
		quit(err)
	}
	if out == "" {
		os.Stdout.Write(code)
	} else if err := os.WriteFile(out, code, 0o644); err != nil {
		quit(err)
	}
}
