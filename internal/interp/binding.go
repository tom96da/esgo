// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package interp

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/ir"
	"github.com/tom96da/esgo/internal/value"
)

// binding is a compiled reference to a binding. A static one reads and writes a slot, a capture or a cell, and the
// others resolve their name at run time.
type binding struct {
	ref    ir.Ref
	name   *value.Atom
	strict bool
	kind   ir.LocalKind
	check  bool // The access checks the temporal dead zone.
	read   func(frm *frame) value.Value
	write  func(frm *frame, v value.Value)
	scopes []*binding // For RefDynamic, the with objects and eval variable objects.
	with   []bool     // For RefDynamic, whether each scope is a with object.
	back   *binding   // For RefDynamic, the static fallback.
}

// placeKind is what a binding resolved to, the base of a Reference Record.
type placeKind uint8

const (
	placeStatic       placeKind = iota // A declarative binding the IR resolved.
	placeGlobal                        // The global environment.
	placeObject                        // A with object.
	placeEvalVars                      // An eval variable object, which is declarative.
	placeUnresolvable                  // No binding.
)

// place is a resolved binding.
type place struct {
	kind placeKind
	obj  *es.Object
	b    *binding // The static binding for placeStatic.
}

func (cp *compiler) binding(r ir.Ref) *binding {
	b := &binding{ref: r, name: value.Intern(r.Name), strict: cp.src.Strict, check: r.Check}
	switch r.Kind {
	case ir.RefLocal:
		cp.localAccess(b, r.Local.Index, r.Local.Boxed)
		b.kind = r.Local.Kind
	case ir.RefCapture:
		i := r.Index
		b.kind = cp.src.Captures[i].Local.Kind
		b.read = func(frm *frame) value.Value { return frm.caps[i].V }
		b.write = func(frm *frame, v value.Value) { frm.caps[i].V = v }
	case ir.RefCell:
		cell := cp.unit.module.Environment[r.Name]
		b.kind = cp.unit.module.Code.Binding(r.Name).Kind
		b.read = func(*frame) value.Value { return cell.V }
		b.write = func(_ *frame, v value.Value) { cell.V = v }
	case ir.RefDynamic:
		for _, s := range r.Scopes {
			sb := cp.binding(s)
			b.scopes = append(b.scopes, sb)
			b.with = append(b.with, sb.kind == ir.LocalWithObject)
		}
		b.back = cp.binding(*r.Fallback)
	case ir.RefGlobal, ir.RefNone:
	}
	return b
}

func (*compiler) localAccess(b *binding, slot int, boxed bool) {
	if boxed {
		b.read = func(frm *frame) value.Value { return es.CellOf(frm.slots[slot]).V }
		b.write = func(frm *frame, v value.Value) { es.CellOf(frm.slots[slot]).V = v }
		return
	}
	b.read = func(frm *frame) value.Value { return frm.slots[slot] }
	b.write = func(frm *frame, v value.Value) { frm.slots[slot] = v }
}

func (b *binding) isStatic() bool { return b.read != nil }

// resolve is ResolveBinding.
func (b *binding) resolve(frm *frame) place {
	switch b.ref.Kind {
	case ir.RefGlobal:
		if frm.agent.Realm().HasGlobalBinding(frm.agent, b.name) {
			return place{kind: placeGlobal}
		}
		return place{kind: placeUnresolvable}
	case ir.RefDynamic:
		return b.resolveDynamic(frm)
	case ir.RefLocal, ir.RefCapture, ir.RefCell, ir.RefNone:
	}
	return place{kind: placeStatic, b: b}
}

func (b *binding) resolveDynamic(frm *frame) place {
	k := value.AtomKey(b.name)
	for i, s := range b.scopes {
		obj := es.ObjectOf(s.read(frm))
		if b.with[i] {
			if hasWithBinding(frm.agent, obj, k) {
				return place{kind: placeObject, obj: obj}
			}
		} else if es.HasOwnProperty(frm.agent, obj, k) {
			return place{kind: placeEvalVars, obj: obj}
		}
	}
	return b.back.resolve(frm)
}

// hasWithBinding is HasBinding of an object environment record of a with statement.
func hasWithBinding(a *es.Agent, obj *es.Object, k value.Key) bool {
	if !obj.HasProperty(a, k) {
		return false
	}
	unscopables := es.ObjectOf(obj.Get(a, value.AtomKey(value.SymbolUnscopables.Symbol()), obj.Value()))
	return unscopables == nil || !es.ToBoolean(unscopables.Get(a, k, unscopables.Value()))
}

