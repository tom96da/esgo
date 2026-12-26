// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package interp

import (
	"math/big"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/ir"
	"github.com/tom96da/esgo/internal/value"
)

//nolint:cyclop,funlen // one case per node type, and a switch in parts no longer shows that every type has one
func (cp *compiler) expr(node ir.Expr) expr {
	cp.nest()
	defer cp.unnest()
	switch node := node.(type) {
	case *ir.Lit:
		if node.Kind == ir.LitBigInt {
			return bigIntLiteral(node)
		}
		v := literal(node)
		return func(*frame) value.Value { return v }
	case *ir.Ident:
		return cp.ident(node)
	case *ir.Member:
		return cp.member(node)
	case *ir.SuperMember, *ir.PrivateMember:
		ref := cp.reference(node)
		return func(frm *frame) value.Value {
			r := ref(frm)
			return r.getValue(frm)
		}
	case *ir.Call:
		return cp.call(node)
	case *ir.New:
		return cp.newExpr(node)
	case *ir.SuperCall:
		return cp.superCall(node)
	case *ir.DirectEval:
		return cp.directEval(node)
	case *ir.Unary:
		return cp.unary(node)
	case *ir.Binary:
		return cp.binary(node)
	case *ir.Logical:
		return cp.logical(node)
	case *ir.Cond:
		test, then, els := cp.cond(node.Test), cp.expr(node.Then), cp.expr(node.Else)
		return func(frm *frame) value.Value {
			if test(frm) {
				return then(frm)
			}
			return els(frm)
		}
	case *ir.Seq:
		return cp.seq(node)
	case *ir.StmtExpr:
		body, result := cp.block(node.Body), cp.expr(node.Result)
		return func(frm *frame) value.Value {
			body(frm)
			return result(frm)
		}
	case *ir.Assign:
		return cp.assign(node)
	case *ir.Update:
		return cp.update(node)
	case *ir.ObjectLit:
		return cp.objectLit(node)
	case *ir.ArrayLit:
		return cp.arrayLit(node)
	case *ir.Closure:
		return cp.closure(node)
	case *ir.Class:
		return cp.class(node)
	case *ir.OpCall:
		return cp.opCall(node)
	}
	return func(frm *frame) value.Value {
		frm.agent.ThrowSyntaxError("the interpreter cannot run this expression outside the normal form")
		return value.Undefined()
	}
}

// literal returns the value of a literal.
func literal(lit *ir.Lit) value.Value {
	switch lit.Kind {
	case ir.LitNull:
		return value.Null()
	case ir.LitBoolean:
		return value.Bool(lit.Bool)
	case ir.LitString:
		s, _ := value.FromWTF8(lit.Str)
		return s.Value()
	case ir.LitNumber:
		return value.Number(lit.Num)
	case ir.LitUndefined, ir.LitBigInt: // A BigInt literal converts on its first evaluation, which may poll.
	}
	return value.Undefined()
}

// bigIntLiteral evaluates a BigInt literal. Its digits convert on the first evaluation, where a long conversion can
// stop for interrupts, and a value longer than a BigInt may be throws RangeError at every evaluation.
func bigIntLiteral(lit *ir.Lit) expr {
	digits, _ := value.FromGo(lit.Str)
	var n *big.Int
	var result value.Value
	return func(frm *frame) value.Value {
		if n == nil {
			n, _ = value.StringToBigInt(digits, frm.agent.Safepoint)
			result = value.FromBigInt(n)
		}
		if es.BigIntTooLarge(n) { // Avoids a call for a BigInt within the bound.
			es.CheckBigInt(frm.agent, n)
		}
		return result
	}
}

func (cp *compiler) ident(node *ir.Ident) expr {
	b := cp.binding(node.Ref)
	if node.Ref.Kind == ir.RefLocal && !node.Ref.Check { // Avoids the checks of a binding for a local that needs none.
		slot := node.Ref.Local.Index
		if node.Ref.Local.Boxed {
			return func(frm *frame) value.Value { return es.CellOf(frm.slots[slot]).V }
		}
		return func(frm *frame) value.Value { return frm.slots[slot] }
	}
	return b.get
}

func (cp *compiler) member(node *ir.Member) expr {
	obj, name := cp.expr(node.Obj), node.SourceName // Avoids a read through the node at each evaluation.
	if k, ok := propertyKey(node.Key); ok {
		return func(frm *frame) value.Value {
			base := obj(frm)
			if o := es.ObjectOf(base); o != nil { // Avoids ToObject for a base that is an object.
				return o.Get(frm.agent, k, base)
			}
			return es.GetV(frm.agent, base, k, name)
		}
	}
	key := cp.expr(node.Key)
	return func(frm *frame) value.Value {
		base := obj(frm)
		kv := key(frm)
		baseObj := es.ReferenceBaseObject(frm.agent, base, kv, name, es.BaseGet)
		return baseObj.Get(frm.agent, es.ToPropertyKey(frm.agent, kv), base)
	}
}

// propertyKey returns the key of a literal string key, and false for any other key expression.
func propertyKey(e ir.Expr) (value.Key, bool) {
	if lit, ok := e.(*ir.Lit); ok && lit.Kind == ir.LitString {
		s, _ := value.FromWTF8(lit.Str)
		return value.KeyFromString(s), true
	}
	return value.Key{}, false
}

func (cp *compiler) logical(node *ir.Logical) expr {
	left, r := cp.expr(node.L), cp.expr(node.R)
	switch node.Op {
	case ir.LogicalAnd:
		return func(frm *frame) value.Value {
			if v := left(frm); !es.ToBoolean(v) {
				return v
			}
			return r(frm)
		}
	case ir.LogicalOr:
		return func(frm *frame) value.Value {
			if v := left(frm); es.ToBoolean(v) {
				return v
			}
			return r(frm)
		}
	case ir.LogicalCoalesce:
	}
	return func(frm *frame) value.Value {
		if v := left(frm); !v.IsNullish() {
			return v
		}
		return r(frm)
	}
}

// cond compiles e as a test.
func (cp *compiler) cond(test ir.Expr) func(frm *frame) bool {
	if u, ok := test.(*ir.Unary); ok && u.Op == ir.UnaryNot {
		x := cp.cond(u.X)
		return func(frm *frame) bool { return !x(frm) }
	}
	if b, ok := test.(*ir.Binary); ok {
		if test := cp.comparison(b); test != nil {
			return test
		}
	}
	x := cp.expr(test)
	return func(frm *frame) bool { return es.ToBoolean(x(frm)) }
}

func (cp *compiler) seq(node *ir.Seq) expr {
	list := make([]expr, len(node.List))
	for i, e := range node.List {
		list[i] = cp.expr(e)
	}
	last := list[len(list)-1]
	list = list[:len(list)-1]
	return func(frm *frame) value.Value {
		for _, x := range list {
			x(frm)
		}
		return last(frm)
	}
}
