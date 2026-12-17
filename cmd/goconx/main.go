// Goconx runs an Icon program that gocont has translated and linked, as
// Icon's iconx runs what icont made.
//
//	goconx file [arg ...]
//
// The file is one that gocont wrote, which is ucode, the code of Icon's
// virtual machine, and a machine in Go carries that out (see
// internal/ucode/goconx).  The run-time system is the one that the Go
// programs of goconc have, gocon/rt.  Such a file is executable, and
// runs goconx on itself, so goconx is seldom named.
//
// The file may also be ucode as "gocont -c" or "icont -c" leaves it:
// name.u1, which is run with its name.u2 and with the ucode files it
// links.
//
// Goconx has no translator in it.  $TRACE is what &trace is to be when
// the program begins.
package main

import (
	"fmt"
	"os"

	"gocon/internal/ucode"
	"gocon/internal/ucode/goconx"
)

func main() {
	args := os.Args[1:]
	if len(args) == 0 || args[0] == "" || args[0][0] == '-' {
		fmt.Fprintln(os.Stderr, "usage: goconx file [arg ...]")
		os.Exit(2)
	}
	file := args[0]
	var prog *ucode.Program
	var err error
	if ucode.IsPair(file) {
		var u ucode.File
		if u, err = ucode.ReadPair(file); err == nil {
			prog = &ucode.Program{}
			prog.Files, err = ucode.Linked([]ucode.File{u}, nil)
		}
	} else {
		prog, err = ucode.ReadProgram(file)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	goconx.Exec(file, prog, args[1:], false)
}
