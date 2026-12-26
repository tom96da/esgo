// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package syntax

// The tree keeps the source's shape. Parentheses stay as ParenExpr, because they decide assignment targets, delete,
// optional chains, and whether the nullish operator mixes with && and ||. An Identifier is only a reference or a
// binding. A property name written as a name is an IdentifierName, a label is a string, and a private name is a
// PrivateIdentifier. A pattern of a declaration, a parameter or a catch clause binds, and a pattern of an assignment
// or of a for-in or for-of head without a declaration assigns, where a MemberExpr may also appear.

// Node is what every node of the tree implements.
type Node interface {
	GetSpan() Span
}

// Expr is implemented by the expression nodes, and by Function and Class.
type Expr interface {
	Node
	exprNode()
}

// Stmt is implemented by the statement and declaration nodes, and by Function and Class.
type Stmt interface {
	Node
	stmtNode()
}

// Program is a Script or a Module.
type Program struct {
	Span

	File             *File
	Module           bool
	Strict           bool
	Body             []Stmt // A directive stays in Body as an ExprStmt of a StringLit, as it has a completion value.
	HasTopLevelAwait bool

	// The static semantics ModuleRequests, ImportEntries and ExportEntries of a module.
	ModuleRequests []ModuleRequest
	ImportEntries  []ImportEntry
	ExportEntries  []ExportEntry
}

// ModuleRequest is a ModuleRequest Record, where two equal requests are one entry.
type ModuleRequest struct {
	Specifier  string
	Attributes []ImportAttribute // Sorted by key, as WithClauseToAttributes sorts them.
	Pos        Pos
}

// ImportEntry is an ImportEntry Record.
type ImportEntry struct {
	ModuleRequest int    // An index into Program.ModuleRequests.
	ImportName    string // Empty for a namespace import.
	Namespace     bool   // The import name is namespace-object, as import * as ns makes.
	LocalName     string
	Pos           Pos
}

// ExportEntry is an ExportEntry Record.
type ExportEntry struct {
	ExportName    string // Absent for a star export.
	ModuleRequest int    // An index into Program.ModuleRequests, and -1 for a local export.
	ImportName    string // Set for an indirect export of a name.
	Namespace     bool   // The import name is all, as export * as ns from makes.
	Star          bool   // The import name is all-but-default, as export * from makes, and there is no export name.
	LocalName     string // Set for a local export.
	Pos           Pos
}

// Identifier is an IdentifierReference or a BindingIdentifier.
type Identifier struct {
	Span

	Name string
}

// IdentifierName is a property name written as a name.
type IdentifierName struct {
	Span

	Name string
}

// PrivateIdentifier is #name, whose Name is its StringValue with the #.
type PrivateIdentifier struct {
	Span

	Name string
}

// ModuleExportName is an IdentifierName or a string literal that names an import or an export.
type ModuleExportName struct {
	Span

	Name     string
	IsString bool
}

// NullLit is null.
type NullLit struct{ Span }

// BooleanLit is true or false.
type BooleanLit struct {
	Span

	Value bool
}

// NumericLit is a numeric literal without the BigInt suffix.
type NumericLit struct {
	Span

	Raw string // The source text, which may have a base prefix and numeric separators.
}

// BigIntLit is a numeric literal with the BigInt suffix.
type BigIntLit struct {
	Span

	Raw string // The source text, which may have a base prefix and numeric separators, with the n.
}

// StringLit is a string literal.
type StringLit struct {
	Span

	Value string // The SV as WTF-8.
}

// RegExpLit is a regular expression literal, whose pattern and flags the parser validated.
type RegExpLit struct {
	Span

	Pattern string
	Flags   string
}

// TemplateElement is the text between the substitutions of a template.
type TemplateElement struct {
	Span

	Cooked      string // The TV as WTF-8.
	CookedValid bool   // False for a NotEscapeSequence, which only a tagged template allows and whose TV is undefined.
	Raw         string // The TRV.
}

// TemplateLit is a template literal, which has one element more than substitutions.
type TemplateLit struct {
	Span

	Elements      []*TemplateElement
	Substitutions []Expr
}

// DirectEvalCallee returns the name eval that a call may call as a direct eval. Parentheses keep the reference, so
// (eval)(x) is one.
func DirectEvalCallee(call *CallExpr) (*Identifier, bool) {
	id, ok := Unparen(call.Callee).(*Identifier)
	if !ok || id.Name != wordEval || call.Optional {
		return nil, false
	}
	return id, true
}

// Unparen strips the parentheses around e.
func Unparen(e Expr) Expr {
	for {
		p, ok := e.(*ParenExpr)
		if !ok {
			return e
		}
		e = p.X
	}
}

func (*Identifier) exprNode()  {}
func (*NullLit) exprNode()     {}
func (*BooleanLit) exprNode()  {}
func (*NumericLit) exprNode()  {}
func (*BigIntLit) exprNode()   {}
func (*StringLit) exprNode()   {}
func (*RegExpLit) exprNode()   {}
func (*TemplateLit) exprNode() {}
