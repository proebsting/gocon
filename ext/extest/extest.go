// Package extest is an extension that does nothing of use: it is what
// the tests of extensions use, and shows how one is written.
package extest

import (
	"fmt"
	"io"
	"strings"

	"gocon/ext"
)

// Package returns the extension, anew: what it keeps is its own.
func Package() *ext.Package {
	var window ext.Value // what &window is
	queue := ext.NewList("first")
	return &ext.Package{
		Name: "extest",
		Funcs: map[string]ext.Func{
			// Counter(i) is a new counter, which begins at i
			"Counter": func(args []ext.Value) ([]ext.Value, error) {
				n, err := ext.Int(ext.Arg(args, 0), 0)
				if err != nil {
					return nil, err
				}
				return ext.One(&counter{n: n})
			},
			// Echo(x) is x, as it comes back from an extension
			"Echo": func(args []ext.Value) ([]ext.Value, error) {
				return ext.One(ext.Arg(args, 0))
			},
			// Upto(i) generates 1 to i
			"Upto": func(args []ext.Value) ([]ext.Value, error) {
				n, err := ext.Int(ext.Arg(args, 0), 0)
				if err != nil {
					return nil, err
				}
				var results []ext.Value
				for i := 1; i <= n; i++ {
					results = append(results, i)
				}
				return results, nil
			},
			// Queue() is a list that the program and the extension
			// share; Enqueue(x) puts x on it, and Dequeue() takes the
			// first value from it, or fails
			"Queue": func(args []ext.Value) ([]ext.Value, error) { return ext.One(queue) },
			"Enqueue": func(args []ext.Value) ([]ext.Value, error) {
				queue.Set(append(queue.Get(), ext.Arg(args, 0)))
				return ext.One(len(queue.Get()))
			},
			"Dequeue": func(args []ext.Value) ([]ext.Value, error) {
				q := queue.Get()
				if len(q) == 0 {
					return ext.Fail()
				}
				queue.Set(q[1:])
				return ext.One(q[0])
			},
			// Point(x, y) is a record point(x, y)
			"Point": func(args []ext.Value) ([]ext.Value, error) {
				return ext.One(&ext.Record{Name: "point", Fields: []string{"x", "y"},
					Values: []ext.Value{ext.Arg(args, 0), ext.Arg(args, 1)}})
			},
		},
		Keywords: map[string]ext.Keyword{
			"window": {
				Get: func() ([]ext.Value, error) { return ext.One(window) },
				Set: func(v ext.Value) error {
					if _, ok := v.(*counter); !ok && v != nil {
						return ext.Errorf(140, v, "window expected")
					}
					window = v
					return nil
				},
			},
			"x":   {Get: func() ([]ext.Value, error) { return ext.One(17) }},
			"col": {Get: func() ([]ext.Value, error) { return ext.Fail() }},
		},
	}
}

// A counter is an object: it has a field n, a method bump(), and can be
// written to and read as a file can, and closed.
type counter struct {
	n       int
	written strings.Builder
	closed  bool
}

func (c *counter) Type() string { return "counter" }

func (c *counter) Image() string { return fmt.Sprintf("counter(%d)", c.n) }

func (c *counter) Field(name string) (ext.Value, bool) {
	switch name {
	case "n":
		return c.n, true
	case "bump":
		return ext.Method("bump", func(args []ext.Value) ([]ext.Value, error) {
			by, err := ext.Int(ext.Arg(args, 0), 1)
			if err != nil {
				return nil, err
			}
			c.n += by
			return ext.One(c.n)
		}), true
	case "self":
		return c, true
	}
	return nil, false
}

func (c *counter) SetField(name string, v ext.Value) error {
	if name != "n" {
		return ext.Errorf(207, c, "invalid field name")
	}
	n, err := ext.Int(v, 0)
	c.n = n
	return err
}

func (c *counter) WriteString(s string) error {
	if c.closed {
		return ext.Errorf(213, c, "attempt to write to closed counter")
	}
	c.written.WriteString(s)
	return nil
}

// (what is read is what was written)
func (c *counter) ReadLine() (string, error) {
	s := c.written.String()
	if s == "" {
		return "", io.EOF
	}
	line, rest, _ := strings.Cut(s, "\n")
	c.written.Reset()
	c.written.WriteString(rest)
	return line, nil
}

func (c *counter) ReadString(n int) (string, error) {
	s := c.written.String()
	if s == "" {
		return "", io.EOF
	}
	n = min(n, len(s))
	c.written.Reset()
	c.written.WriteString(s[n:])
	return s[:n], nil
}

func (c *counter) Close() error {
	c.closed = true
	return nil
}
