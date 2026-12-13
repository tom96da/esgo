// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import (
	"github.com/tom96da/esgo/internal/value"
)

// maxQuotedUnits is how many code units of a string a message keeps, so that a huge string does not land in it.
const maxQuotedUnits = 100

const (
	leadFirst = 0xD800
	leadLast  = 0xDBFF
)

// DescribeValue returns how a message names val. It reads only what the engine holds, and never runs JavaScript code.
func DescribeValue(val value.Value) string {
	switch val.Kind() {
	case value.KindUndefined:
		return "undefined"
	case value.KindNull:
		return "null"
	case value.KindBoolean:
		if val.IsTrue() {
			return "true"
		}
		return "false"
	case value.KindString:
		return Quote(val.Str())
	case value.KindSymbol:
		return describeSymbol(val.Symbol())
	case value.KindNumber:
		return value.NumberToString(val.Float()).ToGo()
	case value.KindBigInt:
		return val.BigInt().String() + "n"
	case value.KindObject:
		if ObjectOf(val).IsCallable() {
			return "a function"
		}
		return "an object"
	case value.KindHole, value.KindUninitialized, value.KindInternal:
	}
	return "an internal value"
}

// QuoteKey returns how a message names a property key or a binding.
func QuoteKey(k value.Key) string {
	if k.IsSymbol() {
		return describeSymbol(k.Atom())
	}
	return Quote(k.Value().Str())
}

// Quote returns s in double quotes, cut after maxQuotedUnits code units with "..." before the closing quote.
func Quote(s value.String) string {
	if s.Len() <= maxQuotedUnits {
		return `"` + s.ToGo() + `"`
	}
	return `"` + cut(s).ToGo() + `..."`
}

func describeSymbol(atom *value.Atom) string {
	description := atom.Description()
	if description.IsUndefined() {
		return "Symbol()"
	}
	s := description.Str()
	if s.Len() <= maxQuotedUnits {
		return "Symbol(" + s.ToGo() + ")"
	}
	return "Symbol(" + cut(s).ToGo() + "...)"
}

// cut keeps the first maxQuotedUnits code units of s, one fewer when the last would be the lead of a pair.
func cut(s value.String) value.String {
	n := maxQuotedUnits
	if c := s.CharCodeAt(n - 1); c >= leadFirst && c <= leadLast {
		n--
	}
	return s.Sub(0, n)
}
