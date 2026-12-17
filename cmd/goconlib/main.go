// Goconlib translates a library of Icon, for the page in a browser to
// give its programs the files they link, and only those:
//
//	goconlib -o web/lib dir...
//
// Each file name.icn of the directories is translated (with $LPATH for
// what it includes), and written as name.json, which is
// {"u1": ..., "u2": ...}: its ucode.  The file index.json says what
// there is: for each name, the names that it links.  A file that is in
// two directories is the one of the first.
//
// A file that cannot be translated is said, and left out.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gocon/internal/frontend/front"
)

func main() {
	out := flag.String("o", "", "the directory to write")
	flag.Parse()
	if *out == "" || flag.NArg() == 0 {
		fmt.Fprintln(os.Stderr, "usage: goconlib -o directory library...")
		os.Exit(2)
	}
	if err := os.MkdirAll(*out, 0o777); err != nil {
		fatal(err)
	}
	index := map[string][]string{}
	size := 0
	for _, dir := range flag.Args() {
		paths, _ := filepath.Glob(filepath.Join(dir, "*.icn"))
		for _, path := range paths {
			name := strings.TrimSuffix(filepath.Base(path), ".icn")
			if _, ok := index[name]; ok {
				continue
			}
			u, err := front.Translate(front.File(path))
			if err != nil {
				fmt.Fprintf(os.Stderr, "goconlib: %s is left out:\n%v\n", path, err)
				continue
			}
			b, err := json.Marshal(map[string]string{"u1": string(u.U1), "u2": string(u.U2)})
			if err == nil {
				err = os.WriteFile(filepath.Join(*out, name+".json"), b, 0o666)
			}
			if err != nil {
				fatal(err)
			}
			links := u.Links()
			if links == nil {
				links = []string{}
			}
			index[name] = links
			size += len(b)
		}
	}
	b, _ := json.Marshal(index)
	if err := os.WriteFile(filepath.Join(*out, "index.json"), b, 0o666); err != nil {
		fatal(err)
	}
	fmt.Printf("%s: %d files, %.1f MB\n", *out, len(index), float64(size)/1e6)
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "goconlib:", err)
	os.Exit(1)
}
