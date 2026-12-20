// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"math"
	"unicode"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/ucd"
	"github.com/tom96da/esgo/internal/value"
)

// String Objects (22.1).

var keyRaw = value.KeyFromGo("raw")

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
			{Name: "raw", Length: 1, Method: stringConstructor.raw},
		},
	},
	Prototype: &es.BuiltinObject[stringPrototype]{
		Intrinsic: es.StringPrototype,
		New:       newStringPrototype,
		This:      asStringPrototype,
		What:      "a value that converts to an object",
		Properties: []es.Property[stringPrototype]{
			{Name: "at", Length: 1, Method: stringPrototype.at},
			{Name: "charAt", Length: 1, Method: stringPrototype.charAt},
			{Name: "charCodeAt", Length: 1, Method: stringPrototype.charCodeAt},
			{Name: "codePointAt", Length: 1, Method: stringPrototype.codePointAt},
			{Name: "concat", Length: 1, Method: stringPrototype.concat},
			{Name: "constructor", Value: es.StringConstructor},
			{Name: "endsWith", Length: 1, Method: stringPrototype.endsWith},
			{Name: "includes", Length: 1, Method: stringPrototype.includes},
			{Name: "indexOf", Length: 1, Method: stringPrototype.indexOf},
			{Name: "isWellFormed", Method: stringPrototype.isWellFormed},
			{Name: "lastIndexOf", Length: 1, Method: stringPrototype.lastIndexOf},
			{Name: "localeCompare", Length: 1, Method: stringPrototype.localeCompare},
			{Name: "normalize", Method: stringPrototype.normalize},
			{Name: "padEnd", Length: 1, Method: stringPrototype.padEnd},
			{Name: "padStart", Length: 1, Method: stringPrototype.padStart},
			{Name: "repeat", Length: 1, Method: stringPrototype.repeat},
			{Name: "slice", Length: 2, Method: stringPrototype.slice},
			{Name: "startsWith", Length: 1, Method: stringPrototype.startsWith},
			{Name: "substring", Length: 2, Method: stringPrototype.substring},
			// Without a locale these two convert as the ones after them.
			{Name: "toLocaleLowerCase", Method: stringPrototype.toLowerCase},
			{Name: "toLocaleUpperCase", Method: stringPrototype.toUpperCase},
			{Name: "toLowerCase", Method: stringPrototype.toLowerCase},
			{Name: "toUpperCase", Method: stringPrototype.toUpperCase},
			{Name: "toWellFormed", Method: stringPrototype.toWellFormed},
			{Name: "trim", Method: stringPrototype.trim},
			{Name: "trimEnd", Method: stringPrototype.trimEnd},
			{Name: "trimStart", Method: stringPrototype.trimStart},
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
				Also: &stringAdditionalMethods,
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

func (stringConstructor) raw(c *es.Agent, args []value.Value) value.Value {
	cooked := es.ToObject(c, es.Argument(args, 0))
	literals := es.ToObject(c, cooked.Get(c, keyRaw, cooked.Value()))
	literalCount := es.LengthOfArrayLike(c, literals)
	var builder value.Builder
	for nextIndex := 0; float64(nextIndex) < literalCount; nextIndex++ {
		c.Safepoint()
		literal := literals.Get(c, value.KeyFromNumber(float64(nextIndex)), literals.Value())
		addString(c, &builder, es.ToString(c, literal))
		if float64(nextIndex+1) < literalCount && nextIndex+1 < len(args) {
			addString(c, &builder, es.ToString(c, args[nextIndex+1]))
		}
	}
	return buildString(c, &builder).Value()
}

func (s stringPrototype) at(c *es.Agent, args []value.Value) value.Value {
	k := es.ToAbsoluteIndex(c, es.Argument(args, 0), float64(s.Len()))
	if k < 0 || k >= float64(s.Len()) {
		return value.Undefined()
	}
	return s.Sub(int(k), int(k)+1).Value()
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

func (s stringPrototype) concat(c *es.Agent, args []value.Value) value.Value {
	parts := make([]value.String, 1, len(args)+1)
	parts[0] = s.String
	for _, next := range args {
		c.Safepoint()
		parts = append(parts, es.ToString(c, next))
	}
	return es.Concat(c, parts...).Value()
}

func (s stringPrototype) endsWith(c *es.Agent, args []value.Value) value.Value {
	searchString := requireNoRegExp(c, es.Argument(args, 0))
	end := float64(s.Len())
	if endPosition := es.Argument(args, 1); !endPosition.IsUndefined() {
		end = clamp(es.ToIntegerOrInfinity(c, endPosition), end)
	}
	return value.Bool(s.HasAt(searchString, int(end)-searchString.Len()))
}

// requireNoRegExp returns the string of a search value, and throws TypeError for a regular expression.
func requireNoRegExp(c *es.Agent, searchValue value.Value) value.String {
	if isRegExp(c, searchValue) {
		c.ThrowTypeError("the string to search for must not be a regular expression")
	}
	return es.ToString(c, searchValue)
}

func (s stringPrototype) includes(c *es.Agent, args []value.Value) value.Value {
	searchString := requireNoRegExp(c, es.Argument(args, 0))
	start := clamp(es.ToIntegerOrInfinity(c, es.Argument(args, 1)), float64(s.Len()))
	return value.Bool(s.IndexOf(searchString, int(start)) >= 0)
}

func (s stringPrototype) indexOf(c *es.Agent, args []value.Value) value.Value {
	searchStr := es.ToString(c, es.Argument(args, 0))
	start := clamp(es.ToIntegerOrInfinity(c, es.Argument(args, 1)), float64(s.Len()))
	return value.Number(float64(s.IndexOf(searchStr, int(start))))
}

func (s stringPrototype) isWellFormed(*es.Agent, []value.Value) value.Value {
	return value.Bool(s.IsWellFormed())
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

// localeCompare orders strings by the code units of their canonical forms, as there is no locale.
func (s stringPrototype) localeCompare(c *es.Agent, args []value.Value) value.Value {
	that := normalized(c, es.ToString(c, es.Argument(args, 0)), ucd.NFC)
	return value.Number(float64(value.Compare(normalized(c, s.String, ucd.NFC), that)))
}

func (s stringPrototype) normalize(c *es.Agent, args []value.Value) value.Value {
	form := ucd.NFC
	if f := es.Argument(args, 0); !f.IsUndefined() {
		name := es.ToString(c, f).ToGo()
		switch name {
		case "NFC":
		case "NFD":
			form = ucd.NFD
		case "NFKC":
			form = ucd.NFKC
		case "NFKD":
			form = ucd.NFKD
		default:
			c.ThrowRangeError("the normalization form must be NFC, NFD, NFKC or NFKD")
		}
	}
	return normalized(c, s.String, form).Value()
}

// normalized throws RangeError past the maximum length.
func normalized(c *es.Agent, s value.String, form ucd.Form) value.String {
	out, ok := s.Normalize(form, c.SafepointFunc())
	if !ok {
		es.ThrowInvalidStringLength(c)
	}
	return out
}

func (s stringPrototype) padEnd(c *es.Agent, args []value.Value) value.Value {
	copies, rest := s.filler(c, args)
	if copies.Len()+rest.Len() == 0 {
		return s.Value()
	}
	return es.Concat(c, s.String, copies, rest).Value()
}

func (s stringPrototype) padStart(c *es.Agent, args []value.Value) value.Value {
	copies, rest := s.filler(c, args)
	if copies.Len()+rest.Len() == 0 {
		return s.Value()
	}
	return es.Concat(c, copies, rest, s.String).Value()
}

// filler is the part of StringPaddingBuiltinsImpl that makes what is added to the string. This is whole copies of the
// fill string and the start of another one.
func (s stringPrototype) filler(c *es.Agent, args []value.Value) (value.String, value.String) {
	maxLength := es.ToLength(c, es.Argument(args, 0))
	if maxLength <= float64(s.Len()) {
		return value.Empty(), value.Empty()
	}
	fillString := value.FromUnit(' ')
	if f := es.Argument(args, 1); !f.IsUndefined() {
		fillString = es.ToString(c, f)
	}
	if fillString.Len() == 0 {
		return fillString, fillString
	}
	if maxLength > value.MaxLength {
		es.ThrowInvalidStringLength(c)
	}
	fillLength := int(maxLength) - s.Len()
	copies := fillLength / fillString.Len()
	return repeatString(c, fillString, float64(copies)), fillString.Sub(0, fillLength-copies*fillString.Len())
}

// repeatString throws RangeError past the maximum length.
func repeatString(c *es.Agent, s value.String, n float64) value.String {
	out, ok := s.Repeat(int(min(n, value.MaxLength+1)))
	if !ok {
		es.ThrowInvalidStringLength(c)
	}
	return out
}

func (s stringPrototype) repeat(c *es.Agent, args []value.Value) value.Value {
	n := es.ToIntegerOrInfinity(c, es.Argument(args, 0))
	if n < 0 || math.IsInf(n, 1) {
		c.ThrowRangeError("the count of String.prototype.repeat must be a finite number that is not negative")
	}
	return repeatString(c, s.String, n).Value()
}

func (s stringPrototype) slice(c *es.Agent, args []value.Value) value.Value {
	length := float64(s.Len())
	from := es.ToClampedIndex(c, es.Argument(args, 0), length)
	to := toClampedEnd(c, es.Argument(args, 1), length)
	if from >= to {
		return value.Empty().Value()
	}
	return s.Sub(int(from), int(to)).Value()
}

func (s stringPrototype) startsWith(c *es.Agent, args []value.Value) value.Value {
	searchString := requireNoRegExp(c, es.Argument(args, 0))
	start := clamp(es.ToIntegerOrInfinity(c, es.Argument(args, 1)), float64(s.Len()))
	return value.Bool(s.HasAt(searchString, int(start)))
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

func (s stringPrototype) toLowerCase(c *es.Agent, _ []value.Value) value.Value {
	lowercase, ok := s.ToLower(c.SafepointFunc())
	if !ok {
		es.ThrowInvalidStringLength(c)
	}
	return lowercase.Value()
}

func (s stringPrototype) toUpperCase(c *es.Agent, _ []value.Value) value.Value {
	uppercase, ok := s.ToUpper(c.SafepointFunc())
	if !ok {
		es.ThrowInvalidStringLength(c)
	}
	return uppercase.Value()
}

func (s stringPrototype) toWellFormed(*es.Agent, []value.Value) value.Value {
	return s.ToWellFormed().Value()
}

func (s stringPrototype) trim(*es.Agent, []value.Value) value.Value {
	return s.Trim(true, true).Value()
}

func (s stringPrototype) trimEnd(*es.Agent, []value.Value) value.Value {
	return s.Trim(false, true).Value()
}

func (s stringPrototype) trimStart(*es.Agent, []value.Value) value.Value {
	return s.Trim(true, false).Value()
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
