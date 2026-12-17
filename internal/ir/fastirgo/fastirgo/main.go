// Fastirgo compiles a program from the IR that icon-in-icon's "iconf -fd -i" writes
// to Go:
//
//	fastirgo [-o file.go] main.json [other.json ...]
//
// It writes the Go to standard output, or to the file -o names.  The Go
// is package main and imports gocon/rt and gocon/internal/ir/fastirgo/run, so
// it is built inside gocon's module.  It is for trying package fastirgo,
// and is not part of gocon's distribution.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gocon/internal/ir/fastirgo"
)

func main() {
	out := flag.String("o", "", "the file to write")
	flag.Parse()
	files := flag.Args()
	if len(files) == 0 {
		fmt.Fprintln(os.Stderr, "usage: fastfastirgo [-o file.go] main.json [other.json ...]")
		os.Exit(2)
	}
	name := strings.TrimSuffix(filepath.Base(files[0]), ".json")
	src, err := fastirgo.Compile(name, files...)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if *out == "" {
		os.Stdout.Write(src)
		return
	}
	if err := os.WriteFile(*out, src, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
