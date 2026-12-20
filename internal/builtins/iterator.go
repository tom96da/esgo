// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"math"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// Iteration (27.1).

// iterationKind is what the iterator of a collection gives for each element.
type iterationKind uint8

const (
	iterateKeys iterationKind = iota
	iterateValues
	iterateEntries
)

// iteratorConstructor is the Iterator constructor, whose functions do not read their this value.
type iteratorConstructor struct{}

var iteratorBuiltin = es.BuiltinClass{
	Name: "Iterator",
	Constructor: &es.BuiltinConstructor[iteratorConstructor]{
		Intrinsic: es.IteratorConstructor,
		Construct: iteratorConstructor.construct,
		Properties: []es.Property[iteratorConstructor]{
			{Name: "concat", Method: iteratorConstructor.concat},
			{Name: "from", Length: 1, Method: iteratorConstructor.from},
			{Name: "prototype", Value: es.IteratorPrototype, Attrs: es.ConstantAttrs},
			{Name: "zip", Length: 1, Method: iteratorConstructor.zip},
			{Name: "zipKeyed", Length: 1, Method: iteratorConstructor.zipKeyed},
		},
	},
	Prototype: &es.BuiltinObject[*anyIterator]{
		Intrinsic: es.IteratorPrototype,
		This:      asAnyIterator,
		What:      "an object",
		Properties: []es.Property[*anyIterator]{
			{Name: "chunks", Length: 1, Method: (*anyIterator).chunks},
			{Name: "drop", Length: 1, Method: (*anyIterator).drop},
			{Name: "every", Length: 1, Method: (*anyIterator).every},
			{Name: "filter", Length: 1, Method: (*anyIterator).filter},
			{Name: "find", Length: 1, Method: (*anyIterator).find},
			{Name: "flatMap", Length: 1, Method: (*anyIterator).flatMap},
			{Name: "forEach", Length: 1, Method: (*anyIterator).forEach},
			{Name: "includes", Length: 1, Method: (*anyIterator).includes},
			{Name: "join", Length: 1, Method: (*anyIterator).join},
			{Name: "map", Length: 1, Method: (*anyIterator).mapValues},
			{Name: "reduce", Length: 1, Method: (*anyIterator).reduce},
			{Name: "some", Length: 1, Method: (*anyIterator).some},
			{Name: "take", Length: 1, Method: (*anyIterator).take},
			{Name: "toArray", Method: (*anyIterator).toArray},
			{Name: "windows", Length: 1, Method: (*anyIterator).windows},
		},
		Also: &es.Methods[iteratorPrototype]{
			This: asIteratorPrototype,
			Properties: []es.Property[iteratorPrototype]{
				{
					Name: "constructor", Getter: iteratorPrototype.constructor, Setter: iteratorPrototype.setConstructor,
				},
				{Symbol: value.SymbolDispose, Method: iteratorPrototype.dispose},
				{Symbol: value.SymbolIterator, Method: iteratorPrototype.iterator},
				{
					Symbol: value.SymbolToStringTag,
					Getter: iteratorPrototype.toStringTag, Setter: iteratorPrototype.setToStringTag,
				},
			},
		},
	},
}

func (iteratorConstructor) construct(c *es.Agent, _ []value.Value, newTarget *es.Object) value.Value {
	if newTarget == nil || newTarget == c.Realm().Intrinsic(es.IteratorConstructor) {
		c.ThrowTypeError(es.QuoteName("Iterator") + " can only be constructed by a class that extends it")
	}
	return es.OrdinaryCreateFromConstructor(c, newTarget, es.IteratorPrototype).Value()
}

func (iteratorConstructor) from(c *es.Agent, args []value.Value) value.Value {
	rec := es.GetIteratorFlattenable(c, es.Argument(args, 0), es.IterateStringPrimitives)
	ctor := c.Realm().Intrinsic(es.IteratorConstructor)
	if es.OrdinaryHasInstance(c, ctor.Value(), rec.Iterator.Value(), "") {
		return rec.Iterator.Value()
	}
	proto := c.Realm().Intrinsic(es.WrapForValidIteratorPrototype)
	return es.Create(c, proto, wrappedIteratorKind, &wrappedIteratorObject{iterated: rec}).Value()
}

// wrappedIteratorObject is the object that Iterator.from makes of an iterator that does not inherit from
// Iterator.prototype.
type wrappedIteratorObject struct {
	es.Object

	iterated *es.IteratorRecord
}

