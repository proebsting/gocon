# Architecture documents

Overviews of gocon's parts, written in [Typst](https://typst.app), that
quote the Go source.  So far there is one, of the run-time system
(`rt.typ`).

    doc/arch/build

makes them, as PDFs in `doc/arch/_build`.  `go test ./doc/arch` does the
same, if `typst` is installed.

## How code is quoted

A document never has code in it.  It names a declaration, and the code
is read from the Go file when the document is made:

- `declcat` (this directory's `declcat/main.go`) reads a package with
  `go/ast` and writes a catalog of its declarations as JSON: for each,
  the file and the lines of the declaration, of its doc comment, of a
  function's signature, of the group it is in, and of each field of a
  struct.  `build` writes the catalogs first, each time.
- `lib/code.typ` looks a name up in the catalog and quotes those lines:
  `decl` (a declaration: of a function or method, only its signature,
  unless `body: true`), `group` (a `const ( ... )`), `field` (a field of
  a struct), and `name` (a name in running text).  A name that is not in the catalog stops the document
  from being made.

So what is quoted is always the code as it is, and a declaration that is
renamed or removed breaks the build, not the document.  Only whole
declarations are quoted, never lines within one, since those could no
longer be what the text says of them without anything noticing.
