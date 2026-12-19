// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package value

import (
	"slices"
	"weak"
)

// The entries of weak collections, such as WeakMap. An entry is with its key and not with its collection, as Go has no
// ephemerons. Its value may be with either, as each of the two keeps the other alive through some values.

// WeakEntries are the entries of one key, at most one for each collection.
type WeakEntries struct {
	list  []WeakEntry
	index map[*WeakKeys]int // The indexes in list by the collection, once the list is longer than maxScan.
	one   [1]WeakEntry      // The first memory of list.
}

// WeakEntry is the entry of a key in one collection.
type WeakEntry struct {
	in *WeakKeys
	V  Value // A hole once the entry is deleted, and uninitialized while the value is with the collection.
	At int   // The index of the key in the collection.
}

// maxScan keeps the search short for a key that many collections have.
const maxScan = 8

// Find returns the entry in the collection, also a deleted one, and nil when there is none. It is valid until the key
// gets or loses an entry.
func (entries *WeakEntries) Find(keys *WeakKeys) *WeakEntry {
	if i := entries.indexOf(keys); i >= 0 {
		return &entries.list[i]
	}
	return nil
}

// Add adds an entry with the value val in the collection, which has none.
func (entries *WeakEntries) Add(keys *WeakKeys, val Value) {
	if entries.list == nil {
		entries.list = entries.one[:0]
	}
	i := len(entries.list)
	entries.list = append(entries.list, WeakEntry{in: keys, V: val, At: len(keys.list)})
	keys.list = append(keys.list, weak.Make(entries))
	if i == len(entries.one) {
		entries.one = [1]WeakEntry{} // Keeps the copy of the first entry from holding its value.
	}
	if entries.index != nil {
		entries.index[keys] = i
	} else {
		entries.makeIndex()
	}
}

// indexOf returns the index of the entry in the collection, and -1 when there is none.
func (entries *WeakEntries) indexOf(keys *WeakKeys) int {
	if entries.index != nil {
		if i, ok := entries.index[keys]; ok {
			return i
		}
		return -1
	}
	for i := range entries.list {
		if entries.list[i].in == keys {
			return i
		}
	}
	return -1
}

// makeIndex makes the index for the list as it is, which is none for a short one.
func (entries *WeakEntries) makeIndex() {
	entries.index = nil
	if len(entries.list) <= maxScan {
		return
	}
	entries.index = make(map[*WeakKeys]int, len(entries.list))
	for i := range entries.list {
		entries.index[entries.list[i].in] = i
	}
}

// remove forgets the collection.
func (entries *WeakEntries) remove(keys *WeakKeys) {
	i, last := entries.indexOf(keys), len(entries.list)-1
	if i < 0 {
		return
	}
	if last == 0 {
		*entries = WeakEntries{}
		return
	}
	if entries.index != nil {
		entries.index[entries.list[last].in] = i
		delete(entries.index, keys)
	}
	entries.list[i] = entries.list[last]
	entries.list[last] = WeakEntry{}
	entries.list = entries.list[:last]
	if last < cap(entries.list)/4 {
		entries.list = slices.Clone(entries.list) // Keeps a list that once was long from staying.
		entries.makeIndex()
	}
}

// WeakKeys are the keys of one collection. The entries of a key tell their collections apart by them. They do not refer
// to the object of the collection, which would otherwise live as long as its keys.
type WeakKeys struct {
	list    []weak.Pointer[WeakEntries]
	sweepAt int // The length of list at which those without an entry are dropped.
}

// minSweep keeps a few keys from being swept over and over.
const minSweep = 32

func (keys *WeakKeys) Len() int { return len(keys.list) }

// Entry returns the entry of the key at the index i, and nil when the key was freed.
func (keys *WeakKeys) Entry(i int) *WeakEntry {
	entries := keys.list[i].Value()
	if entries == nil {
		return nil
	}
	return entries.Find(keys)
}

// MostlyFreed reports whether more than half of the keys were freed, judged by a sample of minSweep keys. It is false
// when there are fewer keys.
func (keys *WeakKeys) MostlyFreed() bool {
	if len(keys.list) < minSweep {
		return false
	}
	freed := 0
	for i := range minSweep {
		if keys.list[i*len(keys.list)/minSweep].Value() == nil {
			freed++
		}
	}
	return freed > minSweep/2
}

// Sweep drops the keys that were freed and those whose entry is deleted, once the keys have doubled since the last
// time. It changes the indexes of the others.
func (keys *WeakKeys) Sweep() {
	if len(keys.list) < max(keys.sweepAt, minSweep) {
		return
	}
	kept := 0
	for i := range keys.list {
		_, kept = keys.Pack(i, kept)
	}
	keys.Truncate(kept)
}

// Pack moves the key at the index i to the index kept, unless it was freed or its entry is deleted. It returns the
// entry, which is nil for such a key, and the index for the next key.
func (keys *WeakKeys) Pack(i, kept int) (*WeakEntry, int) {
	key := keys.list[i]
	keys.list[i] = weak.Pointer[WeakEntries]{}
	entries := key.Value()
	if entries == nil {
		return nil, kept
	}
	entry := entries.Find(keys)
	if entry.V.IsHole() {
		entries.remove(keys)
		return nil, kept
	}
	keys.list[kept], entry.At = key, kept
	return entry, kept + 1
}

// Truncate leaves the first n keys, once Pack has gone over all.
func (keys *WeakKeys) Truncate(n int) {
	keys.list = keys.list[:n]
	if n < cap(keys.list)/4 {
		keys.list = slices.Clone(keys.list) // Keeps a list that once was long from staying.
	}
	keys.sweepAt = 2 * n //nolint:mnd // twice as many keys pay for the next sweep
}

// Drop removes the entries of the last n keys, or of all when there are fewer, and returns how many those are.
func (keys *WeakKeys) Drop(n int) int {
	rest := max(len(keys.list)-n, 0)
	dropped := keys.list[rest:]
	for _, key := range dropped {
		if entries := key.Value(); entries != nil {
			entries.remove(keys)
		}
	}
	keys.list = keys.list[:rest]
	return len(dropped)
}
