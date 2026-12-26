// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"hash/maphash"
	"math"
	"sort"

	"github.com/tom96da/esgo/internal/value"
)

// keyedCollection is a [[MapData]] or a [[SetData]], whose entries have a V next to the key. An entry is found through
// the hash of its key. The List of the specification keeps the entries that became empty, and this one removes them
// from time to time.
type keyedCollection[V any] struct {
	entries []keyedEntry[V] // At most as many as buckets.
	buckets []int           // The last entry of each bucket, counted from 1. Their number is a power of two.
	first   int             // The entries before it are empty.
	size    int             // The number of entries that are not empty.

	// The indexes of the entries in the List of the specification, where the next entry gets nextPlace. They are nil
	// while the entries are the last ones of that List.
	places    []int
	nextPlace int
	removals  int // How many times empty entries were removed, which moves the others.
	cursors   int // The cursors that may still need the places.
}

type keyedEntry[V any] struct {
	value  V           // Comes first, as a field without a size takes room at the end.
	key    value.Value // A hole when the entry is empty.
	before int         // The entry before in the bucket, counted from 1, and 0 for none.
}

const minBuckets = 1 << 2

// find returns the index of the entry with the key k, or -1, and the hash of k.
func (data *keyedCollection[V]) find(k value.Value) (int, int) {
	hash := hashKey(k)
	if data.size == 0 {
		return -1, hash
	}
	i := data.buckets[hash&(len(data.buckets)-1)] - 1
	for i >= 0 && !value.SameValueZero(data.entries[i].key, k) {
		i = data.entries[i].before - 1
	}
	return i, hash
}

func (data *keyedCollection[V]) has(k value.Value) bool {
	i, _ := data.find(k)
	return i >= 0
}

// add appends an entry with the key k, which has the hash and no entry yet.
func (data *keyedCollection[V]) add(k value.Value, hash int, val V) {
	if len(data.entries) == len(data.buckets) {
		n := max(len(data.buckets), minBuckets)
		if data.size > n/2 {
			n *= 2
		}
		data.rebuild(n)
	}
	bucket := &data.buckets[hash&(len(data.buckets)-1)]
	data.entries = append(data.entries, keyedEntry[V]{value: val, key: canonicalizeKeyedCollectionKey(k), before: *bucket})
	*bucket = len(data.entries)
	if data.places != nil {
		data.places = append(data.places, data.nextPlace)
	}
	data.nextPlace++
	data.size++
}

// set gives the entry with the key k the value v, and appends one when there is none.
func (data *keyedCollection[V]) set(k value.Value, v V) {
	if i, hash := data.find(k); i >= 0 {
		data.entries[i].value = v
	} else {
		data.add(k, hash, v)
	}
}

// remove empties the entry with the key k, and returns false when there is none.
func (data *keyedCollection[V]) remove(k value.Value) bool {
	i, _ := data.find(k)
	if i < 0 {
		return false
	}
	data.entries[i] = keyedEntry[V]{key: value.Hole(), before: data.entries[i].before}
	data.size--
	for data.first < len(data.entries) && data.entries[data.first].key.IsHole() {
		data.first++ // Avoids a walk over the same empty entries by each new cursor of a queue.
	}
	if n := len(data.buckets); n > minBuckets && data.size < n/4 {
		data.rebuild(n / 2)
	}
	return true
}

// clear empties all entries.
func (data *keyedCollection[V]) clear() {
	*data = keyedCollection[V]{nextPlace: data.nextPlace, removals: data.removals + 1, cursors: data.cursors}
}

// clone returns a copy without the empty entries.
func (data *keyedCollection[V]) clone() keyedCollection[V] {
	copied := keyedCollection[V]{
		entries:   append(make([]keyedEntry[V], 0, len(data.buckets)), data.entries...),
		buckets:   append([]int(nil), data.buckets...),
		size:      data.size,
		nextPlace: len(data.entries),
	}
	if copied.size < len(copied.entries) {
		copied.rebuild(len(copied.buckets))
	}
	return copied
}

