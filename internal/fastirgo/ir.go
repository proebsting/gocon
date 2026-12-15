package fastirgo

import (
	"encoding/json"
	"fmt"
	"os"
	"unicode/utf8"
)

// The IR as JSON: see ir.icn and ir_json.icn in icon-in-icon's tran directory.
// One struct has the fields of all the instructions; each has some of
// them.  (These are package seq's.)
type (
	jDoc struct {
		Format       string
		Revision     int
		Declarations []jDecl
	}
	jDecl struct {
		Type       string
		Name       string
		NameList   []string // Global
		FieldList  []string // Record
		ParamList  []string
		Accumulate *int
		LocalList  []string
		StaticList []string
		CodeList   []jChunk
		CodeStart  *jLabel
		Suspends   json.RawMessage // not null if the procedure may suspend
	}
	jChunk struct {
		Label    jLabel
		InsnList []jInsn
	}
	jLabel struct{ Value string }
	jTmp   struct{ Name string }
	jID    struct{ ID string }
	jCoord struct {
		File string
		Line int
	}
	jFn struct { // a Tmp for a Call, an Operator for an OpFunction
		Type  string
		Name  string
		Arity int
		Rval  *string
	}
	jJoin struct {
		ID           string
		SuccessLabel jLabel
	}
	jInsn struct {
		Type                                   string
		Coord                                  *jCoord
		Lhs                                    *jTmp
		Name                                   string
		Val                                    json.RawMessage
		FailLabel                              *jLabel
		Site                                   *jID
		Fn                                     *jFn
		ArgList, ValueList                     []jTmp
		TargetLabel, StartLabel, CoexpLabel    *jLabel
		ResumeLabel, ThenLabel, ElseLabel      *jLabel
		Join                                   *jJoin
		Flag                                   *jID
		SiteList, JoinList                     []jID
		Expr, Value, Rhs, Target, Subject, Pos *jTmp
		Field                                  string
		Rval                                   *string // of a Var: its value will do
	}
)

// read reads the IR of a file.
func read(file string) (jDoc, error) {
	var d jDoc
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

// literalBytes returns the string or cset of a literal, whose characters are
// written in JSON as Unicode's first 256.
func literalBytes(raw json.RawMessage) string {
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
