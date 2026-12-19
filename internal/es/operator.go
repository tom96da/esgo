// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import (
	"math"
	"math/big"

	"github.com/tom96da/esgo/internal/bigint"
	"github.com/tom96da/esgo/internal/value"
)

// NumericOp is an operator of ApplyStringOrNumericBinaryOperator, in the order of its table.
type NumericOp uint8

const (
	OpExponentiate NumericOp = iota
	OpMultiply
	OpDivide
	OpRemainder
	OpAdd
	OpSubtract
	OpLeftShift
	OpSignedRightShift
	OpUnsignedRightShift
	OpBitwiseAnd
	OpBitwiseXor
	OpBitwiseOr
)

// Add is ApplyStringOrNumericBinaryOperator for +.
func Add(c *Agent, l, r value.Value) value.Value {
	// Avoids the conversions to primitives for two numbers.
	if value.BothNumbers(l, r) {
		return value.Number(l.Float() + r.Float())
	}
	left, right := ToPrimitive(c, l, HintDefault), ToPrimitive(c, r, HintDefault)
	if left.IsString() || right.IsString() {
		// Concat appends to a string built by appends, or makes a rope, where copying both parts would make a loop
		// of appends quadratic.
		s, ok := value.Concat(ToString(c, left), ToString(c, right))
		if !ok {
			ThrowInvalidStringLength(c)
		}
		return s.Value()
	}
	return applyNumeric(c, OpAdd, left, right)
}

// Numeric is ApplyStringOrNumericBinaryOperator for every operator but +, which Add handles.
func Numeric(c *Agent, op NumericOp, l, r value.Value) value.Value {
	return applyNumeric(c, op, l, r)
}

func applyNumeric(c *Agent, op NumericOp, l, r value.Value) value.Value {
	ln, rn := ToNumeric(c, l), ToNumeric(c, r)
	if ln.IsBigInt() != rn.IsBigInt() {
		c.ThrowTypeError("cannot mix BigInt and other types, use explicit conversions")
	}
	if ln.IsBigInt() {
		return bigIntOp(c, op, ln.BigInt(), rn.BigInt())
	}
	return value.Number(NumberOp(op, ln.Float(), rn.Float()))
}

// NumberOp applies op to two numbers.
func NumberOp(op NumericOp, x, y float64) float64 {
	switch op {
	case OpExponentiate:
		return value.NumberExponentiate(x, y)
	case OpMultiply:
		return x * y
	case OpDivide:
		return x / y
	case OpRemainder:
		return math.Mod(x, y)
	case OpAdd:
		return x + y
	case OpSubtract:
		return x - y
	case OpLeftShift:
		return value.NumberLeftShift(x, y)
	case OpSignedRightShift:
		return value.NumberSignedRightShift(x, y)
	case OpUnsignedRightShift:
		return value.NumberUnsignedRightShift(x, y)
	case OpBitwiseAnd:
		return float64(value.ToInt32(x) & value.ToInt32(y))
	case OpBitwiseXor:
		return float64(value.ToInt32(x) ^ value.ToInt32(y))
	case OpBitwiseOr:
		return float64(value.ToInt32(x) | value.ToInt32(y))
	}
	return math.NaN()
}

func bigIntOp(c *Agent, operator NumericOp, x, y *big.Int) value.Value {
	var result *big.Int
	switch operator {
	case OpExponentiate:
		return bigIntExponentiate(c, x, y)
	case OpMultiply:
		return bigIntMultiply(c, x, y)
	case OpDivide, OpRemainder:
		if y.Sign() == 0 {
			c.ThrowRangeError("division by zero")
		}
		q, r := bigint.QuoRem(x, y, c.Safepoint)
		if operator == OpDivide {
			return value.FromBigInt(q)
		}
		return value.FromBigInt(r)
	case OpAdd:
		result = new(big.Int).Add(x, y)
	case OpSubtract:
		result = new(big.Int).Sub(x, y)
	case OpLeftShift, OpSignedRightShift:
		return bigIntShift(c, operator, x, y)
	case OpUnsignedRightShift:
		c.ThrowTypeError("BigInts have no unsigned right shift, use >> instead")
	case OpBitwiseAnd:
		result = new(big.Int).And(x, y)
	case OpBitwiseXor:
		result = new(big.Int).Xor(x, y)
	case OpBitwiseOr:
		result = new(big.Int).Or(x, y)
	}
	return bigIntValue(c, result)
}

