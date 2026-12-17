# The runners of the syntax tree

These read the decorated syntax tree that icon-in-icon's translator
writes (see [`../frontend`](../frontend/README.md)): each node of the
program, with what the translator's analysis found, such as whether an
expression may be resumed and whether its value or its variable is
wanted.

| Runner | What it is |
|---|---|
| [`goconc`](goconc/README.md) | gocon's compiler: it translates the tree to Go |
| [`walk`](walk/README.md) | an interpreter of the tree, written to be read |
| [`fastwalk`](fastwalk/README.md) | walk, made fast |

The tree is the program much as it was written, so these are the
runners that are closest to the source: goconc's Go has the shape of the
Icon, and walk is a reference for what each expression means.  They
share only the reading of the tree (`../frontend/ast`), and `rt`.

walk and fastwalk were made to compare interpreting the tree with
interpreting ucode (goconx) and the IR (seq): see "Two interpreters of
the syntax tree" in [`doc/FINDINGS.md`](../../doc/FINDINGS.md).
