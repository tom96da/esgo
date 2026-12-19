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
			{Symbol: value.SymbolToStringTag, Value: "Promise", Attrs: es.ConfigurableOnly},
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
				},
			},
		},
	},
}

func (promiseConstructor) construct(c *es.Agent, args []value.Value, newTarget *es.Object) value.Value {
	if newTarget == nil {
		c.ThrowTypeError(es.QuoteName("Promise") + " cannot be called without new")
	}
	executor := callable(c, es.Argument(args, 0), "the executor of a promise")
	promise := es.NewPromise(c, es.GetPrototypeFromConstructor(c, newTarget, es.PromisePrototype))
	resolve, reject := es.CreateResolvingFunctions(c, promise)
	thrown := c.Catch(func() {
		es.Call(c, executor.Value(), value.Undefined(), resolve.Value(), reject.Value())
	})
	if thrown != nil {
		es.Call(c, reject.Value(), value.Undefined(), thrown.Value)
	}
	return promise.Value()
}

func (ctor promiseConstructor) all(c *es.Agent, args []value.Value) value.Value {
	return ctor.combine(c, es.Argument(args, 0), func(capability *es.PromiseCapability) promiseCombination {
		elements := newPromiseElements(resolveWith(capability))
		return promiseCombination{
			each: func(promise value.Value) {
				onFulfilled := elements.settler(c, elements.add(), unchanged)
				es.Invoke(c, promise, keyThen, onFulfilled, capability.Reject)
			},
			done: func() { elements.settle(c) },
		}
	})
}

func (ctor promiseConstructor) allSettled(c *es.Agent, args []value.Value) value.Value {
	return ctor.combine(c, es.Argument(args, 0), func(capability *es.PromiseCapability) promiseCombination {
		elements := newPromiseElements(resolveWith(capability))
		outcome := func(c *es.Agent, status string, k value.Key, v value.Value) value.Value {
			obj := es.NewObject(c, c.Realm().Intrinsic(es.ObjectPrototype))
			es.CreateDataPropertyOrThrow(c, obj, keyStatus, goValue(status))
			es.CreateDataPropertyOrThrow(c, obj, k, v)
			return obj.Value()
		}
		return promiseCombination{
			each: func(promise value.Value) {
				element := elements.add()
				onFulfilled := elements.settler(c, element, func(c *es.Agent, v value.Value) value.Value {
					return outcome(c, "fulfilled", keyValue, v)
				})
				onRejected := elements.settler(c, element, func(c *es.Agent, reason value.Value) value.Value {
					return outcome(c, "rejected", keyReason, reason)
				})
				es.Invoke(c, promise, keyThen, onFulfilled, onRejected)
			},
			done: func() { elements.settle(c) },
		}
	})
}

func (ctor promiseConstructor) any(c *es.Agent, args []value.Value) value.Value {
	return ctor.combine(c, es.Argument(args, 0), func(capability *es.PromiseCapability) promiseCombination {
		elements := newPromiseElements(func(c *es.Agent, reasons *es.Object) value.Value {
			err := es.NewError(c, es.AggregateError, "every promise was rejected")
			es.CreateNonEnumerableDataPropertyOrThrow(c, err, keyErrors, reasons.Value())
			return es.Call(c, capability.Reject, value.Undefined(), err.Value())
		})
		return promiseCombination{
			each: func(promise value.Value) {
				onRejected := elements.settler(c, elements.add(), unchanged)
				es.Invoke(c, promise, keyThen, capability.Resolve, onRejected)
			},
			done: func() { elements.settle(c) },
		}
	})
}

