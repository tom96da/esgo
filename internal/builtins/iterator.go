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

func (iteratorConstructor) construct(a *es.Agent, _ []value.Value, newTarget *es.Object) value.Value {
	if newTarget == nil || newTarget == a.Realm().Intrinsic(es.IteratorConstructor) {
		a.ThrowTypeError(es.QuoteName("Iterator") + " can only be constructed by a class that extends it")
	}
	return es.OrdinaryCreateFromConstructor(a, newTarget, es.IteratorPrototype).Value()
}

func (iteratorConstructor) from(a *es.Agent, args []value.Value) value.Value {
	rec := es.GetIteratorFlattenable(a, es.Argument(args, 0), es.IterateStringPrimitives, "the obj of Iterator.from", nil)
	ctor := a.Realm().Intrinsic(es.IteratorConstructor)
	if es.OrdinaryHasInstance(a, ctor.Value(), rec.Iterator.Value(), "") {
		return rec.Iterator.Value()
	}
	proto := a.Realm().Intrinsic(es.WrapForValidIteratorPrototype)
	return es.Create(a, proto, wrappedIteratorKind, &wrappedIteratorObject{iterated: rec}).Value()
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

func (iter *wrappedIteratorObject) next(a *es.Agent, _ []value.Value) value.Value {
	return es.Call(a, iter.iterated.NextMethod, iter.iterated.Iterator.Value())
}

// returnValue is the return method.
func (iter *wrappedIteratorObject) returnValue(a *es.Agent, _ []value.Value) value.Value {
	iterator := iter.iterated.Iterator.Value()
	returnMethod := es.GetMethod(a, iterator, keyReturn, "", "", nil)
	if returnMethod.IsUndefined() {
		return es.CreateIteratorResultObject(a, value.Undefined(), true).Value()
	}
	return es.Call(a, returnMethod, iterator)
}

// anyIterator is the this value of the methods of Iterator.prototype that take any object as an iterator.
type anyIterator struct{ es.IteratorRecord }

func asAnyIterator(_ *es.Agent, v value.Value) (*anyIterator, bool) {
	obj := es.ObjectOf(v)
	return &anyIterator{es.IteratorRecord{Iterator: obj}}, obj != nil
}

func (iter *anyIterator) readNextMethod(a *es.Agent) {
	iter.IteratorRecord = *es.GetIteratorDirect(a, iter.Iterator)
}

// readCallback returns the first argument as a function, and reads the next method after it. A message names the
// function by its role.
func (iter *anyIterator) readCallback(a *es.Agent, args []value.Value, role string) value.Value {
	f := es.Argument(args, 0)
	if !es.IsCallable(f) {
		es.IfAbruptCloseIterator(a, &iter.IteratorRecord, func() { callable(a, f, role) })
	}
	iter.readNextMethod(a)
	return f
}

func (iter *anyIterator) every(a *es.Agent, args []value.Value) value.Value {
	predicate := iter.readCallback(a, args, "the predicate of Iterator.prototype.every")
	failed := es.EachIteratorValue(a, &iter.IteratorRecord, func(v value.Value, counter float64) bool {
		return es.ToBoolean(es.Call(a, predicate, value.Undefined(), v, value.Number(counter)))
	})
	return value.Bool(!failed)
}

func (iter *anyIterator) find(a *es.Agent, args []value.Value) value.Value {
	predicate := iter.readCallback(a, args, "the predicate of Iterator.prototype.find")
	found := value.Undefined()
	es.EachIteratorValue(a, &iter.IteratorRecord, func(v value.Value, counter float64) bool {
		if !es.ToBoolean(es.Call(a, predicate, value.Undefined(), v, value.Number(counter))) {
			return true
		}
		found = v
		return false
	})
	return found
}

func (iter *anyIterator) forEach(a *es.Agent, args []value.Value) value.Value {
	procedure := iter.readCallback(a, args, "the procedure of Iterator.prototype.forEach")
	es.EachIteratorValue(a, &iter.IteratorRecord, func(v value.Value, counter float64) bool {
		es.Call(a, procedure, value.Undefined(), v, value.Number(counter))
		return true
	})
	return value.Undefined()
}

func (iter *anyIterator) includes(a *es.Agent, args []value.Value) value.Value {
	searchElement, toSkip := es.Argument(args, 0), float64(0)
	es.IfAbruptCloseIterator(a, &iter.IteratorRecord, func() {
		skippedElements := es.Argument(args, 1)
		if skippedElements.IsUndefined() {
			return
		}
		if !isIntegralNumber(skippedElements) && !(skippedElements.IsNumber() && math.IsInf(skippedElements.Float(), 0)) {
			a.ThrowTypeError(
				es.NotA("the skipped elements of Iterator.prototype.includes", skippedElements, "an integer or an infinity"))
		}
		toSkip = skippedElements.Float()
		if toSkip < 0 || toSkip > value.MaxSafeInteger && !math.IsInf(toSkip, 1) {
			a.ThrowRangeError("the skipped elements of Iterator.prototype.includes must be Infinity or from 0 to 2^53 - 1")
		}
	})
	iter.readNextMethod(a)
	return value.Bool(es.EachIteratorValue(a, &iter.IteratorRecord, func(v value.Value, counter float64) bool {
		return counter < toSkip || !value.SameValueZero(v, searchElement)
	}))
}

func (iter *anyIterator) join(a *es.Agent, args []value.Value) value.Value {
	separator := value.FromUnit(',')
	if sep := es.Argument(args, 0); !sep.IsUndefined() {
		es.IfAbruptCloseIterator(a, &iter.IteratorRecord, func() { separator = es.ToString(a, sep) })
	}
	iter.readNextMethod(a)
	var builder value.Builder
	es.EachIteratorValue(a, &iter.IteratorRecord, func(v value.Value, counter float64) bool {
		if counter > 0 {
			addString(a, &builder, separator)
		}
		if !v.IsNullish() {
			addString(a, &builder, es.ToString(a, v))
		}
		return true
	})
	return buildString(a, &builder).Value()
}

func (iter *anyIterator) reduce(a *es.Agent, args []value.Value) value.Value {
	reducer := iter.readCallback(a, args, "the reducer of Iterator.prototype.reduce")
	accumulator, first := es.Argument(args, 1), float64(0)
	if len(args) < 2 {
		v, ok := es.IteratorStepValue(a, &iter.IteratorRecord)
		if !ok {
			a.ThrowTypeError("an iterator without values cannot be reduced without an initial value")
		}
		accumulator, first = v, 1
	}
	es.EachIteratorValue(a, &iter.IteratorRecord, func(v value.Value, counter float64) bool {
		accumulator = es.Call(a, reducer, value.Undefined(), accumulator, v, value.Number(first+counter))
		return true
	})
	return accumulator
}

func (iter *anyIterator) some(a *es.Agent, args []value.Value) value.Value {
	predicate := iter.readCallback(a, args, "the predicate of Iterator.prototype.some")
	return value.Bool(es.EachIteratorValue(a, &iter.IteratorRecord, func(v value.Value, counter float64) bool {
		return !es.ToBoolean(es.Call(a, predicate, value.Undefined(), v, value.Number(counter)))
	}))
}

func (iter *anyIterator) toArray(a *es.Agent, _ []value.Value) value.Value {
	iter.readNextMethod(a)
	return es.CreateArrayFromList(a, es.IteratorToList(a, &iter.IteratorRecord)).Value()
}

// iteratorPrototype is the this value of the methods of Iterator.prototype that take any value.
type iteratorPrototype struct{ this value.Value }

func asIteratorPrototype(_ *es.Agent, v value.Value) (iteratorPrototype, bool) {
	return iteratorPrototype{v}, true
}

func (iteratorPrototype) constructor(a *es.Agent) value.Value {
	return a.Realm().Intrinsic(es.IteratorConstructor).Value()
}

func (recv iteratorPrototype) setConstructor(a *es.Agent, v value.Value) {
	home := a.Realm().Intrinsic(es.IteratorPrototype)
	setterThatIgnoresPrototypeProperties(a, recv.this, home, keyConstructor, v,
		"the this value of the setter of Iterator.prototype.constructor")
}

func (recv iteratorPrototype) dispose(a *es.Agent, _ []value.Value) value.Value {
	if returnMethod := es.GetMethod(a, recv.this, keyReturn, "", "", nil); !returnMethod.IsUndefined() {
		es.Call(a, returnMethod, recv.this)
	}
	return value.Undefined()
}

// iterator is the Symbol.iterator method, which makes an iterator iterable.
func (recv iteratorPrototype) iterator(*es.Agent, []value.Value) value.Value { return recv.this }

func (iteratorPrototype) toStringTag(*es.Agent) value.Value { return goValue("Iterator") }

func (recv iteratorPrototype) setToStringTag(a *es.Agent, v value.Value) {
	home := a.Realm().Intrinsic(es.IteratorPrototype)
	setterThatIgnoresPrototypeProperties(a, recv.this, home, keyToStringTag, v,
		"the this value of the setter of Iterator.prototype[Symbol.toStringTag]")
}

func setterThatIgnoresPrototypeProperties(a *es.Agent, this value.Value, home *es.Object, k value.Key, val value.Value,
	role string,
) {
	obj := requireObject(a, this, role)
	if obj == home {
		a.ThrowTypeError("the property " + es.QuoteKey(k) + " of Iterator.prototype cannot be changed")
	}
	if _, ok := obj.GetOwnProperty(a, k); ok {
		es.Set(a, obj, k, val, true)
	} else {
		es.CreateDataPropertyOrThrow(a, obj, k, val)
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

func (recv asyncIteratorPrototype) asyncDispose(a *es.Agent, _ []value.Value) value.Value {
	capability := es.NewPromiseCapabilityIntrinsic(a)
	es.IfAbruptRejectPromise(a, capability, func() {
		returnMethod := es.GetMethod(a, recv.this, keyReturn, "", "", nil)
		if returnMethod.IsUndefined() {
			es.Call(a, capability.Resolve, value.Undefined(), value.Undefined())
			return
		}
		result := es.PromiseResolveIntrinsic(a, es.Call(a, returnMethod, recv.this))
		unwrap := newAnonymousFunction(a, 1, func(*es.Agent, value.Value, []value.Value) value.Value {
			return value.Undefined()
		})
		es.PerformPromiseThen(a, result, unwrap, value.Undefined(), capability)
	})
	return capability.Promise.Value()
}

// asyncIterator is the Symbol.asyncIterator method of %AsyncIteratorPrototype%, which makes an async iterator iterable.
func (recv asyncIteratorPrototype) asyncIterator(_ *es.Agent, _ []value.Value) value.Value {
	return recv.this
}

// Async-from-Sync Iterator Objects (27.1.5).

var keyThrow = value.KeyFromGo("throw")

type asyncFromSyncIteratorPrototype struct{ syncIteratorRecord *es.IteratorRecord }

func asAsyncFromSyncIteratorPrototype(_ *es.Agent, v value.Value) (asyncFromSyncIteratorPrototype, bool) {
	rec, ok := es.SyncIteratorRecordOf(v)
	return asyncFromSyncIteratorPrototype{rec}, ok
}

var asyncFromSyncIteratorPrototypeBuiltin = es.BuiltinObject[asyncFromSyncIteratorPrototype]{
	Name:      "%AsyncFromSyncIteratorPrototype%",
	Intrinsic: es.AsyncFromSyncIteratorPrototype,
	Proto:     es.AsyncIteratorPrototype,
	This:      asAsyncFromSyncIteratorPrototype,
	What:      "an Async-from-Sync Iterator",
	Properties: []es.Property[asyncFromSyncIteratorPrototype]{
		{Name: "next", Length: 1, Method: asyncFromSyncIteratorPrototype.next},
		{Name: "return", Length: 1, Method: asyncFromSyncIteratorPrototype.returnValue},
		{Name: "throw", Length: 1, Method: asyncFromSyncIteratorPrototype.throw},
	},
}

// promiseOfSteps returns the promise of a method whose steps are step, and rejects it with what they throw.
func promiseOfSteps(a *es.Agent, step func(capability *es.PromiseCapability)) value.Value {
	capability := es.NewPromiseCapabilityIntrinsic(a)
	es.IfAbruptRejectPromise(a, capability, func() { step(capability) })
	return capability.Promise.Value()
}

func (iter asyncFromSyncIteratorPrototype) next(a *es.Agent, args []value.Value) value.Value {
	return promiseOfSteps(a, func(capability *es.PromiseCapability) {
		var sent *value.Value
		if len(args) > 0 {
			sent = &args[0]
		}
		result := es.IteratorNext(a, iter.syncIteratorRecord, sent)
		asyncFromSyncIteratorContinuation(a, result, capability, iter.syncIteratorRecord, true)
	})
}

// returnValue is the return method.
func (iter asyncFromSyncIteratorPrototype) returnValue(a *es.Agent, args []value.Value) value.Value {
	return promiseOfSteps(a, func(capability *es.PromiseCapability) {
		iterator := iter.syncIteratorRecord.Iterator.Value()
		ret := es.GetMethod(a, iterator, keyReturn, "", "", nil)
		if ret.IsUndefined() {
			result := es.CreateIteratorResultObject(a, es.Argument(args, 0), true)
			es.Call(a, capability.Resolve, value.Undefined(), result.Value())
			return
		}
		result := callWithOptional(a, ret, iterator, args)
		es.CheckReturnResult(a, result)
		asyncFromSyncIteratorContinuation(a, es.ObjectOf(result), capability, iter.syncIteratorRecord, false)
	})
}

func (iter asyncFromSyncIteratorPrototype) throw(a *es.Agent, args []value.Value) value.Value {
	return promiseOfSteps(a, func(capability *es.PromiseCapability) {
		iterator := iter.syncIteratorRecord.Iterator.Value()
		throw := es.GetMethod(a, iterator, keyThrow, "", "", nil)
		if throw.IsUndefined() {
			es.IteratorClose(a, iter.syncIteratorRecord)
			es.ThrowNoThrowMethod(a)
		}
		result := callWithOptional(a, throw, iterator, args)
		if !result.IsObject() {
			a.ThrowTypeError(es.NotA("the result of the throw method of an iterator", result, "an object"))
		}
		asyncFromSyncIteratorContinuation(a, es.ObjectOf(result), capability, iter.syncIteratorRecord, true)
	})
}

// callWithOptional passes the first argument only when it is present.
func callWithOptional(a *es.Agent, f, this value.Value, args []value.Value) value.Value {
	if len(args) > 0 {
		return es.Call(a, f, this, args[0])
	}
	return es.Call(a, f, this)
}

// asyncFromSyncIteratorContinuation takes Go functions as its reactions, as no program reaches them.
func asyncFromSyncIteratorContinuation(
	a *es.Agent, result *es.Object, capability *es.PromiseCapability, rec *es.IteratorRecord, closeOnRejection bool,
) {
	done := es.IteratorComplete(a, result)
	v := es.IteratorValue(a, result)
	var wrapper *es.Object
	if thrown := a.Catch(func() { wrapper = es.PromiseResolveIntrinsic(a, v) }); thrown != nil {
		if !done && closeOnRejection {
			es.IteratorCloseOnThrow(a, rec)
		}
		a.Throw(thrown.Value)
	}
	es.PerformPromiseThenNative(a, wrapper,
		func(a *es.Agent, v value.Value) {
			es.Call(a, capability.Resolve, value.Undefined(), es.CreateIteratorResultObject(a, v, done).Value())
		},
		func(a *es.Agent, reason value.Value) {
			if !done && closeOnRejection {
				es.IteratorCloseOnThrow(a, rec)
			}
			es.Call(a, capability.Reject, value.Undefined(), reason)
		})
}
