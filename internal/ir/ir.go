// Package ir reads icon-in-icon's intermediate representation (IR), as
// "iconf -fd -i" writes it in JSON, for the three runners below it: seq,
// which interprets it, and irgo and fastirgo, which compile it to Go.  See
// README.md.
package ir

import (
	"encoding/json"
	"fmt"
	"os"
	"unicode/utf8"
)

// The IR as JSON: see ir.icn and ir_json.icn in icon-in-icon's tran
// directory.  One struct has the fields of all the instructions; each has
// some of them.
type (
	Doc struct {
		Format       string
		Revision     int
		Declarations []Decl
	}
	Decl struct {
		Type       string
		Name       string
		NameList   []string // Global
		FieldList  []string // Record
		ParamList  []string
		Accumulate *int
		LocalList  []string
		StaticList []string
		CodeList   []Chunk
		CodeStart  *Label
		Suspends   json.RawMessage // not null if the procedure may suspend
	}
	Chunk struct {
		Label    Label
		InsnList []Insn
	}
	Label struct{ Value string }
	Tmp   struct{ Name string }
	ID    struct{ ID string }
	Coord struct {
		File string
		Line int
	}
	Fn struct { // a Tmp for a Call, an Operator for an OpFunction
		Type  string
		Name  string
		Arity int
		Rval  *string
	}
	Join struct {
		ID           string
		SuccessLabel Label
	}
	Insn struct {
		Type                                   string
		Coord                                  *Coord
		Lhs                                    *Tmp
		Name                                   string
		Val                                    json.RawMessage
		FailLabel                              *Label
		Site                                   *ID
		Fn                                     *Fn
		ArgList, ValueList                     []Tmp
		TargetLabel, StartLabel, CoexpLabel    *Label
		ResumeLabel, ThenLabel, ElseLabel      *Label
		Join                                   *Join
		Flag                                   *ID
		SiteList, JoinList                     []ID
		Expr, Value, Rhs, Target, Subject, Pos *Tmp
		Field                                  string
		Rval                                   *string // of a Var: its value will do
	}
)

// Read reads the IR of a file.
func Read(file string) (Doc, error) {
	var d Doc
	data, err := os.ReadFile(file)
	if err != nil {
		return d, err
	}
	if err := json.Unmarshal(data, &d); err != nil {
		return d, fmt.Errorf("%s: %v", file, err)
	}
	if d.Format != "icon-ir" {
		return d, fmt.Errorf("%s: not icon-in-icon's IR", file)
	}
	if d.Revision < 1 { // which added rval and suspends
		return d, fmt.Errorf("%s: written by an iconf older than revision 1 of the IR", file)
	}
	return d, nil
}

// LiteralBytes returns the string or cset of a literal, whose characters are
// written in JSON as Unicode's first 256.
func LiteralBytes(raw json.RawMessage) string {
	var s string
	json.Unmarshal(raw, &s)
	if utf8.ValidString(s) {
		b := make([]byte, 0, len(s))
		for _, r := range s {
			b = append(b, byte(r))
		}
		return string(b)
	}
	return s
}