// rebuild removes the empty entries and gives the collection n buckets, which is enough for the others.
func (data *keyedCollection[V]) rebuild(n int) {
	old := data.entries
	kept := old[:0]
	if n == len(data.buckets) {
		clear(data.buckets)
	} else {
		kept = make([]keyedEntry[V], 0, n)
		data.buckets = make([]int, n)
	}
	moves := data.size < len(old)
	var places []int
	if moves && data.cursors > 0 && data.size > 0 {
		places = make([]int, 0, n)
	}
	for i := range old {
		k := old[i].key
		if k.IsHole() {
			continue
		}
		if places != nil {
			places = append(places, data.place(i))
		}
		bucket := &data.buckets[hashKey(k)&(n-1)]
		kept = append(kept, keyedEntry[V]{value: old[i].value, key: k, before: *bucket})
		*bucket = len(kept)
	}
	if moves {
		clear(old[len(kept):]) // Keeps what the entries at the end held from staying alive.
		data.places, data.first = places, 0
		data.removals++
	}
	data.entries = kept
}

// place returns the index that the entry i has in the List of the specification.
func (data *keyedCollection[V]) place(i int) int {
	if data.places != nil {
		return data.places[i]
	}
	return data.nextPlace - len(data.entries) + i
}

// keyedCursor walks over the entries of a collection, which may change on the way.
type keyedCursor[V any] struct {
	data     *keyedCollection[V]
	index    int // The entry to look at next, as long as removals has not changed.
	place    int // Its index in the List of the specification.
	removals int
}

func (data *keyedCollection[V]) cursor() keyedCursor[V] {
	data.cursors++
	return keyedCursor[V]{data: data, removals: data.removals}
}

// close ends the cursor, which has no data afterwards. The collection forgets the places once no cursor is left.
func (cursor *keyedCursor[V]) close() {
	data := cursor.data
	if data == nil {
		return
	}
	cursor.data = nil
	data.cursors--
	if data.cursors == 0 {
		data.places = nil
	}
}

// next returns the next entry that is not empty, or nil at the end, where it closes the cursor. The entry is valid
// until the collection changes.
func (cursor *keyedCursor[V]) next() *keyedEntry[V] {
	data := cursor.data
	if cursor.removals != data.removals {
		cursor.removals = data.removals
		cursor.index = sort.Search(len(data.entries), func(i int) bool { return data.place(i) >= cursor.place })
	}
	for i := max(cursor.index, data.first); i < len(data.entries); i++ {
		if entry := &data.entries[i]; !entry.key.IsHole() {
			cursor.index, cursor.place = i+1, data.place(i)+1
			return entry
		}
	}
	cursor.close()
	return nil
}

// Abstract Operations for Keyed Collections (24.5).

// canonicalizeKeyedCollectionKey is CanonicalizeKeyedCollectionKey.
func canonicalizeKeyedCollectionKey(k value.Value) value.Value {
	if k.IsNumber() {
		return value.Number(k.Float() + 0)
	}
	return k
}

// hashSeed keeps a program from choosing keys whose hashes collide.
var hashSeed = maphash.MakeSeed()

// hashKey returns a hash of k that is the same for the keys that SameValueZero equates.
func hashKey(k value.Value) int {
	switch k.Kind() {
	case value.KindNumber:
		if math.IsNaN(k.Float()) {
			return 0
		}
		return toHash(maphash.Comparable(hashSeed, math.Float64bits(k.Float()+0)))
	case value.KindString:
		return int(k.Str().Hash())
	case value.KindBigInt:
		var hash maphash.Hash
		hash.SetSeed(hashSeed)
		for _, word := range k.BigInt().Bits() {
			maphash.WriteComparable(&hash, word)
		}
		return toHash(hash.Sum64())
	case value.KindObject, value.KindSymbol:
		return toHash(maphash.Comparable(hashSeed, k.Pointer()))
	case value.KindUndefined, value.KindNull, value.KindBoolean, value.KindHole, value.KindUninitialized,
		value.KindInternal:
	}
	return int(k.Kind())
}

// toHash returns the bits of h that an int has room for without its sign.
func toHash(h uint64) int { return int(h & math.MaxInt64) }
