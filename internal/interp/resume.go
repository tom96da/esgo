// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package interp

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/ir"
	"github.com/tom96da/esgo/internal/value"
)

// A statement that suspends returns ctlSuspend, and each statement around it records where it stands on the way
// out. Resuming runs the body again with the activation's resuming flag set, and each statement takes its position
// back on the way in and enters the child there, skipping scope entries and loop heads, down to the suspension,
// which clears the flag.

func (cp *compiler) resumableStmt(s ir.Stmt) stmt {
	switch node := s.(type) {
	case *ir.Block:
		return cp.resumableBlock(node, nil)
	case *ir.ExprStmt:
		return cp.suspensionStmt(node.X)
	case *ir.Return:
		r := cp.suspensionExpr(node.X)
		return func(frm *frame) ctl {
			v, c := r(frm)
			if c != ctlNormal {
				return c
			}
			frm.ret = v
			return ctlReturn
		}
	case *ir.If:
		return cp.resumableIf(node)
	case *ir.Loop:
		return cp.resumableLoop(node)
	case *ir.Label:
		return cp.label(node)
	case *ir.Try:
		return cp.resumableTry(node)
	}
	//nolint:forbidigo // the IR has no other statement
	panic("interp: a statement of an unknown kind")
}

// rexpr is a suspension, which gives the value it resumes with, or a ctl other than ctlNormal.
type rexpr func(frm *frame) (value.Value, ctl)

func (cp *compiler) suspensionStmt(e ir.Expr) stmt {
	r := cp.suspensionExpr(ir.Suspension(e))
	var store func(frm *frame, v value.Value)
	if a, ok := e.(*ir.Assign); ok {
		b := cp.binding(identRef(a.Target))
		store = b.putStatic
		if a.Op == ir.AssignInit {
			store = b.initializeBinding
		}
	}
	return func(frm *frame) ctl {
		v, c := r(frm)
		if c == ctlNormal && store != nil {
			store(frm, v)
		}
		return c
	}
}

func (cp *compiler) suspensionExpr(e ir.Expr) rexpr {
	switch node := e.(type) {
	case *ir.Await:
		return await(cp.expr(node.X))
	case *ir.Yield:
		arg := func(*frame) value.Value { return value.Undefined() }
		if node.X != nil {
			arg = cp.expr(node.X)
		}
		switch {
		case node.Delegate:
			return yieldStar(arg, node.SourceName, cp.src.Async)
		case cp.src.Async:
			return asyncYield(arg)
		}
		return syncYield(arg)
	}
	//nolint:forbidigo // only a yield and an await suspend
	panic("interp: a suspension of an unknown kind")
}

func await(arg expr) rexpr {
	return func(frm *frame) (value.Value, ctl) {
		act := frm.act
		if act.resuming {
			act.resuming = false
			if act.mode == es.CompletionThrow {
				frm.agent.Throw(act.sent)
			}
			return act.sent, ctlNormal
		}
		act.suspend(suspendAwait, arg(frm))
		return value.Undefined(), ctlSuspend
	}
}

func syncYield(arg expr) rexpr {
	return func(frm *frame) (value.Value, ctl) {
		act := frm.act
		if !act.resuming {
			act.suspend(suspendYield, arg(frm))
			return value.Undefined(), ctlSuspend
		}
		act.resuming = false
		switch act.mode {
		case es.CompletionThrow:
			frm.agent.Throw(act.sent)
		case es.CompletionReturn:
			frm.ret = act.sent
			return value.Undefined(), ctlReturn
		case es.CompletionNormal:
		}
		return act.sent, ctlNormal
	}
}

// The phases of a yield in an async generator.
const (
	phaseAwaitOperand = iota + 1
	phaseYielded
	phaseAwaitReturn
)

// asyncYield is a yield in an async generator, which awaits its operand, yields, and awaits the value of a return
// that resumes it.
func asyncYield(arg expr) rexpr {
	return func(frm *frame) (value.Value, ctl) {
		act := frm.act
		if !act.resuming {
			act.suspend(suspendAwait, arg(frm))
			act.push(phaseAwaitOperand)
			return value.Undefined(), ctlSuspend
		}
		act.resuming = false
		phase := act.pop()
		if act.mode == es.CompletionThrow {
			frm.agent.Throw(act.sent)
		}
		switch phase {
		case phaseAwaitOperand:
			act.suspend(suspendYield, act.sent)
			act.push(phaseYielded)
			return value.Undefined(), ctlSuspend
		case phaseYielded:
			if act.mode == es.CompletionReturn {
				act.suspend(suspendAwait, act.sent)
				act.push(phaseAwaitReturn)
				return value.Undefined(), ctlSuspend
			}
			return act.sent, ctlNormal
		}
		frm.ret = act.sent
		return value.Undefined(), ctlReturn
	}
}

