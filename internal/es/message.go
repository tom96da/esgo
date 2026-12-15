// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import (
	"strconv"

	"github.com/tom96da/esgo/internal/value"
)

// maxQuotedUnits is how many code units of a string a message keeps, so that a huge string does not land in it.
const maxQuotedUnits = 100

// maxQuotedBits is the longest BigInt whose digits a message shows, which has at most maxQuotedUnits digits.
const maxQuotedBits = maxQuotedUnits * 3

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
		b := val.BigInt()
		if b.BitLen() > maxQuotedBits {
			// Keeps a message, which cannot stop for interrupts, from converting every digit of a long BigInt.
			return "a BigInt of " + strconv.Itoa(b.BitLen()) + " bits"
		}
		return b.String() + "n"
	case value.KindObject:
		if ObjectOf(val).IsCallable() {
			return "a function"
		}
		return "an object"
	case value.KindHole, value.KindUninitialized, value.KindInternal:
	}
	return "an internal value"
}

// NotA returns the message that v is not what. The subject is how the message names v, a source name in quotes or a
// role, and v stands alone when the subject is empty.
func NotA(subject string, v value.Value, what string) string {
	if subject == "" {
		return DescribeValue(v) + " is not " + what
	}
	return subject + " is " + DescribeValue(v) + ", not " + what
}

// NameOr returns the source name of a value in quotes, and role when the source gives the value no name.
func NameOr(name, role string) string {
	if name == "" {
		return role
	}
	return QuoteName(name)
}

// Described names v in the object of a message, after its source name when it has one.
func Described(name string, v value.Value) string {
	if name == "" {
		return DescribeValue(v)
	}
	return QuoteName(name) + ", which is " + DescribeValue(v)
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

// QuoteName returns a WTF-8 name in double quotes for a message.
func QuoteName(name string) string {
	s, _ := value.FromWTF8(name)
	return Quote(s)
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
