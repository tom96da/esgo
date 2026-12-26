// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package interp

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/ir"
	"github.com/tom96da/esgo/internal/value"
)

func (cp *compiler) stmt(s ir.Stmt) stmt {
	cp.nest()
	defer cp.unnest()
	if cp.resumable && ir.Suspends(s) {
		return cp.resumableStmt(s)
	}
	switch node := s.(type) {
	case *ir.Block:
		return cp.block(node)
	case *ir.ExprStmt:
		x := cp.expr(node.X)
		return func(frm *frame) ctl {
			x(frm)
			return ctlNormal
		}
	case *ir.If:
		return cp.ifStmt(node)
	case *ir.Loop:
		return cp.loop(node)
	case *ir.Label:
		return cp.label(node)
	case *ir.Break:
		id := node.ID
		return func(frm *frame) ctl {
			frm.label = id
			return ctlBreak
		}
	case *ir.Continue:
		id := node.ID
		return func(frm *frame) ctl {
			frm.label = id
			return ctlContinue
		}
	case *ir.Return:
		return cp.returnStmt(node)
	case *ir.Throw:
		x := cp.expr(node.X)
		return func(frm *frame) ctl {
			frm.agent.Throw(x(frm))
			return ctlNormal
		}
	case *ir.Try:
		return cp.try(node)
	}
	//nolint:forbidigo // the IR has no other statement
	panic("interp: a statement of an unknown kind")
}

func (cp *compiler) stmts(list []ir.Stmt) stmt {
	compiled := make([]stmt, len(list))
	for i, s := range list {
		compiled[i] = cp.stmt(s)
	}
	return seqStmt(compiled)
}

func seqStmt(list []stmt) stmt {
	switch len(list) {
	case 0:
		return func(*frame) ctl { return ctlNormal }
	case 1:
		return list[0]
	}
	return func(frm *frame) ctl {
		for _, s := range list {
			if c := s(frm); c != ctlNormal {
				return c
			}
		}
		return ctlNormal
	}
}

func (cp *compiler) block(b *ir.Block) stmt {
	if cp.resumable && ir.Suspends(b) {
		return cp.resumableBlock(b, nil)
	}
	list := cp.stmts(b.List)
	entry := cp.scope(b.Scope)
	if entry.empty() {
		return list
	}
	return func(frm *frame) ctl {
		entry.enter(frm)
		return list(frm)
	}
}

func (cp *compiler) ifStmt(s *ir.If) stmt {
	test := cp.cond(s.Test)
	then := cp.stmt(s.Then)
	if s.Else == nil {
		return func(frm *frame) ctl {
			if test(frm) {
				return then(frm)
			}
			return ctlNormal
		}
	}
	els := cp.stmt(s.Else)
	return func(frm *frame) ctl {
		if test(frm) {
			return then(frm)
		}
		return els(frm)
	}
}

// loopParts is a compiled Loop.
type loopParts struct {
	id      int
	test    func(frm *frame) bool
	update  expr
	perIter []int // The boxed locals copied into fresh cells per iteration.
	body    stmt
	doWhile bool
}

func (cp *compiler) loopParts(s *ir.Loop) *loopParts {
	parts := &loopParts{id: s.ID, body: cp.stmt(s.Body), doWhile: s.DoWhile}
	if s.Test != nil {
		parts.test = cp.cond(s.Test)
	}
	if s.Update != nil {
		parts.update = cp.expr(s.Update)
	}
	for _, local := range s.PerIter {
		if local.Boxed {
			parts.perIter = append(parts.perIter, local.Index)
		}
	}
	return parts
}

// next starts an iteration after the first, and reports whether the loop goes on.
func (l *loopParts) next(frm *frame, first bool) bool {
	if l.doWhile {
		return first || l.test == nil || l.test(frm)
	}
	for _, slot := range l.perIter {
		frm.slots[slot] = (&es.Cell{V: es.CellOf(frm.slots[slot]).V}).Value()
	}
	if !first {
		frm.agent.BackEdge()
		if l.update != nil {
			l.update(frm)
		}
	}
	return l.test == nil || l.test(frm)
}

// after reports what an iteration's completion c means for the loop, and whether the loop goes on.
func (l *loopParts) after(frm *frame, c ctl) (ctl, bool) {
	switch c {
	case ctlNormal:
		return ctlNormal, true
	case ctlBreak:
		if frm.label == l.id {
			return ctlNormal, false
		}
	case ctlContinue:
		if frm.label == l.id {
			return ctlNormal, true
		}
	case ctlReturn, ctlSuspend:
	}
	return c, false
}

func (cp *compiler) loop(s *ir.Loop) stmt {
	l := cp.loopParts(s)
	return func(frm *frame) ctl {
		for first := true; l.next(frm, first); first = false {
			if l.doWhile && !first {
				frm.agent.BackEdge()
			}
			if c, goOn := l.after(frm, l.body(frm)); !goOn {
				return c
			}
		}
		return ctlNormal
	}
}

func (cp *compiler) label(s *ir.Label) stmt {
	body, id := cp.stmt(s.Body), s.ID
	return func(frm *frame) ctl {
		c := body(frm)
		if c == ctlBreak && frm.label == id {
			return ctlNormal
		}
		return c
	}
}

func (cp *compiler) returnStmt(s *ir.Return) stmt {
	if s.X == nil {
		return func(frm *frame) ctl {
			frm.ret = value.Undefined()
			return ctlReturn
		}
	}
	x := cp.expr(s.X)
	return func(frm *frame) ctl {
		frm.ret = x(frm)
		return ctlReturn
	}
}

// try runs a try statement. A throw is a panic that Catch recovers, restoring the depth, the realm and the value
// stack.
func (cp *compiler) try(s *ir.Try) stmt {
	body := cp.block(s.Body)
	inner := body
	if s.Catch != nil {
		inner = catching(body, cp.catchBlock(s))
	}
	if s.Finally == nil {
		return inner
	}
	return finally(inner, cp.block(s.Finally))
}

// catchBlock returns the catch block, which binds the thrown value.
func (cp *compiler) catchBlock(s *ir.Try) func(frm *frame, thrown value.Value) ctl {
	entry := cp.scope(s.Catch.Scope)
	list := cp.stmts(s.Catch.List)
	var param func(frm *frame, v value.Value)
	if s.CatchParam != nil {
		param = cp.binding(ir.LocalRef(s.CatchParam)).write
	}
	return func(frm *frame, thrown value.Value) ctl {
		entry.enter(frm)
		if param != nil {
			param(frm, thrown)
		}
		return list(frm)
	}
}

func catching(body stmt, catch func(frm *frame, thrown value.Value) ctl) stmt {
	return func(frm *frame) ctl {
		c := ctlNormal
		thrown := frm.agent.Catch(func() { c = body(frm) })
		if thrown == nil {
			return c
		}
		return catch(frm, thrown.Value)
	}
}

func finally(body, fin stmt) stmt {
	return func(frm *frame) ctl {
		c := ctlNormal
		thrown := frm.agent.Catch(func() { c = body(frm) })
		label, ret := frm.label, frm.ret
		if f := fin(frm); f != ctlNormal {
			return f
		}
		if thrown != nil {
			frm.agent.Throw(thrown.Value)
		}
		frm.label, frm.ret = label, ret
		return c
	}
}
