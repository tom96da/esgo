// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import "github.com/tom96da/esgo/internal/es"

// libraryBuiltins are the definitions of the library's intrinsics, each after the one of its [[Prototype]].
var libraryBuiltins = []interface {
	Create(c *es.Agent, r *es.Realm)
}{
	&iteratorBuiltin,
	&iteratorHelperPrototypeBuiltin,
	&wrapForValidIteratorPrototypeBuiltin,
	&asyncIteratorPrototypeBuiltin,
	&es.AsyncFromSyncIteratorPrototypeBuiltin,
	&evalBuiltin,
	&isFiniteBuiltin,
	&isNaNBuiltin,
	&parseFloatBuiltin,
	&parseIntBuiltin,
	&decodeURIBuiltin,
	&decodeURIComponentBuiltin,
	&encodeURIBuiltin,
	&encodeURIComponentBuiltin,
	&objectBuiltin,
	&functionPrototypeHasInstanceBuiltin,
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
	&aggregateErrorBuiltin,
	&suppressedErrorPrototypeBuiltin,
	&numberBuiltin,
	&bigIntBuiltin,
	&mathBuiltin,
	&dateBuiltin,
	&stringBuiltin,
	&stringIteratorPrototypeBuiltin,
	&regExpPrototypeExecBuiltin,
	&regExpBuiltin,
	&regExpStringIteratorPrototypeBuiltin,
	&arrayPrototypeValuesBuiltin,
	&arrayPrototypeToStringBuiltin,
	&arrayBuiltin,
	&arrayIteratorPrototypeBuiltin,
	&typedArrayBuiltin,
	&int8ArrayBuiltin,
	&uint8ArrayBuiltin,
	&uint8ClampedArrayBuiltin,
	&int16ArrayBuiltin,
	&uint16ArrayBuiltin,
	&int32ArrayBuiltin,
	&uint32ArrayBuiltin,
	&bigInt64ArrayBuiltin,
	&bigUint64ArrayBuiltin,
	&float16ArrayBuiltin,
	&float32ArrayBuiltin,
	&float64ArrayBuiltin,
	&mapBuiltin,
	&mapIteratorPrototypeBuiltin,
	&setBuiltin,
	&setIteratorPrototypeBuiltin,
	&weakMapBuiltin,
	&weakSetBuiltin,
	&arrayBufferBuiltin,
	&dataViewBuiltin,
	&jsonBuiltin,
	&promiseBuiltin,
	&generatorFunctionPrototypeBuiltin,
	&asyncGeneratorFunctionPrototypeBuiltin,
	&generatorPrototypeBuiltin,
	&asyncGeneratorPrototypeBuiltin,
	&asyncFunctionPrototypeBuiltin,
	&reflectBuiltin,
	&proxyBuiltin,
}

// CreateIntrinsics adds the library's intrinsics to the realm r and gives the intrinsics that es made their
// properties. Each object gets its properties on its first touch.
func CreateIntrinsics(c *es.Agent, r *es.Realm) {
	c.RegExpCreate = regExpLiteral
	for _, builtin := range libraryBuiltins {
		builtin.Create(c, r)
	}
}
