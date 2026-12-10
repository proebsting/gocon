//go:build ignore

// mkfonts makes the fonts of this directory from fonts of the X Window
// System in BDF, the form they are kept in:
//
//	go run mkfonts.go file.bdf...
//
// Each font is cut down to the characters 0 to 255 and to what says
// what it is (its comments go, its copyright and notice stay), and is
// written compressed, as family-weight-slant-size.bdf.gz: the size is
// in pixels.  A font of a name that is already made is not made again.
package main

import (
	"bufio"
	"compress/gzip"
	"fmt"
	"os"
	"strconv"
	"strings"
)

func main() {
	for _, file := range os.Args[1:] {
		if err := convert(file); err != nil {
			fmt.Fprintln(os.Stderr, "mkfonts:", err)
			os.Exit(1)
		}
	}
}

func convert(file string) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	var head, chars []string // lines
	var glyph []string
	keep, n := false, 0
	props := map[string]string{}
	sc := bufio.NewScanner(strings.NewReader(string(data)))
	for sc.Scan() {
		line := sc.Text()
		word, rest, _ := strings.Cut(line, " ")
		switch {
		case word == "COMMENT" || word == "CHARS" || word == "ENDFONT":
		case word == "STARTCHAR":
			glyph = []string{line}
		case glyph != nil:
			glyph = append(glyph, line)
			if word == "ENCODING" {
				code, _ := strconv.Atoi(rest)
				keep = code >= 0 && code < 256
			}
			if word == "ENDCHAR" {
				if keep {
					chars = append(chars, glyph...)
					n++
				}
				glyph = nil
			}
		default:
			head = append(head, line)
			props[word] = strings.Trim(rest, `"`)
		}
	}
	name := fmt.Sprintf("%s-%s-%s-%s.bdf.gz", strings.ToLower(strings.ReplaceAll(props["FAMILY_NAME"], " ", "")),
		strings.ToLower(props["WEIGHT_NAME"]), strings.ToLower(props["SLANT"]), props["PIXEL_SIZE"])
	if _, err := os.Stat(name); err == nil {
		fmt.Println(file, "is", name, "which there is")
		return nil
	}
	f, err := os.Create(name)
	if err != nil {
		return err
	}
	z, _ := gzip.NewWriterLevel(f, gzip.BestCompression)
	z.Header.Name = "" // the same bytes each time
	all := append(append(head, fmt.Sprintf("CHARS %d", n)), chars...)
	fmt.Fprintf(z, "%s\nENDFONT\n", strings.Join(all, "\n"))
	if err := z.Close(); err != nil {
		return err
	}
	fmt.Println(file, "is", name)
	return f.Close()
}