// maxBigIntDigits is the most decimal digits of a BigInt, which leave room for a minus sign in the longest string.
const maxBigIntDigits = value.MaxLength - 1

// MaxBigIntBits bounds the bits of a BigInt, so that every BigInt converts to a string. A number below 2^bits has at
// most bits log10(2) + 1 digits, and 30103/100000 lies above log10(2), which keeps the bound on the safe side.
const MaxBigIntBits = (maxBigIntDigits - 1) * 100_000 / 30_103

func ThrowBigIntTooLarge(c *Agent) { c.ThrowRangeError("maximum BigInt size exceeded") }

// BigIntTooLarge reports whether b is longer than a BigInt may be.
func BigIntTooLarge(b *big.Int) bool { return b.BitLen() > MaxBigIntBits }

// CheckBigInt throws RangeError if b is longer than a BigInt may be.
func CheckBigInt(c *Agent, b *big.Int) {
	if BigIntTooLarge(b) {
		ThrowBigIntTooLarge(c)
	}
}

// bigIntValue returns b as a value, and throws RangeError if it is longer than a BigInt may be.
func bigIntValue(c *Agent, b *big.Int) value.Value {
	CheckBigInt(c, b)
	return value.FromBigInt(b)
}

func bigIntMultiply(c *Agent, x, y *big.Int) value.Value {
	// The product of numbers of m and n bits has at least m + n - 1 bits.
	if x.Sign() != 0 && y.Sign() != 0 && x.BitLen()+y.BitLen()-1 > MaxBigIntBits {
		ThrowBigIntTooLarge(c)
	}
	return bigIntValue(c, bigint.Mul(x, y, c.Safepoint))
}

func bigIntExponentiate(c *Agent, x, y *big.Int) value.Value {
	if y.Sign() < 0 {
		c.ThrowRangeError("a BigInt exponent must not be negative")
	}
	switch {
	case x.BitLen() <= 1 || y.Sign() == 0:
		// 0, 1 and -1 keep their size for any exponent, which may be longer than a word.
		r := int64(1)
		switch {
		case y.Sign() == 0:
		case x.Sign() == 0:
			r = 0
		case x.Sign() < 0 && y.Bit(0) == 1:
			r = -1
		}
		return value.FromBigInt(big.NewInt(r))
	case exponentTooLarge(x, y):
		ThrowBigIntTooLarge(c)
	}
	return bigIntValue(c, bigint.Exp(x, int(y.Int64()), c.Safepoint))
}

// exponentTooLarge reports whether x ** y surely has more bits than a BigInt may have, for |x| above 1. It is also
// false for a power that is too long by a bit or two.
func exponentTooLarge(x, y *big.Int) bool {
	if !y.IsInt64() || y.Int64() > MaxBigIntBits {
		return true
	}
	const mantissaBits = 53
	cut := max(x.BitLen()-mantissaBits, 0)
	magnitude := new(big.Int).SetBits(x.Bits()) // Shares the words of x, which must not be written.
	logarithm := float64(cut) + math.Log2(float64(new(big.Int).Rsh(magnitude, uint(cut)).Uint64()))
	// The power has more than y log2 |x| bits. Keeps the rounding from refusing a power that fits, by one bit more.
	return float64(y.Int64())*logarithm > MaxBigIntBits+1
}

func bigIntShift(c *Agent, op NumericOp, x, y *big.Int) value.Value {
	left := op == OpLeftShift
	if y.Sign() < 0 {
		left = !left
	}
	n := new(big.Int).Abs(y)
	huge := !n.IsUint64() || n.Uint64() > MaxBigIntBits
	switch {
	case huge && !left:
		return value.FromBigInt(big.NewInt(int64(min(x.Sign(), 0))))
	case x.Sign() == 0:
		return value.FromBigInt(new(big.Int))
	case huge || left && x.BitLen()+int(n.Int64()) > MaxBigIntBits:
		ThrowBigIntTooLarge(c)
	case left:
		return value.FromBigInt(new(big.Int).Lsh(x, uint(n.Uint64())))
	}
	return value.FromBigInt(new(big.Int).Rsh(x, uint(n.Uint64())))
}

