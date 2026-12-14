// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import (
	"slices"

	"github.com/tom96da/esgo/internal/value"
)

//nolint:gochecknoglobals // keys of the dispose protocol, interned once for the process
var (
	keyDispose      = value.AtomKey(value.SymbolDispose.Symbol())
	keyAsyncDispose = value.AtomKey(value.SymbolAsyncDispose.Symbol())
	keyError        = value.KeyFromGo("error")
	keySuppressed   = value.KeyFromGo("suppressed")
)

// DisposeCapability is a DisposeCapability Record, the resources of one scope in the order they were added.
type DisposeCapability struct {
	resources []*DisposableResource
}

// DisposableResource is a DisposableResource Record.
type DisposableResource struct {
	value    value.Value
	Async    bool // Set for a resource of await using.
	method   value.Value
	wrapSync bool // The method is a sync dispose method that an await using calls.
}

// AddDisposableResource adds val with its dispose method, the async one first when async is set, and throws
// TypeError when val is not an object or has no such method. Undefined and null add nothing to a sync scope, and a
// resource without a method to an async one. The source names val name unless it is empty.
func (dc *DisposeCapability) AddDisposableResource(c *Agent, val value.Value, async bool, name string) {
	if val.IsNullish() {
		if async {
			dc.resources = append(dc.resources, &DisposableResource{
				value: value.Undefined(), method: value.Undefined(), Async: true,
			})
		}
		return
	}
	if !val.IsObject() {
		c.ThrowTypeError(NotA(NameOr(name, "the value of using"), val, "an object"))
	}
	r := &DisposableResource{value: val, Async: async}
	if async {
		r.method = GetMethod(c, val, keyAsyncDispose)
		if r.method.IsUndefined() {
			r.method = GetMethod(c, val, keyDispose)
			r.wrapSync = true
		}
	} else {
		r.method = GetMethod(c, val, keyDispose)
	}
	if r.method.IsUndefined() {
		c.ThrowTypeError(NameOr(name, "the value of using") + " has no dispose method")
	}
	dc.resources = append(dc.resources, r)
}

// HasMethod reports whether the resource has a dispose method.
func (r *DisposableResource) HasMethod() bool { return !r.method.IsUndefined() }

// Dispose calls the dispose method. For a sync method that an await using calls, it returns a promise, rejected
// when the method throws, as the closure of GetDisposeMethod does.
func (r *DisposableResource) Dispose(c *Agent) value.Value {
	if !r.wrapSync {
		return Call(c, r.method, r.value)
	}
	capability := NewPromiseCapabilityIntrinsic(c)
	if thrown := c.Catch(func() { Call(c, r.method, r.value) }); thrown != nil {
		Call(c, capability.Reject, value.Undefined(), thrown.Value)
	} else {
		Call(c, capability.Resolve, value.Undefined(), value.Undefined())
	}
	return capability.Promise.Value()
}

// Pop removes the last resource and returns it, and nil when none is left.
func (dc *DisposeCapability) Pop() *DisposableResource {
	if len(dc.resources) == 0 {
		return nil
	}
	r := dc.resources[len(dc.resources)-1]
	dc.resources = dc.resources[:len(dc.resources)-1]
	return r
}

// DisposeResources disposes the sync resources in reverse order, and throws the error that remains, err when
// hasError is set and nothing else throws.
func (dc *DisposeCapability) DisposeResources(c *Agent, hasError bool, err value.Value) {
	for _, r := range slices.Backward(dc.resources) {
		if thrown := c.Catch(func() { Call(c, r.method, r.value) }); thrown != nil {
			err = SuppressError(c, hasError, err, thrown.Value)
			hasError = true
		}
	}
	dc.resources = nil
	if hasError {
		c.Throw(err)
	}
}

// SuppressError returns newError, or a SuppressedError of newError that suppresses err when hasError is set.
func SuppressError(c *Agent, hasError bool, err, newError value.Value) value.Value {
	if !hasError {
		return newError
	}
	e := NewError(c, SuppressedError, "")
	CreateNonEnumerableDataPropertyOrThrow(c, e, keyError, newError)
	CreateNonEnumerableDataPropertyOrThrow(c, e, keySuppressed, err)
	return e.Value()
}
