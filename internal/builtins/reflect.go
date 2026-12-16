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
		{Name: "construct", Length: 2, Method: reflectFunctions.construct},
		{Name: "ownKeys", Length: 1, Method: reflectFunctions.ownKeys},
		{Symbol: value.SymbolToStringTag, Value: "Reflect", Attrs: es.ConfigurableOnly},
	},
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

func (reflectFunctions) ownKeys(c *es.Agent, args []value.Value) value.Value {
	target := es.ObjectOf(es.Argument(args, 0))
	if target == nil {
		c.ThrowTypeError(es.NotA("the target of Reflect.ownKeys", es.Argument(args, 0), "an object"))
	}
	return arrayOfKeys(c, target.OwnPropertyKeys(c))
}
