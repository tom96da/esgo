// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package interp

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/ir"
	"github.com/tom96da/esgo/internal/value"
)

func (cp *compiler) unary(node *ir.Unary) expr {
	switch node.Op {
	case ir.UnaryDelete:
		return cp.deleteExpr(node.X)
	case ir.UnaryTypeof:
		if id, ok := node.X.(*ir.Ident); ok {
			b := cp.binding(id.Ref)
			return func(frm *frame) value.Value {
				p := b.resolveBinding(frm)
				if p.kind == placeUnresolvable {
					return es.Typeof(value.Undefined())
				}
				return es.Typeof(b.getAt(frm, p))
			}
		}
	case ir.UnaryVoid, ir.UnaryPlus, ir.UnaryMinus, ir.UnaryBitNot, ir.UnaryNot:
	}
	operand := cp.expr(node.X)
	switch node.Op {
	case ir.UnaryVoid:
		return func(frm *frame) value.Value {
			operand(frm)
			return value.Undefined()
		}
	case ir.UnaryTypeof:
		return func(frm *frame) value.Value { return es.Typeof(operand(frm)) }
	case ir.UnaryPlus:
		return func(frm *frame) value.Value { return value.Number(es.ToNumber(frm.agent, operand(frm))) }
	case ir.UnaryMinus:
		return func(frm *frame) value.Value { return es.Negate(frm.agent, operand(frm)) }
	case ir.UnaryBitNot:
		return func(frm *frame) value.Value { return es.BitwiseNot(frm.agent, operand(frm)) }
	case ir.UnaryNot, ir.UnaryDelete:
	}
	return func(frm *frame) value.Value { return value.Bool(!es.ToBoolean(operand(frm))) }
}

func (cp *compiler) deleteExpr(target ir.Expr) expr {
	switch node := target.(type) {
	case *ir.Ident:
		b := cp.binding(node.Ref)
		if b.kind == ir.LocalThis || b.kind == ir.LocalNewTarget {
			get := cp.expr(node) // These bindings stand for this and new.target, which are no references.
			return func(frm *frame) value.Value {
				get(frm)
				return value.True()
			}
		}
		return func(frm *frame) value.Value { return value.Bool(b.deleteAt(frm, b.resolveBinding(frm))) }
	case *ir.Member:
		ref, strict := cp.reference(node), cp.src.Strict
		return func(frm *frame) value.Value {
			r := ref(frm)
			baseObj := es.ReferenceBaseObject(frm.agent, r.base, r.name, r.source, es.BaseDelete)
			k := r.propertyKey(frm.agent)
			ok := baseObj.Delete(frm.agent, k)
			if !ok && strict {
				es.ThrowNotDeletable(frm.agent, k)
			}
			return value.Bool(ok)
		}
	case *ir.SuperMember:
		ref := cp.reference(node)
		return func(frm *frame) value.Value {
			ref(frm)
			es.ThrowDeleteSuper(frm.agent)
			return value.Undefined()
		}
	}
	x := cp.expr(target)
	return func(frm *frame) value.Value {
		x(frm)
		return value.True()
	}
}

// numericOps maps the arithmetic operators of the IR to those of es.
//
//nolint:gochecknoglobals // a table that nothing writes to
var numericOps = map[ir.BinaryOp]es.NumericOp{
	ir.BinaryExp: es.OpExponentiate, ir.BinaryMul: es.OpMultiply, ir.BinaryDiv: es.OpDivide,
	ir.BinaryRemainder: es.OpRemainder, ir.BinaryAdd: es.OpAdd, ir.BinarySub: es.OpSubtract, ir.BinaryShl: es.OpLeftShift,
	ir.BinaryShr: es.OpSignedRightShift, ir.BinaryUShr: es.OpUnsignedRightShift, ir.BinaryBitAnd: es.OpBitwiseAnd,
	ir.BinaryBitXor: es.OpBitwiseXor, ir.BinaryBitOr: es.OpBitwiseOr,
}

