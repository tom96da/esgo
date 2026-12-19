// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// Iteration (27.1).

// iterationKind is what the iterator of a collection gives for each element.
type iterationKind uint8

const (
	iterateKeys iterationKind = iota
	iterateValues
	iterateEntries
)

// iteratorPrototype is the this value of the methods of %Iterator.prototype%, which take any value.
type iteratorPrototype struct{ this value.Value }

func asIteratorPrototype(_ *es.Agent, v value.Value) (iteratorPrototype, bool) {
	return iteratorPrototype{v}, true
}

var iteratorPrototypeBuiltin = es.BuiltinObject[iteratorPrototype]{
	Name:      "Iterator.prototype",
	Intrinsic: es.IteratorPrototype,
	This:      asIteratorPrototype,
	Properties: []es.Property[iteratorPrototype]{
		{Symbol: value.SymbolIterator, Method: iteratorPrototype.iterator},
	},
}

// iterator is the Symbol.iterator method of %Iterator.prototype%, which makes an iterator iterable.
func (recv iteratorPrototype) iterator(_ *es.Agent, _ []value.Value) value.Value {
	return recv.this
}

// asyncIteratorPrototype is the this value of the methods of %AsyncIteratorPrototype%, which take any value.
type asyncIteratorPrototype struct{ this value.Value }

func asAsyncIteratorPrototype(_ *es.Agent, v value.Value) (asyncIteratorPrototype, bool) {
	return asyncIteratorPrototype{v}, true
}

var asyncIteratorPrototypeBuiltin = es.BuiltinObject[asyncIteratorPrototype]{
	Name:      "%AsyncIteratorPrototype%",
	Intrinsic: es.AsyncIteratorPrototype,
	This:      asAsyncIteratorPrototype,
	Properties: []es.Property[asyncIteratorPrototype]{
		{Symbol: value.SymbolAsyncIterator, Method: asyncIteratorPrototype.asyncIterator},
	},
}

// asyncIterator is the Symbol.asyncIterator method of %AsyncIteratorPrototype%, which makes an async iterator iterable.
func (recv asyncIteratorPrototype) asyncIterator(_ *es.Agent, _ []value.Value) value.Value {
	return recv.this
}
