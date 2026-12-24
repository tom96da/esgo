// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package esgo

import (
	"errors"
	"math"
	"math/big"

	"github.com/tom96da/esgo/internal/value"
)

// Value is an ECMAScript value. Its methods that read what it holds panic for a value of another kind.
// The zero Value is the number +0.
type Value struct {
	// Stays the only field for esgo to read the engine's values as Values.
	v value.Value
}

// Kind is the specification's type of a value.
type Kind uint8

const (
	KindUndefined = Kind(value.KindUndefined)
	KindNull      = Kind(value.KindNull)
	KindBoolean   = Kind(value.KindBoolean)
	KindString    = Kind(value.KindString)
	KindSymbol    = Kind(value.KindSymbol)
	KindNumber    = Kind(value.KindNumber)
	KindBigInt    = Kind(value.KindBigInt)
	KindObject    = Kind(value.KindObject)
)

func (k Kind) String() string { return value.Kind(k).String() }

func Undefined() Value       { return Value{value.Undefined()} }
func Null() Value            { return Value{value.Null()} }
func Bool(b bool) Value      { return Value{value.Bool(b)} }
func Number(f float64) Value { return Value{value.NumberFromBits(math.Float64bits(f))} }

// FromGo turns invalid UTF-8 into U+FFFD, and reports false for text longer than a string can be.
func FromGo(text string) (String, bool) {
	s, ok := value.FromGo(text)
	return String{s}, ok
}

func (v Value) Kind() Kind        { return Kind(v.v.Kind()) }
func (v Value) IsUndefined() bool { return v.v.IsUndefined() }
func (v Value) IsNull() bool      { return v.v.IsNull() }
func (v Value) IsNullish() bool   { return v.v.IsNullish() }
func (v Value) IsBoolean() bool   { return v.v.IsBoolean() }
func (v Value) IsTrue() bool      { return v.v.IsTrue() }
func (v Value) IsString() bool    { return v.v.IsString() }
func (v Value) IsSymbol() bool    { return v.v.IsSymbol() }
func (v Value) IsNumber() bool    { return v.v.IsNumber() }
func (v Value) IsBigInt() bool    { return v.v.IsBigInt() }
func (v Value) IsObject() bool    { return v.v.IsObject() }

func (v Value) Float() float64 {
	if !v.v.IsNumber() {
		panic(ErrNotNumber) //nolint:forbidigo // a misuse that the Is methods rule out
	}
	return v.v.Float()
}

func (v Value) Str() String {
	if !v.v.IsString() {
		panic(ErrNotString) //nolint:forbidigo // a misuse that the Is methods rule out
	}
	return String{v.v.Str()}
}

func (v Value) Symbol() Symbol {
	if !v.v.IsSymbol() {
		panic(ErrNotSymbol) //nolint:forbidigo // a misuse that the Is methods rule out
	}
	return Symbol{v.v.Symbol()}
}

func (v Value) BigInt() *big.Int {
	if !v.v.IsBigInt() {
		panic(ErrNotBigInt) //nolint:forbidigo // a misuse that the Is methods rule out
	}
	return new(big.Int).Set(v.v.BigInt()) // Copies, which keeps the caller from changing the engine's BigInt.
}

// The errors that the readers of a value panic with.
var (
	ErrNotNumber = errors.New("esgo: call of Value.Float on a value that is not a number")
	ErrNotString = errors.New("esgo: call of Value.Str on a value that is not a string")
	ErrNotSymbol = errors.New("esgo: call of Value.Symbol on a value that is not a symbol")
	ErrNotBigInt = errors.New("esgo: call of Value.BigInt on a value that is not a BigInt")
)

// String counts its length in UTF-16 code units, and the zero String is the empty string.
type String struct {
	s value.String
}

func (s String) Value() Value {
	if s.s == (value.String{}) {
		return Value{value.Empty().Value()}
	}
	return Value{s.s.Value()}
}

func (s String) Len() int          { return s.s.Len() }
func (s String) ToGo() string      { return s.s.ToGo() }   // Turns a lone surrogate into U+FFFD.
func (s String) ToWTF8() string    { return s.s.ToWTF8() } // Keeps a lone surrogate.
func (s String) ToUTF16() []uint16 { return s.s.ToUTF16() }

// Symbol values are == when they are the same symbol. The zero Symbol is no symbol, and its methods panic.
type Symbol struct {
	a *value.Atom
}

func (s Symbol) Value() Value       { return Value{value.FromSymbol(s.atom())} }
func (s Symbol) Description() Value { return Value{s.atom().Description()} }

func (s Symbol) atom() *value.Atom {
	if s.a == nil {
		panic("esgo: call of a method of the zero Symbol") //nolint:forbidigo // a misuse that Value.Symbol rules out
	}
	return s.a
}
