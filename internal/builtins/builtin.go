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
	keyIterator    = value.AtomKey(value.SymbolIterator.Symbol())
	keyToStringTag = value.AtomKey(value.SymbolToStringTag.Symbol())
)

// goValue returns a short Go text of the engine as a string value.
func goValue(g string) value.Value { return es.GoString(g).Value() }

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
func callable(c *es.Agent, f value.Value, role string) *es.Object {
	obj := es.ObjectOf(f)
	if obj == nil || !obj.IsCallable() {
		c.ThrowTypeError(es.NotA(role, f, "a function"))
	}
	return obj
}

// requireObject returns v as an object, and throws TypeError when it is none. A message names v by its role.
func requireObject(c *es.Agent, v value.Value, role string) *es.Object {
	obj := es.ObjectOf(v)
	if obj == nil {
		c.ThrowTypeError(es.NotA(role, v, "an object"))
	}
	return obj
}

// requirePrototype throws TypeError when proto is neither an object nor null. The function called name takes it as a
// prototype.
func requirePrototype(c *es.Agent, proto value.Value, name string) {
	if !proto.IsObject() && !proto.IsNull() {
		c.ThrowTypeError(es.NotA("the prototype of "+name, proto, "an object or null"))
	}
}

// clamp returns the nearest to n of the numbers from 0 to upper.
func clamp(n, upper float64) float64 { return min(max(n, 0), upper) }

// relativeIndex resolves an argument v that counts from the end of length when it is negative, as the methods that
// take a start or an end do, to an index from 0 to length.
func relativeIndex(c *es.Agent, v value.Value, length float64) float64 {
	n := es.ToIntegerOrInfinity(c, v)
	if n < 0 {
		return max(length+n, 0)
	}
	return min(n, length)
}

// addString adds s to builder, and throws RangeError once the string is too long.
func addString(c *es.Agent, builder *value.Builder, s value.String) {
	addSubstring(c, builder, s, 0, s.Len())
}

// addSubstring adds the units of s from i up to but not including j as addString adds a string.
func addSubstring(c *es.Agent, builder *value.Builder, s value.String, i, j int) {
	builder.AddString(s, i, j)
	if builder.Len() > value.MaxLength {
		es.ThrowInvalidStringLength(c)
	}
}

// buildString returns the string that builder holds, and throws RangeError past the maximum length.
func buildString(c *es.Agent, builder *value.Builder) value.String {
	s, ok := builder.Build()
	if !ok {
		es.ThrowInvalidStringLength(c)
	}
	return s
}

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

func arrayOfKeys(c *es.Agent, keys []value.Key) value.Value {
	list := make([]value.Value, len(keys))
	for i, k := range keys {
		list[i] = k.Value()
	}
	return es.CreateArrayFromList(c, list).Value()
}
