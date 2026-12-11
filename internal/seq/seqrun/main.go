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
	p.Run(args)
}
