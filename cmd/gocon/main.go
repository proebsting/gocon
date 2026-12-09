// Gocon translates an Icon program into Go.
//
//	gocon [-o file.go] [-package name] file.icn
//
// It writes the Go source of the program to file.go, or to standard
// output.  The source is package main and imports gocon/rt, so it is
// built inside this module.  With -package it is a package of that name,
// and its function Main runs the program.
//
// The Icon file is parsed by Jcon's translator, of which gocon has its
// own copy (see internal/jtran); if $JCONT is set, that jcont is run
// instead.  A file.json that "jcont -A" wrote may be given in place of
// file.icn.
package main

import (
	"flag"
	"fmt"
	"os"

	"gocon/internal/front"
	"gocon/internal/gen"
)

func main() {
	out := flag.String("o", "", "write the Go source to this `file` instead of standard output")
	pkg := flag.String("package", "main", "the `name` of the Go package")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: gocon [-o file.go] [-package name] file.icn")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}
	tree, src, err := front.Tree(flag.Arg(0))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	code, err := gen.GeneratePackage(tree, src, *pkg)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if *out == "" {
		os.Stdout.Write(code)
	} else if err := os.WriteFile(*out, code, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
