// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// Promise Objects (27.5).

var (
	keyErrors  = value.KeyFromGo("errors")
	keyPromise = value.KeyFromGo("promise")
	keyReason  = value.KeyFromGo("reason")
	keyReject  = value.KeyFromGo("reject")
	keyResolve = value.KeyFromGo("resolve")
	keyStatus  = value.KeyFromGo("status")
	keyThen    = value.KeyFromGo("then")
	keyValue   = value.KeyFromGo("value")
)

// promiseConstructor is the this value of the functions of Promise, which is the constructor of the promises they make.
type promiseConstructor struct{ this value.Value }

func asPromiseConstructor(_ *es.Agent, v value.Value) (promiseConstructor, bool) {
	return promiseConstructor{v}, true
}

// promisePrototype is the this value of the methods of Promise.prototype that take any value.
type promisePrototype struct{ this value.Value }

func asPromisePrototype(_ *es.Agent, v value.Value) (promisePrototype, bool) {
	return promisePrototype{v}, true
}

// anyObject is the this value of the methods that take any object.
type anyObject struct{ *es.Object }

func asAnyObject(_ *es.Agent, v value.Value) (anyObject, bool) {
	obj := es.ObjectOf(v)
	return anyObject{obj}, obj != nil
}

// promiseInstance is the this value of the methods that take only a promise.
type promiseInstance struct{ *es.Object }

func asPromiseInstance(_ *es.Agent, v value.Value) (promiseInstance, bool) {
	return promiseInstance{es.ObjectOf(v)}, es.IsPromise(v)
}

var promiseBuiltin = es.BuiltinClass{
	Name: "Promise",
	Constructor: &es.BuiltinConstructor[promiseConstructor]{
		Intrinsic: es.PromiseConstructor,
		Length:    1,
		This:      asPromiseConstructor,
		Construct: promiseConstructor.construct,
		Properties: []es.Property[promiseConstructor]{
			{Name: "all", Length: 1, Method: promiseConstructor.all},
			{Name: "allSettled", Length: 1, Method: promiseConstructor.allSettled},
			{Name: "any", Length: 1, Method: promiseConstructor.any},
			{Name: "prototype", Value: es.PromisePrototype, Attrs: es.ConstantAttrs},
			{Name: "race", Length: 1, Method: promiseConstructor.race},
			{Name: "reject", Length: 1, Method: promiseConstructor.reject},
			{Name: "resolve", Length: 1, Method: promiseConstructor.resolve},
			{Name: "try", Length: 1, Method: promiseConstructor.try},
			{Name: "withResolvers", Method: promiseConstructor.withResolvers},
			{Symbol: value.SymbolSpecies, Getter: promiseConstructor.species},
		},
	},
	Prototype: &es.BuiltinObject[promisePrototype]{
		Intrinsic: es.PromisePrototype,
		This:      asPromisePrototype,
		Properties: []es.Property[promisePrototype]{
			{Name: "catch", Length: 1, Method: promisePrototype.catch},
			{Name: "constructor", Value: es.PromiseConstructor},
		},
		Also: &es.Methods[anyObject]{
			This: asAnyObject,
			What: "an object",
			Properties: []es.Property[anyObject]{
				{Name: "finally", Length: 1, Method: anyObject.finally},
			},
			Also: &es.Methods[promiseInstance]{
				This: asPromiseInstance,
				What: "a promise",
				Properties: []es.Property[promiseInstance]{
					{Name: "then", Length: 2, Method: promiseInstance.then},
					{Symbol: value.SymbolToStringTag, Value: "Promise", Attrs: es.ConfigurableAttrs},
				},
			},
		},
	},
}

func (promiseConstructor) construct(a *es.Agent, args []value.Value, newTarget *es.Object) value.Value {
	if newTarget == nil {
		es.ThrowConstructorCall(a, "Promise")
	}
	executor := callable(a, es.Argument(args, 0), "the executor of Promise")
	promise := es.NewPromise(a, es.GetPrototypeFromConstructor(a, newTarget, es.PromisePrototype))
	resolve, reject := es.CreateResolvingFunctions(a, promise)
	thrown := a.Catch(func() {
		es.Call(a, executor.Value(), value.Undefined(), resolve.Value(), reject.Value())
	})
	if thrown != nil {
		es.Call(a, reject.Value(), value.Undefined(), thrown.Value)
	}
	return promise.Value()
}

func (ctor promiseConstructor) all(a *es.Agent, args []value.Value) value.Value {
	return ctor.combine(a, es.Argument(args, 0), func(capability *es.PromiseCapability) promiseCombination {
		elements := newPromiseElements(resolveWith(capability))
		return promiseCombination{
			each: func(promise value.Value) {
				onFulfilled := elements.settler(a, elements.add(), unchanged)
				es.Invoke(a, promise, keyThen, onFulfilled, capability.Reject)
			},
			done: func() { elements.settle(a) },
		}
	}, "Promise.all")
}

