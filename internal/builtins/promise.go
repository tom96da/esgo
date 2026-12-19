// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// Promise Objects (27.5).

var (
	keyThen    = value.KeyFromGo("then")
	keyPromise = value.KeyFromGo("promise")
	keyResolve = value.KeyFromGo("resolve")
	keyReject  = value.KeyFromGo("reject")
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
			{Name: "prototype", Value: es.PromisePrototype, Attrs: es.ConstantAttrs},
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
