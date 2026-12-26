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

// symbolPrototype is the Symbol that the this value of a method of Symbol.prototype is or wraps.
type symbolPrototype struct{ value.Value }

// thisSymbolValue is ThisSymbolValue, and returns false where that throws.
func thisSymbolValue(_ *es.Agent, v value.Value) (symbolPrototype, bool) {
	p, ok := primitiveOf(v, value.KindSymbol)
	return symbolPrototype{p}, ok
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
	Prototype: &es.BuiltinObject[symbolPrototype]{
		Intrinsic: es.SymbolPrototype,
		This:      thisSymbolValue,
		What:      "a Symbol",
		Properties: []es.Property[symbolPrototype]{
			{Name: "constructor", Value: es.SymbolConstructor},
			{Name: "description", Getter: symbolPrototype.description},
			{Name: "toString", Method: symbolPrototype.toString},
			{Name: "valueOf", Method: symbolPrototype.valueOf},
			{Symbol: value.SymbolToPrimitive, Length: 1, Method: symbolPrototype.valueOf, Attrs: es.ConfigurableAttrs},
			{Symbol: value.SymbolToStringTag, Value: "Symbol", Attrs: es.ConfigurableAttrs},
		},
	},
}

func (symbolConstructor) construct(a *es.Agent, args []value.Value, newTarget *es.Object) value.Value {
	if newTarget != nil {
		a.ThrowTypeError(es.QuoteName("Symbol") + " cannot be called with new")
	}
	desc := es.Argument(args, 0)
	if !desc.IsUndefined() {
		desc = es.ToString(a, desc).Value()
	}
	return value.FromSymbol(value.NewSymbol(desc))
}

// forKey is Symbol.for.
func (symbolConstructor) forKey(a *es.Agent, args []value.Value) value.Value {
	return value.FromSymbol(es.GlobalSymbol(a, es.ToString(a, es.Argument(args, 0))))
}

func (symbolConstructor) keyFor(a *es.Agent, args []value.Value) value.Value {
	sym := es.Argument(args, 0)
	if !sym.IsSymbol() {
		a.ThrowTypeError(es.NotA("the symbol of Symbol.keyFor", sym, "a Symbol"))
	}
	return es.KeyForSymbol(a, sym.Symbol())
}

func (s symbolPrototype) description(_ *es.Agent) value.Value {
	return s.Symbol().Description()
}

func (s symbolPrototype) toString(a *es.Agent, _ []value.Value) value.Value {
	return symbolDescriptiveString(a, s.Symbol())
}

// symbolDescriptiveString is SymbolDescriptiveString.
func symbolDescriptiveString(a *es.Agent, sym *value.Atom) value.Value {
	desc := value.Empty()
	if d := sym.Description(); !d.IsUndefined() {
		desc = d.Str()
	}
	return es.Concat(a, es.GoString("Symbol("), desc, es.GoString(")")).Value()
}

func (s symbolPrototype) valueOf(_ *es.Agent, _ []value.Value) value.Value {
	return s.Value
}
