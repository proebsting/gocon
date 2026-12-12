// Package ext is how Go code gives an Icon system new functions,
// keywords and types of value, and it is all that such code needs of
// gocon.
//
// An extension is a Package: functions by name, keywords by name.  It
// is written once, and reaches an Icon program in one of two ways,
// which the program cannot tell apart:
//
//   - as a helper: a command of its own, whose main calls Serve.  The
//     Icon system starts it when a program first uses one of its names,
//     and speaks to it through a pipe (Connect).  A file name.ext, which
//     the helper itself writes (Serve, with the argument -manifest), says
//     what the names are and what the command is.
//   - linked in: the Go program that has the Icon system in it hands the
//     Package to the run-time system (rt.Use).  A page in a browser has
//     no processes, and so has its extensions this way.
//
// So that the two are the same to the program, what passes between an
// Icon program and an extension is a message, even when no pipe is
// there.  Values are copied: a list that a function is given is a copy
// of the program's list, and to change it changes nothing of the
// program's.  A value that the extension keeps for itself, such as a
// window, is an Object: the program has it as a value of a type of its
// own, which it can pass around, compare and hand back, and nothing
// else.  And an extension does not call the Icon program.
package ext

import (
	"fmt"
	"math/big"
)

// A Value is an Icon value, as a Go value:
//
//	null                  nil
//	integer               int, or *big.Int if it does not fit one
//	real                  float64
//	string                string (its bytes are the characters)
//	cset                  Cset
//	list                  []Value
//	set                   Set
//	table                 *Table
//	record                *Record
//	a list that is shared *List
//	a value of an         Object
//	extension's own
//
// Procedures, co-expressions and files of the Icon program cannot be
// given to an extension: to pass one is a run-time error.
type Value = any

// A Cset is a cset: its members, in order.
type Cset string

// A Set is a set: its members, in no order.
type Set []Value

// A Table is a table: its default value, and its keys with their values.
type Table struct {
	Default Value
	Keys    []Value
	Values  []Value
}

// A Record is a record: the name of its type, and its fields.  One that
// an extension returns is of the program's record type of that name, if
// the program declares one with those fields, and otherwise of a type
// that is made for it.
type Record struct {
	Name   string
	Fields []string
	Values []Value
}

// An Object is a value of an extension's own: the Icon program has it,
// and can do nothing with it but pass it on.  Type is what type(x)
// gives, and Image what image(x) does.
//
// An Object must be a pointer.  Two values of the program are the same
// (===) if they are the same pointer.
//
// An Object may also be any of Fielder, Writer, Reader and Closer.
type Object interface {
	Type() string
	Image() string
}

// A Fielder has fields: x.name is Field(name), and is an error if that
// is false; x.name := v is SetField(name, v).  A field may be a method:
// see Method.
type Fielder interface {
	Field(name string) (Value, bool)
	SetField(name string, v Value) error
}

// A Writer can be written to, as a file can: write(x, s) and writes(x, s).
type Writer interface {
	WriteString(s string) error
}

// A Reader can be read, as a file can.  ReadLine is read(x): a line
// without its end.  ReadString is reads(x, n): up to n characters.
// Each returns io.EOF at the end, which read and reads fail at, and any
// other error is a run-time error.
type Reader interface {
	ReadLine() (string, error)
	ReadString(n int) (string, error)
}

// A Closer is told of close(x).
type Closer interface {
	Close() error
}

// A Func is a function.  It is given its arguments, as many as the
// program gave it, and returns its results: none if it fails, one as a
// rule, and more if it generates, in which case the program is given
// them one after another as it asks.
type Func func(args []Value) ([]Value, error)

// One is the result of a function that has one, and Fail that of one
// that fails.
func One(v Value) ([]Value, error) { return []Value{v}, nil }
func Fail() ([]Value, error)       { return nil, nil }

// A Keyword is a keyword.  Get gives its value, as a function gives its
// results: none is failure.  Set, if it is not nil, makes the keyword a
// variable that can be assigned, and Get of such a keyword must not
// fail.
//
// The keyword must be one that Icon has: the translator knows no
// others.
type Keyword struct {
	Get func() ([]Value, error)
	Set func(Value) error
}

