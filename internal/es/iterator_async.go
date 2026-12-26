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

// SyncIteratorRecordOf returns the [[SyncIteratorRecord]] of the Async-from-Sync Iterator in v, and false when v is
// none.
func SyncIteratorRecordOf(v value.Value) (*IteratorRecord, bool) {
	it, ok := OfKind[asyncFromSyncIterator](v, asyncFromSyncIteratorKind)
	if !ok {
		return nil, false
	}
	return it.syncIteratorRecord, true
}
