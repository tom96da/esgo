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

// newAsyncFromSyncIteratorPrototype makes %AsyncFromSyncIteratorPrototype% with its methods.
func newAsyncFromSyncIteratorPrototype(c *Agent, r *Realm) *Object {
	proto := NewObject(c, r.Intrinsic(AsyncIteratorPrototype))
	for _, method := range []struct {
		key  value.Key
		step func(c *Agent, it *asyncFromSyncIterator, capability *PromiseCapability, args []value.Value)
	}{{keyNext, asyncFromSyncNext}, {keyReturn, asyncFromSyncReturn}, {keyThrow, asyncFromSyncThrow}} {
		step := method.step
		f := NewNative(c, r, method.key.Value(), 1, func(c *Agent, this value.Value, args []value.Value) value.Value {
			it := As[asyncFromSyncIterator](ObjectOf(this))
			capability := NewPromiseCapabilityIntrinsic(c)
			if thrown := c.Catch(func() { step(c, it, capability, args) }); thrown != nil {
				Call(c, capability.Reject, value.Undefined(), thrown.Value)
			}
			return capability.Promise.Value()
		})
		proto.DefineOwnProperty(c, method.key, DataDescriptor(f.Value(), AttrWritable|AttrConfigurable))
	}
	return proto
}

// asyncFromSyncNext is the next method of %AsyncFromSyncIteratorPrototype%.
func asyncFromSyncNext(c *Agent, it *asyncFromSyncIterator, capability *PromiseCapability, args []value.Value) {
	var result *Object
	if len(args) > 0 {
		result = IteratorNext(c, it.sync, &args[0])
	} else {
		result = IteratorNext(c, it.sync, nil)
	}
	asyncFromSyncContinuation(c, result, capability, it.sync, true)
}

// asyncFromSyncReturn is the return method of %AsyncFromSyncIteratorPrototype%.
func asyncFromSyncReturn(c *Agent, iter *asyncFromSyncIterator, capability *PromiseCapability, args []value.Value) {
	iterator := iter.sync.Iterator.Value()
	ret := GetMethod(c, iterator, keyReturn)
	if ret.IsUndefined() {
		Call(c, capability.Resolve, value.Undefined(), CreateIteratorResultObject(c, Argument(args, 0), true).Value())
		return
	}
	result := callWithOptional(c, ret, iterator, args)
	CheckReturnResult(c, result)
	asyncFromSyncContinuation(c, ObjectOf(result), capability, iter.sync, false)
}

// asyncFromSyncThrow is the throw method of %AsyncFromSyncIteratorPrototype%.
func asyncFromSyncThrow(c *Agent, iter *asyncFromSyncIterator, capability *PromiseCapability, args []value.Value) {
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