func (ctor promiseConstructor) race(c *es.Agent, args []value.Value) value.Value {
	return ctor.combine(c, es.Argument(args, 0), func(capability *es.PromiseCapability) promiseCombination {
		return promiseCombination{
			each: func(promise value.Value) { es.Invoke(c, promise, keyThen, capability.Resolve, capability.Reject) },
			done: func() {},
		}
	})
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
func (ctor promiseConstructor) combine(c *es.Agent, iterable value.Value,
	start func(capability *es.PromiseCapability) promiseCombination,
) value.Value {
	capability := es.NewPromiseCapability(c, ctor.this)
	es.IfAbruptRejectPromise(c, capability, func() {
		promiseResolve := getPromiseResolve(c, es.ObjectOf(ctor.this))
		rec := es.GetIterator(c, iterable, es.IteratorSync, "")
		combination := start(capability)
		thrown := c.Catch(func() {
			for {
				c.Safepoint()
				next, ok := es.IteratorStepValue(c, rec)
				if !ok {
					break
				}
				combination.each(es.Call(c, promiseResolve, ctor.this, next))
			}
			combination.done()
		})
		if thrown == nil {
			return
		}
		if !rec.Done {
			es.IteratorCloseOnThrow(c, rec)
		}
		c.Throw(thrown.Value)
	})
	return capability.Promise.Value()
}

// getPromiseResolve is GetPromiseResolve.
func getPromiseResolve(c *es.Agent, ctor *es.Object) value.Value {
	return callable(c, ctor.Get(c, keyResolve, ctor.Value()), "the resolve method of the constructor").Value()
}

// resolveWith returns a function that resolves the promise of capability with an array.
func resolveWith(capability *es.PromiseCapability) func(c *es.Agent, values *es.Object) value.Value {
	return func(c *es.Agent, values *es.Object) value.Value {
		return es.Call(c, capability.Resolve, value.Undefined(), values.Value())
	}
}

// promiseElements collects what combined promises settle with, in the order of the promises.
type promiseElements struct {
	values    []value.Value
	remaining int // The promises that have not settled, and one more until all of them are known.
	finish    func(c *es.Agent, values *es.Object) value.Value
}

// promiseElement is the place of a promise among others, and whether it has settled.
type promiseElement struct {
	index   int
	settled bool
}

// newPromiseElements returns no elements yet. Once every one has settled, finish is called with an array of the values.
func newPromiseElements(finish func(c *es.Agent, values *es.Object) value.Value) *promiseElements {
	return &promiseElements{remaining: 1, finish: finish}
}

func (elements *promiseElements) add() *promiseElement {
	elements.values = append(elements.values, value.Undefined())
	elements.remaining++
	return &promiseElement{index: len(elements.values) - 1}
}

// settler returns the function that settles element with what valueOf makes of its argument, once.
func (elements *promiseElements) settler(c *es.Agent, element *promiseElement,
	valueOf func(c *es.Agent, settlement value.Value) value.Value,
) value.Value {
	return newAnonymousFunction(c, 1, func(c *es.Agent, _ value.Value, args []value.Value) value.Value {
		if element.settled {
			return value.Undefined()
		}
		element.settled = true
		elements.values[element.index] = valueOf(c, es.Argument(args, 0))
		return elements.settle(c)
	})
}

// settle takes one from the remaining, and finishes when none is left.
func (elements *promiseElements) settle(c *es.Agent) value.Value {
	elements.remaining--
	if elements.remaining > 0 {
		return value.Undefined()
	}
	return elements.finish(c, es.CreateArrayFromList(c, elements.values))
}

func (ctor promiseConstructor) reject(c *es.Agent, args []value.Value) value.Value {
	capability := es.NewPromiseCapability(c, ctor.this)
	es.Call(c, capability.Reject, value.Undefined(), es.Argument(args, 0))
	return capability.Promise.Value()
}

func (ctor promiseConstructor) resolve(c *es.Agent, args []value.Value) value.Value {
	obj := requireObject(c, ctor.this, "the this value of Promise.resolve")
	return es.PromiseResolve(c, obj, es.Argument(args, 0)).Value()
}

func (ctor promiseConstructor) try(c *es.Agent, args []value.Value) value.Value {
	obj := requireObject(c, ctor.this, "the this value of Promise.try")
	var result value.Value
	thrown := c.Catch(func() {
		result = es.Call(c, es.Argument(args, 0), value.Undefined(), args[min(1, len(args)):]...)
	})
	if thrown != nil {
		capability := es.NewPromiseCapability(c, ctor.this)
		es.Call(c, capability.Reject, value.Undefined(), thrown.Value)
		return capability.Promise.Value()
	}
	return es.PromiseResolve(c, obj, result).Value()
}

func (ctor promiseConstructor) withResolvers(c *es.Agent, _ []value.Value) value.Value {
	capability := es.NewPromiseCapability(c, ctor.this)
	obj := es.NewObject(c, c.Realm().Intrinsic(es.ObjectPrototype))
	es.CreateDataPropertyOrThrow(c, obj, keyPromise, capability.Promise.Value())
	es.CreateDataPropertyOrThrow(c, obj, keyResolve, capability.Resolve)
	es.CreateDataPropertyOrThrow(c, obj, keyReject, capability.Reject)
	return obj.Value()
}

func (ctor promiseConstructor) species(*es.Agent) value.Value { return ctor.this }

func (recv promisePrototype) catch(c *es.Agent, args []value.Value) value.Value {
	return es.Invoke(c, recv.this, keyThen, value.Undefined(), es.Argument(args, 0))
}

func (obj anyObject) finally(c *es.Agent, args []value.Value) value.Value {
	ctor := es.SpeciesConstructor(c, obj.Object, c.Realm().Intrinsic(es.PromiseConstructor))
	onFinally := es.Argument(args, 0)
	if !es.IsCallable(onFinally) {
		return es.Invoke(c, obj.Value(), keyThen, onFinally, onFinally)
	}
	afterFinally := func(next func(c *es.Agent, settlement value.Value) value.Value) value.Value {
		return newAnonymousFunction(c, 1, func(c *es.Agent, _ value.Value, args []value.Value) value.Value {
			settlement := es.Argument(args, 0)
			result := es.Call(c, onFinally, value.Undefined())
			promise := es.PromiseResolve(c, ctor, result)
			return es.Invoke(c, promise.Value(), keyThen,
				newAnonymousFunction(c, 0, func(c *es.Agent, _ value.Value, _ []value.Value) value.Value {
					return next(c, settlement)
				}))
		})
	}
	thenFinally := afterFinally(unchanged)
	catchFinally := afterFinally(func(c *es.Agent, reason value.Value) value.Value {
		c.Throw(reason)
		return value.Undefined()
	})
	return es.Invoke(c, obj.Value(), keyThen, thenFinally, catchFinally)
}

func (promise promiseInstance) then(c *es.Agent, args []value.Value) value.Value {
	ctor := es.SpeciesConstructor(c, promise.Object, c.Realm().Intrinsic(es.PromiseConstructor))
	capability := es.NewPromiseCapability(c, ctor.Value())
	return es.PerformPromiseThen(c, promise.Object, es.Argument(args, 0), es.Argument(args, 1), capability)
}

// unchanged is the Go function that gives its argument back.
func unchanged(_ *es.Agent, v value.Value) value.Value { return v }

// newAnonymousFunction is CreateBuiltinFunction for a function without a name, which a built-in makes while it runs.
func newAnonymousFunction(c *es.Agent, length int, steps es.Native) value.Value {
	return es.NewNative(c, c.Realm(), value.Empty().Value(), length, steps).Value()
}

// awaitValue is Await for a built-in, which goes on in onFulfilled or onRejected.
func awaitValue(c *es.Agent, v value.Value, onFulfilled, onRejected func(c *es.Agent, v value.Value)) {
	es.PerformPromiseThenNative(c, es.PromiseResolveIntrinsic(c, v), onFulfilled, onRejected)
}
