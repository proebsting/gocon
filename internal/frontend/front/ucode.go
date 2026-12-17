package front

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gocon/internal/ucode"
)

// Translate returns the ucode of the source file in, which icon-in-icon's
// translator writes.
func Translate(in Input) (ucode.File, error) {
	u := ucode.File{Name: in.Path}
	files, _, err := translated(in, append(analysis[:len(analysis):len(analysis)], "u_gen_File", "-out:out")...)
	if err != nil {
		return u, err
	}
	u.U1, u.U2 = files["out.u1"], files["out.u2"]
	if u.U1 == nil || u.U2 == nil {
		return u, fmt.Errorf("%s: the translator wrote no ucode", in.Path)
	}
	return u, nil
}

// Linked returns the files of a program, which are those given, with
// the ucode of each file that they link, and that those link, after
// them (see ucode.Linked).  A file that is linked as name, and is not
// there as ucode, is the source file name.icn, which is translated: it
// is looked for in the directory of the file that links it, that of the
// first file, the current directory, and the directories of $IPATH and
// $LPATH.
func Linked(files []ucode.File) ([]ucode.File, error) {
	if len(files) == 0 {
		return nil, nil
	}
	main := files[0].Name
	return ucode.Linked(files, func(name, from string) (ucode.File, bool, error) {
		source := findLinked(name, append([]string{filepath.Dir(from)}, linkDirs(main)...))
		if source == "" {
			return ucode.File{}, false, nil
		}
		u, err := Translate(File(source))
		return u, true, err
	})
}

// linkDirs returns where the source files that a program links are
// looked for, after the directory of the file that links them.
func linkDirs(main string) []string {
	dirs := []string{filepath.Dir(main), "."}
	for _, v := range []string{"IPATH", "LPATH"} {
		dirs = append(dirs, strings.FieldsFunc(os.Getenv(v), func(r rune) bool { return r == ' ' || r == ':' })...)
	}
	return dirs
}
