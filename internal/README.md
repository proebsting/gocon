# The ways gocon runs a program

gocon has seven ways to run an Icon program.  Two are what gocon is:
goconc, which translates a program to Go, and goconx, which interprets
ucode as Icon's own interpreter does.  The other five are experiments,
kept to compare ways of implementing Icon; they are not in the
distribution.

All seven share one run-time system, `rt` (at the top of the module,
since translated programs import it): Icon's values, operators,
functions, keywords, errors, co-expressions, files and extensions.  What
differs is how each carries out the control of Icon, above all
goal-directed evaluation: how a generator gives its results, and how the
code that fails gets back to it.

The runners are grouped by what they read, which is what they share:

| Directory | What is in it |
|---|---|
| [`frontend`](frontend/README.md) | icon-in-icon's translator, as Go, and the packages that get and read what it writes |
| [`tree`](tree/README.md) | the runners that read the decorated syntax tree: goconc, walk, fastwalk |
| [`ucode`](ucode/README.md) | ucode, the code of Icon's virtual machine, and goconx, which runs it |
| [`ir`](ir/README.md) | icon-in-icon's intermediate representation (IR), and the runners that read it: seq, irgo, fastirgo |

The rest are helpers: `getopt` (the commands' options), `icontests`
(the test programs of icon-tests, for the Go tests), `sandbox` (programs
translated and run in memory, many in one process) and `webworker` (the
page in a browser).

## The seven compared

| Runner | Reads | Runs it by | Goal-directed evaluation is | For | Time, as a multiple of icont's |
|---|---|---|---|---|--:|
| [goconc](tree/goconc/README.md) | tree | translating to Go | Go's own control: a generator is a Go loop, failure leaves an `if`, backtracking is the nesting of loops | gocon's compiler | 0.37 |
| [goconx](ucode/goconx/README.md) | ucode | interpreting | Icon's virtual machine: expression and generator frames on a stack, no recursion | gocon's interpreter, and the page in a browser | 1.7 |
| [walk](tree/walk/README.md) | tree | interpreting | every expression calls a function, yield, with each result; the nesting of Go calls is the order of backtracking | a reference, written to be read | 5.1 |
| [fastwalk](tree/fastwalk/README.md) | tree | interpreting | as walk, with most of the closures gone | an experiment in speed | 2.4 |
| [seq](ir/seq/README.md) | IR | interpreting | as walk, but over the IR: the interpreter calls itself for the code that uses each result | an experiment: Jcon's design in Go | 1.2 |
| [irgo](ir/irgo/README.md) | IR | translating to Go | seq's, compiled: its loop with the decoding gone | a reference, written to be read | 1.4 |
| [fastirgo](ir/fastirgo/README.md) | IR | translating to Go | closures: the code that uses a generator's results is a Go function that the generator calls | an experiment in speed | 0.63 |

The times are the medians of the 12 programs of icon-tests' performance
suite in [`doc/TIMINGS.md`](../doc/TIMINGS.md), which has each program's
time and what each time includes; below 1 is faster than icont.
`bench/seq` takes them again.  [`doc/FINDINGS.md`](../doc/FINDINGS.md)
has what was measured and learned on the way, runner by runner.

All seven are tested with the programs of icon-tests (`go test ./...`),
and each names in its tests the programs it is known to get wrong, and
why.