var wrappedIteratorKind = &es.ObjectKind{Name: "Wrapped Iterator"}

// asWrappedIterator returns the wrapped iterator in v, and false when v is none.
func asWrappedIterator(_ *es.Agent, v value.Value) (*wrappedIteratorObject, bool) {
	return es.OfKind[wrappedIteratorObject](v, wrappedIteratorKind)
}

var wrapForValidIteratorPrototypeBuiltin = es.BuiltinObject[*wrappedIteratorObject]{
	Name:      "%WrapForValidIteratorPrototype%",
	Intrinsic: es.WrapForValidIteratorPrototype,
	Proto:     es.IteratorPrototype,
	This:      asWrappedIterator,
	What:      "an iterator that Iterator.from wrapped",
	Properties: []es.Property[*wrappedIteratorObject]{
		{Name: "next", Method: (*wrappedIteratorObject).next},
		{Name: "return", Method: (*wrappedIteratorObject).returnValue},
	},
}

func (iter *wrappedIteratorObject) next(c *es.Agent, _ []value.Value) value.Value {
	return es.Call(c, iter.iterated.NextMethod, iter.iterated.Iterator.Value())
}

// returnValue is the return method.
func (iter *wrappedIteratorObject) returnValue(c *es.Agent, _ []value.Value) value.Value {
	iterator := iter.iterated.Iterator.Value()
	returnMethod := es.GetMethod(c, iterator, keyReturn)
	if returnMethod.IsUndefined() {
		return es.CreateIteratorResultObject(c, value.Undefined(), true).Value()
	}
	return es.Call(c, returnMethod, iterator)
}

// anyIterator is the this value of the methods of Iterator.prototype that take any object as an iterator.
type anyIterator struct{ es.IteratorRecord }

func asAnyIterator(_ *es.Agent, v value.Value) (*anyIterator, bool) {
	obj := es.ObjectOf(v)
	return &anyIterator{es.IteratorRecord{Iterator: obj}}, obj != nil
}

func (iter *anyIterator) readNextMethod(c *es.Agent) {
	iter.IteratorRecord = *es.GetIteratorDirect(c, iter.Iterator)
}

// readCallback returns the first argument as a function, and reads the next method after it. A message names the
// function by its role.
func (iter *anyIterator) readCallback(c *es.Agent, args []value.Value, role string) value.Value {
	f := es.Argument(args, 0)
	if !es.IsCallable(f) {
		es.IfAbruptCloseIterator(c, &iter.IteratorRecord, func() { callable(c, f, role) })
	}
	iter.readNextMethod(c)
	return f
}

// readLimit returns the first argument as the number of values to take or drop, and reads the next method after it.
func (iter *anyIterator) readLimit(c *es.Agent, args []value.Value) float64 {
	var limit float64
	es.IfAbruptCloseIterator(c, &iter.IteratorRecord, func() {
		limit = es.ToNumber(c, es.Argument(args, 0))
		if !math.IsNaN(limit) {
			limit = math.Trunc(limit)
		}
		if math.IsNaN(limit) || limit < 0 || limit > value.MaxSafeInteger && !math.IsInf(limit, 1) {
			c.ThrowRangeError("the limit must be Infinity or an integer from 0 to 2^53 - 1")
		}
	})
	iter.readNextMethod(c)
	return limit
}

// requireSize returns v as the number of values in a chunk or a window. A message names it by role.
func requireSize(c *es.Agent, v value.Value, role string) int {
	if !isIntegralNumber(v) {
		c.ThrowTypeError(es.NotA(role, v, "an integer"))
	}
	if size := v.Float(); size < 1 || size > math.MaxUint32 {
		c.ThrowRangeError(role + " must be from 1 to 2^32 - 1")
	}
	return int(v.Float())
}

// eachValue calls visit with each value and its number, which counts from first on. It closes the iterator when visit
// throws or returns false, and reports the latter.
func (iter *anyIterator) eachValue(
	c *es.Agent, first float64, visit func(v value.Value, counter float64) bool,
) bool {
	stopped := false
	es.IfAbruptCloseIterator(c, &iter.IteratorRecord, func() {
		for counter := first; !stopped; counter++ {
			c.Safepoint()
			v, ok := es.IteratorStepValue(c, &iter.IteratorRecord)
			if !ok {
				return
			}
			stopped = !visit(v, counter)
		}
	})
	if stopped {
		es.IteratorClose(c, &iter.IteratorRecord)
	}
	return stopped
}

