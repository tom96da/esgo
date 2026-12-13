// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package syntax

const slabSize = 256

// slab hands out values of T from chunks that the tree then owns.
type slab[T any] struct{ free []T }

// Avoids one allocation per node for the node types that a program has most of.
func (s *slab[T]) alloc(v T) *T {
	if len(s.free) == 0 {
		s.free = make([]T, slabSize)
	}
	x := &s.free[0]
	s.free = s.free[1:]
	*x = v
	return x
}

// nodeAllocator holds the slabs of the most frequent node types.
type nodeAllocator struct {
	identifiers     slab[Identifier]
	identifierNames slab[IdentifierName]
	members         slab[MemberExpr]
	calls           slab[CallExpr]
	binaries        slab[BinaryExpr]
	exprStmts       slab[ExprStmt]
	strings         slab[StringLit]
	numerics        slab[NumericLit]
}

func (a *nodeAllocator) identifier(v Identifier) *Identifier { return a.identifiers.alloc(v) }

func (a *nodeAllocator) identifierName(v IdentifierName) *IdentifierName {
	return a.identifierNames.alloc(v)
}

func (a *nodeAllocator) member(v MemberExpr) *MemberExpr { return a.members.alloc(v) }

func (a *nodeAllocator) call(v CallExpr) *CallExpr { return a.calls.alloc(v) }

func (a *nodeAllocator) binary(v BinaryExpr) *BinaryExpr { return a.binaries.alloc(v) }

func (a *nodeAllocator) exprStmt(v ExprStmt) *ExprStmt { return a.exprStmts.alloc(v) }

func (a *nodeAllocator) string(v StringLit) *StringLit { return a.strings.alloc(v) }

func (a *nodeAllocator) numeric(v NumericLit) *NumericLit { return a.numerics.alloc(v) }
