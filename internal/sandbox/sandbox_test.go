package sandbox

import (
	"strings"
	"testing"

	"gocon/ext"
	"gocon/ext/extest"
	"os"
)

func run(t *testing.T, source, input string, args ...string) (string, Ended) {
	t.Helper()
	c := Check(source)
	if !c.OK {
		t.Fatalf("not translated: %v", c.Problems)
	}
	var out strings.Builder
	end := Run{U1: c.U1, U2: c.U2, Args: args, Input: input, Output: &out, Errout: &out}.Do()
	return out.String(), end
}

// TestMany has one process check and run programs one after another,
// good and bad, and each is to see nothing of those before it.
func TestMany(t *testing.T) {
	hello := "procedure main(args)\n   l := [1, 2]\n   write(\"hello \", args[1], \" \", image(l), \" \", read())\nend"
	for range 3 {
		out, end := run(t, hello, "line one\nline two\n", "there")
		if out != "hello there list_2(2) line one\n" || end.Status != 0 {
			t.Errorf("hello wrote %q and ended %+v", out, end)
		}

		c := Check("procedure main()\n   write(1 +)\nend")
		if c.OK || len(c.Problems) != 1 || c.Problems[0].Line != 2 || !strings.Contains(c.Problems[0].Message, "invalid argument") {
			t.Errorf("a syntax error gave %+v", c)
		}

		c = Check(hello)
		if !c.OK || len(c.Problems) != 1 || !c.Problems[0].Warning || !strings.Contains(c.Problems[0].Message, `"l": undeclared identifier`) {
			t.Errorf("an undeclared identifier gave %+v", c.Problems)
		}

		c = Check("procedure main()\nend\nprocedure main()\nend")
		if c.OK || len(c.Problems) == 0 {
			t.Errorf("two procedures of one name gave %+v", c)
		}

		out, end = run(t, "procedure main()\n   write(\"before\")\n   p([])\nend\nprocedure p(x)\n   return x + 1\nend", "")
		if end.Status != 2 || end.Line != 6 || end.Error != "Run-time error 102: numeric expected" ||
			!strings.Contains(end.Traceback, "p(list_1 = [])") || !strings.HasPrefix(out, "before\n\nRun-time error 102\n") {
			t.Errorf("an error ended %+v after writing %q", end, out)
		}

		out, end = run(t, "procedure main()\n   c := create (write(\"in\"), stop(\"stopped\"))\n   @c\n   write(\"not reached\")\nend", "")
		if out != "in\nstopped\n" || end.Status != 1 {
			t.Errorf("stop in a co-expression wrote %q and ended %+v", out, end)
		}

		out, end = run(t, "record r(a)\nglobal g\nprocedure main()\n   /g := 0\n   f := open(\"x\", \"w\"); write(f, \"kept\"); close(f)\n   write(read(open(\"x\")), \" \", g +:= 1, \" \", image(r(1)), \" \", &trace)\n   exit(7)\nend", "")
		if out != "kept 1 record r_1(1) 0\n" || end.Status != 7 {
			t.Errorf("files and exit wrote %q and ended %+v", out, end)
		}
	}
}

// TestExtension runs the program that tests extensions with the
// extension in this process, as a page in a browser has one.
func TestExtension(t *testing.T) {
	source, err := os.ReadFile("../../ext/extest/extest.icn")
	if err != nil {
		t.Fatal(err)
	}
	want, _ := os.ReadFile("../../ext/extest/extest.std")
	for range 2 {
		c := Check(string(source), extest.Package())
		if !c.OK || len(c.Problems) != 0 {
			t.Fatalf("not translated: %v", c.Problems)
		}
		var out strings.Builder
		end := Run{U1: c.U1, U2: c.U2, Output: &out, Errout: &out, Extensions: []*ext.Package{extest.Package()}}.Do()
		if out.String() != string(want) || end.Status != 0 {
			t.Errorf("it ended %+v and wrote\n%s", end, out.String())
		}
	}
	// and a program that follows has nothing of it
	if c := Check("procedure main()\n   Counter()\nend"); len(c.Problems) != 1 || !c.Problems[0].Warning {
		t.Errorf("without the extension: %+v", c)
	}
}
