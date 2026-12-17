# The front end

gocon has no parser of its own.  Every runner starts from what
icon-in-icon's translator writes: the decorated syntax tree, ucode, or
the intermediate representation (IR).  icon-in-icon began as the front
end of Jcon, and is an Icon program.

| Package | What it is |
|---|---|
| `itran` | icon-in-icon's translator, translated to Go by goconc (generated: do not edit) |
| `front` | runs the translator on a file and gives back the tree or the ucode, and those of what the file links |
| `ast` | the decorated syntax tree, read from its JSON |

## The translator inside every command

`itran` is in every command, so gocon needs nothing but Go: the
translator runs inside the process that wants a file translated, with
the source and what it writes in memory (`rt.Embed`).  It is only the
part of icon-in-icon's translator that gocon uses, about 5,500 lines:
what parses and analyzes a program and writes it as a tree or as ucode.
What makes the IR is left out; the runners of [`../ir`](../ir/README.md)
take the IR from icon-in-icon's `iconf -fd -i`.

It need not run inside: `$ITRAN` names a command to run as the
translator in a process of its own, and `$ICONF` names an `iconf` to run
for the tree.

## Keeping it up to date

`itran/itran.go` must always be what icon-in-icon's current sources
make.  When they change:

1. run `make` in icon-in-icon (beside gocon), then `itran/regen` until a
   run changes nothing (three runs, if what the translator writes has
   changed, since each is made by the one before);
2. run `../ir/seq/testdata/regen`, for the IR of the tests;
3. run `go test ./...`, and commit.

The translator is needed to make itself again.  So `itran` also has it
as ucode (`itran.u1`, `itran.u2`), which goconx can run: if `itran.go` is
lost or wrong, `ITRAN="/dir/goconx /dir/itran.u1" itran/regen` makes it
again (see `itran/regen`).  With an `iconf`, `ICONF=... itran/regen`
does too.

`itran` is under Jcon's licence (`itran/COPYRIGHT`).
