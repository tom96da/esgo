// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"math"
	"unicode"
	"unicode/utf16"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// String Objects (22.1).

// stringConstructor is the String constructor. Its methods are the functions of String.
type stringConstructor struct{}

// stringPrototype is the this value of the methods of String.prototype as a string.
type stringPrototype struct{ value.String }

func asStringPrototype(c *es.Agent, v value.Value) (stringPrototype, bool) {
	if v.IsNullish() {
		return stringPrototype{}, false
	}
	return stringPrototype{es.ToString(c, v)}, true
}

// stringValue is the string that the this value of a method is or wraps.
type stringValue struct{ value.Value }

// thisStringValue is ThisStringValue, and returns false where that throws.
func thisStringValue(_ *es.Agent, v value.Value) (stringValue, bool) {
	p, ok := primitiveOf(v, value.KindString)
	return stringValue{p}, ok
}

var stringBuiltin = es.BuiltinClass{
	Name: "String",
	Constructor: &es.BuiltinConstructor[stringConstructor]{
		Intrinsic: es.StringConstructor,
		Length:    1,
		Construct: stringConstructor.construct,
		Properties: []es.Property[stringConstructor]{
			{Name: "fromCharCode", Length: 1, Method: stringConstructor.fromCharCode},
			{Name: "fromCodePoint", Length: 1, Method: stringConstructor.fromCodePoint},
			{Name: "prototype", Value: es.StringPrototype, Attrs: es.ConstantAttrs},
		},
	},
	Prototype: &es.BuiltinObject[stringPrototype]{
		Intrinsic: es.StringPrototype,
		New:       newStringPrototype,
		This:      asStringPrototype,
		What:      "a value that converts to an object",
		Properties: []es.Property[stringPrototype]{
			{Name: "charAt", Length: 1, Method: stringPrototype.charAt},
			{Name: "charCodeAt", Length: 1, Method: stringPrototype.charCodeAt},
			{Name: "codePointAt", Length: 1, Method: stringPrototype.codePointAt},
			{Name: "constructor", Value: es.StringConstructor},
			{Name: "indexOf", Length: 1, Method: stringPrototype.indexOf},
			{Name: "lastIndexOf", Length: 1, Method: stringPrototype.lastIndexOf},
			{Name: "padStart", Length: 1, Method: stringPrototype.padStart},
			{Name: "slice", Length: 2, Method: stringPrototype.slice},
			{Name: "substring", Length: 2, Method: stringPrototype.substring},
			{Name: "toUpperCase", Method: stringPrototype.toUpperCase},
			{Symbol: value.SymbolIterator, Method: stringPrototype.iterator},
		},
		Also: &es.Methods[stringValue]{
			This: thisStringValue,
			What: "a String",
			Properties: []es.Property[stringValue]{
				{Name: "toString", Method: stringValue.valueOf},
				{Name: "valueOf", Method: stringValue.valueOf},
			},
			Also: &es.Methods[stringCoercible]{
				This: asStringCoercible,
				What: "a value that converts to an object",
				Properties: []es.Property[stringCoercible]{
					{Name: "match", Length: 1, Method: stringCoercible.match},
					{Name: "matchAll", Length: 1, Method: stringCoercible.matchAll},
					{Name: "replace", Length: 2, Method: stringCoercible.replace},
					{Name: "replaceAll", Length: 2, Method: stringCoercible.replaceAll},
					{Name: "search", Length: 1, Method: stringCoercible.search},
					{Name: "split", Length: 2, Method: stringCoercible.split},
				},
			},
		},
	},
}

func newStringPrototype(c *es.Agent, proto *es.Object) *es.Object {
	return es.NewPrimitiveObject(c, proto, value.Empty().Value())
}

func (stringConstructor) construct(c *es.Agent, args []value.Value, newTarget *es.Object) value.Value {
	s := value.Empty()
	if len(args) > 0 {
		if newTarget == nil && args[0].IsSymbol() {
			return symbolDescriptiveString(c, args[0].Symbol())
		}
		s = es.ToString(c, args[0])
	}
	if newTarget == nil {
		return s.Value()
	}
	proto := es.GetPrototypeFromConstructor(c, newTarget, es.StringPrototype)
	return es.NewPrimitiveObject(c, proto, s.Value()).Value()
}

func (stringConstructor) fromCharCode(c *es.Agent, args []value.Value) value.Value {
	var builder value.Builder
	for _, next := range args {
		c.Safepoint()
		builder.AddUnit(uint16(value.ToUint32(es.ToNumber(c, next)) & math.MaxUint16))
	}
	return buildString(c, &builder).Value()
}

func (stringConstructor) fromCodePoint(c *es.Agent, args []value.Value) value.Value {
	var builder value.Builder
	for _, next := range args {
		c.Safepoint()
		codePoint := es.ToNumber(c, next)
		if codePoint != math.Trunc(codePoint) || codePoint < 0 || codePoint > unicode.MaxRune {
			c.ThrowRangeError(es.NotA("the code point", next, "an integer from 0 to 0x10FFFF"))
		}
		builder.AddRune(rune(codePoint))
	}
	return buildString(c, &builder).Value()
}

func (s stringPrototype) charAt(c *es.Agent, args []value.Value) value.Value {
	pos := es.ToIntegerOrInfinity(c, es.Argument(args, 0))
	if pos < 0 || pos >= float64(s.Len()) {
		return value.Empty().Value()
	}
	return s.Sub(int(pos), int(pos)+1).Value()
}

func (s stringPrototype) charCodeAt(c *es.Agent, args []value.Value) value.Value {
	pos := es.ToIntegerOrInfinity(c, es.Argument(args, 0))
	if pos < 0 || pos >= float64(s.Len()) {
		return value.NaN()
	}
	return value.Number(float64(s.CharCodeAt(int(pos))))
}

