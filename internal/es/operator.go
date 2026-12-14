// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import (
	"math"
	"math/big"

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
			c.ThrowRangeError("invalid string length")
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
	result := new(big.Int)
	switch operator {
	case OpExponentiate:
		if y.Sign() < 0 {
			c.ThrowRangeError("a BigInt exponent must not be negative")
		}
		if exponentTooLarge(x, y) {
			c.ThrowRangeError("maximum BigInt size exceeded")
		}
		result.Exp(x, y, nil)
	case OpMultiply:
		result.Mul(x, y)
	case OpDivide, OpRemainder:
		if y.Sign() == 0 {
			c.ThrowRangeError("division by zero")
		}
		if operator == OpDivide {
			result.Quo(x, y)
		} else {
			result.Rem(x, y)
		}
	case OpAdd:
		result.Add(x, y)
	case OpSubtract:
		result.Sub(x, y)
	case OpLeftShift, OpSignedRightShift:
		return bigIntShift(c, operator, x, y)
	case OpUnsignedRightShift:
		c.ThrowTypeError("BigInts have no unsigned right shift, use >> instead")
	case OpBitwiseAnd:
		result.And(x, y)
	case OpBitwiseXor:
		result.Xor(x, y)
	case OpBitwiseOr:
		result.Or(x, y)
	}
	return value.FromBigInt(result)
}

// maxBigIntBits bounds the bits of a BigInt, so that its decimal digits fit in the longest string, and a result too
// large for memory throws RangeError instead of ending the process.
const maxBigIntBits = 1 << 30

// exponentTooLarge reports whether x ** y has more bits than a BigInt may have. A base of 0, 1 or -1 keeps its
// size, and the power of any other base has at least y times as many bits as the base has, less one.
func exponentTooLarge(x, y *big.Int) bool {
	bits := x.BitLen()
	if bits <= 1 {
		return false
	}
	return y.Cmp(big.NewInt(maxBigIntBits/int64(bits-1))) > 0
}

func bigIntShift(c *Agent, op NumericOp, x, y *big.Int) value.Value {
	left := op == OpLeftShift
	if y.Sign() < 0 {
		left = !left
	}
	n := new(big.Int).Abs(y)
	huge := !n.IsUint64() || n.Uint64() > maxBigIntBits
	switch {
	case huge && !left:
		return value.FromBigInt(big.NewInt(int64(min(x.Sign(), 0))))
	case huge && x.Sign() == 0:
		return value.FromBigInt(new(big.Int))
	case huge:
		c.ThrowRangeError("maximum BigInt size exceeded")
	case left:
		return value.FromBigInt(new(big.Int).Lsh(x, uint(n.Uint64())))
	}
	return value.FromBigInt(new(big.Int).Rsh(x, uint(n.Uint64())))
}

//nolint:gochecknoglobals // the results of typeof, made once for the process
var (
	typeofUndefined = goString("undefined").Value()
	typeofObject    = goString("object").Value()
	typeofBoolean   = goString("boolean").Value()
	typeofNumber    = goString("number").Value()
	typeofString    = goString("string").Value()
	typeofSymbol    = goString("symbol").Value()
	typeofBigInt    = goString("bigint").Value()
	typeofFunction  = goString("function").Value()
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
		return value.FromBigInt(new(big.Int).Not(n.BigInt()))
	}
	return value.Number(float64(^value.ToInt32(n.Float())))
}

// Increment adds delta, 1 or -1, to a numeric value, as ++ and -- do.
func Increment(n value.Value, delta int64) value.Value {
	if n.IsBigInt() {
		return value.FromBigInt(new(big.Int).Add(n.BigInt(), big.NewInt(delta)))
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
		ny, ok := value.StringToBigInt(py.Str())
		if !ok {
			return false, true
		}
		return px.BigInt().Cmp(ny) < 0, false
	}
	if px.IsString() && py.IsBigInt() {
		nx, ok := value.StringToBigInt(px.Str())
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
			n, ok := value.StringToBigInt(y.Str())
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
	if handler := GetMethod(c, target, value.AtomKey(value.SymbolHasInstance.Symbol())); !handler.IsUndefined() {
		return ToBoolean(Call(c, handler, target, val))
	}
	if !ObjectOf(target).IsCallable() {
		c.ThrowTypeError(NotA(NameOr(name, "the right-hand side of instanceof"), target, "callable"))
	}
	return OrdinaryHasInstance(c, target, val, name)
}

// ThrowDeleteSuper throws ReferenceError for the delete operator on a super property.
func ThrowDeleteSuper(c *Agent) {
	c.ThrowReferenceError("cannot delete a super property")
}
