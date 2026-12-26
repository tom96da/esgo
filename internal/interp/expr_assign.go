// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package interp

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/ir"
	"github.com/tom96da/esgo/internal/value"
)

func (cp *compiler) assign(node *ir.Assign) expr {
	val := cp.expr(node.Value)
	switch node.Op {
	case ir.AssignInit:
		b := cp.binding(identRef(node.Target))
		return func(frm *frame) value.Value {
			v := val(frm)
			b.initializeBinding(frm, v)
			return v
		}
	case ir.AssignSet:
		return cp.assignSet(node.Target, val)
	case ir.AssignCompound:
		ref, op := cp.reference(node.Target), binaryOp(node.Bin, "")
		return func(frm *frame) value.Value {
			r := ref(frm)
			old := r.getValue(frm)
			v := op(frm.agent, old, val(frm))
			r.putValue(frm, v)
			return v
		}
	case ir.AssignAnd, ir.AssignOr, ir.AssignCoalesce:
	}
	ref, op := cp.reference(node.Target), node.Op
	return func(frm *frame) value.Value {
		r := ref(frm)
		old := r.getValue(frm)
		switch op {
		case ir.AssignAnd:
			if !es.ToBoolean(old) {
				return old
			}
		case ir.AssignOr:
			if es.ToBoolean(old) {
				return old
			}
		case ir.AssignCoalesce:
			if !old.IsNullish() {
				return old
			}
		case ir.AssignInit, ir.AssignSet, ir.AssignCompound:
		}
		v := val(frm)
		r.putValue(frm, v)
		return v
	}
}

func (cp *compiler) assignSet(target ir.Expr, val expr) expr {
	id, ok := target.(*ir.Ident)
	if !ok {
		ref := cp.reference(target)
		return func(frm *frame) value.Value {
			r := ref(frm)
			v := val(frm)
			r.putValue(frm, v)
			return v
		}
	}
	b := cp.binding(id.Ref)
	switch {
	case id.Ref.Kind == ir.RefLocal && !id.Ref.Check && !b.kind.Immutable() && !id.Ref.Local.Boxed:
		// Avoids the checks of a binding for a local that needs none.
		slot := id.Ref.Local.Index
		return func(frm *frame) value.Value {
			v := val(frm)
			frm.slots[slot] = v
			return v
		}
	case b.isStatic():
		return func(frm *frame) value.Value {
			v := val(frm)
			b.putStatic(frm, v)
			return v
		}
	}
	return func(frm *frame) value.Value {
		p := b.resolveBinding(frm)
		v := val(frm)
		b.putAt(frm, p, v)
		return v
	}
}

func (cp *compiler) update(node *ir.Update) expr {
	ref := cp.reference(node.Target)
	delta := int64(-1)
	if node.Inc {
		delta = 1
	}
	prefix := node.Prefix // Avoids a read through the node at each evaluation.
	return func(frm *frame) value.Value {
		r := ref(frm)
		old := es.ToNumeric(frm.agent, r.getValue(frm))
		v := es.Increment(frm.agent, old, delta)
		r.putValue(frm, v)
		if prefix {
			return v
		}
		return old
	}
}
