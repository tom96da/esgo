// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// Array Iterator Objects (23.1.5).

// createArrayIterator is CreateArrayIterator.
func createArrayIterator(c *es.Agent, array *es.Object, kind iterationKind) value.Value {
	proto := c.Realm().Intrinsic(es.ArrayIteratorPrototype)
	return es.Create(c, proto, arrayIteratorKind, &arrayIteratorObject{source: array, kind: kind}).Value()
}

// arrayIteratorObject is an Array Iterator over the elements of source, which is nil once the iterator is done.
type arrayIteratorObject struct {
	es.Object

	source *es.Object
	index  float64
	kind   iterationKind
}

var arrayIteratorKind = &es.ObjectKind{Name: "Array Iterator"}

// asArrayIterator returns the Array Iterator in v, and false when v is none.
func asArrayIterator(_ *es.Agent, v value.Value) (*arrayIteratorObject, bool) {
	return es.OfKind[arrayIteratorObject](v, arrayIteratorKind)
}

var arrayIteratorPrototypeBuiltin = es.BuiltinObject[*arrayIteratorObject]{
	Name:      "%ArrayIteratorPrototype%",
	Intrinsic: es.ArrayIteratorPrototype,
	Proto:     es.IteratorPrototype,
	This:      asArrayIterator,
	What:      "an Array Iterator",
	Properties: []es.Property[*arrayIteratorObject]{
		{Name: "next", Method: (*arrayIteratorObject).next},
		{Symbol: value.SymbolToStringTag, Value: "Array Iterator", Attrs: es.ConfigurableOnly},
	},
}

func (iter *arrayIteratorObject) next(c *es.Agent, _ []value.Value) value.Value {
	if iter.source == nil {
		return es.CreateIteratorResultObject(c, value.Undefined(), true).Value()
	}
	if iter.index >= es.LengthOfArrayLike(c, iter.source) {
		iter.source = nil
		return es.CreateIteratorResultObject(c, value.Undefined(), true).Value()
	}
	index := iter.index
	iter.index++
	if iter.kind == iterateKeys {
		return es.CreateIteratorResultObject(c, value.Number(index), false).Value()
	}
	v := iter.source.Get(c, value.KeyFromNumber(index), iter.source.Value())
	if iter.kind == iterateEntries {
		v = es.CreateArrayFromList(c, []value.Value{value.Number(index), v}).Value()
	}
	return es.CreateIteratorResultObject(c, v, false).Value()
}
