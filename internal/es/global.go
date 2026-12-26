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

func (r *Realm) HasBinding(a *Agent, name *value.Atom) bool {
	return r.lexical[name] != nil || r.globalObject.HasProperty(a, value.AtomKey(name))
}

func (r *Realm) CreateMutableBinding(name *value.Atom) *GlobalLexical {
	return r.createLexical(name, false)
}

func (r *Realm) CreateImmutableBinding(name *value.Atom) *GlobalLexical {
	return r.createLexical(name, true)
}

// createLexical creates the declarative binding name in its temporal dead zone.
func (r *Realm) createLexical(name *value.Atom, isConst bool) *GlobalLexical {
	if r.lexical == nil {
		r.lexical = map[*value.Atom]*GlobalLexical{}
	}
	b := &GlobalLexical{Cell: Cell{V: value.Uninitialized()}, Const: isConst}
	r.lexical[name] = b
	return b
}

// SetMutableBinding requires a name that the environment binds.
func (r *Realm) SetMutableBinding(a *Agent, name *value.Atom, val value.Value, strict bool) {
	if b := r.lexical[name]; b != nil {
		switch {
		case b.V.IsUninitialized():
			ThrowUninitialized(a, value.AtomKey(name))
		case b.Const:
			ThrowAssignToConstant(a, value.AtomKey(name))
		}
		b.V = val
		return
	}
	ObjectEnvironmentSetMutableBinding(a, r.globalObject, name, val, strict)
}

// GetBindingValue requires a name that the environment binds.
func (r *Realm) GetBindingValue(a *Agent, name *value.Atom, strict bool) value.Value {
	if b := r.lexical[name]; b != nil {
		if b.V.IsUninitialized() {
			ThrowUninitialized(a, value.AtomKey(name))
		}
		return b.V
	}
	if r.globalObject.plain() { // Avoids searching twice for most variables.
		if i := r.globalObject.shape.find(name); i >= 0 {
			return readStored(a, r.globalObject.slots[i], r.globalObject.shape.props[i].attrs, r.globalObject.Value())
		}
	}
	k := value.AtomKey(name)
	if !r.globalObject.HasProperty(a, k) {
		if strict {
			ThrowNotDefined(a, k)
		}
		return value.Undefined()
	}
	return r.globalObject.Get(a, k, r.globalObject.Value())
}

func (r *Realm) DeleteBinding(a *Agent, name *value.Atom) bool {
	if r.lexical[name] != nil {
		return false
	}
	k := value.AtomKey(name)
	if HasOwnProperty(a, r.globalObject, k) {
		return r.globalObject.Delete(a, k)
	}
	return true
}

// HasLexicalDeclaration is the method of that name of the global Environment Record.
func (r *Realm) HasLexicalDeclaration(name *value.Atom) bool { return r.lexical[name] != nil }

// HasRestrictedGlobalProperty is the method of that name of the global Environment Record.
func (r *Realm) HasRestrictedGlobalProperty(a *Agent, name *value.Atom) bool {
	existing, ok := r.globalObject.GetOwnProperty(a, value.AtomKey(name))
	return ok && existing.Attrs&AttrConfigurable == 0
}

// CanDeclareGlobalVar is the method of that name of the global Environment Record.
func (r *Realm) CanDeclareGlobalVar(a *Agent, name *value.Atom) bool {
	return HasOwnProperty(a, r.globalObject, value.AtomKey(name)) || r.globalObject.IsExtensible(a)
}

// CanDeclareGlobalFunction is the method of that name of the global Environment Record.
func (r *Realm) CanDeclareGlobalFunction(a *Agent, name *value.Atom) bool {
	existing, ok := r.globalObject.GetOwnProperty(a, value.AtomKey(name))
	switch {
	case !ok:
		return r.globalObject.IsExtensible(a)
	case existing.Attrs&AttrConfigurable != 0:
		return true
	}
	return existing.IsData() && existing.Attrs&(AttrWritable|AttrEnumerable) == AttrWritable|AttrEnumerable
}

// CreateGlobalVarBinding is the method of that name of the global Environment Record.
func (r *Realm) CreateGlobalVarBinding(a *Agent, name *value.Atom, deletable bool) {
	k := value.AtomKey(name)
	if HasOwnProperty(a, r.globalObject, k) || !r.globalObject.IsExtensible(a) {
		return
	}
	attrs := AttrWritable | AttrEnumerable
	if deletable {
		attrs |= AttrConfigurable
	}
	DefinePropertyOrThrow(a, r.globalObject, k, DataDescriptor(value.Undefined(), attrs))
	ObjectEnvironmentSetMutableBinding(a, r.globalObject, name, value.Undefined(), false)
}

// CreateGlobalFunctionBinding is the method of that name of the global Environment Record.
func (r *Realm) CreateGlobalFunctionBinding(a *Agent, name *value.Atom, val value.Value, deletable bool) {
	k := value.AtomKey(name)
	desc := PropertyDescriptor{Value: val, Has: HasValue}
	if existing, ok := r.globalObject.GetOwnProperty(a, k); !ok || existing.Attrs&AttrConfigurable != 0 {
		attrs := AttrWritable | AttrEnumerable
		if deletable {
			attrs |= AttrConfigurable
		}
		desc = DataDescriptor(val, attrs)
	}
	DefinePropertyOrThrow(a, r.globalObject, k, desc)
	Set(a, r.globalObject, k, val, false)
}
