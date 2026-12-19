// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// Symbol Objects (20.4).

// symbolConstructor is the Symbol constructor. Its methods are the functions of Symbol.
type symbolConstructor struct{}

// symbolValue is the Symbol that the this value of a method of Symbol.prototype is or wraps.
type symbolValue struct{ value.Value }

// thisSymbolValue is ThisSymbolValue, and returns false where that throws.
func thisSymbolValue(_ *es.Agent, v value.Value) (symbolValue, bool) {
	p, ok := primitiveOf(v, value.KindSymbol)
	return symbolValue{p}, ok
}

var symbolBuiltin = es.BuiltinClass{
	Name: "Symbol",
	Constructor: &es.BuiltinConstructor[symbolConstructor]{
		Intrinsic: es.SymbolConstructor,
		Construct: symbolConstructor.construct,
		Properties: []es.Property[symbolConstructor]{
			{Name: "asyncDispose", Value: value.SymbolAsyncDispose, Attrs: es.ConstantAttrs},
			{Name: "asyncIterator", Value: value.SymbolAsyncIterator, Attrs: es.ConstantAttrs},
			{Name: "dispose", Value: value.SymbolDispose, Attrs: es.ConstantAttrs},
			{Name: "for", Length: 1, Method: symbolConstructor.forKey},
			{Name: "hasInstance", Value: value.SymbolHasInstance, Attrs: es.ConstantAttrs},
			{Name: "isConcatSpreadable", Value: value.SymbolIsConcatSpreadable, Attrs: es.ConstantAttrs},
			{Name: "iterator", Value: value.SymbolIterator, Attrs: es.ConstantAttrs},
			{Name: "keyFor", Length: 1, Method: symbolConstructor.keyFor},
			{Name: "match", Value: value.SymbolMatch, Attrs: es.ConstantAttrs},
			{Name: "matchAll", Value: value.SymbolMatchAll, Attrs: es.ConstantAttrs},
			{Name: "prototype", Value: es.SymbolPrototype, Attrs: es.ConstantAttrs},
			{Name: "replace", Value: value.SymbolReplace, Attrs: es.ConstantAttrs},
			{Name: "search", Value: value.SymbolSearch, Attrs: es.ConstantAttrs},
			{Name: "species", Value: value.SymbolSpecies, Attrs: es.ConstantAttrs},
			{Name: "split", Value: value.SymbolSplit, Attrs: es.ConstantAttrs},
			{Name: "toPrimitive", Value: value.SymbolToPrimitive, Attrs: es.ConstantAttrs},
			{Name: "toStringTag", Value: value.SymbolToStringTag, Attrs: es.ConstantAttrs},
			{Name: "unscopables", Value: value.SymbolUnscopables, Attrs: es.ConstantAttrs},
		},
	},
	Prototype: &es.BuiltinObject[symbolValue]{
		Intrinsic: es.SymbolPrototype,
		This:      thisSymbolValue,
		What:      "a Symbol",
		Properties: []es.Property[symbolValue]{
			{Name: "constructor", Value: es.SymbolConstructor},
			{Name: "description", Getter: symbolValue.description},
			{Name: "toString", Method: symbolValue.toString},
			{Name: "valueOf", Method: symbolValue.valueOf},
			{Symbol: value.SymbolToPrimitive, Length: 1, Method: symbolValue.valueOf, Attrs: es.ConfigurableOnly},
			{Symbol: value.SymbolToStringTag, Value: "Symbol", Attrs: es.ConfigurableOnly},
		},
	},
}

func (symbolConstructor) construct(c *es.Agent, args []value.Value, newTarget *es.Object) value.Value {
	if newTarget != nil {
		c.ThrowTypeError(es.QuoteName("Symbol") + " cannot be called with new")
	}
	desc := es.Argument(args, 0)
	if !desc.IsUndefined() {
		desc = es.ToString(c, desc).Value()
	}
	return value.FromSymbol(value.NewSymbol(desc))
}

// forKey is Symbol.for.
func (symbolConstructor) forKey(c *es.Agent, args []value.Value) value.Value {
	return value.FromSymbol(es.GlobalSymbol(c, es.ToString(c, es.Argument(args, 0))))
}

func (symbolConstructor) keyFor(c *es.Agent, args []value.Value) value.Value {
	sym := es.Argument(args, 0)
	if !sym.IsSymbol() {
		c.ThrowTypeError(es.NotA("the argument of Symbol.keyFor", sym, "a Symbol"))
	}
	return es.KeyForSymbol(c, sym.Symbol())
}

func (s symbolValue) description(_ *es.Agent) value.Value {
	return s.Symbol().Description()
}

func (s symbolValue) toString(c *es.Agent, _ []value.Value) value.Value {
	return symbolDescriptiveString(c, s.Symbol())
}

// symbolDescriptiveString is SymbolDescriptiveString.
func symbolDescriptiveString(c *es.Agent, sym *value.Atom) value.Value {
	desc := value.Empty()
	if d := sym.Description(); !d.IsUndefined() {
		desc = d.Str()
	}
	return es.Concat(c, es.GoString("Symbol("), desc, es.GoString(")")).Value()
}

func (s symbolValue) valueOf(_ *es.Agent, _ []value.Value) value.Value {
	return s.Value
}
