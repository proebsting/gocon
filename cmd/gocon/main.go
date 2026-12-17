// Gocon runs an Icon program, as Icon's command icon does.
//
//	gocon sourcefile [arg ...]
//	gocon -P 'program' [arg ...]
//
// The source file is translated, linked with the files it links, and
// run with the arguments, by the interpreter that goconx is (see
// internal/ucode/goconx).  Nothing is written.  The file's name is given
// exactly, and need not end in .icn; "-" is standard input.  With -P
// the program is the argument itself.
//
// Nothing is said of the translation unless it fails, but identifiers
// that are declared nowhere are reported, as "gocont -s -u" does.
//
// A source file whose first line is "#!/usr/bin/env gocon", and that
// may be executed, is so a command.
package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"gocon/internal/frontend/front"
	"gocon/internal/ucode"
	"gocon/internal/ucode/goconx"
)

func main() {
	args := os.Args[1:]
	var in front.Input
	switch {
	case len(args) >= 2 && args[0] == "-P":
		in = front.Input{Path: "stdin", Text: []byte(args[1] + "\n")}
		args = args[2:]
	case len(args) >= 1 && args[0] == "-":
		text, err := io.ReadAll(os.Stdin)
		if err != nil {
			quit(err)
		}
		in = front.Input{Path: "stdin", Text: text}
		args = args[1:]
	case len(args) >= 1 && !strings.HasPrefix(args[0], "-"):
		in = front.File(args[0])
		args = args[1:]
	default:
		fmt.Fprintln(os.Stderr, "usage: gocon sourcefile [arg ...]\n       gocon -P 'program' [arg ...]")
		os.Exit(2)
	}
	u, err := front.Translate(in)
	if err != nil {
		quit(err)
	}
	files, err := front.Linked([]ucode.File{u})
	if err != nil {
		quit(err)
	}
	// (as Icon's icon command, which links with profiling if $ICONPROFILE is set)
	prog := &ucode.Program{Files: files, Profile: os.Getenv("ICONPROFILE") != ""}
	goconx.Exec(strings.TrimSuffix(in.Path, ".icn"), prog, args, true)
}

func quit(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