func (ctor promiseConstructor) allSettled(a *es.Agent, args []value.Value) value.Value {
	return ctor.combine(a, es.Argument(args, 0), func(capability *es.PromiseCapability) promiseCombination {
		elements := newPromiseElements(resolveWith(capability))
		outcome := func(a *es.Agent, status string, k value.Key, v value.Value) value.Value {
			obj := es.OrdinaryObjectCreate(a, a.Realm().Intrinsic(es.ObjectPrototype))
			es.CreateDataPropertyOrThrow(a, obj, keyStatus, goValue(status))
			es.CreateDataPropertyOrThrow(a, obj, k, v)
			return obj.Value()
		}
		return promiseCombination{
			each: func(promise value.Value) {
				element := elements.add()
				onFulfilled := elements.settler(a, element, func(a *es.Agent, v value.Value) value.Value {
					return outcome(a, "fulfilled", keyValue, v)
				})
				onRejected := elements.settler(a, element, func(a *es.Agent, reason value.Value) value.Value {
					return outcome(a, "rejected", keyReason, reason)
				})
				es.Invoke(a, promise, keyThen, onFulfilled, onRejected)
			},
			done: func() { elements.settle(a) },
		}
	}, "Promise.allSettled")
}

func (ctor promiseConstructor) any(a *es.Agent, args []value.Value) value.Value {
	return ctor.combine(a, es.Argument(args, 0), func(capability *es.PromiseCapability) promiseCombination {
		elements := newPromiseElements(func(a *es.Agent, reasons *es.Object) value.Value {
			err := es.NewError(a, es.AggregateError, "every promise was rejected")
			es.CreateNonEnumerableDataPropertyOrThrow(a, err, keyErrors, reasons.Value())
			return es.Call(a, capability.Reject, value.Undefined(), err.Value())
		})
		return promiseCombination{
			each: func(promise value.Value) {
				onRejected := elements.settler(a, elements.add(), unchanged)
				es.Invoke(a, promise, keyThen, capability.Resolve, onRejected)
			},
			done: func() { elements.settle(a) },
		}
	}, "Promise.any")
}

func (ctor promiseConstructor) race(a *es.Agent, args []value.Value) value.Value {
	return ctor.combine(a, es.Argument(args, 0), func(capability *es.PromiseCapability) promiseCombination {
		return promiseCombination{
			each: func(promise value.Value) { es.Invoke(a, promise, keyThen, capability.Resolve, capability.Reject) },
			done: func() {},
		}
	}, "Promise.race")
}

// promiseCombination is what is particular to one of the functions that combine promises. Of PerformPromiseAll,
// PerformPromiseAllSettled, PerformPromiseAny and PerformPromiseRace, each has the steps for the next promise and done
// those for when there are no more.
type promiseCombination struct {
	each func(promise value.Value)
	done func()
}

// combine has the steps that the functions that combine promises share. They are those of the function itself, and the
// loop over iterable of the abstract operation that it performs, for which start returns the rest.
func (ctor promiseConstructor) combine(a *es.Agent, iterable value.Value,
	start func(capability *es.PromiseCapability) promiseCombination, method string,
) value.Value {
	capability := es.NewPromiseCapability(a, ctor.this)
	es.IfAbruptRejectPromise(a, capability, func() {
		promiseResolve := getPromiseResolve(a, es.ObjectOf(ctor.this), method)
		rec := es.GetIterator(a, iterable, es.IteratorSync, "", "the iterable of "+method)
		combination := start(capability)
		es.EachIteratorValue(a, rec, func(next value.Value, _ float64) bool {
			combination.each(es.Call(a, promiseResolve, ctor.this, next))
			return true
		})
		combination.done()
	})
	return capability.Promise.Value()
}

// getPromiseResolve is GetPromiseResolve.
func getPromiseResolve(a *es.Agent, ctor *es.Object, method string) value.Value {
	return callable(a, ctor.Get(a, keyResolve, ctor.Value()),
		`the property "resolve" of the this value of `+method).Value()
}

// resolveWith returns a function that resolves the promise of capability with an array.
func resolveWith(capability *es.PromiseCapability) func(a *es.Agent, values *es.Object) value.Value {
	return func(a *es.Agent, values *es.Object) value.Value {
		return es.Call(a, capability.Resolve, value.Undefined(), values.Value())
	}
}

// promiseElements collects what combined promises settle with, in the order of the promises.
type promiseElements struct {
	values    []value.Value
	remaining int // The promises that have not settled, and one more until all of them are known.
	finish    func(a *es.Agent, values *es.Object) value.Value
}

// promiseElement is the place of a promise among others, and whether it has settled.
type promiseElement struct {
	index   int
	settled bool
}

// newPromiseElements returns no elements yet. Once every one has settled, finish is called with an array of the values.
func newPromiseElements(finish func(a *es.Agent, values *es.Object) value.Value) *promiseElements {
	return &promiseElements{remaining: 1, finish: finish}
}

func (elements *promiseElements) add() *promiseElement {
	elements.values = append(elements.values, value.Undefined())
	elements.remaining++
	return &promiseElement{index: len(elements.values) - 1}
}

