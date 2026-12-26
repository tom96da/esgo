// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package exec

import (
	"slices"
	"sync"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// namespace is a module namespace exotic object.
type namespace struct {
	es.Object

	exports  []value.Key // In the order of the code units of the names.
	bindings map[value.Key]namespaceBinding
}

// namespaceBinding is the cell of an export, or the module of a namespace export, whose namespace is made on first
// read.
type namespaceBinding struct {
	cell *es.Cell
	mod  *Module
}

// export is an export name with its resolved binding.
type export struct {
	name    string
	binding *ResolvedBinding
}

//nolint:gochecknoglobals // a kind is a fixed table that every agent shares
var (
	namespaceKind     = &es.ObjectKind{Name: "Module"}
	namespaceKindOnce sync.Once
)

// setNamespaceMethods fills the table on the first namespace, as the methods lead back to the creation of namespaces
// and so cannot be part of the table's initializer.
func setNamespaceMethods() {
	*namespaceKind = es.ObjectKind{
		Name:              "Module",
		GetPrototypeOf:    func(*es.Agent, *es.Object) *es.Object { return nil },
		SetPrototypeOf:    func(_ *es.Agent, _, proto *es.Object) bool { return proto == nil },
		IsExtensible:      func(*es.Agent, *es.Object) bool { return false },
		PreventExtensions: func(*es.Agent, *es.Object) bool { return true },
		GetOwnProperty:    namespaceGetOwnProperty,
		DefineOwnProperty: namespaceDefineOwnProperty,
		HasProperty:       namespaceHasProperty,
		Get:               namespaceGet,
		Set:               func(*es.Agent, *es.Object, value.Key, value.Value, value.Value) bool { return false },
		Delete:            namespaceDelete,
		OwnPropertyKeys:   namespaceOwnPropertyKeys,
	}
}

func namespaceOf(o *es.Object) *namespace { return es.As[namespace](o) }

func namespaceGetOwnProperty(a *es.Agent, o *es.Object, k value.Key) (es.PropertyDescriptor, bool) {
	if k.IsSymbol() {
		return o.OrdinaryGetOwnProperty(a, k)
	}
	if _, ok := namespaceOf(o).bindings[k]; !ok {
		return es.PropertyDescriptor{}, false
	}
	v := namespaceGet(a, o, k, o.Value())
	return es.DataDescriptor(v, es.AttrWritable|es.AttrEnumerable), true
}

func namespaceDefineOwnProperty(a *es.Agent, o *es.Object, k value.Key, desc es.PropertyDescriptor) bool {
	if k.IsSymbol() {
		return o.OrdinaryDefineOwnProperty(a, k, desc)
	}
	current, ok := namespaceGetOwnProperty(a, o, k)
	switch {
	case !ok,
		desc.Has&es.HasConfigurable != 0 && desc.Attrs&es.AttrConfigurable != 0,
		desc.Has&es.HasEnumerable != 0 && desc.Attrs&es.AttrEnumerable == 0,
		desc.IsAccessor(),
		desc.Has&es.HasWritable != 0 && desc.Attrs&es.AttrWritable == 0:
		return false
	case desc.Has&es.HasValue != 0:
		return value.SameValue(desc.Value, current.Value)
	}
	return true
}

func namespaceHasProperty(a *es.Agent, o *es.Object, k value.Key) bool {
	if k.IsSymbol() {
		return o.OrdinaryHasProperty(a, k)
	}
	_, ok := namespaceOf(o).bindings[k]
	return ok
}

func namespaceGet(a *es.Agent, o *es.Object, k value.Key, receiver value.Value) value.Value {
	if k.IsSymbol() {
		return o.OrdinaryGet(a, k, receiver)
	}
	binding, ok := namespaceOf(o).bindings[k]
	switch {
	case !ok:
		return value.Undefined()
	case binding.mod != nil:
		return GetModuleNamespace(a, binding.mod).Value()
	}
	v := binding.cell.V
	if v.IsUninitialized() {
		es.ThrowUninitialized(a, k)
	}
	return v
}

func namespaceDelete(a *es.Agent, o *es.Object, k value.Key) bool {
	if k.IsSymbol() {
		return o.OrdinaryDelete(a, k)
	}
	_, ok := namespaceOf(o).bindings[k]
	return !ok
}

func namespaceOwnPropertyKeys(a *es.Agent, o *es.Object) []value.Key {
	return append(slices.Clone(namespaceOf(o).exports), o.OrdinaryOwnPropertyKeys(a)...)
}

// moduleNamespaceCreate is ModuleNamespaceCreate. A cell of an export is the exporter's own cell, which exists from the
// creation of its module, so the namespace keeps it.
func moduleNamespaceCreate(a *es.Agent, exports []export) *es.Object {
	namespaceKindOnce.Do(setNamespaceMethods)
	object := &namespace{bindings: make(map[value.Key]namespaceBinding, len(exports))}
	es.InitHeader(a, &object.Object, nil, namespaceKind)
	type sortKey struct {
		key  value.Key
		name value.String
	}
	keys := make([]sortKey, 0, len(exports))
	for _, e := range exports {
		key, s := keyOf(e.name)
		keys = append(keys, sortKey{key: key, name: s})
		if e.binding.Namespace {
			object.bindings[key] = namespaceBinding{mod: e.binding.Module}
		} else {
			object.bindings[key] = namespaceBinding{cell: e.binding.Module.Environment[e.binding.BindingName]}
		}
	}
	slices.SortFunc(keys, func(x, y sortKey) int { return value.Compare(x.name, y.name) })
	for _, k := range keys {
		object.exports = append(object.exports, k.key)
	}
	tag, _ := value.FromGo("Module")
	object.DefineAtCreation(value.AtomKey(value.SymbolToStringTag.Symbol()), es.DataDescriptor(tag.Value(), 0))
	return &object.Object
}

// keyOf returns the property key of the export name, which the IR holds in WTF-8.
func keyOf(name string) (value.Key, value.String) {
	s, _ := value.FromWTF8(name)
	return value.KeyFromString(s), s
}
