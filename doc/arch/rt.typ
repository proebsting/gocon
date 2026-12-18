#import "lib/code.typ": decl, sig, group, field, name

#set document(title: "gocon: the run-time system")
#set page(paper: "us-letter", margin: 1in, numbering: "1")
#set text(size: 10.5pt)
#set heading(numbering: "1.")
#show raw: set text(size: 0.85em)
#set raw(tab-size: 4)

#let rt(key) = name("rt", key)

= The run-time system

Package `rt` is what every way of running a program shares: the values
of Icon, its operations and functions, and the machinery of calls,
scanning, errors and co-expressions.  The seven runners differ in how
they evaluate expressions; all of them call `rt` to do what an
expression does.

== Values

A value is a #rt("V"): a kind, and the value in the form its kind has.

#decl("rt", "V")
#group("rt", "kNull")

A variable is a value too, of the kind `kVar`: what an assignment
assigns to.  #rt("Deref") gives its value, and #rt("Assign") changes it.

#decl("rt", "Var")
#sig("rt", "Deref")
#sig("rt", "Assign")

== Strings

A string is its characters and length in the #rt("V").  Concatenation
appends in place where it can.

#decl("rt", "catBuf")
#sig("rt", "cat")

== Structures

#decl("rt", "List")
#decl("rt", "Table")
#decl("rt", "Set")
#decl("rt", "RecordType")
#decl("rt", "Record")

== Procedures and functions

A procedure, function or record constructor, as a value, is a
#rt("Proc").  Its results are a sequence; one that has at most one result
also has it directly.

#decl("rt", "Proc")
#sig("rt", "Proc.Results")
#sig("rt", "Proc.Single")
#sig("rt", "Proc.Once")
#sig("rt", "Proc.Stepper")

The functions are made by #rt("function") and #rt("function1"):

#decl("rt", "function")
#decl("rt", "function1")

== Generators

A generator gives its results to a function that it calls with each,
which says whether it wants more: an `iter.Seq`.

#decl("rt", "Upto")

== Scanning

#decl("rt", "ScanEnv")
#sig("rt", "Scan")
#decl("rt", "Tab")

== Calls and errors

A translated procedure begins and ends each call so; the run-time system
keeps the calls for tracing, tracebacks and `display`.

#sig("rt", "Begin")
#decl("rt", "Activation")
#decl("rt", "Error")
#sig("rt", "Run")

== Co-expressions

#decl("rt", "Coexp")
#sig("rt", "Create")
#sig("rt", "Transmit")

== Files

#decl("rt", "File")

== Extensions

#sig("rt", "Use")
