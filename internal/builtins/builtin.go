// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

var (
	keyLength      = value.KeyFromGo("length")
	keyName        = value.KeyFromGo("name")
	keyMessage     = value.KeyFromGo("message")
	keyConstructor = value.KeyFromGo("constructor")
	keySource      = value.KeyFromGo("source")
	keyIterator    = value.AtomKey(value.SymbolIterator.Symbol())
	keyToStringTag = value.AtomKey(value.SymbolToStringTag.Symbol())
)

// goValue returns a short Go text of the engine as a string value.
func goValue(g string) value.Value { return es.GoString(g).Value() }

// newAnonymousFunction is CreateBuiltinFunction for a function without a name, which a built-in makes while it runs.
func newAnonymousFunction(
	a *es.Agent, length int, steps es.Behaviour, //nolint:misspell // a name of the specification
) value.Value {
	return es.CreateBuiltinFunction(a, a.Realm(), value.Empty().Value(), length, steps).Value()
}

// primitiveOf returns v when it is a primitive of the kind k, or the primitive of that kind that v wraps.
func primitiveOf(v value.Value, k value.Kind) (value.Value, bool) {
	if v.Kind() == k {
		return v, true
	}
	if obj := es.ObjectOf(v); obj != nil {
		p, ok := es.PrimitiveOf(obj)
		return p, ok && p.Kind() == k
	}
	return v, false
}

// callable returns f as an object, and throws TypeError when it is not callable. A message names f by its role.
func callable(a *es.Agent, f value.Value, role string) *es.Object {
	obj := es.ObjectOf(f)
	if obj == nil || !obj.IsCallable() {
		a.ThrowTypeError(es.NotA(role, f, "a function"))
	}
	return obj
}

// requireObject returns v as an object, and throws TypeError when it is none. A message names v by its role.
func requireObject(a *es.Agent, v value.Value, role string) *es.Object {
	obj := es.ObjectOf(v)
	if obj == nil {
		a.ThrowTypeError(es.NotA(role, v, "an object"))
	}
	return obj
}

// requireWeakKey throws TypeError when k cannot be held weakly. A message names k by its role.
func requireWeakKey(a *es.Agent, k value.Value, role string) {
	if !es.CanBeHeldWeakly(a, k) {
		a.ThrowTypeError(es.NotA(role, k, "an object or a symbol that is not registered"))
	}
}

// requirePrototype throws TypeError when proto is neither an object nor null. The function called name takes it as a
// prototype.
func requirePrototype(a *es.Agent, proto value.Value, name string) {
	if !proto.IsObject() && !proto.IsNull() {
		a.ThrowTypeError(es.NotA("the proto of "+name, proto, "an object or null"))
	}
}

// tooManyElements is the message for an array whose length would pass 2^53 - 1.
const tooManyElements = "an array cannot have more than 2^53 - 1 elements"

// throwTooManyElements throws TypeError for an array whose length would pass 2^53 - 1.
func throwTooManyElements(a *es.Agent) {
	a.ThrowTypeError(tooManyElements)
}

// clamp returns the nearest to n of the numbers from 0 to upper.
func clamp(n, upper float64) float64 { return min(max(n, 0), upper) }

// toClampedEnd returns the end of a range, which is length when v is undefined and clamped as its start otherwise.
func toClampedEnd(a *es.Agent, v value.Value, length float64) float64 {
	if v.IsUndefined() {
		return length
	}
	return es.ToClampedIndex(a, v, length)
}

// addString adds s to builder, and throws RangeError once the string is too long.
func addString(a *es.Agent, builder *value.Builder, s value.String) {
	addSubstring(a, builder, s, 0, s.Len())
}

// addSubstring adds the units of s from i up to but not including j as addString adds a string.
func addSubstring(a *es.Agent, builder *value.Builder, s value.String, i, j int) {
	builder.AddString(s, i, j)
	if builder.Len() > value.MaxLength {
		es.ThrowInvalidStringLength(a)
	}
}

// buildString returns the string that builder holds, and throws RangeError past the maximum length.
func buildString(a *es.Agent, builder *value.Builder) value.String {
	s, ok := builder.Build()
	if !ok {
		es.ThrowInvalidStringLength(a)
	}
	return s
}

// appendDoubling is append with room for as many items again when there is none left. Keeps a long list from being
// copied in many small steps.
func appendDoubling[T any](list []T, item T) []T {
	if len(list) == cap(list) {
		grown := make([]T, len(list), max(2*len(list), 1))
		copy(grown, list)
		list = grown
	}
	return append(list, item)
}

// unitBlock is how many code units are read or written before the next safepoint.
const unitBlock = 1 << 12

// sharedUTF16 returns the units of s, which the caller must not change. Avoids a copy when s is UTF-16.
func sharedUTF16(s value.String) []uint16 {
	if units, ok := s.UTF16(); ok {
		return units
	}
	return s.ToUTF16()
}

// orNull returns obj as a value, which is null for none.
func orNull(obj *es.Object) value.Value {
	if obj == nil {
		return value.Null()
	}
	return obj.Value()
}

func arrayOfKeys(a *es.Agent, keys []value.Key) value.Value {
	list := make([]value.Value, len(keys))
	for i, k := range keys {
		list[i] = k.Value()
	}
	return es.CreateArrayFromList(a, list).Value()
}
