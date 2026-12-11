// Seqrun runs a program from the IR that Jcon's "jcont -i" writes:
//
//	seqrun main.json [other.json ...] [-- args ...]
//
// It is for trying package seq, and is not part of gocon's distribution.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"slices"
	"strings"

	"gocon/internal/seq"
)

func main() {
	files, args := os.Args[1:], []string(nil)
	if i := slices.Index(files, "--"); i >= 0 {
		files, args = files[:i], files[i+1:]
	}
	if len(files) == 0 {
		fmt.Fprintln(os.Stderr, "usage: seqrun main.json [other.json ...] [-- args ...]")
		os.Exit(2)
	}
	name := strings.TrimSuffix(filepath.Base(files[0]), ".json")
	p, err := seq.Load(name, files...)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	// $SEQMEMPROF names a file for a profile of what is allocated, for
	// trying, which is written if the program ends by returning from
	// main.  (rt has $GOCON_CPUPROFILE for one of the time taken.)
	memprof := os.Getenv("SEQMEMPROF")
	if memprof != "" {
		runtime.MemProfileRate = 4096
	}
	p.Run(args)
	if f, err := os.Create(memprof); memprof != "" && err == nil {
		pprof.Lookup("allocs").WriteTo(f, 0)
		f.Close()
	}
}
