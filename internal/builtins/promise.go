// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import "github.com/tom96da/esgo/internal/es"

// Promise Objects (27.5).

var promisePrototypeBuiltin = es.BuiltinObject[struct{}]{
	Name:      "Promise.prototype",
	Intrinsic: es.PromisePrototype,
}
