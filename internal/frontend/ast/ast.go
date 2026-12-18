// Package ast reads the decorated syntax tree that "iconf -A" writes.
//
// The format is defined by icon-in-icon: tran/icon-ast.schema.json is its
// schema and the header of tran/ast_sem.icn describes the semantic members.
// One Node type serves for every kind of node; a member that a kind of
// node does not have is nil or empty.
//
// An expression that is left out, as in f(x,), [,], x[], {} or a bare
// return, is a node of the type "Empty", which produces the null value.
// A nil expression is a clause that is not there: the else of an if, the
// body of a loop, the default of a case, the by of a to, the initial
// clause.  doc/ast.md of icon-in-icon has the history of the versions.
package ast

import (
	"encoding/json"
	"fmt"
)

// Version is the version of the format that this package reads.
const Version = 2

type File struct {
	Format       string  `json:"format"`
	Version      int     `json:"version"`
	Revision     int     `json:"revision"`
	SourceFile   string  `json:"source_file"`
	Declarations []*Node `json:"declarations"`

	// Sources has the text of the source files by name, as the
	// coordinates name them, if it is known.  It is not part of the
	// document.
	Sources map[string][]byte `json:"-"`

	// Extensions has the extensions that the program uses: see
	// front.Tree.  It is not part of the document.
	Extensions []Extension `json:"-"`

	// Features has what the extensions of the Icon system add to
	// &features (see ext.Package), which the program has whether or not
	// it uses them.  It is not part of the document either.
	Features []string `json:"-"`
	// Profile is whether the program is to be profiled when it runs
	// (goconc -p).  It is not part of the document either.
	Profile bool `json:"-"`
}

// An Extension is an extension that a program uses (see package ext):
// its name, the path of its manifest, the functions of it that the
// program uses, which are global variables of the tree, and its
// keywords, with whether each can be assigned.
type Extension struct {
	Name     string
	Manifest string
	Funcs    []string
	Keywords map[string]bool
}

type Coord struct {
	File   string `json:"file"`
	Line   int    `json:"line"`
	Column int    `json:"column"`
}

func (c *Coord) String() string {
	if c == nil {
		return "?"
	}
	return fmt.Sprintf("%s:%d:%d", c.File, c.Line, c.Column)
}

// Ref is a reference to another node of the tree.
type Ref struct {
	ID int `json:"node_id"`
}

// Sem is the semantic decoration of a node: the seven members that every
// expression has, and those of the particular kinds of node.
type Sem struct {
	UsedAs      string   `json:"used_as"`
	Boundedness string   `json:"boundedness"`
	Needs       string   `json:"needs"`
	Results     string   `json:"results"`
	Yields      string   `json:"yields"`
	Reachable   string   `json:"reachable"`
	Escapes     []string `json:"escapes"`

	// an identifier
	Scope       string `json:"scope"`
	GlobalKind  string `json:"global_kind"`
	Declaration *Ref   `json:"declaration"`

	// a loop
	Breaks []Ref `json:"breaks"`

	// break and next
	TargetLoop *Ref `json:"target_loop"`

	// a scanning expression, a loop, break, next, return and fail
	EnclosingScan *Ref `json:"enclosing_scan"`

	Within string `json:"within"`
}

type Node struct {
	Type  string `json:"type"`
	ID    int    `json:"node_id"`
	Coord *Coord `json:"coord"`
	Sem   *Sem   `json:"semantics"`

	Name       string          `json:"id"`   // Ident, Key
	Op         string          `json:"op"`   // Binop, Unop, Scan, Sectionop
	Int        json.RawMessage `json:"int"`  // Intlit
	Real       json.RawMessage `json:"real"` // Reallit
	Str        string          `json:"str"`  // Stringlit, Csetlit
	SourceText string          `json:"source_text"`

	Expr     *Node `json:"expr"`
	Body     *Node `json:"body"`
	Left     *Node `json:"left"`
	Right    *Node `json:"right"`
	Operand  *Node `json:"operand"`
	Fn       *Node `json:"fn"`
	Args     *Node `json:"args"`
	ThenExpr *Node `json:"thenexpr"`
	ElseExpr *Node `json:"elseexpr"`
	FromExpr *Node `json:"fromexpr"`
	ToExpr   *Node `json:"toexpr"`
	ByExpr   *Node `json:"byexpr"`
	Limit    *Node `json:"limit"`
	Dflt     *Node `json:"dflt"`
	Val      *Node `json:"val"`
	Field    *Node `json:"field"` // Field: the name after the dot; not an expression

	// declarations
	Ident      *Node           `json:"ident"`
	Accumulate json.RawMessage `json:"accumulate"` // ProcDecl: not null if the last parameter is name[]
	EndCoord   *Coord          `json:"endcoord"`   // ProcDecl: where "end" is
	Code       *Node           `json:"code"`
	Init       *Node           `json:"init"`
	ParamList  []*Node         `json:"paramList"`
	LocalsList []*Node         `json:"localsList"`
	IdList     []*Node         `json:"idList"`
	NexprList  []*Node         `json:"nexprList"`

	LinkFiles []string `json:"linkfileList"` // Link

	ExprList   []*Node `json:"exprList"`
	EList      []*Node `json:"eList"`
	ClauseList []*Node `json:"clauseList"`
}

// Parse reads a document and refuses one whose format or version it does
// not know.  A later revision is accepted: its additions are ignored.
func Parse(data []byte) (*File, error) {
	var f File
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, err
	}
	if f.Format != "icon-ast" {
		return nil, fmt.Errorf("not a icon-ast document (format %q)", f.Format)
	}
	if f.Version != Version {
		return nil, fmt.Errorf("icon-ast version %d is not supported (want %d)", f.Version, Version)
	}
	return &f, nil
}

// Empty reports whether n is an expression that is left out (or the
// NoOp that the schema also allows): one that produces the null value
// and does nothing else.  A clause that is not there is nil, not Empty.
func (n *Node) Empty() bool {
	return n != nil && (n.Type == "Empty" || n.Type == "NoOp")
}

// Children returns the nodes directly under n, in source order, without
// the nil ones.
func (n *Node) Children() []*Node {
	var out []*Node
	add := func(ns ...*Node) {
		for _, c := range ns {
			if c != nil {
				out = append(out, c)
			}
		}
	}
	add(n.Ident)
	add(n.ParamList...)
	add(n.LocalsList...)
	add(n.IdList...)
	add(n.Code, n.Init)
	add(n.Fn, n.Args)
	add(n.Expr, n.Val, n.Left, n.Right, n.Operand)
	add(n.FromExpr, n.ToExpr, n.ByExpr)
	add(n.ThenExpr, n.ElseExpr)
	add(n.Limit)
	add(n.ExprList...)
	add(n.EList...)
	add(n.ClauseList...)
	add(n.Body, n.Dflt)
	add(n.NexprList...)
	return out
}
