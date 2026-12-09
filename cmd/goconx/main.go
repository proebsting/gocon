// Goconx runs an Icon program without translating it into Go.
//
//	goconx [-c] file.icn [argument ...]
//
// With -c the program is only read and linked, as a check of it.  A
// file name.u1 is ucode already, and is run with the name.u2 beside it.
//
// Jcon's translator, of which gocon has its own copy, writes the program
// as ucode, the code of Icon's virtual machine, and a machine in Go
// carries that out (see internal/interp).  The run-time system is the
// one that gocon's Go programs have, gocon/rt.
package main

import (
	"fmt"
	"os"

	"gocon/internal/interp"
)

func main() {
	args := os.Args[1:]
	check := len(args) > 0 && args[0] == "-c"
	if check {
		args = args[1:]
	}
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: goconx [-c] file.icn [argument ...]")
		os.Exit(2)
	}
	p, err := interp.Load(args[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if !check {
		p.Run(args[1:])
	}
}
