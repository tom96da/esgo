// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import "github.com/tom96da/esgo/internal/value"

// arguments is an arguments object. The [[ParameterMap]] of a mapped one holds the cells of the parameters that its
// indexes still alias, and is nil for an unmapped one.
type arguments struct {
	ordinary

	mapped map[uint32]*Cell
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

func newArguments(c *Agent, list []value.Value, kind *ObjectKind) *arguments {
	args := &arguments{}
	InitHeader(c, &args.Object, c.realm.Intrinsic(ObjectPrototype), kind)
	args.slots = args.inline[:0:inlineSlots]
	args.store(keyLength, DataDescriptor(value.Number(float64(len(list))), AttrWritable|AttrConfigurable), false)
	dense := make([]value.Value, len(list))
	copy(dense, list)
	args.elems.set(dense)
	values := c.realm.Intrinsic(ArrayPrototypeValues)
	iterator := value.Undefined()
	if values != nil {
		iterator = values.Value()
	}
	iteratorKey := value.AtomKey(value.SymbolIterator.Symbol())
	args.store(iteratorKey, DataDescriptor(iterator, AttrWritable|AttrConfigurable), false)
	return args
}

// CreateUnmappedArgumentsObject returns the arguments object of a strict function or one with a parameter list that
// is not simple.
func CreateUnmappedArgumentsObject(c *Agent, list []value.Value) *Object {
	a := newArguments(c, list, unmappedArgumentsKind)
	thrower := c.realm.Intrinsic(ThrowTypeError).Value()
	a.store(keyCallee, AccessorDescriptor(thrower, thrower, 0), false)
	return &a.Object
}

// CreateMappedArgumentsObject returns the arguments object of f whose index i aliases the cell params[i], unless
// that is nil.
func CreateMappedArgumentsObject(c *Agent, f *Function, params []*Cell, list []value.Value) *Object {
	a := newArguments(c, list, mappedArgumentsKind)
	a.mapped = map[uint32]*Cell{}
	for i, cell := range params {
		if cell != nil && i < len(list) {
			a.mapped[uint32(i&maxUint32)] = cell
		}
	}
	a.store(keyCallee, DataDescriptor(f.Value(), AttrWritable|AttrConfigurable), false)
	return &a.Object
}

// mappedCell returns the cell that the index key k aliases, and nil when it aliases none.
func mappedCell(o *Object, k value.Key) *Cell {
	if !k.IsIndex() {
		return nil
	}
	return As[arguments](o).mapped[k.Index()]
}

func argumentsGetOwnProperty(c *Agent, o *Object, k value.Key) (PropertyDescriptor, bool) {
	desc, ok := o.OrdinaryGetOwnProperty(c, k)
	if !ok {
		return desc, false
	}
	if cell := mappedCell(o, k); cell != nil {
		desc.Value = cell.V
	}
	return desc, true
}

func argumentsDefineOwnProperty(c *Agent, obj *Object, k value.Key, desc PropertyDescriptor) bool {
	cell := mappedCell(obj, k)
	newDesc := desc
	if cell != nil && desc.IsData() && !desc.has(HasValue) && desc.has(HasWritable) && desc.Attrs&AttrWritable == 0 {
		newDesc.Value = cell.V
		newDesc.Has |= HasValue
	}
	if !obj.OrdinaryDefineOwnProperty(c, k, newDesc) {
		return false
	}
	if cell == nil {
		return true
	}
	if desc.IsAccessor() {
		delete(As[arguments](obj).mapped, k.Index())
		return true
	}
	if desc.has(HasValue) {
		cell.V = desc.Value
	}
	if desc.has(HasWritable) && desc.Attrs&AttrWritable == 0 {
		delete(As[arguments](obj).mapped, k.Index())
	}
	return true
}

func argumentsGet(c *Agent, o *Object, k value.Key, receiver value.Value) value.Value {
	if cell := mappedCell(o, k); cell != nil {
		return cell.V
	}
	return o.OrdinaryGet(c, k, receiver)
}

func argumentsSet(c *Agent, o *Object, k value.Key, v, receiver value.Value) bool {
	if value.SameValue(o.Value(), receiver) {
		if cell := mappedCell(o, k); cell != nil {
			cell.V = v
		}
	}
	return o.OrdinarySet(c, k, v, receiver)
}

func argumentsDelete(c *Agent, o *Object, k value.Key) bool {
	cell := mappedCell(o, k)
	if !o.OrdinaryDelete(c, k) {
		return false
	}
	if cell != nil {
		delete(As[arguments](o).mapped, k.Index())
	}
	return true
}
