// Walkrun runs an Icon program with the interpreter of package walk,
// which evaluates the program's syntax tree:
//
//	walkrun prog.icn [args ...]
//
// $TRACE is what &trace begins as.  It is for trying package walk, and is
// not part of gocon's distribution.
package main

import (
	"fmt"
	"os"
	"strconv"

	"gocon/internal/tree/walk"
	"gocon/rt"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: walkrun prog.icn [args ...]")
		os.Exit(2)
	}
	p, err := walk.Load(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if t := os.Getenv("TRACE"); t != "" {
		n, _ := strconv.Atoi(t)
		rt.Trace = rt.Int(n)
	}
	p.Run(os.Args[2:])
}