// BigIntToString is BigInt::toString, which throws RangeError for a text longer than a string may be.
func BigIntToString(c *Agent, x *big.Int, radix int) value.String {
	if x.BitLen() >= value.MaxLength && float64(x.BitLen()-1)/math.Log2(float64(radix)) >= value.MaxLength {
		ThrowInvalidStringLength(c) // Avoids making a text far too long first.
	}
	text := bigint.Text(x, radix, c.Safepoint)
	if len(text) > value.MaxLength {
		ThrowInvalidStringLength(c)
	}
	return GoString(text)
}

//nolint:gochecknoglobals // the results of typeof, made once for the process
var (
	typeofUndefined = GoString("undefined").Value()
	typeofObject    = GoString("object").Value()
	typeofBoolean   = GoString("boolean").Value()
	typeofNumber    = GoString("number").Value()
	typeofString    = GoString("string").Value()
	typeofSymbol    = GoString("symbol").Value()
	typeofBigInt    = GoString("bigint").Value()
	typeofFunction  = GoString("function").Value()
)

// Typeof is the typeof operator applied to a value.
func Typeof(val value.Value) value.Value {
	switch val.Kind() {
	case value.KindUndefined:
		return typeofUndefined
	case value.KindNull:
		return typeofObject
	case value.KindBoolean:
		return typeofBoolean
	case value.KindNumber:
		return typeofNumber
	case value.KindString:
		return typeofString
	case value.KindSymbol:
		return typeofSymbol
	case value.KindBigInt:
		return typeofBigInt
	case value.KindObject:
		if ObjectOf(val).IsCallable() {
			return typeofFunction
		}
		return typeofObject
	case value.KindHole, value.KindUninitialized, value.KindInternal:
	}
	return typeofUndefined
}

// Negate is the unary - operator.
func Negate(c *Agent, v value.Value) value.Value {
	n := ToNumeric(c, v)
	if n.IsBigInt() {
		return value.FromBigInt(new(big.Int).Neg(n.BigInt()))
	}
	return value.Number(-n.Float())
}

// BitwiseNot is the ~ operator.
func BitwiseNot(c *Agent, v value.Value) value.Value {
	n := ToNumeric(c, v)
	if n.IsBigInt() {
		return bigIntValue(c, new(big.Int).Not(n.BigInt()))
	}
	return value.Number(float64(^value.ToInt32(n.Float())))
}

// Increment adds delta, 1 or -1, to a numeric value, as ++ and -- do.
func Increment(c *Agent, n value.Value, delta int64) value.Value {
	if n.IsBigInt() {
		return bigIntValue(c, new(big.Int).Add(n.BigInt(), big.NewInt(delta)))
	}
	return value.Number(n.Float() + float64(delta))
}

// IsLessThan reports x < y, and whether the result is undefined, which counts as false. With leftFirst, x is
// converted first.
func IsLessThan(c *Agent, x, y value.Value, leftFirst bool) (bool, bool) {
	// Avoids the conversions to primitives for two numbers.
	if value.BothNumbers(x, y) {
		return x.Float() < y.Float(), math.IsNaN(x.Float()) || math.IsNaN(y.Float())
	}
	var px, py value.Value
	if leftFirst {
		px = ToPrimitive(c, x, HintNumber)
		py = ToPrimitive(c, y, HintNumber)
	} else {
		py = ToPrimitive(c, y, HintNumber)
		px = ToPrimitive(c, x, HintNumber)
	}
	if px.IsString() && py.IsString() {
		return value.Compare(px.Str(), py.Str()) < 0, false
	}
	if px.IsBigInt() && py.IsString() {
		ny, ok := value.StringToBigInt(py.Str(), c.Safepoint)
		if !ok {
			return false, true
		}
		return px.BigInt().Cmp(ny) < 0, false
	}
	if px.IsString() && py.IsBigInt() {
		nx, ok := value.StringToBigInt(px.Str(), c.Safepoint)
		if !ok {
			return false, true
		}
		return nx.Cmp(py.BigInt()) < 0, false
	}
	nx, ny := ToNumeric(c, px), ToNumeric(c, py)
	return numericLess(nx, ny)
}

func numericLess(x, y value.Value) (bool, bool) {
	switch {
	case !x.IsBigInt() && !y.IsBigInt():
		return x.Float() < y.Float(), math.IsNaN(x.Float()) || math.IsNaN(y.Float())
	case x.IsBigInt() && y.IsBigInt():
		return x.BigInt().Cmp(y.BigInt()) < 0, false
	case x.IsBigInt():
		f := y.Float()
		if math.IsNaN(f) {
			return false, true
		}
		return compareBigIntNumber(x.BigInt(), f) < 0, false
	}
	f := x.Float()
	if math.IsNaN(f) {
		return false, true
	}
	return compareBigIntNumber(y.BigInt(), f) > 0, false
}