// A Package is an extension.  Features are what it adds to &features,
// as "graphics": a program that has it is translated with the symbol
// that the preprocessor defines for each, as _GRAPHICS.
type Package struct {
	Name     string
	Funcs    map[string]Func
	Keywords map[string]Keyword
	Features []string
}

// An Error is a run-time error of Icon, which a function or an Object
// returns to end the program with it (or to fail, if the program has
// set &error).  Number is the number Icon gives the error, as 101 for
// "integer expected", and Offending the value the message shows.
//
// An error that is not an *Error is run-time error 1000, with the text
// of the error.
type Error struct {
	Number    int
	Message   string
	Offending Value
	HasValue  bool // Offending is to be shown (it may be null)
}

func (e *Error) Error() string { return fmt.Sprintf("run-time error %d: %s", e.Number, e.Message) }

// Errorf returns the run-time error with the number and message, for
// the offending value v.
func Errorf(number int, v Value, format string, args ...any) error {
	return &Error{Number: number, Message: fmt.Sprintf(format, args...), Offending: v, HasValue: true}
}

// ---- help for the arguments of a function

// Arg returns args[i], or nil if there are not that many.
func Arg(args []Value, i int) Value {
	if i < len(args) {
		return args[i]
	}
	return nil
}

// Int returns v as an integer, as Icon converts one: a real that has no
// fraction, or a string that is a number, will do.  A null v is dflt.
// It is run-time error 101 otherwise.
func Int(v Value, dflt int) (int, error) {
	switch x := v.(type) {
	case nil:
		return dflt, nil
	case int:
		return x, nil
	case float64:
		if x == float64(int(x)) {
			return int(x), nil
		}
	case string:
		var n int
		var rest string
		if k, _ := fmt.Sscanf(x, "%d%s", &n, &rest); k == 1 {
			return n, nil
		}
	}
	return 0, Errorf(101, v, "integer expected or out of range")
}

// Float returns v as a real, as Icon converts one.  A null v is dflt.
// It is run-time error 102 otherwise.
func Float(v Value, dflt float64) (float64, error) {
	switch x := v.(type) {
	case nil:
		return dflt, nil
	case int:
		return float64(x), nil
	case float64:
		return x, nil
	case *big.Int:
		f, _ := new(big.Float).SetInt(x).Float64()
		return f, nil
	case string:
		var f float64
		var rest string
		if k, _ := fmt.Sscanf(x, "%g%s", &f, &rest); k == 1 {
			return f, nil
		}
	}
	return 0, Errorf(102, v, "numeric expected")
}

// String returns v as a string, as Icon converts one: a number or a
// cset will do.  A null v is dflt.  It is run-time error 103 otherwise.
func String(v Value, dflt string) (string, error) {
	switch x := v.(type) {
	case nil:
		return dflt, nil
	case string:
		return x, nil
	case Cset:
		return string(x), nil
	case int:
		return fmt.Sprint(x), nil
	case *big.Int:
		return x.String(), nil
	case float64:
		return RealImage(x), nil
	}
	return "", Errorf(103, v, "string expected")
}

// RealImage returns a real as Icon writes it.
func RealImage(f float64) string {
	s := fmt.Sprintf("%.15g", f)
	for _, c := range s {
		if c == '.' || c == 'e' || c == 'n' || c == 'I' {
			return s
		}
	}
	return s + ".0"
}

// Method returns a field's value that is a method: what the program
// gets for x.name, where x.name(a, b) is to call f(a, b).
//
// (It is an Object whose type is "procedure" and that the run-time
// system knows how to call.)
func Method(name string, f Func) Value { return &method{name, f} }

type method struct {
	name string
	f    Func
}

func (m *method) Type() string  { return "procedure" }
func (m *method) Image() string { return "function " + m.name }

// Callable returns the function of a value that Method made.
func Callable(v Value) (Func, bool) {
	m, ok := v.(*method)
	if !ok {
		return nil, false
	}
	return m.f, true
}
