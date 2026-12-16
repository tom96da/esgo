// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"math"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// The Math Object (21.3).

// mathFunctions has the functions of Math as its methods.
type mathFunctions struct{}

var mathBuiltin = es.BuiltinObject[mathFunctions]{
	Name:      "Math",
	Intrinsic: es.Math,
	Properties: []es.Property[mathFunctions]{
		{Symbol: value.SymbolToStringTag, Value: "Math", Attrs: es.ConfigurableOnly},
		{Name: "max", Length: 2, Method: mathFunctions.max},
	},
}

func (mathFunctions) max(c *es.Agent, args []value.Value) value.Value {
	highest := math.Inf(-1)
	for _, a := range args {
		c.Safepoint()
		highest = max(highest, es.ToNumber(c, a))
	}
	return value.Number(highest)
}