// compareBigIntNumber compares a BigInt with a number that is not NaN.
func compareBigIntNumber(b *big.Int, f float64) int {
	if math.IsInf(f, 1) {
		return -1
	}
	if math.IsInf(f, -1) {
		return 1
	}
	return new(big.Float).SetInt(b).Cmp(big.NewFloat(f))
}

// IsLooselyEqual is the == operator.
//
//nolint:cyclop,gocognit // each case is one step of the specification, in its order, to be checked against it
func IsLooselyEqual(c *Agent, x, y value.Value) bool {
	for {
		if x.Kind() == y.Kind() {
			return value.IsStrictlyEqual(x, y)
		}
		if x.IsNullish() && y.IsNullish() {
			return true
		}
		switch {
		case x.IsNumber() && y.IsString():
			return x.Float() == value.StringToNumber(y.Str())
		case x.IsString() && y.IsNumber():
			return value.StringToNumber(x.Str()) == y.Float()
		case x.IsBigInt() && y.IsString():
			n, ok := value.StringToBigInt(y.Str(), c.Safepoint)
			return ok && x.BigInt().Cmp(n) == 0
		case x.IsString() && y.IsBigInt():
			x, y = y, x
		case x.IsBoolean():
			x = value.Number(ToNumber(c, x))
		case y.IsBoolean():
			y = value.Number(ToNumber(c, y))
		case y.IsObject() && (x.IsString() || x.IsNumber() || x.IsBigInt() || x.IsSymbol()):
			y = ToPrimitive(c, y, HintDefault)
		case x.IsObject() && (y.IsString() || y.IsNumber() || y.IsBigInt() || y.IsSymbol()):
			x = ToPrimitive(c, x, HintDefault)
		case x.IsBigInt() && y.IsNumber():
			return !math.IsNaN(y.Float()) && !math.IsInf(y.Float(), 0) && compareBigIntNumber(x.BigInt(), y.Float()) == 0
		case x.IsNumber() && y.IsBigInt():
			x, y = y, x
		default:
			return false
		}
	}
}

// InOperator is the in operator with a property key. The source names target name unless it is empty.
func InOperator(c *Agent, val, target value.Value, name string) bool {
	return inTarget(c, target, name).HasProperty(c, ToPropertyKey(c, val))
}

// PrivateInOperator is the in operator with a private name. The source names target name unless it is empty.
func PrivateInOperator(c *Agent, pn *PrivateName, target value.Value, name string) bool {
	return PrivateElementFind(inTarget(c, target, name), pn) != nil
}

func inTarget(c *Agent, target value.Value, name string) *Object {
	o := ObjectOf(target)
	if o == nil {
		c.ThrowTypeError(NotA(NameOr(name, "the right-hand side of in"), target, "an object"))
	}
	return o
}

// InstanceofOperator is the instanceof operator. The source names target name unless it is empty.
func InstanceofOperator(c *Agent, val, target value.Value, name string) bool {
	if !target.IsObject() {
		c.ThrowTypeError(NotA(NameOr(name, "the right-hand side of instanceof"), target, "an object"))
	}
	handler := GetMethod(c, target, keyHasInstance)
	switch {
	case isOrdinaryHasInstance(c, handler):
		return OrdinaryHasInstance(c, target, val, name)
	case !handler.IsUndefined():
		return ToBoolean(Call(c, handler, target, val))
	}
	if !ObjectOf(target).IsCallable() {
		c.ThrowTypeError(NotA(NameOr(name, "the right-hand side of instanceof"), target, "callable"))
	}
	return OrdinaryHasInstance(c, target, val, name)
}

// isOrdinaryHasInstance reports whether handler is %Function.prototype[%Symbol.hasInstance%]%. Avoids a call for every
// instanceof with an ordinary constructor, and Go stack for every target of a chain of bound functions.
func isOrdinaryHasInstance(c *Agent, handler value.Value) bool {
	return handler.IsObject() && ObjectOf(handler) == c.realm.Intrinsic(FunctionPrototypeHasInstance)
}

// ThrowDeleteSuper throws ReferenceError for the delete operator on a super property.
func ThrowDeleteSuper(c *Agent) {
	c.ThrowReferenceError("cannot delete a super property")
}
