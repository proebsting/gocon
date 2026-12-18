// Declcat writes a catalog of the declarations of Go packages, for the
// architecture documents (doc/arch), which quote the source through it:
//
//	declcat -o dir pkgdir ...
//
// Each pkgdir is a directory of the module, relative to its root, which
// is where declcat is run.  The catalog of a package is dir/name.json,
// where name is pkgdir with "/" made "-".  It has, for each declaration
// of the package's files (but its tests), where it is: the file, and the
// first and last lines of the declaration and of its doc comment.
//
// A declaration is known by its name: a function, type, constant or
// variable by its own (Proc), a method by its receiver's type and its
// name (Proc.Once).  A declaration made in more than one file (one for
// each system, by build constraints) is known by its name in the first
// file, in the order of their names, and in each by name@file as well.
// The functions called init, of which there may be several, are left
// out.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// A Span is the first and last lines of something in a file, from 1.
type Span [2]int

// A Decl is where a declaration is.
type Decl struct {
	Kind string `json:"kind"` // func, method, type, const or var
	File string `json:"file"` // relative to the module's root
	Span Span   `json:"span"` // the declaration, without its doc comment
	Doc  *Span  `json:"doc"`  // its doc comment, if it has one

	// A function or method: its signature, up to the line of the "{"
	// that begins its body, and the column of that "{" (in bytes, from 1).
	Sig    *Span `json:"sig,omitempty"`
	SigCol int   `json:"sigcol,omitempty"`

	// A constant, variable or type declared in a group, as in
	// "const ( ... )": the whole group, with the group's doc comment.
	Group *Span `json:"group,omitempty"`

	// A struct: its fields; an interface: its methods.
	Fields map[string]Field `json:"fields,omitempty"`
}

// A Field is where a field of a struct, or a method of an interface, is.
type Field struct {
	Span Span  `json:"span"`
	Doc  *Span `json:"doc"`
}

// A Catalog is the declarations of a package.
type Catalog struct {
	Package string          `json:"package"`
	Dir     string          `json:"dir"`
	Decls   map[string]Decl `json:"decls"`
}

func main() {
	out := flag.String("o", ".", "the directory to write the catalogs in")
	flag.Parse()
	if flag.NArg() == 0 {
		fmt.Fprintln(os.Stderr, "usage: declcat -o dir pkgdir ...")
		os.Exit(2)
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		fail(err)
	}
	for _, dir := range flag.Args() {
		c, err := catalog(filepath.ToSlash(filepath.Clean(dir)))
		if err != nil {
			fail(err)
		}
		data, err := json.MarshalIndent(c, "", "  ")
		if err != nil {
			fail(err)
		}
		name := strings.ReplaceAll(c.Dir, "/", "-") + ".json"
		if err := os.WriteFile(filepath.Join(*out, name), append(data, '\n'), 0o644); err != nil {
			fail(err)
		}
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "declcat:", err)
	os.Exit(1)
}

// catalog makes the catalog of the package in dir.
func catalog(dir string) (*Catalog, error) {
	names, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		return nil, err
	}
	slices.Sort(names)
	c := &Catalog{Dir: dir, Decls: map[string]Decl{}}
	fset := token.NewFileSet()
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, parser.ParseComments)
		if err != nil {
			return nil, err
		}
		if c.Package == "" {
			c.Package = f.Name.Name
		}
		file := filepath.ToSlash(name)
		for _, d := range f.Decls {
			for key, decl := range declsOf(fset, file, d) {
				c.add(key, decl)
			}
		}
	}
	if c.Package == "" {
		return nil, fmt.Errorf("%s: no Go files", dir)
	}
	return c, nil
}

// add adds the declaration decl, called key.  If there is already one
// of that name, from another file, each is known by name@file as well.
func (c *Catalog) add(key string, decl Decl) {
	first, ok := c.Decls[key]
	if !ok {
		c.Decls[key] = decl
		return
	}
	c.Decls[key+"@"+filepath.Base(first.File)] = first
	c.Decls[key+"@"+filepath.Base(decl.File)] = decl
}

