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
	_, ofTypedArray := es.AsTypedArray(c, array.Value())
	iter := &arrayIteratorObject{source: array, kind: kind, ofTypedArray: ofTypedArray}
	return es.Create(c, proto, arrayIteratorKind, iter).Value()
}

// arrayIteratorObject is an Array Iterator over the elements of source, which is nil once the iterator is done.
type arrayIteratorObject struct {
	es.Object

	source       *es.Object
	index        float64
	kind         iterationKind
	ofTypedArray bool // Avoids asking for the kind of the source at each step.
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
	source, index := iter.source, iter.index // Getting the length may call next again, which changes both.
	if source == nil {
		return es.CreateIteratorResultObject(c, value.Undefined(), true).Value()
	}
	if index >= iter.sourceLength(c) {
		iter.source = nil
		return es.CreateIteratorResultObject(c, value.Undefined(), true).Value()
	}
	iter.index = index + 1
	if iter.kind == iterateKeys {
		return es.CreateIteratorResultObject(c, value.Number(index), false).Value()
	}
	v := source.Get(c, value.KeyFromNumber(index), source.Value())
	if iter.kind == iterateEntries {
		v = es.CreateArrayFromList(c, []value.Value{value.Number(index), v}).Value()
	}
	return es.CreateIteratorResultObject(c, v, false).Value()
}

// sourceLength throws TypeError for a TypedArray that is out of bounds.
func (iter *arrayIteratorObject) sourceLength(c *es.Agent) float64 {
	if iter.ofTypedArray {
		return float64(typedArray{es.As[es.TypedArray](iter.source)}.validate(c))
	}
	return es.LengthOfArrayLike(c, iter.source)
}
