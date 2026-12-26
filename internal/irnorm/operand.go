// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package irnorm

import (
	"github.com/tom96da/esgo/internal/ir"
)

// wrap is how an operand evaluated early is stored.
type wrap uint8

const (
	wrapValue      wrap = iota // As the value itself.
	wrapKey                    // As ToPropertyKey of the value, which a computed key does at once.
	wrapSpread                 // As the list of the values of its iterator.
	wrapHeritage               // As the checked heritage of a class.
	wrapCopy                   // As a copy of the own enumerable properties, as an object spread makes.
	wrapNamedClass             // As a class named after its property key.
)

type operand struct {
	slot   *ir.Expr
	wrap   wrap
	spread *ir.Spread // For a spread.
	prop   *ir.Prop   // For a class named after its property key.
	name   string     // The source name of a spread or a heritage, for the message of its check.
	static bool       // For a key, whether it is of a static method, getter or setter.
}

// list rewrites operands that are evaluated in order. The operands before the last that suspends are evaluated now
// into temporaries, the last is rewritten, and the later ones stay. With all, every operand is evaluated now.
func (n *normer) list(ops []operand, all bool) {
	last := -1
	for i, o := range ops {
		if n.suspends(*o.slot) {
			last = i
		}
	}
	if all {
		last = len(ops)
	}
	for i := 0; i < last && i < len(ops); i++ {
		*ops[i].slot = n.early(ops[i], n.expr(*ops[i].slot))
	}
	if last >= 0 && last < len(ops) {
		*ops[last].slot = n.expr(*ops[last].slot)
	}
}

// early stores the value of an operand that a later suspension follows.
func (n *normer) early(opd operand, r ir.Expr) ir.Expr {
	p := r.Pos()
	switch opd.wrap {
	case wrapKey:
		key := r
		if lit, ok := r.(*ir.Lit); !ok || lit.Kind != ir.LitString {
			key = n.store(op(ir.OpToPropertyKey, p, r))
		}
		if opd.static {
			n.checkStaticKey(key)
		}
		return key
	case wrapSpread:
		get := op(ir.OpGetIterator, p, r)
		get.SourceName = opd.name
		it := n.store(get)
		opd.spread.List = true
		return n.store(op(ir.OpIteratorToList, p, it))
	case wrapHeritage:
		heritage := op(ir.OpClassHeritage, p, r)
		heritage.SourceName = opd.name
		return n.store(heritage)
	case wrapCopy:
		return n.store(op(ir.OpCopyDataProperties, p, &ir.ObjectLit{Meta: ir.Meta{P: p}}, r))
	case wrapNamedClass:
		if _, ok := r.(*ir.Class); ok {
			return n.namedClass(opd.prop, r)
		}
	case wrapValue:
	}
	return n.spill(r)
}

// checkStaticKey throws as DefineMethodProperty does for a static method, getter or setter named "prototype", at the
// place of its key, which the class defines only after a later key suspends.
func (n *normer) checkStaticKey(key ir.Expr) {
	p := key.Pos()
	msg := `cannot redefine the property "` + keyPrototype + `"`
	throw := &ir.ExprStmt{Meta: ir.Meta{P: p}, X: op(ir.OpThrowError, p, str("TypeError", p), str(msg, p))}
	switch k := key.(type) {
	case *ir.Lit:
		if k.Str == keyPrototype {
			n.emit(throw)
		}
	case *ir.Ident:
		read := &ir.Ident{Meta: ir.Meta{P: p}, Ref: k.Ref}
		test := &ir.Binary{Meta: ir.Meta{P: p}, Op: ir.BinaryStrictEq, L: read, R: str(keyPrototype, p)}
		n.emit(&ir.If{Meta: ir.Meta{P: p}, Test: test, Then: throw})
	}
}

// namedClass evaluates a class that takes its name from a property key, which is already stored, through an object
// literal of that one property. Reading the property back has no observable step.
func (n *normer) namedClass(prop *ir.Prop, class ir.Expr) ir.Expr {
	p := class.Pos()
	holder := n.store(&ir.ObjectLit{Meta: ir.Meta{P: p}, Props: []ir.Prop{{
		Kind: ir.PropInit, Key: copyExpr(prop.Key), Value: class, SetName: true, P: prop.P,
	}}})
	prop.SetName = false
	return n.store(&ir.Member{Meta: ir.Meta{P: p}, Obj: holder, Key: copyExpr(prop.Key)})
}