// declsOf returns the declarations that d makes, by name.
func declsOf(fset *token.FileSet, file string, d ast.Decl) map[string]Decl {
	span := func(from, to token.Pos) Span { return Span{fset.Position(from).Line, fset.Position(to).Line} }
	doc := func(g *ast.CommentGroup) *Span {
		if g == nil {
			return nil
		}
		s := span(g.Pos(), g.End())
		return &s
	}
	out := map[string]Decl{}
	switch d := d.(type) {
	case *ast.FuncDecl:
		if d.Recv == nil && d.Name.Name == "init" {
			break
		}
		decl := Decl{Kind: "func", File: file, Span: span(d.Pos(), d.End()), Doc: doc(d.Doc)}
		if d.Body != nil {
			sig := span(d.Pos(), d.Body.Lbrace)
			decl.Sig, decl.SigCol = &sig, fset.Position(d.Body.Lbrace).Column
		}
		key := d.Name.Name
		if d.Recv != nil && len(d.Recv.List) > 0 {
			decl.Kind = "method"
			key = receiver(d.Recv.List[0].Type) + "." + key
		}
		out[key] = decl

	case *ast.GenDecl:
		if d.Tok == token.IMPORT {
			break
		}
		grouped := d.Lparen.IsValid()
		for _, s := range d.Specs {
			decl := Decl{Kind: d.Tok.String(), File: file}
			if grouped {
				decl.Span, decl.Doc = span(s.Pos(), s.End()), doc(specDoc(s))
				g := span(d.Pos(), d.End())
				if d.Doc != nil {
					g[0] = fset.Position(d.Doc.Pos()).Line
				}
				decl.Group = &g
			} else {
				decl.Span, decl.Doc = span(d.Pos(), d.End()), doc(d.Doc)
			}
			switch s := s.(type) {
			case *ast.TypeSpec:
				decl.Fields = fieldsOf(s.Type, span, doc)
				out[s.Name.Name] = decl
			case *ast.ValueSpec:
				for _, n := range s.Names {
					if n.Name != "_" {
						out[n.Name] = decl
					}
				}
			}
		}
	}
	return out
}

// specDoc returns the doc comment of a spec of a group.
func specDoc(s ast.Spec) *ast.CommentGroup {
	switch s := s.(type) {
	case *ast.TypeSpec:
		return s.Doc
	case *ast.ValueSpec:
		return s.Doc
	}
	return nil
}

// fieldsOf returns the fields of a struct, or the methods of an
// interface, by name; an embedded one is known by its type's name.
func fieldsOf(t ast.Expr, span func(from, to token.Pos) Span, doc func(*ast.CommentGroup) *Span) map[string]Field {
	var list *ast.FieldList
	switch t := t.(type) {
	case *ast.StructType:
		list = t.Fields
	case *ast.InterfaceType:
		list = t.Methods
	}
	if list == nil || len(list.List) == 0 {
		return nil
	}
	out := map[string]Field{}
	for _, f := range list.List {
		field := Field{Span: span(f.Pos(), f.End()), Doc: doc(f.Doc)}
		if len(f.Names) == 0 {
			out[receiver(f.Type)] = field
		}
		for _, n := range f.Names {
			if n.Name != "_" {
				out[n.Name] = field
			}
		}
	}
	return out
}

// receiver returns the name of the type of a receiver, or of an embedded
// field: T of T, *T, T[P] and pkg.T.
func receiver(t ast.Expr) string {
	switch t := t.(type) {
	case *ast.StarExpr:
		return receiver(t.X)
	case *ast.IndexExpr:
		return receiver(t.X)
	case *ast.IndexListExpr:
		return receiver(t.X)
	case *ast.SelectorExpr:
		return t.Sel.Name
	case *ast.Ident:
		return t.Name
	}
	return "?"
}
