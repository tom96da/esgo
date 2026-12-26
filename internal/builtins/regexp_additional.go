// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	re7es "github.com/tom96da/re7/es"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// Additional Properties of the RegExp.prototype Object (B.2.4).

var regExpAdditionalMethods = es.Methods[*regExpObject]{
	This: asRegExp,
	What: "a RegExp",
	Properties: []es.Property[*regExpObject]{
		{Name: "compile", Length: 2, Method: (*regExpObject).compile},
	},
}

func (obj *regExpObject) compile(a *es.Agent, args []value.Value) value.Value {
	from, ok := asRegExp(a, es.Argument(args, 0))
	if !ok {
		return regExpInitialize(a, obj, es.Argument(args, 0), es.Argument(args, 1)).Value()
	}
	if flags := es.Argument(args, 1); !flags.IsUndefined() {
		a.ThrowTypeError(es.NotA("the flags of RegExp.prototype.compile with a RegExp", flags, "undefined"))
	}
	obj.initialize(a, from.originalFlags, func(re7es.Flag) (*re7es.Regexp, error) { return from.matcher.Clone() })
	return obj.Value()
}