func (cp *compiler) resumableBlock(b *ir.Block, prelude func(frm *frame)) stmt {
	list := make([]stmt, len(b.List))
	for i, s := range b.List {
		list[i] = cp.stmt(s)
	}
	entry := cp.scope(b.Scope)
	return func(frm *frame) ctl {
		act := frm.act
		i := 0
		if act.resuming {
			i = act.pop()
		} else {
			entry.enter(frm)
			if prelude != nil {
				prelude(frm)
			}
		}
		for ; i < len(list); i++ {
			c := list[i](frm)
			if c == ctlSuspend {
				act.push(i)
				return c
			}
			if c != ctlNormal {
				return c
			}
		}
		return ctlNormal
	}
}

func (cp *compiler) resumableIf(s *ir.If) stmt {
	test, then := cp.cond(s.Test), cp.stmt(s.Then)
	els := func(*frame) ctl { return ctlNormal }
	if s.Else != nil {
		els = cp.stmt(s.Else)
	}
	return func(frm *frame) ctl {
		act := frm.act
		branch := 0
		if act.resuming {
			branch = act.pop()
		} else if !test(frm) {
			branch = 1
		}
		var c ctl
		if branch == 0 {
			c = then(frm)
		} else {
			c = els(frm)
		}
		if c == ctlSuspend {
			act.push(branch)
		}
		return c
	}
}

func (cp *compiler) resumableLoop(s *ir.Loop) stmt {
	parts := cp.loopParts(s)
	return func(frm *frame) ctl {
		act := frm.act
		resumed := act.resuming
		if resumed {
			act.pop()
		}
		for first := true; resumed || parts.next(frm, first); first = false {
			if parts.doWhile && !first && !resumed {
				frm.agent.BackEdge()
			}
			resumed = false
			c := parts.body(frm)
			if c == ctlSuspend {
				act.push(0)
				return c
			}
			if c, goOn := parts.after(frm, c); !goOn {
				return c
			}
		}
		return ctlNormal
	}
}

// finState is the completion that a finally block that suspends keeps until it ends.
type finState struct {
	c      ctl
	thrown *es.Throw
	ret    value.Value
	label  int
}

func (cp *compiler) resumableTry(s *ir.Try) stmt {
	body := cp.block(s.Body)
	inner := body
	if s.Catch != nil {
		inner = resumableCatching(body, cp.resumableCatch(s))
	}
	if s.Finally == nil {
		return inner
	}
	fin := cp.block(s.Finally)
	return func(frm *frame) ctl {
		act := frm.act
		var state finState
		if act.resuming && act.pop() == 1 {
			state, _ = act.popSaved().(finState)
		} else {
			c := ctlNormal
			thrown := frm.agent.Catch(func() { c = inner(frm) })
			if thrown == nil && c == ctlSuspend {
				act.push(0)
				return c
			}
			state = finState{c: c, thrown: thrown, ret: frm.ret, label: frm.label}
		}
		return state.finish(frm, fin(frm))
	}
}

// finish completes a try statement after its finally block completed with f.
func (state finState) finish(frm *frame, f ctl) ctl {
	switch f {
	case ctlSuspend:
		frm.act.saved = append(frm.act.saved, state)
		frm.act.push(1)
		return f
	case ctlNormal:
	case ctlBreak, ctlContinue, ctlReturn:
		return f
	}
	if state.thrown != nil {
		frm.agent.Throw(state.thrown.Value)
	}
	frm.ret, frm.label = state.ret, state.label
	return state.c
}

// resumableCatch returns the catch block of a try statement whose parts suspend.
func (cp *compiler) resumableCatch(s *ir.Try) func(frm *frame, thrown value.Value) ctl {
	if !ir.Suspends(s.Catch) {
		return cp.catchBlock(s)
	}
	var param func(frm *frame, v value.Value)
	if s.CatchParam != nil {
		param = cp.binding(ir.LocalRef(s.CatchParam)).write
	}
	block := cp.resumableBlock(s.Catch, func(frm *frame) {
		if param != nil {
			param(frm, frm.act.caught)
		}
	})
	return func(frm *frame, thrown value.Value) ctl {
		frm.act.caught = thrown
		return block(frm)
	}
}

func resumableCatching(body stmt, catch func(frm *frame, thrown value.Value) ctl) stmt {
	return func(frm *frame) ctl {
		act := frm.act
		if act.resuming && act.pop() == 1 {
			return act.at(1, catch(frm, value.Undefined()))
		}
		c := ctlNormal
		if thrown := frm.agent.Catch(func() { c = body(frm) }); thrown != nil {
			return act.at(1, catch(frm, thrown.Value))
		}
		return act.at(0, c)
	}
}

// at records the position of a part that suspended, and passes c on.
func (act *activation) at(part int, c ctl) ctl {
	if c == ctlSuspend {
		act.push(part)
	}
	return c
}
