# ucode

Ucode is the code of Icon's virtual machine: what `icont -c` writes, a
pair of files, `name.u1` (the code) and `name.u2` (the declarations).
icon-in-icon's translator writes the same ucode (see
[`../frontend`](../frontend/README.md)).

This package reads and writes those files, and the executable file that
`gocont` makes of a linked program.  [`goconx`](goconx/README.md), below
it, links ucode and carries it out.

Since the ucode is Icon's own, goconx can also run ucode that `icont -c`
wrote.
