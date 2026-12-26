// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import (
	"math"
	"math/big"

	"github.com/tom96da/esgo/internal/value"
)

// decimalRadix is the radix in which ToString writes a BigInt.
const decimalRadix = 10

// Hint is the preferred type of ToPrimitive.
type Hint uint8

const (
	HintDefault Hint = iota
	HintString
	HintNumber
)

//nolint:gochecknoglobals // keys that the object model itself uses, interned once for the process
var (
	keyLength      = value.KeyFromGo("length")
	keyName        = value.KeyFromGo("name")
	keyMessage     = value.KeyFromGo("message")
	keyValueOf     = value.KeyFromGo("valueOf")
	keyToString    = value.KeyFromGo("toString")
	keyThen        = value.KeyFromGo("then")
	keyConstructor = value.KeyFromGo("constructor")
	keyPrototype   = value.KeyFromGo("prototype")
	keyHasInstance = value.AtomKey(value.SymbolHasInstance.Symbol())
	keyIterator    = value.AtomKey(value.SymbolIterator.Symbol())
	keySpecies     = value.AtomKey(value.SymbolSpecies.Symbol())
)

func (h Hint) name() string {
	switch h {
	case HintDefault:
		return "default"
	case HintString:
		return "string"
	case HintNumber:
		return "number"
	}
	return "default"
}

func ToPrimitive(a *Agent, val value.Value, hint Hint) value.Value {
	obj := ObjectOf(val)
	if obj == nil {
		return val
	}
	exotic := GetMethod(a, val, value.AtomKey(value.SymbolToPrimitive.Symbol()), "", "", nil)
	if exotic.IsUndefined() {
		if hint == HintDefault {
			hint = HintNumber
		}
		return OrdinaryToPrimitive(a, obj, hint)
	}
	result := Call(a, exotic, val, GoString(hint.name()).Value())
	if result.IsObject() {
		a.ThrowTypeError("cannot convert an object to a primitive value")
	}
	return result
}

func OrdinaryToPrimitive(a *Agent, o *Object, hint Hint) value.Value {
	order := [2]value.Key{keyValueOf, keyToString}
	if hint == HintString {
		order = [2]value.Key{keyToString, keyValueOf}
	}
	for _, k := range order {
		method := o.Get(a, k, o.Value())
		if IsCallable(method) {
			if result := Call(a, method, o.Value()); !result.IsObject() {
				return result
			}
		}
	}
	a.ThrowTypeError("cannot convert an object to a primitive value")
	return value.Undefined()
}

func ToBoolean(val value.Value) bool {
	switch val.Kind() {
	case value.KindBoolean:
		return val.IsTrue()
	case value.KindUndefined, value.KindNull:
		return false
	case value.KindNumber:
		f := val.Float()
		return f != 0 && !math.IsNaN(f)
	case value.KindBigInt:
		return val.BigInt().Sign() != 0
	case value.KindString:
		return val.Str().Len() > 0
	case value.KindSymbol, value.KindObject:
		return true
	case value.KindHole, value.KindUninitialized, value.KindInternal:
	}
	return false
}

// ToNumeric returns a number or a BigInt.
func ToNumeric(a *Agent, val value.Value) value.Value {
	p := ToPrimitive(a, val, HintNumber)
	if p.IsBigInt() {
		return p
	}
	return value.Number(ToNumber(a, p))
}

func ToNumber(a *Agent, val value.Value) float64 {
	if val.IsNumber() {
		return val.Float() // Avoids the call for the common case.
	}
	return toNumberSlow(a, val)
}

func toNumberSlow(a *Agent, val value.Value) float64 {
	switch val.Kind() {
	case value.KindNumber:
		return val.Float()
	case value.KindSymbol:
		a.ThrowTypeError("cannot convert a Symbol value to a number")
	case value.KindBigInt:
		a.ThrowTypeError("cannot convert a BigInt value to a number")
	case value.KindUndefined:
		return math.NaN()
	case value.KindNull:
		return 0
	case value.KindBoolean:
		if val.IsTrue() {
			return 1
		}
		return 0
	case value.KindString:
		return value.StringToNumber(val.Str())
	case value.KindObject:
		return ToNumber(a, ToPrimitive(a, val, HintNumber))
	case value.KindHole, value.KindUninitialized, value.KindInternal:
	}
	return math.NaN()
}

// ToIntegerOrInfinity returns val without its fraction, and 0 for NaN.
func ToIntegerOrInfinity(a *Agent, val value.Value) float64 {
	return value.IntegerOrInfinity(ToNumber(a, val))
}

