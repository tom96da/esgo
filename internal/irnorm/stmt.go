// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package irnorm

import (
	"github.com/tom96da/esgo/internal/ir"
)

func (n *normer) stmtList(list []ir.Stmt) []ir.Stmt {
	saved := n.out
	n.out = make([]ir.Stmt, 0, len(list))
	for _, s := range list {
		n.stmt(s)
	}
	res := n.out
	n.out = saved
	return res
}

// single rewrites s into one statement.
func (n *normer) single(s ir.Stmt) ir.Stmt {
	if s == nil {
		return nil
	}
	list := n.stmtList([]ir.Stmt{s})
	if len(list) == 1 {
		return list[0]
	}
	return &ir.Block{Meta: ir.Meta{P: s.Pos()}, List: list}
}

func (n *normer) block(b *ir.Block) *ir.Block {
	if b != nil {
		b.List = n.stmtList(b.List)
	}
	return b
}

func (n *normer) stmt(s ir.Stmt) {
	n.top = n.floor // The temporaries of the statements before are dead.
	switch node := s.(type) {
	case *ir.Block:
		n.emit(n.block(node))
	case *ir.ExprStmt:
		if !n.suspends(node.X) {
			n.emit(node)
			return
		}
		n.exprStmt(node.X)
	case *ir.If:
		node.Test = n.expr(node.Test)
		node.Then = n.single(node.Then)
		node.Else = n.single(node.Else)
		n.emit(node)
	case *ir.Loop:
		n.loop(node)
	case *ir.Label:
		node.Body = n.single(node.Body)
		n.emit(node)
	case *ir.Break, *ir.Continue:
		n.emit(s)
	case *ir.Return:
		n.returnStmt(node)
	case *ir.Throw:
		node.X = n.expr(node.X)
		n.emit(node)
	case *ir.Try:
		n.block(node.Body)
		n.block(node.Catch)
		n.block(node.Finally)
		n.emit(node)
	}
}

// exprStmt rewrites an expression whose value is unused.
func (n *normer) exprStmt(expr ir.Expr) {
	if !n.suspends(expr) {
		n.emitExpr(expr)
		return
	}
	switch node := expr.(type) {
	case *ir.Logical:
		if n.suspends(node.R) {
			left := n.expr(node.L)
			then := n.sub(node.P, func() { n.exprStmt(node.R) })
			n.emit(&ir.If{Meta: node.Meta, Test: continues(node.Op, left), Then: then})
			return
		}
	case *ir.Cond:
		if n.suspends(node.Then) || n.suspends(node.Else) {
			test := n.expr(node.Test)
			then := n.sub(node.P, func() { n.exprStmt(node.Then) })
			els := n.sub(node.P, func() { n.exprStmt(node.Else) })
			n.emit(&ir.If{Meta: node.Meta, Test: test, Then: then, Else: els})
			return
		}
	case *ir.Seq:
		for _, y := range node.List {
			n.exprStmt(y)
		}
		return
	case *ir.Assign:
		if ir.SuspensionTarget(node) {
			node.Value = n.statementOperand(node.Value)
			n.emitExpr(node)
			return
		}
	case *ir.Yield, *ir.Await:
		n.emitExpr(n.statementOperand(node))
		return
	}
	if r := n.expr(expr); !n.stable(r) {
		n.emitExpr(r)
	}
}

// statementOperand rewrites the operand of a statement, which may stay a suspension itself.
func (n *normer) statementOperand(expr ir.Expr) ir.Expr {
	switch node := expr.(type) {
	case *ir.Yield:
		node.X = n.expr(node.X)
		return node
	case *ir.Await:
		node.X = n.expr(node.X)
		return node
	}
	return n.expr(expr)
}

// loop moves a test or an update that suspends into the body.
func (n *normer) loop(loop *ir.Loop) {
	testSuspends := n.suspends(loop.Test)
	updateSuspends := n.suspends(loop.Update)
	body := n.single(loop.Body)
	switch {
	case loop.DoWhile && testSuspends:
		loop.Body = n.doWhileBody(loop, body)
		loop.DoWhile, loop.Test = false, nil
	case updateSuspends:
		loop.Body = n.updateBody(loop, body)
		loop.Test, loop.Update = nil, nil
	case testSuspends:
		loop.Body = n.sub(loop.P, func() {
			n.exit(loop)
			n.emit(body)
		})
		loop.Test = nil
	default:
		loop.Body = body
	}
	n.emit(loop)
}

// exit emits the test of l that leaves it.
func (n *normer) exit(l *ir.Loop) {
	if l.Test == nil {
		return
	}
	n.top = n.floor
	test := n.expr(l.Test)
	n.emit(&ir.If{Meta: l.Meta, Test: not(test, test.Pos()), Then: &ir.Break{Meta: l.Meta, ID: l.ID}})
}

// doWhileBody runs the body in a label that its continue statements leave, then the test.
func (n *normer) doWhileBody(loop *ir.Loop, body ir.Stmt) *ir.Block {
	label := n.nextID
	n.nextID++
	if c, ok := body.(*ir.Continue); ok && c.ID == loop.ID {
		body = &ir.Break{Meta: c.Meta, ID: label}
	}
	retarget(body, loop.ID, label)
	return n.sub(loop.P, func() {
		n.emit(&ir.Label{Meta: loop.Meta, ID: label, Body: body})
		n.exit(loop)
	})
}

// updateBody runs the update at the start of every iteration but the first, then the test.
func (n *normer) updateBody(loop *ir.Loop, body ir.Stmt) *ir.Block {
	p := loop.P
	first := n.flag(p)
	n.emitExpr(set(use(first, p), boolean(true, p), p))
	update := loop.Update
	return n.sub(p, func() {
		n.top = n.floor
		then := n.sub(p, func() { n.emitExpr(set(use(first, p), boolean(false, p), p)) })
		els := n.sub(p, func() { n.exprStmt(update) })
		n.emit(&ir.If{Meta: loop.Meta, Test: use(first, p), Then: then, Else: els})
		n.exit(loop)
		n.emit(body)
	})
}

// retarget turns the continue statements of the loop from into breaks of the label to.
func retarget(s ir.Stmt, from, to int) {
	eachInnerStmt(s, func(st ir.Stmt) {
		replace := func(slot *ir.Stmt) {
			if c, ok := (*slot).(*ir.Continue); ok && c.ID == from {
				*slot = &ir.Break{Meta: c.Meta, ID: to}
			}
		}
		switch node := st.(type) {
		case *ir.Block:
			for i := range node.List {
				replace(&node.List[i])
			}
		case *ir.If:
			replace(&node.Then)
			if node.Else != nil {
				replace(&node.Else)
			}
		case *ir.Loop:
			replace(&node.Body)
		case *ir.Label:
			replace(&node.Body)
		}
	})
}

// returnStmt keeps a suspension as the operand. In an async generator the operand is awaited.
func (n *normer) returnStmt(s *ir.Return) {
	if s.X != nil {
		s.X = n.statementOperand(s.X)
		if n.asyncGen {
			if n.suspends(s.X) {
				s.X = n.store(s.X)
			}
			s.X = &ir.Await{Meta: ir.Meta{P: s.P}, X: s.X}
		}
	}
	n.emit(s)
}
