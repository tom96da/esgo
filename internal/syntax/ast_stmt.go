// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package syntax

// DeclKind is in the order of the specification's declarations, from VariableStatement to AwaitUsingDeclaration.
type DeclKind uint8

const (
	DeclVar        DeclKind = iota // A VariableStatement.
	DeclLet                        // A LexicalDeclaration with let.
	DeclConst                      // A LexicalDeclaration with const.
	DeclUsing                      // A UsingDeclaration.
	DeclAwaitUsing                 // An AwaitUsingDeclaration.
)

func (k DeclKind) String() string {
	switch k {
	case DeclVar:
		return "var"
	case DeclLet:
		return "let"
	case DeclConst:
		return "const"
	case DeclUsing:
		return "using"
	case DeclAwaitUsing:
		return "await using"
	}
	return ""
}

// Declarator is a VariableDeclaration or a LexicalBinding.
type Declarator struct {
	Span

	Target      Node // A binding pattern.
	Initializer Expr // May be nil.
}

// VarDecl is a declaration of Kind.
type VarDecl struct {
	Span

	Kind DeclKind
	List []*Declarator
}

// ExprStmt is an ExpressionStatement.
type ExprStmt struct {
	Span

	X Expr
}

// BlockStmt is { List }.
type BlockStmt struct {
	Span

	List []Stmt
}

// EmptyStmt is ;.
type EmptyStmt struct{ Span }

// DebuggerStmt is debugger;.
type DebuggerStmt struct{ Span }

// IfStmt is if (Test) Then else Else, where Else may be nil. Then and Else may be a Function declaration in non-strict
// code, which stands as if a block held it (B.3.3).
type IfStmt struct {
	Span

	Test       Expr
	Then, Else Stmt
}

// ForStmt is for (Init; Test; Update) Body, where each part of the head may be nil.
type ForStmt struct {
	Span

	Init   Node // A VarDecl or an Expr.
	Test   Expr
	Update Expr
	Body   Stmt
}

// ForInStmt is for (Left in Right) Body.
type ForInStmt struct {
	Span

	Left  Node // A VarDecl of one declarator, whose Init only non-strict code allows (B.3.5), or an assignment target.
	Right Expr
	Body  Stmt
}

// ForOfStmt is for (Left of Right) Body, or for await when Await is set.
type ForOfStmt struct {
	Span

	Await bool
	Left  Node // A VarDecl of one declarator without Init, or an assignment pattern or target.
	Right Expr
	Body  Stmt
}

// WhileStmt is while (Test) Body.
type WhileStmt struct {
	Span

	Test Expr
	Body Stmt
}

// DoWhileStmt is do Body while (Test).
type DoWhileStmt struct {
	Span

	Body Stmt
	Test Expr
}

// ContinueStmt is continue with an optional Label.
type ContinueStmt struct {
	Span

	Label string
}

// BreakStmt is break with an optional Label.
type BreakStmt struct {
	Span

	Label string
}

// ReturnStmt is return with an optional X.
type ReturnStmt struct {
	Span

	X Expr
}

// WithStmt is with (Object) Body.
type WithStmt struct {
	Span

	Object Expr
	Body   Stmt
}

// SwitchCase is a CaseClause, or the DefaultClause when Test is nil.
type SwitchCase struct {
	Span

	Test Expr
	List []Stmt
}

// SwitchStmt is switch (Discriminant) { Cases }.
type SwitchStmt struct {
	Span

	Discriminant Expr
	Cases        []*SwitchCase
}

// LabelledStmt is Label: Body, whose Body may be a Function declaration in non-strict code (B.3.1).
type LabelledStmt struct {
	Span

	Label string
	Body  Stmt
}

// ThrowStmt is throw X.
type ThrowStmt struct {
	Span

	X Expr
}

// TryStmt is try Block catch (Param) Catch finally Finally. Catch is nil without a catch clause, Param is nil for
// catch without a parameter, and Finally is nil without a finally clause.
type TryStmt struct {
	Span

	Block   *BlockStmt
	Param   Node
	Catch   *BlockStmt
	Finally *BlockStmt
}

// ImportAttribute is key: "value" of a WithClause.
type ImportAttribute struct {
	Key   string
	Value string
	Pos   Pos
}

// ImportSpecifier is Imported as Local.
type ImportSpecifier struct {
	Span

	Imported *ModuleExportName
	Local    *Identifier
}

// ImportDecl is import Default, * as Namespace, { Specifiers } from "Specifier" with { Attributes }, where each part
// of the clause may be absent.
type ImportDecl struct {
	Span

	Default         *Identifier
	Namespace       *Identifier
	Specifiers      []*ImportSpecifier
	ModuleSpecifier *StringLit
	Attributes      []ImportAttribute
}

// ExportSpecifier is Local as Exported, where Local is the imported name when the export has a from clause.
type ExportSpecifier struct {
	Span

	Local    *ModuleExportName
	Exported *ModuleExportName
}

// ExportNamed is export { Specifiers }, or with from "Specifier".
type ExportNamed struct {
	Span

	Specifiers      []*ExportSpecifier
	ModuleSpecifier *StringLit // Nil without a from clause.
	Attributes      []ImportAttribute
}

// ExportAll is export * from "Specifier", or export * as Exported from "Specifier".
type ExportAll struct {
	Span

	Exported        *ModuleExportName // Nil without as.
	ModuleSpecifier *StringLit
	Attributes      []ImportAttribute
}

// ExportDefault is export default Value, where Value is a Function or Class declaration, whose name may be absent, or
// an expression.
type ExportDefault struct {
	Span

	Value Node
}

// ExportDecl is export followed by a declaration or a VariableStatement.
type ExportDecl struct {
	Span

	Decl Stmt
}

func (*VarDecl) stmtNode()       {}
func (*ExprStmt) stmtNode()      {}
func (*BlockStmt) stmtNode()     {}
func (*EmptyStmt) stmtNode()     {}
func (*DebuggerStmt) stmtNode()  {}
func (*IfStmt) stmtNode()        {}
func (*ForStmt) stmtNode()       {}
func (*ForInStmt) stmtNode()     {}
func (*ForOfStmt) stmtNode()     {}
func (*WhileStmt) stmtNode()     {}
func (*DoWhileStmt) stmtNode()   {}
func (*ContinueStmt) stmtNode()  {}
func (*BreakStmt) stmtNode()     {}
func (*ReturnStmt) stmtNode()    {}
func (*WithStmt) stmtNode()      {}
func (*SwitchStmt) stmtNode()    {}
func (*LabelledStmt) stmtNode()  {}
func (*ThrowStmt) stmtNode()     {}
func (*TryStmt) stmtNode()       {}
func (*ImportDecl) stmtNode()    {}
func (*ExportNamed) stmtNode()   {}
func (*ExportAll) stmtNode()     {}
func (*ExportDefault) stmtNode() {}
func (*ExportDecl) stmtNode()    {}
