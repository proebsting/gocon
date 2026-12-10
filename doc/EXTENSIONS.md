# Extensions: functions, keywords and types written in Go

An extension gives Icon programs functions, keywords and values of new
types that are written in Go.  It is written against one small package,
`gocon/ext`, and nothing else of gocon.

Icon's graphics is one, in a module of its own: see
[GRAPHICS.md](GRAPHICS.md).  The one that is here, `ext/extest`, does
nothing of use, and is what the tests run.

## Three uses

| Use | How |
|-----|-----|
| An Icon program that wants some Go | The program says `link name`, and `name.ext` is found as `name.u1` or `name.icn` would be. |
| An Icon system that has more than Icon (graphics) | `name.ext` is in the directory `ext` beside the commands, or in a directory of `$GOCONEXT`.  Every program then has its names as it has `write`, with no `link`. |
| A Go program that wants some Icon | The Go program has the Icon system in it (`internal/sandbox` is one such) and hands it the package: no file, no process. |

The first two differ only in where the manifest is.  A file of Icon
that can be linked by a name is linked in preference to an extension
of that name.

## What a program sees

- **Functions**, called as Icon's are.  One may fail, or generate.
  A procedure of the program with the same name takes its place, as it
  would a function of Icon.
- **`open` with a mode of its own**: an extension that has a function
  called `open(g)` is given `open(name, "g", ...)`, all its arguments.
  (No program can call a function of that name.)
- **Keywords**, of those that Icon has names for (`&window`, `&x`, ...):
  the translator knows no others.  One may be assignable.
- **Objects**: values of a type of the extension's own.  `type(x)` and
  `image(x)` are what the extension says.  A program can pass one
  around, compare it with `===`, and use it as the key of a table.
  What else it can do depends on what the object is in Go:

| If the object has | the program can |
|-------------------|-----------------|
| `Field`, `SetField` | refer to `x.name`, and assign to it |
| a field whose value is `ext.Method(...)` | call `x.name(a, b)` |
| `WriteString` | `write(x, ...)` and `writes(x, ...)` |
| `ReadLine`, `ReadString` | `read(x)` and `reads(x, n)`, which fail at `io.EOF` |
| `Close` | `close(x)` |

## Writing one

```go
package counter

import "gocon/ext"

func Package() *ext.Package {
	return &ext.Package{
		Name: "counter",
		Funcs: map[string]ext.Func{
			"Counter": func(args []ext.Value) ([]ext.Value, error) {
				n, err := ext.Int(ext.Arg(args, 0), 0)
				if err != nil {
					return nil, err // run-time error 101
				}
				return ext.One(&counter{n: n})
			},
		},
	}
}

type counter struct{ n int }

func (c *counter) Type() string  { return "counter" }
func (c *counter) Image() string { return fmt.Sprintf("counter(%d)", c.n) }
```

and, to make it a helper, a command:

```go
func main() { ext.Serve(counter.Package()) }
```

```
go build -o counter-helper ./counter/helper
./counter-helper -manifest > counter.ext
```

The manifest says what the names are and what the command is, so an
Icon system knows them without starting anything.  Put the two files
together, where programs link from or where the system has its
extensions.  `ext/extest` is a fuller example.

## Values are copied, and an extension does not call Icon

What passes between a program and an extension is a message, even when
both are in one process:

- A number, string or cset is its value.
- A list, set, table or record is **a copy**.  To change the copy
  changes nothing of the program's.
- A list that the extension made with `ext.NewList` is **shared**, the
  one exception: the program has it as a list like any other, and the
  extension reads and changes it with `Get` and `Set` while it is being
  called.  It is for what Icon gives a program as a live list, as it
  does the events that are pending for a window.
- An object is the extension's: the program has a reference to it.
  When the program has dropped it, the extension is told, and may drop
  it too.
- A procedure, co-expression or file of the program cannot be passed
  (run-time error 123).
- **An extension does not call the program.**  What happens of its own
  accord in an extension (a click, a packet, a timer) waits there until
  the program asks for it: with a function that waits, as Icon's
  `Event()` does, or one that says what is pending.  Callbacks are then
  written in Icon: `handlers[Event()]()`.

These rules are what make one extension the same in a helper and in
process.  They cost a copy where a list is passed, and there is no way
for Go code to call an Icon procedure, as a comparison for a sort would.

## How it reaches the program

| The program is run by | The extension is |
|-----------------------|------------------|
| `gocon`, `gocont`, `goconx` | a helper: a process that is started when the program first calls a function of it or uses a keyword, and ends with the program |
| Go that `goconc` wrote | the same.  The Go has the name of the extension and where its manifest was, and does not import the extension, so the program is built as any other. |
| a Go program with the Icon system in it, such as the page in a browser | in the process: a browser has no other.  `sandbox.Run.Extensions` and `interp.Link` take packages. |

A program that `gocont` keeps has the path of each manifest it linked.
If the manifest is not there when the program is run, it is looked for
by name where the system has its extensions.

The helper is spoken to through its standard input and output:
`ext/wire.go` has the form of the messages.  One thing is asked and
answered at a time.  A helper need not be written in Go.

## What is not there

- An object cannot yet say what `*x`, `!x`, `copy(x)` or a subscript
  is, and objects sort by type alone.
- Each call of a helper is a message and an answer.  Calls that have no
  result could be sent without waiting, as X sends drawing; that is not
  done, and graphics will say whether it is needed.
- `goconc` has no way to link an extension into the program it
  translates, which would spare the process.  The run-time system has
  what it would take (`rt.Use`).
- A Go program cannot yet call one procedure of an Icon program and
  have its results; it runs whole programs.
- The run-time system has one Icon program at a time in a process, so a
  Go program cannot run two at once.

## Where it is

| | |
|---|---|
| `ext/ext.go` | what an extension is written with: `Package`, `Func`, `Keyword`, `Object`, `Value` |
| `ext/wire.go`, `serve.go`, `connect.go` | the messages, the helper's end, and the Icon system's |
| `ext/list.go` | `List`, a list that an extension shares with the program |
| `ext/manifest.go` | the manifest, and where extensions are looked for |
| `rt/ext.go` | all that the run-time system has for it: the kind of value, the copying, `Use` |
| `ext/extest` | the extension that the tests use |