// ToBigInt returns val as a BigInt, and throws TypeError for a value that has no BigInt and SyntaxError for a string
// that spells none.
func ToBigInt(a *Agent, val value.Value) *big.Int {
	prim := ToPrimitive(a, val, HintNumber)
	switch prim.Kind() {
	case value.KindBoolean:
		if prim.IsTrue() {
			return big.NewInt(1)
		}
		return new(big.Int)
	case value.KindBigInt:
		return prim.BigInt()
	case value.KindString:
		n, ok := value.StringToBigInt(prim.Str(), a.Safepoint)
		if !ok {
			a.ThrowSyntaxError(NotA("", prim, "a BigInt"))
		}
		return n
	case value.KindUndefined, value.KindNull, value.KindNumber, value.KindSymbol, value.KindObject, value.KindHole,
		value.KindUninitialized, value.KindInternal:
	}
	a.ThrowTypeError("cannot convert " + DescribeValue(prim) + " to a BigInt")
	return nil
}

func ToString(a *Agent, val value.Value) value.String {
	switch val.Kind() {
	case value.KindString:
		return val.Str()
	case value.KindSymbol:
		a.ThrowTypeError("cannot convert a Symbol value to a string")
	case value.KindUndefined:
		return GoString("undefined")
	case value.KindNull:
		return GoString("null")
	case value.KindBoolean:
		if val.IsTrue() {
			return GoString("true")
		}
		return GoString("false")
	case value.KindNumber:
		return a.NumberToString(val.Float())
	case value.KindBigInt:
		return BigIntToString(a, val.BigInt(), decimalRadix)
	case value.KindObject:
		return ToString(a, ToPrimitive(a, val, HintString))
	case value.KindHole, value.KindUninitialized, value.KindInternal:
	}
	return value.Empty()
}

// GoString returns the string of a short Go text of the engine.
func GoString(g string) value.String {
	s, _ := value.FromGo(g)
	return s
}

// Concat joins strings and throws RangeError past the maximum length.
func Concat(a *Agent, parts ...value.String) value.String {
	s, ok := value.ConcatN(parts...)
	if !ok {
		ThrowInvalidStringLength(a)
	}
	return s
}

// ThrowInvalidStringLength throws RangeError for a string past the maximum length.
func ThrowInvalidStringLength(a *Agent) { a.ThrowRangeError("invalid string length") }

// ToObject returns the object of val, wrapping a primitive in the current realm, and throws TypeError for undefined
// and null.
// ToObject names val in a message by role.
func ToObject(a *Agent, val value.Value, role string) *Object {
	r := a.realm
	switch val.Kind() {
	case value.KindUndefined, value.KindNull:
		a.ThrowTypeError(NotA(role, val, "a value that converts to an object"))
	case value.KindBoolean:
		return newWrapper(a, r.Intrinsic(BooleanPrototype), booleanKind, val)
	case value.KindNumber:
		return newWrapper(a, r.Intrinsic(NumberPrototype), numberKind, val)
	case value.KindString:
		return newStringObject(a, r.Intrinsic(StringPrototype), val.Str())
	case value.KindSymbol:
		return newWrapper(a, r.Intrinsic(SymbolPrototype), symbolKind, val)
	case value.KindBigInt:
		return newWrapper(a, r.Intrinsic(BigIntPrototype), bigintKind, val)
	case value.KindObject:
		return ObjectOf(val)
	case value.KindHole, value.KindUninitialized, value.KindInternal:
	}
	a.ThrowTypeError(NotA("", val, "an object"))
	return nil
}

func ToPropertyKey(a *Agent, val value.Value) value.Key {
	switch {
	case val.IsString():
		return value.KeyFromString(val.Str())
	case val.IsSymbol():
		return value.AtomKey(val.Symbol())
	case val.IsNumber():
		return value.KeyFromNumber(val.Float())
	}
	key := ToPrimitive(a, val, HintString)
	if key.IsSymbol() {
		return value.AtomKey(key.Symbol())
	}
	return value.KeyFromString(ToString(a, key))
}

// ToLength returns val as an integer from 0 to 2^53 - 1.
func ToLength(a *Agent, val value.Value) float64 {
	return min(max(ToIntegerOrInfinity(a, val), 0), value.MaxSafeInteger)
}

// ToIndex throws RangeError for a number that is no integer index. A message names val by its role.
func ToIndex(a *Agent, val value.Value, role string) float64 {
	index := ToIntegerOrInfinity(a, val)
	if index < 0 || index > value.MaxSafeInteger {
		a.ThrowRangeError(role + " must be an integer from 0 to 2^53 - 1")
	}
	return index
}

// ToAbsoluteIndex counts from the end of length when val is negative.
func ToAbsoluteIndex(a *Agent, val value.Value, length float64) float64 {
	index := ToIntegerOrInfinity(a, val)
	if index < 0 {
		return length + index
	}
	return index
}

// ToClampedIndex is ToAbsoluteIndex with a result from 0 to length.
func ToClampedIndex(a *Agent, val value.Value, length float64) float64 {
	return min(max(ToAbsoluteIndex(a, val, length), 0), length)
}

// RequireObjectCoercible returns val, and throws TypeError if it is undefined or null. A message names val by its
// source name, or by its role when the source gives it none.
func RequireObjectCoercible(a *Agent, val value.Value, name, role string) value.Value {
	if val.IsNullish() {
		a.ThrowTypeError(NotA(NameOr(name, role), val, "a value that converts to an object"))
	}
	return val
}
