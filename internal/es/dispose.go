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

// DisposableResourceStack is a [[DisposableResourceStack]], the resources of one scope in the order they were added.
type DisposableResourceStack struct {
	resources []*DisposableResource
}

// DisposeKind is the [[Kind]] of a DisposableResource Record.
type DisposeKind bool

const (
	SyncDispose  DisposeKind = false
	AsyncDispose DisposeKind = true
)

// DisposableResource is a DisposableResource Record.
type DisposableResource struct {
	resourceValue value.Value
	Kind          DisposeKind
	disposeMethod value.Value
	wrapSync      bool // The method is a sync dispose method that an await using calls.
}

// AddDisposableResource adds val with its dispose method, the async one first for an async hint, and throws
// TypeError when val is not an object or has no such method. Undefined and null add nothing to a sync scope, and a
// resource without a method to an async one. The source names val name unless it is empty.
func (dc *DisposableResourceStack) AddDisposableResource(a *Agent, val value.Value, kind DisposeKind, name string) {
	if val.IsNullish() {
		if kind == AsyncDispose {
			dc.resources = append(dc.resources, &DisposableResource{
				resourceValue: value.Undefined(), disposeMethod: value.Undefined(), Kind: AsyncDispose,
			})
		}
		return
	}
	if !val.IsObject() {
		a.ThrowTypeError(NotA(NameOr(name, "the value of using"), val, "an object"))
	}
	r := &DisposableResource{resourceValue: val, Kind: kind}
	if kind == AsyncDispose {
		r.disposeMethod = GetMethod(a, val, keyAsyncDispose, name, "the value of using", nil)
		if r.disposeMethod.IsUndefined() {
			r.disposeMethod = GetMethod(a, val, keyDispose, name, "the value of using", nil)
			r.wrapSync = true
		}
	} else {
		r.disposeMethod = GetMethod(a, val, keyDispose, name, "the value of using", nil)
	}
	if r.disposeMethod.IsUndefined() {
		a.ThrowTypeError(NameOr(name, "the value of using") + " has no dispose method")
	}
	dc.resources = append(dc.resources, r)
}

// HasDisposeMethod reports whether the resource has a dispose method.
func (r *DisposableResource) HasDisposeMethod() bool { return !r.disposeMethod.IsUndefined() }

// Dispose calls the dispose method. For a sync method that an await using calls, it returns a promise, rejected
// when the method throws, as the closure of GetDisposeMethod does.
func (r *DisposableResource) Dispose(a *Agent) value.Value {
	if !r.wrapSync {
		return Call(a, r.disposeMethod, r.resourceValue)
	}
	capability := NewPromiseCapabilityIntrinsic(a)
	if thrown := a.Catch(func() { Call(a, r.disposeMethod, r.resourceValue) }); thrown != nil {
		Call(a, capability.Reject, value.Undefined(), thrown.Value)
	} else {
		Call(a, capability.Resolve, value.Undefined(), value.Undefined())
	}
	return capability.Promise.Value()
}

// Pop removes the last resource and returns it, and nil when none is left.
func (dc *DisposableResourceStack) Pop() *DisposableResource {
	if len(dc.resources) == 0 {
		return nil
	}
	r := dc.resources[len(dc.resources)-1]
	dc.resources = dc.resources[:len(dc.resources)-1]
	return r
}

// DisposeResources disposes the sync resources in reverse order, and throws the error that remains, err when
// hasError is set and nothing else throws.
func (dc *DisposableResourceStack) DisposeResources(a *Agent, hasError bool, err value.Value) {
	for _, r := range slices.Backward(dc.resources) {
		if thrown := a.Catch(func() { Call(a, r.disposeMethod, r.resourceValue) }); thrown != nil {
			err = SuppressError(a, hasError, err, thrown.Value)
			hasError = true
		}
	}
	dc.resources = nil
	if hasError {
		a.Throw(err)
	}
}

// SuppressError returns newError, or a SuppressedError of newError that suppresses err when hasError is set.
func SuppressError(a *Agent, hasError bool, err, newError value.Value) value.Value {
	if !hasError {
		return newError
	}
	e := NewError(a, SuppressedError, "")
	CreateNonEnumerableDataPropertyOrThrow(a, e, keyError, newError)
	CreateNonEnumerableDataPropertyOrThrow(a, e, keySuppressed, err)
	return e.Value()
}
