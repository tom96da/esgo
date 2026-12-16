// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import "github.com/tom96da/esgo/internal/es"

// CreateIntrinsics adds the library's intrinsics to the realm r and gives the intrinsics that es made their
// properties. Each object gets its properties on its first touch.
func CreateIntrinsics(c *es.Agent, r *es.Realm) {
	for _, builtin := range []interface {
		Create(c *es.Agent, r *es.Realm)
	}{
		&evalBuiltin,
		&isNaNBuiltin,
		&objectBuiltin,
		&functionBuiltin,
		&booleanBuiltin,
		&symbolBuiltin,
		&errorBuiltin,
		&evalErrorBuiltin,
		&rangeErrorBuiltin,
		&referenceErrorBuiltin,
		&syntaxErrorBuiltin,
		&typeErrorBuiltin,
		&uriErrorBuiltin,
		&aggregateErrorPrototypeBuiltin,
		&suppressedErrorPrototypeBuiltin,
		&numberBuiltin,
		&mathBuiltin,
		&dateBuiltin,
		&stringBuiltin,
		&stringIteratorPrototypeBuiltin,
		&arrayPrototypeValuesBuiltin,
		&arrayBuiltin,
		&arrayIteratorPrototypeBuiltin,
		&mapBuiltin,
		&mapIteratorPrototypeBuiltin,
		&reflectBuiltin,
	} {
		builtin.Create(c, r)
	}
}