func (s stringPrototype) codePointAt(c *es.Agent, args []value.Value) value.Value {
	pos := es.ToIntegerOrInfinity(c, es.Argument(args, 0))
	if pos < 0 || pos >= float64(s.Len()) {
		return value.Undefined()
	}
	return value.Number(float64(s.CodePointAt(int(pos))))
}

func (s stringPrototype) indexOf(c *es.Agent, args []value.Value) value.Value {
	searchStr := es.ToString(c, es.Argument(args, 0))
	start := clamp(es.ToIntegerOrInfinity(c, es.Argument(args, 1)), float64(s.Len()))
	return value.Number(float64(s.IndexOf(searchStr, int(start))))
}

func (s stringPrototype) lastIndexOf(c *es.Agent, args []value.Value) value.Value {
	searchStr := es.ToString(c, es.Argument(args, 0))
	pos := math.Inf(1)
	if numPos := es.ToNumber(c, es.Argument(args, 1)); !math.IsNaN(numPos) {
		pos = value.IntegerOrInfinity(numPos)
	}
	start := clamp(pos, float64(s.Len()))
	return value.Number(float64(s.LastIndexOf(searchStr, int(start))))
}

func (s stringPrototype) padStart(c *es.Agent, args []value.Value) value.Value {
	maxLength := es.ToLength(c, es.Argument(args, 0))
	if maxLength <= float64(s.Len()) {
		return s.Value()
	}
	filler := value.FromUnit(' ')
	if f := es.Argument(args, 1); !f.IsUndefined() {
		filler = es.ToString(c, f)
	}
	if filler.Len() == 0 {
		return s.Value()
	}
	if maxLength > value.MaxLength {
		es.ThrowInvalidStringLength(c)
	}
	var builder value.Builder
	for fill := int(maxLength) - s.Len(); fill > 0; fill -= filler.Len() {
		c.Safepoint()
		addSubstring(c, &builder, filler, 0, min(fill, filler.Len()))
	}
	addString(c, &builder, s.String)
	return buildString(c, &builder).Value()
}

func (s stringPrototype) slice(c *es.Agent, args []value.Value) value.Value {
	length := float64(s.Len())
	from := relativeIndex(c, es.Argument(args, 0), length)
	to := length
	if end := es.Argument(args, 1); !end.IsUndefined() {
		to = relativeIndex(c, end, length)
	}
	if from >= to {
		return value.Empty().Value()
	}
	return s.Sub(int(from), int(to)).Value()
}

func (s stringPrototype) substring(c *es.Agent, args []value.Value) value.Value {
	length := float64(s.Len())
	start := clamp(es.ToIntegerOrInfinity(c, es.Argument(args, 0)), length)
	end := length
	if e := es.Argument(args, 1); !e.IsUndefined() {
		end = clamp(es.ToIntegerOrInfinity(c, e), length)
	}
	return s.Sub(int(min(start, end)), int(max(start, end))).Value()
}

// toUpperCase maps each code point by the simple mappings of the Unicode Character Database.
func (s stringPrototype) toUpperCase(c *es.Agent, _ []value.Value) value.Value {
	units := s.ToUTF16()
	var builder value.Builder
	for i := 0; i < len(units); i++ {
		c.Safepoint()
		r := rune(units[i])
		if utf16.IsSurrogate(r) && i+1 < len(units) {
			if pair := utf16.DecodeRune(r, rune(units[i+1])); pair != unicode.ReplacementChar {
				r = pair
				i++
			}
		}
		if !utf16.IsSurrogate(r) {
			r = unicode.ToUpper(r)
		}
		builder.AddRune(r)
	}
	return buildString(c, &builder).Value()
}

func (s stringValue) valueOf(_ *es.Agent, _ []value.Value) value.Value {
	return s.Value
}

func (s stringPrototype) iterator(c *es.Agent, _ []value.Value) value.Value {
	proto := c.Realm().Intrinsic(es.StringIteratorPrototype)
	iter := es.Create(c, proto, stringIteratorKind, &stringIteratorObject{
		source: s.String,
	})
	return iter.Value()
}

// String Iterator Objects (22.1.5).

// stringIteratorObject is a String Iterator with the string it iterates and the position of the next code point.
type stringIteratorObject struct {
	es.Object

	source value.String
	index  int
}

var stringIteratorKind = &es.ObjectKind{Name: "String Iterator"}

// asStringIterator returns the String Iterator in v, and false when v is none.
func asStringIterator(_ *es.Agent, v value.Value) (*stringIteratorObject, bool) {
	return es.OfKind[stringIteratorObject](v, stringIteratorKind)
}

var stringIteratorPrototypeBuiltin = es.BuiltinObject[*stringIteratorObject]{
	Name:      "%StringIteratorPrototype%",
	Intrinsic: es.StringIteratorPrototype,
	Proto:     es.IteratorPrototype,
	This:      asStringIterator,
	What:      "a String Iterator",
	Properties: []es.Property[*stringIteratorObject]{
		{Name: "next", Method: (*stringIteratorObject).next},
		{Symbol: value.SymbolToStringTag, Value: "String Iterator", Attrs: es.ConfigurableOnly},
	},
}

func (iter *stringIteratorObject) next(c *es.Agent, _ []value.Value) value.Value {
	if iter.index >= iter.source.Len() {
		return es.CreateIteratorResultObject(c, value.Undefined(), true).Value()
	}
	n := 1
	if iter.source.CodePointAt(iter.index) > math.MaxUint16 {
		n = 2
	}
	result := iter.source.Sub(iter.index, iter.index+n)
	iter.index += n
	return es.CreateIteratorResultObject(c, result.Value(), false).Value()
}
