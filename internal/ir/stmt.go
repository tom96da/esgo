// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package ir

// Block enters Scope, which may be nil, and runs List.
type Block struct {
	Meta

	Scope *Scope
	List  []Stmt
}

// ExprStmt evaluates X for its effects.
type ExprStmt struct {
	Meta

	X Expr
}

// If runs Then or Else.
type If struct {
	Meta

	Test Expr
	Then Stmt
	Else Stmt // May be nil.
}

// Loop is the only loop. Each iteration copies the cells of PerIter, evaluates Update after the first, then Test, and
// runs Body. With DoWhile, Body runs first, and Update and PerIter are empty.
type Loop struct {
	Meta

	ID      int
	Test    Expr
	DoWhile bool
	Update  Expr
	PerIter []*Local
	Body    Stmt
}

// Label is a break target around Body.
type Label struct {
	Meta

	ID   int
	Body Stmt
}

// Break leaves the enclosing Loop or Label with the same ID in the same function.
type Break struct {
	Meta

	ID int
}

// Continue ends the body of the enclosing Loop with the same ID in the same function.
type Continue struct {
	Meta

	ID int
}

// Return returns X from the function, which is neither top-level code nor a class initializer.
type Return struct {
	Meta

	X Expr // Nil for undefined.
}

// Throw throws the value of X.
type Throw struct {
	Meta

	X Expr
}

// Try runs Body, then Catch on a throw, then Finally, whose abrupt completion replaces the pending one. Catch, its
// CatchParam and Finally may each be nil.
type Try struct {
	Meta

	Body       *Block
	CatchParam *Local
	Catch      *Block
	Finally    *Block
}

func (*Block) stmtNode()    {}
func (*ExprStmt) stmtNode() {}
func (*If) stmtNode()       {}
func (*Loop) stmtNode()     {}
func (*Label) stmtNode()    {}
func (*Break) stmtNode()    {}
func (*Continue) stmtNode() {}
func (*Return) stmtNode()   {}
func (*Throw) stmtNode()    {}
func (*Try) stmtNode()      {}
