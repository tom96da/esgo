// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import "github.com/tom96da/esgo/internal/value"

// arguments is an arguments object. The [[ParameterMap]] of a mapped one holds the cells of the parameters that its
// indexes still alias, and is nil for an unmapped one.
type arguments struct {
	ordinary

	parameterMap map[uint32]*Cell
}

//nolint:gochecknoglobals // a kind is a fixed table that every agent shares
var (
	unmappedArgumentsKind = &ObjectKind{Name: "Arguments"}
	mappedArgumentsKind   = &ObjectKind{
		Name:              "Arguments",
		GetOwnProperty:    argumentsGetOwnProperty,
		DefineOwnProperty: argumentsDefineOwnProperty,
		Get:               argumentsGet,
		Set:               argumentsSet,
		Delete:            argumentsDelete,
		// Its [[Get]] reads a mapped value that its [[GetOwnProperty]] gives as well, and its [[Set]] updates the
		// map only for itself as the receiver.
		OrdinaryAsPrototype: true,
	}
)

//nolint:gochecknoglobals // a key of arguments objects, interned once for the process
var keyCallee = value.KeyFromGo("callee")

// IsArguments reports whether o has a [[ParameterMap]].
func IsArguments(o *Object) bool {
	return o.shape.kind == unmappedArgumentsKind || o.shape.kind == mappedArgumentsKind
}

// mappedCell returns the cell that the index key k aliases, and nil when it aliases none.
func mappedCell(o *Object, k value.Key) *Cell {
	if !k.IsIndex() {
		return nil
	}
	return As[arguments](o).parameterMap[k.Index()]
}

func argumentsGetOwnProperty(a *Agent, o *Object, k value.Key) (PropertyDescriptor, bool) {
	desc, ok := o.OrdinaryGetOwnProperty(a, k)
	if !ok {
		return desc, false
	}
	if cell := mappedCell(o, k); cell != nil {
		desc.Value = cell.V
	}
	return desc, true
}

func argumentsDefineOwnProperty(a *Agent, o *Object, k value.Key, desc PropertyDescriptor) bool {
	cell := mappedCell(o, k)
	newDesc := desc
	if cell != nil && desc.IsData() && !desc.has(HasValue) && desc.has(HasWritable) && desc.Attrs&AttrWritable == 0 {
		newDesc.Value = cell.V
		newDesc.Has |= HasValue
	}
	if !o.OrdinaryDefineOwnProperty(a, k, newDesc) {
		return false
	}
	if cell == nil {
		return true
	}
	if desc.IsAccessor() {
		delete(As[arguments](o).parameterMap, k.Index())
		return true
	}
	if desc.has(HasValue) {
		cell.V = desc.Value
	}
	if desc.has(HasWritable) && desc.Attrs&AttrWritable == 0 {
		delete(As[arguments](o).parameterMap, k.Index())
	}
	return true
}

func argumentsGet(a *Agent, o *Object, k value.Key, receiver value.Value) value.Value {
	if cell := mappedCell(o, k); cell != nil {
		return cell.V
	}
	return o.OrdinaryGet(a, k, receiver)
}

func argumentsSet(a *Agent, o *Object, k value.Key, v, receiver value.Value) bool {
	if value.SameValue(o.Value(), receiver) {
		if cell := mappedCell(o, k); cell != nil {
			cell.V = v
		}
	}
	return o.OrdinarySet(a, k, v, receiver)
}

func argumentsDelete(a *Agent, o *Object, k value.Key) bool {
	cell := mappedCell(o, k)
	if !o.OrdinaryDelete(a, k) {
		return false
	}
	if cell != nil {
		delete(As[arguments](o).parameterMap, k.Index())
	}
	return true
}

func newArguments(a *Agent, list []value.Value, kind *ObjectKind) *arguments {
	args := &arguments{}
	InitHeader(a, &args.Object, a.realm.Intrinsic(ObjectPrototype), kind)
	args.slots = args.inline[:0:inlineSlots]
	args.store(keyLength, DataDescriptor(value.Number(float64(len(list))), AttrWritable|AttrConfigurable), false)
	dense := make([]value.Value, len(list))
	copy(dense, list)
	args.elems.set(dense)
	values := a.realm.Intrinsic(ArrayPrototypeValues)
	iterator := value.Undefined()
	if values != nil {
		iterator = values.Value()
	}
	args.store(keyIterator, DataDescriptor(iterator, AttrWritable|AttrConfigurable), false)
	return args
}

// CreateUnmappedArgumentsObject returns the arguments object of a strict function or one with a parameter list that
// is not simple.
func CreateUnmappedArgumentsObject(a *Agent, list []value.Value) *Object {
	args := newArguments(a, list, unmappedArgumentsKind)
	thrower := a.realm.Intrinsic(ThrowTypeError).Value()
	args.store(keyCallee, AccessorDescriptor(thrower, thrower, 0), false)
	return &args.Object
}

// CreateMappedArgumentsObject returns the arguments object of f whose index i aliases the cell params[i], unless
// that is nil.
func CreateMappedArgumentsObject(a *Agent, f *Function, params []*Cell, list []value.Value) *Object {
	args := newArguments(a, list, mappedArgumentsKind)
	args.parameterMap = map[uint32]*Cell{}
	for i, cell := range params {
		if cell != nil && i < len(list) {
			args.parameterMap[uint32(i&maxUint32)] = cell
		}
	}
	args.store(keyCallee, DataDescriptor(f.Value(), AttrWritable|AttrConfigurable), false)
	return &args.Object
}
