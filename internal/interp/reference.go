// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package interp

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/ir"
	"github.com/tom96da/esgo/internal/value"
)

// refKind is what a Reference Record refers to.
type refKind uint8

const (
	refBinding refKind = iota
	refProperty
	refSuper
	refPrivate
)

// reference is a Reference Record. The name of a property reference is the key value until GetValue or PutValue
// converts it, which happens once.
type reference struct {
	kind    refKind
	base    value.Value
	source  string // The source name of the base, for messages.
	name    value.Value
	key     value.Key
	keyDone bool
	strict  bool
	this    value.Value // The this value of a super reference.
	private *es.PrivateName
	b       *binding
	place   place
}

// reference compiles the evaluation of target as a reference, which evaluates its parts but reads nothing through it.
func (cp *compiler) reference(target ir.Expr) func(frm *frame) reference {
	strict := cp.src.Strict
	switch node := target.(type) {
	case *ir.Ident:
		b := cp.binding(node.Ref)
		return func(frm *frame) reference {
			return reference{kind: refBinding, strict: strict, b: b, place: b.resolveBinding(frm)}
		}
	case *ir.Member:
		obj, source := cp.expr(node.Obj), node.SourceName
		if k, ok := propertyKey(node.Key); ok {
			name := k.Value()
			return func(frm *frame) reference {
				return reference{
					kind: refProperty, strict: strict, base: obj(frm), source: source, name: name, key: k, keyDone: true,
				}
			}
		}
		key := cp.expr(node.Key)
		return func(frm *frame) reference {
			base := obj(frm)
			return reference{kind: refProperty, strict: strict, base: base, source: source, name: key(frm)}
		}
	case *ir.SuperMember:
		return cp.superReference(node)
	case *ir.PrivateMember:
		obj, source := cp.expr(node.Obj), node.SourceName
		name := cp.binding(node.Name)
		return func(frm *frame) reference {
			base := obj(frm)
			pn := es.PrivateNameOf(name.read(frm))
			return reference{kind: refPrivate, strict: true, base: base, source: source, private: pn}
		}
	}
	x := cp.expr(target)
	return func(frm *frame) reference {
		x(frm)
		es.ThrowNotReference(frm.agent)
		return reference{}
	}
}

// superReference compiles a super property, MakeSuperPropertyReference, whose key ToPropertyKey converts
// only at GetValue or PutValue.
func (cp *compiler) superReference(node *ir.SuperMember) func(frm *frame) reference {
	this, home := cp.binding(node.This), cp.binding(node.HomeObject)
	this.check = true
	key := cp.expr(node.Key)
	k, static := propertyKey(node.Key)
	strict := cp.src.Strict
	return func(frm *frame) reference {
		actualThis := this.get(frm)
		name := key(frm)
		base := value.Null()
		if proto := es.ObjectOf(home.read(frm)).GetPrototypeOf(frm.agent); proto != nil {
			base = proto.Value()
		}
		return reference{kind: refSuper, strict: strict, base: base, name: name, key: k, keyDone: static, this: actualThis}
	}
}

func (r *reference) propertyKey(a *es.Agent) value.Key {
	if !r.keyDone {
		r.key, r.keyDone = es.ToPropertyKey(a, r.name), true
	}
	return r.key
}

func (r *reference) thisValue() value.Value {
	switch r.kind {
	case refSuper:
		return r.this
	case refBinding:
		return withBaseObject(r.place)
	case refProperty, refPrivate:
	}
	return r.base
}

func (r *reference) getValue(frm *frame) value.Value {
	a := frm.agent
	switch r.kind {
	case refBinding:
		return r.b.getAt(frm, r.place)
	case refPrivate:
		baseObj := es.ReferenceBaseObject(a, r.base, r.private.Description.Value(), r.source, es.BaseGet)
		return es.PrivateGet(a, baseObj, r.private)
	case refProperty, refSuper:
	}
	baseObj := es.ReferenceBaseObject(a, r.base, r.name, r.source, es.BaseGet)
	return baseObj.Get(a, r.propertyKey(a), r.thisValue())
}

func (r *reference) putValue(frm *frame, val value.Value) {
	a := frm.agent
	switch r.kind {
	case refBinding:
		r.b.putAt(frm, r.place, val)
		return
	case refPrivate:
		baseObj := es.ReferenceBaseObject(a, r.base, r.private.Description.Value(), r.source, es.BasePut)
		es.PrivateSet(a, baseObj, r.private, val)
		return
	case refProperty, refSuper:
	}
	baseObj := es.ReferenceBaseObject(a, r.base, r.name, r.source, es.BasePut)
	k := r.propertyKey(a)
	if !baseObj.Set(a, k, val, r.thisValue()) && r.strict {
		// Keeps the receiver out of the Go stack frame of a write that succeeds.
		es.ThrowNotAssignable(a, baseObj, r.thisValue(), k, r.source)
	}
}

// internalReference holds a reference that %MakeReference made.
func internalReference(r reference) value.Value {
	return (&es.Internal{V: &r}).Value()
}

func referenceOf(v value.Value) *reference {
	r, _ := es.InternalOf(v).V.(*reference)
	return r
}
