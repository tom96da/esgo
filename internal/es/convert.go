// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import (
	"math"
	"math/big"

	"github.com/tom96da/esgo/internal/bigint"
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

func ToPrimitive(c *Agent, val value.Value, hint Hint) value.Value {
	obj := ObjectOf(val)
	if obj == nil {
		return val
	}
	exotic := GetMethod(c, val, value.AtomKey(value.SymbolToPrimitive.Symbol()))
	if exotic.IsUndefined() {
		if hint == HintDefault {
			hint = HintNumber
		}
		return ordinaryToPrimitive(c, obj, hint)
	}
	s, _ := value.FromGo(hint.name())
	result := Call(c, exotic, val, s.Value())
	if result.IsObject() {
		c.ThrowTypeError("cannot convert an object to a primitive value")
	}
	return result
}

func ordinaryToPrimitive(c *Agent, o *Object, hint Hint) value.Value {
	order := [2]value.Key{keyValueOf, keyToString}
	if hint == HintString {
		order = [2]value.Key{keyToString, keyValueOf}
	}
	for _, k := range order {
		method := o.Get(c, k, o.Value())
		if IsCallable(method) {
			if result := Call(c, method, o.Value()); !result.IsObject() {
				return result
			}
		}
	}
	c.ThrowTypeError("cannot convert an object to a primitive value")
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
func ToNumeric(c *Agent, val value.Value) value.Value {
	p := ToPrimitive(c, val, HintNumber)
	if p.IsBigInt() {
		return p
	}
	return value.Number(ToNumber(c, p))
}

func ToNumber(c *Agent, val value.Value) float64 {
	if val.IsNumber() {
		return val.Float() // Avoids the call for the common case.
	}
	return toNumberSlow(c, val)
}

func toNumberSlow(c *Agent, val value.Value) float64 {
	switch val.Kind() {
	case value.KindNumber:
		return val.Float()
	case value.KindSymbol:
		c.ThrowTypeError("cannot convert a Symbol value to a number")
	case value.KindBigInt:
		c.ThrowTypeError("cannot convert a BigInt value to a number")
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
		return ToNumber(c, ToPrimitive(c, val, HintNumber))
	case value.KindHole, value.KindUninitialized, value.KindInternal:
	}
	return math.NaN()
}

// ToIntegerOrInfinity returns val without its fraction, and 0 for NaN.
func ToIntegerOrInfinity(c *Agent, val value.Value) float64 {
	return value.IntegerOrInfinity(ToNumber(c, val))
}

// ToBigInt returns val as a BigInt, and throws TypeError for a value that has no BigInt and SyntaxError for a string
// that spells none.
func ToBigInt(c *Agent, val value.Value) *big.Int {
	prim := ToPrimitive(c, val, HintNumber)
	switch prim.Kind() {
	case value.KindBoolean:
		if prim.IsTrue() {
			return big.NewInt(1)
		}
		return new(big.Int)
	case value.KindBigInt:
		return prim.BigInt()
	case value.KindString:
		n, ok := value.StringToBigInt(prim.Str(), c.Safepoint)
		if !ok {
			c.ThrowSyntaxError(NotA("", prim, "a BigInt"))
		}
		return n
	case value.KindUndefined, value.KindNull, value.KindNumber, value.KindSymbol, value.KindObject, value.KindHole,
		value.KindUninitialized, value.KindInternal:
	}
	c.ThrowTypeError("cannot convert " + DescribeValue(prim) + " to a BigInt")
	return nil
}

func ToString(c *Agent, val value.Value) value.String {
	switch val.Kind() {
	case value.KindString:
		return val.Str()
	case value.KindSymbol:
		c.ThrowTypeError("cannot convert a Symbol value to a string")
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
		return c.NumberToString(val.Float())
	case value.KindBigInt:
		return GoString(bigint.Text(val.BigInt(), decimalRadix, c.Safepoint))
	case value.KindObject:
		return ToString(c, ToPrimitive(c, val, HintString))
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
func Concat(c *Agent, parts ...value.String) value.String {
	s, ok := value.ConcatN(parts...)
	if !ok {
		ThrowInvalidStringLength(c)
	}
	return s
}

// ThrowInvalidStringLength throws RangeError for a string past the maximum length.
func ThrowInvalidStringLength(c *Agent) { c.ThrowRangeError("invalid string length") }

// ToObject returns the object of val, wrapping a primitive in the current realm, and throws TypeError for undefined
// and null.
func ToObject(c *Agent, val value.Value) *Object {
	r := c.realm
	switch val.Kind() {
	case value.KindUndefined, value.KindNull:
		c.ThrowTypeError(NotA("", val, "an object"))
	case value.KindBoolean:
		return newWrapper(c, r.Intrinsic(BooleanPrototype), booleanKind, val)
	case value.KindNumber:
		return newWrapper(c, r.Intrinsic(NumberPrototype), numberKind, val)
	case value.KindString:
		return newStringObject(c, r.Intrinsic(StringPrototype), val.Str())
	case value.KindSymbol:
		return newWrapper(c, r.Intrinsic(SymbolPrototype), symbolKind, val)
	case value.KindBigInt:
		return newWrapper(c, r.Intrinsic(BigIntPrototype), bigintKind, val)
	case value.KindObject:
		return ObjectOf(val)
	case value.KindHole, value.KindUninitialized, value.KindInternal:
	}
	c.ThrowTypeError(NotA("", val, "an object"))
	return nil
}

func ToPropertyKey(c *Agent, val value.Value) value.Key {
	switch {
	case val.IsString():
		return value.KeyFromString(val.Str())
	case val.IsSymbol():
		return value.AtomKey(val.Symbol())
	case val.IsNumber():
		return value.KeyFromNumber(val.Float())
	}
	key := ToPrimitive(c, val, HintString)
	if key.IsSymbol() {
		return value.AtomKey(key.Symbol())
	}
	return value.KeyFromString(ToString(c, key))
}

// ToLength returns val as an integer from 0 to 2^53 - 1.
func ToLength(c *Agent, val value.Value) float64 {
	return min(max(ToIntegerOrInfinity(c, val), 0), value.MaxSafeInteger)
}

// RequireObjectCoercible returns val, and throws TypeError if it is undefined or null. The source names val name
// unless it is empty.
func RequireObjectCoercible(c *Agent, val value.Value, name string) value.Value {
	if val.IsNullish() {
		c.ThrowTypeError(NotA(NameOr(name, ""), val, "an object"))
	}
	return val
}

// GetV reads the property k of val, which may be a primitive. The source names val name unless it is empty.
func GetV(c *Agent, val value.Value, k value.Key, name string) value.Value {
	if val.IsNullish() {
		throwReadNullish(c, k, val, name)
	}
	return ToObject(c, val).Get(c, k, val)
}

func throwReadNullish(c *Agent, k value.Key, val value.Value, name string) {
	c.ThrowTypeError("cannot read the property " + QuoteKey(k) + " of " + Described(name, val))
}

// GetMethod returns the method k of val, undefined when it is undefined or null, and throws TypeError if it is not
// callable.
func GetMethod(c *Agent, val value.Value, k value.Key) value.Value {
	f := GetV(c, val, k, "")
	if f.IsNullish() {
		return value.Undefined()
	}
	if !IsCallable(f) {
		ThrowNotCallable(c, "", f)
	}
	return f
}
