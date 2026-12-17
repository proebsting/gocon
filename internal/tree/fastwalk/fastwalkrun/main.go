// Fastwalkrun runs an Icon program with the interpreter of package
// fastwalk, which evaluates the program's syntax tree:
//
//	fastwalkrun prog.icn [args ...]
//
// $TRACE is what &trace begins as, and $WALKMEMPROF names a file for a
// profile of what the program allocates, which is written if the program
// ends by returning from main ($GOCON_CPUPROFILE, of rt, is for one of
// its time).  It is for trying package fastwalk, and is not part of
// gocon's distribution.
package main

import (
	"fmt"
	"os"
	"runtime"
	"runtime/pprof"
	"strconv"

	"gocon/internal/tree/fastwalk"
	"gocon/rt"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: fastwalkrun prog.icn [args ...]")
		os.Exit(2)
	}
	p, err := fastwalk.Load(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	memprof := os.Getenv("WALKMEMPROF")
	if memprof != "" {
		runtime.MemProfileRate = 4096
	}
	if t := os.Getenv("TRACE"); t != "" {
		n, _ := strconv.Atoi(t)
		rt.Trace = rt.Int(n)
	}
	p.Run(os.Args[2:])
	if f, err := os.Create(memprof); memprof != "" && err == nil {
		pprof.Lookup("allocs").WriteTo(f, 0)
		f.Close()
	}
}
