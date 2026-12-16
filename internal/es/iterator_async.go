// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import (
	"github.com/tom96da/esgo/internal/value"
)

// asyncFromSyncIterator is an object of %AsyncFromSyncIteratorPrototype% with its [[SyncIteratorRecord]].
type asyncFromSyncIterator struct {
	ordinary

	sync *IteratorRecord
}

//nolint:gochecknoglobals // a kind is a fixed table that every agent shares
var asyncFromSyncKind = &ObjectKind{Name: "Async-from-Sync Iterator"}

// CreateAsyncFromSyncIterator returns an async iterator over a sync one.
func CreateAsyncFromSyncIterator(c *Agent, rec *IteratorRecord) *IteratorRecord {
	it := &asyncFromSyncIterator{sync: rec}
	InitHeader(c, &it.Object, c.realm.Intrinsic(AsyncFromSyncIteratorPrototype), asyncFromSyncKind)
	it.slots = it.inline[:0:inlineSlots]
	return &IteratorRecord{Iterator: &it.Object, NextMethod: it.Get(c, keyNext, it.Value())}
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
	return OfKind[asyncFromSyncIterator](v, asyncFromSyncKind)
}

// settle returns the promise of a method whose steps are step, and rejects it with what they throw.
func settle(c *Agent, step func(capability *PromiseCapability)) value.Value {
	capability := NewPromiseCapabilityIntrinsic(c)
	if thrown := c.Catch(func() { step(capability) }); thrown != nil {
		Call(c, capability.Reject, value.Undefined(), thrown.Value)
	}
	return capability.Promise.Value()
}

func (iter *asyncFromSyncIterator) next(c *Agent, args []value.Value) value.Value {
	return settle(c, func(capability *PromiseCapability) {
		var sent *value.Value
		if len(args) > 0 {
			sent = &args[0]
		}
		asyncFromSyncContinuation(c, IteratorNext(c, iter.sync, sent), capability, iter.sync, true)
	})
}

// returnValue is the return method.
func (iter *asyncFromSyncIterator) returnValue(c *Agent, args []value.Value) value.Value {
	return settle(c, func(capability *PromiseCapability) {
		iterator := iter.sync.Iterator.Value()
		ret := GetMethod(c, iterator, keyReturn)
		if ret.IsUndefined() {
			result := CreateIteratorResultObject(c, Argument(args, 0), true)
			Call(c, capability.Resolve, value.Undefined(), result.Value())
			return
		}
		result := callWithOptional(c, ret, iterator, args)
		CheckReturnResult(c, result)
		asyncFromSyncContinuation(c, ObjectOf(result), capability, iter.sync, false)
	})
}

func (iter *asyncFromSyncIterator) throw(c *Agent, args []value.Value) value.Value {
	return settle(c, func(capability *PromiseCapability) {
		iterator := iter.sync.Iterator.Value()
		throw := GetMethod(c, iterator, keyThrow)
		if throw.IsUndefined() {
			IteratorClose(c, iter.sync)
			ThrowNoThrowMethod(c)
		}
		result := callWithOptional(c, throw, iterator, args)
		if !result.IsObject() {
			c.ThrowTypeError(NotA("the result of the throw method of an iterator", result, "an object"))
		}
		asyncFromSyncContinuation(c, ObjectOf(result), capability, iter.sync, true)
	})
}

// callWithOptional passes the first argument only when it is present.
func callWithOptional(c *Agent, f, this value.Value, args []value.Value) value.Value {
	if len(args) > 0 {
		return Call(c, f, this, args[0])
	}
	return Call(c, f, this)
}

// asyncFromSyncContinuation is AsyncFromSyncIteratorContinuation. Its reactions are Go functions, as no program
// reaches them.
func asyncFromSyncContinuation(c *Agent, result *Object, capability *PromiseCapability, rec *IteratorRecord,
	closeOnRejection bool,
) {
	done := IteratorComplete(c, result)
	v := IteratorValue(c, result)
	var wrapper *Object
	if thrown := c.Catch(func() { wrapper = PromiseResolveIntrinsic(c, v) }); thrown != nil {
		if !done && closeOnRejection {
			IteratorCloseOnThrow(c, rec)
		}
		c.Throw(thrown.Value)
	}
	PerformPromiseThenNative(c, wrapper,
		func(c *Agent, v value.Value) {
			Call(c, capability.Resolve, value.Undefined(), CreateIteratorResultObject(c, v, done).Value())
		},
		func(c *Agent, reason value.Value) {
			if !done && closeOnRejection {
				IteratorCloseOnThrow(c, rec)
			}
			Call(c, capability.Reject, value.Undefined(), reason)
		})
}
