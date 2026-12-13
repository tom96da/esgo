// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

// Package ir holds the Core IR, the tree that every frontend produces and every backend runs.
package ir

// Strings of source text in the IR, such as literals, templates and specifiers, are WTF-8 to keep lone surrogates.

// Version stays 0 while esgo promises no compatibility, as stored IR is keyed by the build.
const Version = 0

// Pos is the byte offset of a node's origin in its source plus one, so that the zero Pos means an unknown position.
type Pos uint32

const NoPos Pos = 0

func MakePos(off uint32) Pos { return Pos(off + 1) }

// Offset requires that p is not NoPos.
func (p Pos) Offset() uint32 { return uint32(p) - 1 }

// TypeAnn is a static type from the TypeScript frontend, absent for JavaScript.
type TypeAnn struct{}

// Meta is embedded in every node.
type Meta struct {
	P Pos
	T *TypeAnn
}

func (m *Meta) Pos() Pos       { return m.P }
func (m *Meta) Type() *TypeAnn { return m.T }

// Node is what every expression and statement node implements.
type Node interface {
	Pos() Pos
	Type() *TypeAnn
}

// Expr is implemented only by the expression nodes of this package.
type Expr interface {
	Node
	exprNode()
}

// Stmt is implemented only by the statement nodes of this package.
type Stmt interface {
	Node
	stmtNode()
}