func (iter *anyIterator) every(c *es.Agent, args []value.Value) value.Value {
	predicate := iter.readCallback(c, args, "the callback of Iterator.prototype.every")
	failed := iter.eachValue(c, 0, func(v value.Value, counter float64) bool {
		return es.ToBoolean(es.Call(c, predicate, value.Undefined(), v, value.Number(counter)))
	})
	return value.Bool(!failed)
}

func (iter *anyIterator) find(c *es.Agent, args []value.Value) value.Value {
	predicate := iter.readCallback(c, args, "the callback of Iterator.prototype.find")
	found := value.Undefined()
	iter.eachValue(c, 0, func(v value.Value, counter float64) bool {
		if !es.ToBoolean(es.Call(c, predicate, value.Undefined(), v, value.Number(counter))) {
			return true
		}
		found = v
		return false
	})
	return found
}

func (iter *anyIterator) forEach(c *es.Agent, args []value.Value) value.Value {
	procedure := iter.readCallback(c, args, "the callback of Iterator.prototype.forEach")
	iter.eachValue(c, 0, func(v value.Value, counter float64) bool {
		es.Call(c, procedure, value.Undefined(), v, value.Number(counter))
		return true
	})
	return value.Undefined()
}

func (iter *anyIterator) includes(c *es.Agent, args []value.Value) value.Value {
	searchElement, toSkip := es.Argument(args, 0), float64(0)
	es.IfAbruptCloseIterator(c, &iter.IteratorRecord, func() {
		skippedElements := es.Argument(args, 1)
		if skippedElements.IsUndefined() {
			return
		}
		if !isIntegralNumber(skippedElements) && !(skippedElements.IsNumber() && math.IsInf(skippedElements.Float(), 0)) {
			c.ThrowTypeError(es.NotA("the number of values to skip", skippedElements, "an integer or an infinity"))
		}
		toSkip = skippedElements.Float()
		if toSkip < 0 || toSkip > value.MaxSafeInteger && !math.IsInf(toSkip, 1) {
			c.ThrowRangeError("the number of values to skip must be Infinity or from 0 to 2^53 - 1")
		}
	})
	iter.readNextMethod(c)
	return value.Bool(iter.eachValue(c, 0, func(v value.Value, counter float64) bool {
		return counter < toSkip || !value.SameValueZero(v, searchElement)
	}))
}

func (iter *anyIterator) join(c *es.Agent, args []value.Value) value.Value {
	separator := value.FromUnit(',')
	if sep := es.Argument(args, 0); !sep.IsUndefined() {
		es.IfAbruptCloseIterator(c, &iter.IteratorRecord, func() { separator = es.ToString(c, sep) })
	}
	iter.readNextMethod(c)
	var builder value.Builder
	iter.eachValue(c, 0, func(v value.Value, counter float64) bool {
		if counter > 0 {
			addString(c, &builder, separator)
		}
		if !v.IsNullish() {
			addString(c, &builder, es.ToString(c, v))
		}
		return true
	})
	return buildString(c, &builder).Value()
}

func (iter *anyIterator) reduce(c *es.Agent, args []value.Value) value.Value {
	reducer := iter.readCallback(c, args, "the callback of Iterator.prototype.reduce")
	accumulator, first := es.Argument(args, 1), float64(0)
	if len(args) < 2 {
		v, ok := es.IteratorStepValue(c, &iter.IteratorRecord)
		if !ok {
			c.ThrowTypeError("an iterator without values cannot be reduced without an initial value")
		}
		accumulator, first = v, 1
	}
	iter.eachValue(c, first, func(v value.Value, counter float64) bool {
		accumulator = es.Call(c, reducer, value.Undefined(), accumulator, v, value.Number(counter))
		return true
	})
	return accumulator
}

func (iter *anyIterator) some(c *es.Agent, args []value.Value) value.Value {
	predicate := iter.readCallback(c, args, "the callback of Iterator.prototype.some")
	return value.Bool(iter.eachValue(c, 0, func(v value.Value, counter float64) bool {
		return !es.ToBoolean(es.Call(c, predicate, value.Undefined(), v, value.Number(counter)))
	}))
}

