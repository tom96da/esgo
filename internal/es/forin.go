// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import "github.com/tom96da/esgo/internal/value"

// ForInIterator is the iterator of EnumerateObjectProperties. It visits the own string keys of each object of the
// prototype chain at the time it reaches the object, skips deleted keys, and skips keys that an object nearer the
// start had.
type ForInIterator struct {
	obj     *Object
	keys    []value.Key
	index   int
	visited map[value.Key]bool
}

// EnumerateObjectProperties returns the iterator over the enumerable string keys of o and its prototypes, which
// gives nothing when o is nil.
func EnumerateObjectProperties(o *Object) *ForInIterator {
	return &ForInIterator{obj: o, visited: map[value.Key]bool{}}
}

// Next returns the next key, and undefined after the last one.
func (it *ForInIterator) Next(c *Agent) value.Value {
	for it.obj != nil {
		if it.keys == nil {
			it.load(c)
		}
		for it.index < len(it.keys) {
			k := it.keys[it.index]
			it.index++
			if it.visited[k] {
				continue
			}
			if desc, ok := it.obj.GetOwnProperty(c, k); ok {
				it.visited[k] = true
				if desc.Attrs&AttrEnumerable != 0 {
					return k.Value()
				}
			}
		}
		it.obj, it.keys = it.obj.GetPrototypeOf(c), nil
	}
	return value.Undefined()
}

// load takes the own string keys of the object that the iterator reached.
func (it *ForInIterator) load(c *Agent) {
	it.keys, it.index = []value.Key{}, 0
	for _, k := range it.obj.OwnPropertyKeys(c) {
		if !k.IsSymbol() {
			it.keys = append(it.keys, k)
		}
	}
}
