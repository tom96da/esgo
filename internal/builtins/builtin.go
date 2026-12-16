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

// build returns the string that builder holds, and throws RangeError past the maximum length.
func build(c *es.Agent, builder *value.Builder) value.String {
	s, ok := builder.Build()
	if !ok {
		es.ThrowInvalidStringLength(c)
	}
	return s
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