// get is GetValue of the binding.
func (b *binding) get(frm *frame) value.Value {
	if b.read != nil {
		return b.getStatic(frm)
	}
	return b.getAt(frm, b.resolve(frm))
}

func (b *binding) getStatic(frm *frame) value.Value {
	v := b.read(frm)
	if b.check && v.IsUninitialized() {
		b.throwUninitialized(frm)
	}
	return v
}

func (b *binding) getAt(frm *frame, p place) value.Value {
	a := frm.agent
	switch p.kind {
	case placeStatic:
		return p.b.getStatic(frm)
	case placeGlobal:
		return a.Realm().GetGlobalBindingValue(a, b.name, b.strict)
	case placeObject:
		k := value.AtomKey(b.name)
		if !p.obj.HasProperty(a, k) {
			if b.strict {
				b.throwUndefined(frm)
			}
			return value.Undefined()
		}
		return p.obj.Get(a, k, p.obj.Value())
	case placeEvalVars:
		return p.obj.Get(a, value.AtomKey(b.name), p.obj.Value())
	case placeUnresolvable:
	}
	b.throwUndefined(frm)
	return value.Undefined()
}

// put is PutValue of the binding, which resolves it now.
func (b *binding) put(frm *frame, v value.Value) {
	if b.read != nil {
		b.putStatic(frm, v)
		return
	}
	b.putAt(frm, b.resolve(frm), v)
}

func (b *binding) putStatic(frm *frame, val value.Value) {
	if b.check && b.read(frm).IsUninitialized() {
		b.throwUninitialized(frm)
	}
	if b.kind.Immutable() {
		if b.kind == ir.LocalFuncName && !b.strict {
			return
		}
		es.ThrowAssignToConstant(frm.agent, value.AtomKey(b.name))
	}
	b.write(frm, val)
}

func (b *binding) putAt(frm *frame, p place, val value.Value) {
	a := frm.agent
	k := value.AtomKey(b.name)
	switch p.kind {
	case placeStatic:
		p.b.putStatic(frm, val)
	case placeGlobal:
		a.Realm().SetGlobalMutableBinding(a, b.name, val, b.strict)
	case placeObject:
		if !p.obj.HasProperty(a, k) && b.strict {
			b.throwUndefined(frm)
		}
		es.Set(a, p.obj, k, val, b.strict)
	case placeEvalVars:
		if !es.HasOwnProperty(a, p.obj, k) {
			if b.strict {
				b.throwUndefined(frm)
			}
			es.CreateDataPropertyOrThrow(a, p.obj, k, val)
			return
		}
		es.Set(a, p.obj, k, val, b.strict)
	case placeUnresolvable:
		if b.strict {
			b.throwUndefined(frm)
		}
		es.Set(a, a.Realm().Global(), k, val, false)
	}
}

// initialize is InitializeBinding, which ends a temporal dead zone without the checks of an assignment.
func (b *binding) initialize(frm *frame, val value.Value) {
	if b.read != nil {
		b.write(frm, val)
		return
	}
	if b.ref.Kind == ir.RefGlobal {
		if lex := frm.agent.Realm().Lexical(b.name); lex != nil {
			lex.V = val
			return
		}
	}
	b.put(frm, val)
}

// thisAt is the this value of a call through the binding, WithBaseObject of its environment.
func thisAt(p place) value.Value {
	if p.kind == placeObject {
		return p.obj.Value()
	}
	return value.Undefined()
}

// deleteAt is the delete operator on the binding.
func (b *binding) deleteAt(frm *frame, p place) bool {
	a := frm.agent
	switch p.kind {
	case placeGlobal:
		return a.Realm().DeleteGlobalBinding(a, b.name)
	case placeObject, placeEvalVars:
		return p.obj.Delete(a, value.AtomKey(b.name))
	case placeUnresolvable:
		return true
	case placeStatic:
	}
	return false
}

func (b *binding) throwUninitialized(frm *frame) {
	if b.kind == ir.LocalThis {
		es.ThrowThisBeforeSuper(frm.agent)
	}
	es.ThrowUninitialized(frm.agent, value.AtomKey(b.name))
}

func (b *binding) throwUndefined(frm *frame) {
	es.ThrowNotDefined(frm.agent, value.AtomKey(b.name))
}
