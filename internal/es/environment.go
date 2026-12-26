// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import "github.com/tom96da/esgo/internal/value"

func ThrowUninitialized(a *Agent, k value.Key) {
	a.ThrowReferenceError(QuoteKey(k) + " is accessed before its initialization")
}

func ThrowNotDefined(a *Agent, k value.Key) {
	a.ThrowReferenceError(QuoteKey(k) + " is not defined")
}

func ThrowAssignToConstant(a *Agent, k value.Key) {
	a.ThrowTypeError("cannot assign to the constant " + QuoteKey(k))
}