// binaryOp returns the operation of a binary operator on two values. The source names the right side name unless it
// is empty, which in and instanceof report.
func binaryOp(operator ir.BinaryOp, name string) func(a *es.Agent, l, r value.Value) value.Value {
	if operator == ir.BinaryAdd {
		return es.Add
	}
	if nop, ok := numericOps[operator]; ok {
		return func(a *es.Agent, l, r value.Value) value.Value {
			// Avoids the conversions of es.Numeric for two numbers.
			if value.BothNumbers(l, r) {
				return value.Number(es.NumberOp(nop, l.Float(), r.Float()))
			}
			return es.Numeric(a, nop, l, r)
		}
	}
	test := relation(operator, name)
	return func(a *es.Agent, l, r value.Value) value.Value { return value.Bool(test(a, l, r)) }
}

// relation returns the test of a relational or equality operator, as binaryOp returns the operation.
func relation(op ir.BinaryOp, name string) func(a *es.Agent, l, r value.Value) bool {
	switch op {
	case ir.BinaryLt:
		return func(a *es.Agent, l, r value.Value) bool { less, _ := es.IsLessThan(a, l, r, true); return less }
	case ir.BinaryGt:
		return func(a *es.Agent, l, r value.Value) bool { less, _ := es.IsLessThan(a, r, l, false); return less }
	case ir.BinaryLe:
		return func(a *es.Agent, l, r value.Value) bool {
			less, undef := es.IsLessThan(a, r, l, false)
			return !less && !undef
		}
	case ir.BinaryGe:
		return func(a *es.Agent, l, r value.Value) bool {
			less, undef := es.IsLessThan(a, l, r, true)
			return !less && !undef
		}
	case ir.BinaryInstanceof:
		return func(a *es.Agent, l, r value.Value) bool { return es.InstanceofOperator(a, l, r, name) }
	case ir.BinaryIn:
		return func(a *es.Agent, l, r value.Value) bool { return es.InOperator(a, l, r, name) }
	case ir.BinaryEq:
		return es.IsLooselyEqual
	case ir.BinaryNe:
		return func(a *es.Agent, l, r value.Value) bool { return !es.IsLooselyEqual(a, l, r) }
	case ir.BinaryStrictEq:
		return func(_ *es.Agent, l, r value.Value) bool { return value.IsStrictlyEqual(l, r) }
	case ir.BinaryStrictNe:
		return func(_ *es.Agent, l, r value.Value) bool { return !value.IsStrictlyEqual(l, r) }
	case ir.BinaryExp, ir.BinaryMul, ir.BinaryDiv, ir.BinaryRemainder, ir.BinaryAdd, ir.BinarySub, ir.BinaryShl,
		ir.BinaryShr, ir.BinaryUShr, ir.BinaryBitAnd, ir.BinaryBitXor, ir.BinaryBitOr:
	}
	return nil
}

func (cp *compiler) binary(node *ir.Binary) expr {
	left, right, op := cp.expr(node.L), cp.expr(node.R), binaryOp(node.Op, node.SourceName)
	return func(frm *frame) value.Value {
		lv := left(frm)
		return op(frm.agent, lv, right(frm))
	}
}

// comparison compiles a relational or equality operator as a test, and returns nil for other operators.
func (cp *compiler) comparison(node *ir.Binary) func(frm *frame) bool {
	test := relation(node.Op, node.SourceName)
	if test == nil {
		return nil
	}
	left, right := cp.expr(node.L), cp.expr(node.R)
	if node.Op == ir.BinaryLt {
		return func(frm *frame) bool {
			lv := left(frm)
			rv := right(frm)
			// Avoids the conversions of es.IsLessThan for two numbers.
			if value.BothNumbers(lv, rv) {
				return lv.Float() < rv.Float()
			}
			less, _ := es.IsLessThan(frm.agent, lv, rv, true)
			return less
		}
	}
	return func(frm *frame) bool {
		lv := left(frm)
		return test(frm.agent, lv, right(frm))
	}
}
