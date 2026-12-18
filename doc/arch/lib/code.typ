// Quoting Go source in the architecture documents.
//
// Nothing here has the text of any code: what is quoted is read from the
// Go file when the document is made, at the lines that the package's
// catalog gives (doc/arch/declcat, which doc/arch/build runs first).  A
// declaration is named as the catalog names it: Proc, Proc.Once, V.  A
// name that is not in the catalog stops the document from being made,
// so that a document cannot quote, or name, what is no longer there.
//
// The document is made with the module's directory as Typst's root, so
// that "/rt/value.go" is that file.

// The catalog of the package in the directory dir, such as "rt".
#let catalog(dir) = json("/doc/arch/_build/" + dir.replace("/", "-") + ".json")

// The declaration key of the package in dir.
#let entry(dir, key) = {
  let decls = catalog(dir).decls
  assert(key in decls, message: "doc/arch: " + dir + " has no declaration " + key)
  decls.at(key)
}

// The lines from..to (from 1, both kept) of a file.
#let lines(file, span) = read("/" + file).split("\n").slice(span.at(0) - 1, span.at(1))

// lines without the tabs that all of them begin with.
#let dedent(ls) = {
  let tabs(l) = l.len() - l.trim("\t", at: start).len()
  let n = calc.min(..ls.filter(l => l.trim() != "").map(tabs))
  ls.map(l => if l.trim() == "" { "" } else { l.slice(n) })
}

// Where the lines are, under what is quoted.
#let place(file, span) = {
  let at = if span.at(0) == span.at(1) { str(span.at(0)) } else { str(span.at(0)) + "–" + str(span.at(1)) }
  align(right, text(size: 0.75em, fill: luma(110), raw(file + ":" + at)))
}

// The lines from..to of file, as Go, with where they are.
#let quote(file, span, ls: none) = {
  let ls = if ls == none { lines(file, span) } else { ls }
  block(breakable: true, width: 100%, inset: (x: 0.6em, y: 0.5em), fill: luma(246), radius: 2pt,
    raw(dedent(ls).join("\n"), lang: "go", block: true))
  v(-0.6em)
  place(file, span)
}

// The span from the doc comment, if doc is true and there is one, to the
// end of the span s.
#let with-doc(d, s, doc) = if doc and d.doc != none { (d.doc.at(0), s.at(1)) } else { s }

// A declaration, with its doc comment unless doc is false.
#let decl(dir, key, doc: true) = {
  let d = entry(dir, key)
  quote(d.file, with-doc(d, d.span, doc))
}

// The signature of a function or method, without its body.
#let sig(dir, key, doc: true) = {
  let d = entry(dir, key)
  assert("sig" in d, message: "doc/arch: " + key + " is not a function with a body")
  let s = with-doc(d, d.sig, doc)
  let ls = lines(d.file, s)
  ls.last() = ls.last().slice(0, d.sigcol - 1).trim(at: end)
  quote(d.file, s, ls: ls)
}

// The whole group, as in "const ( ... )", that a declaration is in.
#let group(dir, key) = {
  let d = entry(dir, key)
  assert("group" in d, message: "doc/arch: " + key + " is not declared in a group")
  quote(d.file, d.group)
}

// A field of a struct, or a method of an interface, with its comment.
#let field(dir, type, name, doc: true) = {
  let d = entry(dir, type)
  assert("fields" in d and name in d.fields, message: "doc/arch: " + type + " has no field " + name)
  let f = d.fields.at(name)
  quote(d.file, with-doc(f, f.span, doc))
}

// The name of a declaration, in running text: there must be one.
#let name(dir, key) = {
  let _ = entry(dir, key)
  raw(key, lang: none)
}
