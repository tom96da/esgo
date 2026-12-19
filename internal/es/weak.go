// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import "github.com/tom96da/esgo/internal/value"

// WeakCollection is a [[WeakMapData]], or a [[WeakSetData]], whose values mean nothing. It is a field of the object
// that has it.
type WeakCollection struct {
	keys *value.WeakKeys // Nil before the first entry.
	// The values that are here and not with their keys, by the index of the key, where +0 stands for none. It is nil
	// from the end of one round to the next that moves values or packs the keys.
	held   []value.Value
	refers bool // Whether a value was an object or a symbol, through which it may refer to the collection.
	used   int  // The round of the last use.
	// The entries whose keys are well-known symbols, which all agents share and which live forever.
	wellKnown map[*value.Atom]value.Value
}

// CanBeHeldWeakly is CanBeHeldWeakly.
func CanBeHeldWeakly(c *Agent, v value.Value) bool {
	return v.IsObject() || v.IsSymbol() && KeyForSymbol(c, v.Symbol()).IsUndefined()
}

// weakEntries returns the entries whose key is k, and nil when there are none, unless create is set.
func weakEntries(k value.Value, create bool) *value.WeakEntries {
	if k.IsSymbol() {
		return k.Symbol().WeakEntries(create)
	}
	obj := ObjectOf(k)
	if obj == nil || obj.ext == nil && !create {
		return nil
	}
	ext := obj.extension()
	if ext.weak == nil && create {
		ext.weak = &value.WeakEntries{}
	}
	return ext.weak
}

// Get returns the value of the key k, which is any value, and false when there is none.
func (data *WeakCollection) Get(c *Agent, k value.Value) (value.Value, bool) {
	if k.IsSymbol() && k.Symbol().IsWellKnown() {
		v, ok := data.wellKnown[k.Symbol()]
		return v, ok
	}
	entry := data.find(c, k)
	if entry == nil {
		return value.Undefined(), false
	}
	if entry.V.IsUninitialized() {
		return data.held[entry.At], true
	}
	return entry.V, true
}

// Set gives the key k, for which CanBeHeldWeakly is true, the value val.
func (data *WeakCollection) Set(c *Agent, k, val value.Value) {
	if k.IsSymbol() && k.Symbol().IsWellKnown() {
		if data.wellKnown == nil {
			data.wellKnown = map[*value.Atom]value.Value{}
		}
		data.wellKnown[k.Symbol()] = val
		return
	}
	if data.keys == nil {
		data.keys = &value.WeakKeys{}
		c.weakRounds.add(c, data)
	}
	data.used = c.weakRounds.round
	data.refers = data.refers || val.IsObject() || val.IsSymbol()
	entries := weakEntries(k, true)
	if entry := entries.Find(data.keys); entry != nil {
		data.replace(entry, val)
		return
	}
	if data.held == nil {
		data.keys.Sweep()
	}
	entries.Add(data.keys, val)
}

// Delete deletes the entry with the key k, which is any value, and returns false when there is none.
func (data *WeakCollection) Delete(c *Agent, k value.Value) bool {
	if k.IsSymbol() && k.Symbol().IsWellKnown() {
		_, ok := data.wellKnown[k.Symbol()]
		delete(data.wellKnown, k.Symbol())
		return ok
	}
	entry := data.find(c, k)
	if entry != nil {
		data.replace(entry, value.Hole())
	}
	return entry != nil
}

// find returns the entry of the key k, and nil when there is none.
func (data *WeakCollection) find(c *Agent, k value.Value) *value.WeakEntry {
	data.used = c.weakRounds.round
	entries := weakEntries(k, false)
	if entries == nil || data.keys == nil {
		return nil
	}
	entry := entries.Find(data.keys)
	if entry == nil || entry.V.IsHole() {
		return nil
	}
	return entry
}

// replace gives entry the value val, wherever its value before is.
func (data *WeakCollection) replace(entry *value.WeakEntry, val value.Value) {
	if entry.V.IsUninitialized() {
		data.held[entry.At] = value.Value{}
	}
	entry.V = val
}
