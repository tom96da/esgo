// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package ir

import "slices"

// The normal form for suspension points puts every Yield and Await of a function at statement level, outside any
// statement expression, with an operand that does not suspend, so that a suspended function resumes at a statement.

// Suspension returns the Yield or the Await that an expression statement of the normal form suspends at, the
// expression itself or the value of a set or an initialization of a binding, and nil for any other expression.
func Suspension(e Expr) Expr {
	switch node := e.(type) {
	case *Yield, *Await:
		return node
	case *Assign:
		if SuspensionTarget(node) {
			return node.Value
		}
	}
	return nil
}

// SuspensionTarget reports whether an assignment is a set or an initialization of a binding whose value is a Yield or
// an Await, the only assignment that may hold a suspension in the normal form.
func SuspensionTarget(a *Assign) bool {
	id, ok := a.Target.(*Ident)
	if !ok || a.Op != AssignSet && a.Op != AssignInit || !id.Ref.IsBinding() {
		return false
	}
	switch a.Value.(type) {
	case *Yield, *Await:
		return true
	}
	return false
}

// returnSuspension returns the Yield or the Await that a Return of the normal form suspends at, and nil if it has none.
// A Return in an async generator returns an Await of its operand, as the specification awaits it there.
func returnSuspension(r *Return) Expr {
	switch r.X.(type) {
	case *Yield, *Await:
		return r.X
	}
	return nil
}

// Suspends reports whether a statement of the normal form suspends, at its own level or in a statement it holds.
// Only a Block, an If, a Loop, a Label and a Try hold statements that suspend, and the test and the update of a Loop
// never do.
func Suspends(s Stmt) bool {
	switch node := s.(type) {
	case *Block:
		return slices.ContainsFunc(node.List, Suspends)
	case *ExprStmt:
		return Suspension(node.X) != nil
	case *Return:
		return returnSuspension(node) != nil
	case *If:
		return Suspends(node.Then) || node.Else != nil && Suspends(node.Else)
	case *Loop:
		return Suspends(node.Body)
	case *Label:
		return Suspends(node.Body)
	case *Try:
		return Suspends(node.Body) || node.Catch != nil && Suspends(node.Catch) ||
			node.Finally != nil && Suspends(node.Finally)
	}
	return false
}