func (iter *anyIterator) toArray(c *es.Agent, _ []value.Value) value.Value {
	iter.readNextMethod(c)
	return es.CreateArrayFromList(c, es.IteratorToList(c, &iter.IteratorRecord)).Value()
}

// iteratorPrototype is the this value of the methods of Iterator.prototype that take any value.
type iteratorPrototype struct{ this value.Value }

func asIteratorPrototype(_ *es.Agent, v value.Value) (iteratorPrototype, bool) {
	return iteratorPrototype{v}, true
}

func (iteratorPrototype) constructor(c *es.Agent) value.Value {
	return c.Realm().Intrinsic(es.IteratorConstructor).Value()
}

func (recv iteratorPrototype) setConstructor(c *es.Agent, v value.Value) {
	home := c.Realm().Intrinsic(es.IteratorPrototype)
	setterThatIgnoresPrototypeProperties(c, recv.this, home, keyConstructor, v)
}

func (recv iteratorPrototype) dispose(c *es.Agent, _ []value.Value) value.Value {
	if returnMethod := es.GetMethod(c, recv.this, keyReturn); !returnMethod.IsUndefined() {
		es.Call(c, returnMethod, recv.this)
	}
	return value.Undefined()
}

// iterator is the Symbol.iterator method, which makes an iterator iterable.
func (recv iteratorPrototype) iterator(*es.Agent, []value.Value) value.Value { return recv.this }

func (iteratorPrototype) toStringTag(*es.Agent) value.Value { return goValue("Iterator") }

func (recv iteratorPrototype) setToStringTag(c *es.Agent, v value.Value) {
	home := c.Realm().Intrinsic(es.IteratorPrototype)
	setterThatIgnoresPrototypeProperties(c, recv.this, home, keyToStringTag, v)
}

func setterThatIgnoresPrototypeProperties(c *es.Agent, this value.Value, home *es.Object, k value.Key, v value.Value) {
	obj := requireObject(c, this, "the this value of the setter of "+es.QuoteKey(k))
	if obj == home {
		c.ThrowTypeError("the property " + es.QuoteKey(k) + " of Iterator.prototype cannot be changed")
	}
	if _, ok := obj.GetOwnProperty(c, k); ok {
		es.Set(c, obj, k, v, true)
	} else {
		es.CreateDataPropertyOrThrow(c, obj, k, v)
	}
}

// asyncIteratorPrototype is the this value of the methods of %AsyncIteratorPrototype%, which take any value.
type asyncIteratorPrototype struct{ this value.Value }

func asAsyncIteratorPrototype(_ *es.Agent, v value.Value) (asyncIteratorPrototype, bool) {
	return asyncIteratorPrototype{v}, true
}

var asyncIteratorPrototypeBuiltin = es.BuiltinObject[asyncIteratorPrototype]{
	Name:      "%AsyncIteratorPrototype%",
	Intrinsic: es.AsyncIteratorPrototype,
	This:      asAsyncIteratorPrototype,
	Properties: []es.Property[asyncIteratorPrototype]{
		{Symbol: value.SymbolAsyncDispose, Method: asyncIteratorPrototype.asyncDispose},
		{Symbol: value.SymbolAsyncIterator, Method: asyncIteratorPrototype.asyncIterator},
	},
}

func (recv asyncIteratorPrototype) asyncDispose(c *es.Agent, _ []value.Value) value.Value {
	capability := es.NewPromiseCapabilityIntrinsic(c)
	es.IfAbruptRejectPromise(c, capability, func() {
		returnMethod := es.GetMethod(c, recv.this, keyReturn)
		if returnMethod.IsUndefined() {
			es.Call(c, capability.Resolve, value.Undefined(), value.Undefined())
			return
		}
		result := es.PromiseResolveIntrinsic(c, es.Call(c, returnMethod, recv.this))
		unwrap := newAnonymousFunction(c, 1, func(*es.Agent, value.Value, []value.Value) value.Value {
			return value.Undefined()
		})
		es.PerformPromiseThen(c, result, unwrap, value.Undefined(), capability)
	})
	return capability.Promise.Value()
}

// asyncIterator is the Symbol.asyncIterator method of %AsyncIteratorPrototype%, which makes an async iterator iterable.
func (recv asyncIteratorPrototype) asyncIterator(_ *es.Agent, _ []value.Value) value.Value {
	return recv.this
}
