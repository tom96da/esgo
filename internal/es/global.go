// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import "github.com/tom96da/esgo/internal/value"

// The global environment of a realm is its global object and the let, const and class declarations of its scripts.

// GlobalLexical is a binding of the declarative record of a global environment.
type GlobalLexical struct {
	Cell

	Const bool
}

// Lexical returns the declarative binding name, and nil when there is none.
func (r *Realm) Lexical(name *value.Atom) *GlobalLexical { return r.lexical[name] }

// CreateLexical creates the declarative binding name in its temporal dead zone.
func (r *Realm) CreateLexical(name *value.Atom, isConst bool) *GlobalLexical {
	if r.lexical == nil {
		r.lexical = map[*value.Atom]*GlobalLexical{}
	}
	b := &GlobalLexical{Cell: Cell{V: value.Uninitialized()}, Const: isConst}
	r.lexical[name] = b
	return b
}

// HasGlobalBinding is HasBinding of the global environment.
func (r *Realm) HasGlobalBinding(c *Agent, name *value.Atom) bool {
	return r.lexical[name] != nil || r.global.HasProperty(c, value.AtomKey(name))
}

// SetGlobalMutableBinding is SetMutableBinding of the global environment for a name that it binds.
func (r *Realm) SetGlobalMutableBinding(c *Agent, name *value.Atom, val value.Value, strict bool) {
	if b := r.lexical[name]; b != nil {
		switch {
		case b.V.IsUninitialized():
			ThrowUninitialized(c, value.AtomKey(name))
		case b.Const:
			ThrowAssignToConstant(c, value.AtomKey(name))
		}
		b.V = val
		return
	}
	r.objectSetMutableBinding(c, name, val, strict)
}

// objectSetMutableBinding is SetMutableBinding of the object record.
func (r *Realm) objectSetMutableBinding(c *Agent, name *value.Atom, v value.Value, strict bool) {
	k := value.AtomKey(name)
	if !r.global.HasProperty(c, k) && strict {
		ThrowNotDefined(c, k)
	}
	Set(c, r.global, k, v, strict)
}

// GetGlobalBindingValue is GetBindingValue of the global environment for a name that it binds.
func (r *Realm) GetGlobalBindingValue(c *Agent, name *value.Atom, strict bool) value.Value {
	if b := r.lexical[name]; b != nil {
		if b.V.IsUninitialized() {
			ThrowUninitialized(c, value.AtomKey(name))
		}
		return b.V
	}
	if r.global.plain() { // Avoids searching twice for most variables.
		if i := r.global.shape.find(name); i >= 0 {
			return readStored(c, r.global.slots[i], r.global.shape.props[i].attrs, r.global.Value())
		}
	}
	k := value.AtomKey(name)
	if !r.global.HasProperty(c, k) {
		if strict {
			ThrowNotDefined(c, k)
		}
		return value.Undefined()
	}
	return r.global.Get(c, k, r.global.Value())
}

// DeleteGlobalBinding is DeleteBinding of the global environment.
func (r *Realm) DeleteGlobalBinding(c *Agent, name *value.Atom) bool {
	if r.lexical[name] != nil {
		return false
	}
	k := value.AtomKey(name)
	if HasOwnProperty(c, r.global, k) {
		return r.global.Delete(c, k)
	}
	return true
}

// HasLexicalDeclaration is the method of that name of the global Environment Record.
func (r *Realm) HasLexicalDeclaration(name *value.Atom) bool { return r.lexical[name] != nil }

// HasRestrictedGlobalProperty is the method of that name of the global Environment Record.
func (r *Realm) HasRestrictedGlobalProperty(c *Agent, name *value.Atom) bool {
	existing, ok := r.global.GetOwnProperty(c, value.AtomKey(name))
	return ok && existing.Attrs&AttrConfigurable == 0
}

// CanDeclareGlobalVar is the method of that name of the global Environment Record.
func (r *Realm) CanDeclareGlobalVar(c *Agent, name *value.Atom) bool {
	return HasOwnProperty(c, r.global, value.AtomKey(name)) || r.global.IsExtensible(c)
}

// CanDeclareGlobalFunction is the method of that name of the global Environment Record.
func (r *Realm) CanDeclareGlobalFunction(c *Agent, name *value.Atom) bool {
	existing, ok := r.global.GetOwnProperty(c, value.AtomKey(name))
	switch {
	case !ok:
		return r.global.IsExtensible(c)
	case existing.Attrs&AttrConfigurable != 0:
		return true
	}
	return existing.IsData() && existing.Attrs&(AttrWritable|AttrEnumerable) == AttrWritable|AttrEnumerable
}

// CreateGlobalVarBinding is the method of that name of the global Environment Record.
func (r *Realm) CreateGlobalVarBinding(c *Agent, name *value.Atom, deletable bool) {
	k := value.AtomKey(name)
	if HasOwnProperty(c, r.global, k) || !r.global.IsExtensible(c) {
		return
	}
	attrs := AttrWritable | AttrEnumerable
	if deletable {
		attrs |= AttrConfigurable
	}
	DefinePropertyOrThrow(c, r.global, k, DataDescriptor(value.Undefined(), attrs))
	r.objectSetMutableBinding(c, name, value.Undefined(), false)
}

// CreateGlobalFunctionBinding is the method of that name of the global Environment Record.
func (r *Realm) CreateGlobalFunctionBinding(c *Agent, name *value.Atom, val value.Value, deletable bool) {
	k := value.AtomKey(name)
	desc := PropertyDescriptor{Value: val, Has: HasValue}
	if existing, ok := r.global.GetOwnProperty(c, k); !ok || existing.Attrs&AttrConfigurable != 0 {
		attrs := AttrWritable | AttrEnumerable
		if deletable {
			attrs |= AttrConfigurable
		}
		desc = DataDescriptor(val, attrs)
	}
	DefinePropertyOrThrow(c, r.global, k, desc)
	Set(c, r.global, k, val, false)
}
