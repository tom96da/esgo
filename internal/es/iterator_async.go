// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import (
	"github.com/tom96da/esgo/internal/value"
)

// asyncFromSyncIterator is an object of %AsyncFromSyncIteratorPrototype% with its [[SyncIteratorRecord]].
type asyncFromSyncIterator struct {
	ordinary

	syncIteratorRecord *IteratorRecord
}

//nolint:gochecknoglobals // a kind is a fixed table that every agent shares
var asyncFromSyncIteratorKind = &ObjectKind{Name: "Async-from-Sync Iterator"}

// CreateAsyncFromSyncIterator returns an async iterator over a sync one.
func CreateAsyncFromSyncIterator(a *Agent, rec *IteratorRecord) *IteratorRecord {
	it := &asyncFromSyncIterator{syncIteratorRecord: rec}
	InitHeader(a, &it.Object, a.realm.Intrinsic(AsyncFromSyncIteratorPrototype), asyncFromSyncIteratorKind)
	it.slots = it.inline[:0:inlineSlots]
	return &IteratorRecord{Iterator: &it.Object, NextMethod: it.Get(a, keyNext, it.Value())}
}

// AsyncFromSyncIteratorPrototypeBuiltin is %AsyncFromSyncIteratorPrototype%.
//
//nolint:gochecknoglobals // a definition, which every realm makes its object of
var AsyncFromSyncIteratorPrototypeBuiltin = BuiltinObject[*asyncFromSyncIterator]{
	Name:      "%AsyncFromSyncIteratorPrototype%",
	Intrinsic: AsyncFromSyncIteratorPrototype,
	Proto:     AsyncIteratorPrototype,
	This:      asAsyncFromSyncIterator,
	What:      "an Async-from-Sync Iterator",
	Properties: []Property[*asyncFromSyncIterator]{
		{Name: "next", Length: 1, Method: (*asyncFromSyncIterator).next},
		{Name: "return", Length: 1, Method: (*asyncFromSyncIterator).returnValue},
		{Name: "throw", Length: 1, Method: (*asyncFromSyncIterator).throw},
	},
}

// asAsyncFromSyncIterator returns the Async-from-Sync Iterator in v, and false when v is none.
func asAsyncFromSyncIterator(_ *Agent, v value.Value) (*asyncFromSyncIterator, bool) {
	return OfKind[asyncFromSyncIterator](v, asyncFromSyncIteratorKind)
}

// promiseOfSteps returns the promise of a method whose steps are step, and rejects it with what they throw.
func promiseOfSteps(a *Agent, step func(capability *PromiseCapability)) value.Value {
	capability := NewPromiseCapabilityIntrinsic(a)
	IfAbruptRejectPromise(a, capability, func() { step(capability) })
	return capability.Promise.Value()
}

func (iter *asyncFromSyncIterator) next(a *Agent, args []value.Value) value.Value {
	return promiseOfSteps(a, func(capability *PromiseCapability) {
		var sent *value.Value
		if len(args) > 0 {
			sent = &args[0]
		}
		result := IteratorNext(a, iter.syncIteratorRecord, sent)
		asyncFromSyncIteratorContinuation(a, result, capability, iter.syncIteratorRecord, true)
	})
}

// returnValue is the return method.
func (iter *asyncFromSyncIterator) returnValue(a *Agent, args []value.Value) value.Value {
	return promiseOfSteps(a, func(capability *PromiseCapability) {
		iterator := iter.syncIteratorRecord.Iterator.Value()
		ret := GetMethod(a, iterator, keyReturn, "", "", nil)
		if ret.IsUndefined() {
			result := CreateIteratorResultObject(a, Argument(args, 0), true)
			Call(a, capability.Resolve, value.Undefined(), result.Value())
			return
		}
		result := callWithOptional(a, ret, iterator, args)
		CheckReturnResult(a, result)
		asyncFromSyncIteratorContinuation(a, ObjectOf(result), capability, iter.syncIteratorRecord, false)
	})
}

func (iter *asyncFromSyncIterator) throw(a *Agent, args []value.Value) value.Value {
	return promiseOfSteps(a, func(capability *PromiseCapability) {
		iterator := iter.syncIteratorRecord.Iterator.Value()
		throw := GetMethod(a, iterator, keyThrow, "", "", nil)
		if throw.IsUndefined() {
			IteratorClose(a, iter.syncIteratorRecord)
			ThrowNoThrowMethod(a)
		}
		result := callWithOptional(a, throw, iterator, args)
		if !result.IsObject() {
			a.ThrowTypeError(NotA("the result of the throw method of an iterator", result, "an object"))
		}
		asyncFromSyncIteratorContinuation(a, ObjectOf(result), capability, iter.syncIteratorRecord, true)
	})
}

// callWithOptional passes the first argument only when it is present.
func callWithOptional(a *Agent, f, this value.Value, args []value.Value) value.Value {
	if len(args) > 0 {
		return Call(a, f, this, args[0])
	}
	return Call(a, f, this)
}

// asyncFromSyncIteratorContinuation takes Go functions as its reactions, as no program reaches them.
func asyncFromSyncIteratorContinuation(a *Agent, result *Object, capability *PromiseCapability, rec *IteratorRecord,
	closeOnRejection bool,
) {
	done := IteratorComplete(a, result)
	v := IteratorValue(a, result)
	var wrapper *Object
	if thrown := a.Catch(func() { wrapper = PromiseResolveIntrinsic(a, v) }); thrown != nil {
		if !done && closeOnRejection {
			IteratorCloseOnThrow(a, rec)
		}
		a.Throw(thrown.Value)
	}
	PerformPromiseThenNative(a, wrapper,
		func(a *Agent, v value.Value) {
			Call(a, capability.Resolve, value.Undefined(), CreateIteratorResultObject(a, v, done).Value())
		},
		func(a *Agent, reason value.Value) {
			if !done && closeOnRejection {
				IteratorCloseOnThrow(a, rec)
			}
			Call(a, capability.Reject, value.Undefined(), reason)
		})
}
