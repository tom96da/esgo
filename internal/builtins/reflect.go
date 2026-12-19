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
		{Symbol: value.SymbolToStringTag, Value: "Reflect", Attrs: es.ConfigurableOnly},
	},
}

func (reflectFunctions) apply(c *es.Agent, args []value.Value) value.Value {
	target := callable(c, es.Argument(args, 0), "the target of Reflect.apply")
	return es.Call(c, target.Value(), es.Argument(args, 1), es.CreateListFromArrayLike(c, es.Argument(args, 2))...)
}

func (reflectFunctions) construct(c *es.Agent, args []value.Value) value.Value {
	target := es.ObjectOf(es.Argument(args, 0))
	if target == nil || !target.IsConstructor() {
		es.ThrowNotConstructor(c, "", es.Argument(args, 0))
	}
	newTarget := target
	if len(args) > 2 {
		newTarget = es.ObjectOf(args[2])
		if newTarget == nil || !newTarget.IsConstructor() {
			c.ThrowTypeError(es.NotA("the new target", args[2], "a constructor"))
		}
	}
	return es.Construct(c, target, es.CreateListFromArrayLike(c, es.Argument(args, 1)), newTarget)
}

func (reflectFunctions) defineProperty(c *es.Agent, args []value.Value) value.Value {
	target := requireObject(c, es.Argument(args, 0), "the target of Reflect.defineProperty")
	k := es.ToPropertyKey(c, es.Argument(args, 1))
	return value.Bool(target.DefineOwnProperty(c, k, es.ToPropertyDescriptor(c, es.Argument(args, 2))))
}

func (reflectFunctions) deleteProperty(c *es.Agent, args []value.Value) value.Value {
	target := requireObject(c, es.Argument(args, 0), "the target of Reflect.deleteProperty")
	return value.Bool(target.Delete(c, es.ToPropertyKey(c, es.Argument(args, 1))))
}

func (reflectFunctions) get(c *es.Agent, args []value.Value) value.Value {
	target := requireObject(c, es.Argument(args, 0), "the target of Reflect.get")
	k := es.ToPropertyKey(c, es.Argument(args, 1))
	receiver := target.Value()
	if len(args) > 2 {
		receiver = args[2]
	}
	return target.Get(c, k, receiver)
}

func (reflectFunctions) getOwnPropertyDescriptor(c *es.Agent, args []value.Value) value.Value {
	target := requireObject(c, es.Argument(args, 0), "the target of Reflect.getOwnPropertyDescriptor")
	desc, ok := target.GetOwnProperty(c, es.ToPropertyKey(c, es.Argument(args, 1)))
	if !ok {
		return value.Undefined()
	}
	return es.FromPropertyDescriptor(c, desc).Value()
}

func (reflectFunctions) getPrototypeOf(c *es.Agent, args []value.Value) value.Value {
	target := requireObject(c, es.Argument(args, 0), "the target of Reflect.getPrototypeOf")
	return orNull(target.GetPrototypeOf(c))
}

func (reflectFunctions) has(c *es.Agent, args []value.Value) value.Value {
	target := requireObject(c, es.Argument(args, 0), "the target of Reflect.has")
	return value.Bool(target.HasProperty(c, es.ToPropertyKey(c, es.Argument(args, 1))))
}

func (reflectFunctions) isExtensible(c *es.Agent, args []value.Value) value.Value {
	target := requireObject(c, es.Argument(args, 0), "the target of Reflect.isExtensible")
	return value.Bool(target.IsExtensible(c))
}

func (reflectFunctions) ownKeys(c *es.Agent, args []value.Value) value.Value {
	target := requireObject(c, es.Argument(args, 0), "the target of Reflect.ownKeys")
	return arrayOfKeys(c, target.OwnPropertyKeys(c))
}

func (reflectFunctions) preventExtensions(c *es.Agent, args []value.Value) value.Value {
	target := requireObject(c, es.Argument(args, 0), "the target of Reflect.preventExtensions")
	return value.Bool(target.PreventExtensions(c))
}

func (reflectFunctions) set(c *es.Agent, args []value.Value) value.Value {
	target := requireObject(c, es.Argument(args, 0), "the target of Reflect.set")
	k := es.ToPropertyKey(c, es.Argument(args, 1))
	receiver := target.Value()
	if len(args) > 3 {
		receiver = args[3]
	}
	return value.Bool(target.Set(c, k, es.Argument(args, 2), receiver))
}

func (reflectFunctions) setPrototypeOf(c *es.Agent, args []value.Value) value.Value {
	target := requireObject(c, es.Argument(args, 0), "the target of Reflect.setPrototypeOf")
	proto := es.Argument(args, 1)
	requirePrototype(c, proto, "Reflect.setPrototypeOf")
	return value.Bool(target.SetPrototypeOf(c, es.ObjectOf(proto)))
}