// settler returns the function that settles element with what valueOf makes of its argument, once.
func (elements *promiseElements) settler(a *es.Agent, element *promiseElement,
	valueOf func(a *es.Agent, settlement value.Value) value.Value,
) value.Value {
	return newAnonymousFunction(a, 1, func(a *es.Agent, _ value.Value, args []value.Value) value.Value {
		if element.settled {
			return value.Undefined()
		}
		element.settled = true
		elements.values[element.index] = valueOf(a, es.Argument(args, 0))
		return elements.settle(a)
	})
}

// settle takes one from the remaining, and finishes when none is left.
func (elements *promiseElements) settle(a *es.Agent) value.Value {
	elements.remaining--
	if elements.remaining > 0 {
		return value.Undefined()
	}
	return elements.finish(a, es.CreateArrayFromList(a, elements.values))
}

func (ctor promiseConstructor) reject(a *es.Agent, args []value.Value) value.Value {
	capability := es.NewPromiseCapability(a, ctor.this)
	es.Call(a, capability.Reject, value.Undefined(), es.Argument(args, 0))
	return capability.Promise.Value()
}

func (ctor promiseConstructor) resolve(a *es.Agent, args []value.Value) value.Value {
	obj := requireObject(a, ctor.this, "the this value of Promise.resolve")
	return es.PromiseResolve(a, obj, es.Argument(args, 0)).Value()
}

func (ctor promiseConstructor) try(a *es.Agent, args []value.Value) value.Value {
	obj := requireObject(a, ctor.this, "the this value of Promise.try")
	var result value.Value
	thrown := a.Catch(func() {
		result = es.Call(a, es.Argument(args, 0), value.Undefined(), args[min(1, len(args)):]...)
	})
	if thrown != nil {
		capability := es.NewPromiseCapability(a, ctor.this)
		es.Call(a, capability.Reject, value.Undefined(), thrown.Value)
		return capability.Promise.Value()
	}
	return es.PromiseResolve(a, obj, result).Value()
}

func (ctor promiseConstructor) withResolvers(a *es.Agent, _ []value.Value) value.Value {
	capability := es.NewPromiseCapability(a, ctor.this)
	obj := es.OrdinaryObjectCreate(a, a.Realm().Intrinsic(es.ObjectPrototype))
	es.CreateDataPropertyOrThrow(a, obj, keyPromise, capability.Promise.Value())
	es.CreateDataPropertyOrThrow(a, obj, keyResolve, capability.Resolve)
	es.CreateDataPropertyOrThrow(a, obj, keyReject, capability.Reject)
	return obj.Value()
}

func (ctor promiseConstructor) species(*es.Agent) value.Value { return ctor.this }

func (recv promisePrototype) catch(a *es.Agent, args []value.Value) value.Value {
	return es.Invoke(a, recv.this, keyThen, value.Undefined(), es.Argument(args, 0))
}

func (obj anyObject) finally(a *es.Agent, args []value.Value) value.Value {
	ctor := es.SpeciesConstructor(a, obj.Object, a.Realm().Intrinsic(es.PromiseConstructor))
	onFinally := es.Argument(args, 0)
	if !es.IsCallable(onFinally) {
		return es.Invoke(a, obj.Value(), keyThen, onFinally, onFinally)
	}
	afterFinally := func(next func(a *es.Agent, settlement value.Value) value.Value) value.Value {
		return newAnonymousFunction(a, 1, func(a *es.Agent, _ value.Value, args []value.Value) value.Value {
			settlement := es.Argument(args, 0)
			result := es.Call(a, onFinally, value.Undefined())
			promise := es.PromiseResolve(a, ctor, result)
			return es.Invoke(a, promise.Value(), keyThen,
				newAnonymousFunction(a, 0, func(a *es.Agent, _ value.Value, _ []value.Value) value.Value {
					return next(a, settlement)
				}))
		})
	}
	thenFinally := afterFinally(unchanged)
	catchFinally := afterFinally(func(a *es.Agent, reason value.Value) value.Value {
		a.Throw(reason)
		return value.Undefined()
	})
	return es.Invoke(a, obj.Value(), keyThen, thenFinally, catchFinally)
}

func (promise promiseInstance) then(a *es.Agent, args []value.Value) value.Value {
	ctor := es.SpeciesConstructor(a, promise.Object, a.Realm().Intrinsic(es.PromiseConstructor))
	capability := es.NewPromiseCapability(a, ctor.Value())
	return es.PerformPromiseThen(a, promise.Object, es.Argument(args, 0), es.Argument(args, 1), capability)
}

// unchanged is the Go function that gives its argument back.
func unchanged(_ *es.Agent, v value.Value) value.Value { return v }

// awaitValue is Await for a built-in, which goes on in onFulfilled or onRejected.
func awaitValue(a *es.Agent, v value.Value, onFulfilled, onRejected func(a *es.Agent, v value.Value)) {
	es.PerformPromiseThenNative(a, es.PromiseResolveIntrinsic(a, v), onFulfilled, onRejected)
}
