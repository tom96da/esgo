// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import "github.com/tom96da/esgo/internal/value"

// ThrowUninitialized throws ReferenceError for the binding k used in its temporal dead zone.
func ThrowUninitialized(c *Agent, k value.Key) {
	c.ThrowReferenceError(QuoteKey(k) + " is accessed before its initialization")
}

// ThrowNotDefined throws ReferenceError for the name k that no environment binds.
func ThrowNotDefined(c *Agent, k value.Key) {
	c.ThrowReferenceError(QuoteKey(k) + " is not defined")
}

// ThrowAssignToConstant throws TypeError for an assignment to the constant binding k.
func ThrowAssignToConstant(c *Agent, k value.Key) {
	c.ThrowTypeError("cannot assign to the constant " + QuoteKey(k))
}
