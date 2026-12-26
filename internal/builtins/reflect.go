// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// The Reflect Object (28.1).

// reflectFunctions has the functions of Reflect as its methods.
type reflectFunctions struct{}

var reflectBuiltin = es.BuiltinObject[reflectFunctions]{
	Name:      "Reflect",
	Intrinsic: es.Reflect,
	Properties: []es.Property[reflectFunctions]{
		{Name: "apply", Length: 3, Method: reflectFunctions.apply},
		{Name: "construct", Length: 2, Method: reflectFunctions.construct},
		{Name: "defineProperty", Length: 3, Method: reflectFunctions.defineProperty},
		{Name: "deleteProperty", Length: 2, Method: reflectFunctions.deleteProperty},
		{Name: "get", Length: 2, Method: reflectFunctions.get},
		{Name: "getOwnPropertyDescriptor", Length: 2, Method: reflectFunctions.getOwnPropertyDescriptor},
		{Name: "getPrototypeOf", Length: 1, Method: reflectFunctions.getPrototypeOf},
		{Name: "has", Length: 2, Method: reflectFunctions.has},
		{Name: "isExtensible", Length: 1, Method: reflectFunctions.isExtensible},
		{Name: "ownKeys", Length: 1, Method: reflectFunctions.ownKeys},
		{Name: "preventExtensions", Length: 1, Method: reflectFunctions.preventExtensions},
		{Name: "set", Length: 3, Method: reflectFunctions.set},
		{Name: "setPrototypeOf", Length: 2, Method: reflectFunctions.setPrototypeOf},
		{Symbol: value.SymbolToStringTag, Value: "Reflect", Attrs: es.ConfigurableAttrs},
	},
}

func (reflectFunctions) apply(a *es.Agent, args []value.Value) value.Value {
	target := callable(a, es.Argument(args, 0), "the target of Reflect.apply")
	argList := es.CreateListFromArrayLike(a, es.Argument(args, 2), "the args of Reflect.apply")
	return es.Call(a, target.Value(), es.Argument(args, 1), argList...)
}

func (reflectFunctions) construct(a *es.Agent, args []value.Value) value.Value {
	target := es.ObjectOf(es.Argument(args, 0))
	if target == nil || !target.IsConstructor() {
		es.ThrowNotConstructor(a, "", "the target of Reflect.construct", es.Argument(args, 0))
	}
	newTarget := target
	if len(args) > 2 {
		newTarget = es.ObjectOf(args[2])
		if newTarget == nil || !newTarget.IsConstructor() {
			a.ThrowTypeError(es.NotA("the new target of Reflect.construct", args[2], "a constructor"))
		}
	}
	argList := es.CreateListFromArrayLike(a, es.Argument(args, 1), "the args of Reflect.construct")
	return es.Construct(a, target, argList, newTarget)
}

func (reflectFunctions) defineProperty(a *es.Agent, args []value.Value) value.Value {
	target := requireObject(a, es.Argument(args, 0), "the target of Reflect.defineProperty")
	k := es.ToPropertyKey(a, es.Argument(args, 1))
	desc := es.ToPropertyDescriptor(a, es.Argument(args, 2), "the attrs of Reflect.defineProperty", nil)
	return value.Bool(target.DefineOwnProperty(a, k, desc))
}

func (reflectFunctions) deleteProperty(a *es.Agent, args []value.Value) value.Value {
	target := requireObject(a, es.Argument(args, 0), "the target of Reflect.deleteProperty")
	return value.Bool(target.Delete(a, es.ToPropertyKey(a, es.Argument(args, 1))))
}

func (reflectFunctions) get(a *es.Agent, args []value.Value) value.Value {
	target := requireObject(a, es.Argument(args, 0), "the target of Reflect.get")
	k := es.ToPropertyKey(a, es.Argument(args, 1))
	receiver := target.Value()
	if len(args) > 2 {
		receiver = args[2]
	}
	return target.Get(a, k, receiver)
}

func (reflectFunctions) getOwnPropertyDescriptor(a *es.Agent, args []value.Value) value.Value {
	target := requireObject(a, es.Argument(args, 0), "the target of Reflect.getOwnPropertyDescriptor")
	desc, ok := target.GetOwnProperty(a, es.ToPropertyKey(a, es.Argument(args, 1)))
	if !ok {
		return value.Undefined()
	}
	return es.FromPropertyDescriptor(a, desc).Value()
}

func (reflectFunctions) getPrototypeOf(a *es.Agent, args []value.Value) value.Value {
	target := requireObject(a, es.Argument(args, 0), "the target of Reflect.getPrototypeOf")
	return orNull(target.GetPrototypeOf(a))
}

func (reflectFunctions) has(a *es.Agent, args []value.Value) value.Value {
	target := requireObject(a, es.Argument(args, 0), "the target of Reflect.has")
	return value.Bool(target.HasProperty(a, es.ToPropertyKey(a, es.Argument(args, 1))))
}

func (reflectFunctions) isExtensible(a *es.Agent, args []value.Value) value.Value {
	target := requireObject(a, es.Argument(args, 0), "the target of Reflect.isExtensible")
	return value.Bool(target.IsExtensible(a))
}

func (reflectFunctions) ownKeys(a *es.Agent, args []value.Value) value.Value {
	target := requireObject(a, es.Argument(args, 0), "the target of Reflect.ownKeys")
	return arrayOfKeys(a, target.OwnPropertyKeys(a))
}

func (reflectFunctions) preventExtensions(a *es.Agent, args []value.Value) value.Value {
	target := requireObject(a, es.Argument(args, 0), "the target of Reflect.preventExtensions")
	return value.Bool(target.PreventExtensions(a))
}

func (reflectFunctions) set(a *es.Agent, args []value.Value) value.Value {
	target := requireObject(a, es.Argument(args, 0), "the target of Reflect.set")
	k := es.ToPropertyKey(a, es.Argument(args, 1))
	receiver := target.Value()
	if len(args) > 3 {
		receiver = args[3]
	}
	return value.Bool(target.Set(a, k, es.Argument(args, 2), receiver))
}

func (reflectFunctions) setPrototypeOf(a *es.Agent, args []value.Value) value.Value {
	target := requireObject(a, es.Argument(args, 0), "the target of Reflect.setPrototypeOf")
	proto := es.Argument(args, 1)
	requirePrototype(a, proto, "Reflect.setPrototypeOf")
	return value.Bool(target.SetPrototypeOf(a, es.ObjectOf(proto)))
}
