// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import (
	"math/bits"
	"slices"
	"unsafe"

	"github.com/tom96da/esgo/internal/system"
	"github.com/tom96da/esgo/internal/value"
)

// sparseElementBytes is the memory that an element of the sparse map takes, with its entry and its property.
const sparseElementBytes = 48

// elements is the store of an object's indexed data properties with default attributes, from index 0 on, with holes
// for absent ones. Indexes far beyond it and properties with other attributes are sparse, in the object's extension.
// Its two words avoid a larger size class for the ordinary object.
type elements struct {
	p        *value.Value
	n, limit uint32
}

func (e *elements) slice() []value.Value {
	if e.p == nil {
		return nil
	}
	return unsafe.Slice(e.p, e.limit)[:e.n]
}

func (e *elements) set(s []value.Value) {
	if cap(s) == 0 {
		*e = elements{}
		return
	}
	*e = elements{p: unsafe.SliceData(s[:cap(s)]), n: uint32(len(s) & maxUint32), limit: uint32(cap(s) & maxUint32)}
}

const maxUint32 = 1<<32 - 1

// mapGroupSlots is how many entries a map of Go holds in its one group before it grows into a table.
const mapGroupSlots = 8

type sparseElements struct {
	props   map[uint32]*indexedProperty
	weighAt int // The number of elements at which they are weighed for the dense store again.
	most    int // The most elements that the map has held.
}

// NewElementList returns an empty list for the first length elements of o, with room for those that o stores if the
// system has the memory. Avoids the copies of a list that grows, and memory for elements that a length alone claims.
func (o *Object) NewElementList(length float64) []value.Value {
	stored := int(o.elems.n)
	if o.Kind().typedArray {
		stored, _ = As[TypedArray](o).Length()
	}
	list, _ := system.Allocate[value.Value](0, int(min(length, float64(stored))))
	return list
}

// getIndexed reports false for an absent index.
func (o *Object) getIndexed(i uint32) (indexedProperty, bool) {
	if dense := o.elems.slice(); int64(i) < int64(len(dense)) {
		if v := dense[i]; !v.IsHole() {
			return indexedProperty{v: v, attrs: AttrDefault}, true
		}
	}
	if o.ext != nil && o.ext.sparse != nil {
		if p := o.ext.sparse.props[i]; p != nil {
			return *p, true
		}
	}
	return indexedProperty{}, false
}

// putIndexed stores the own indexed property i, which must be absent or redefined by the caller's checks.
func (o *Object) putIndexed(i uint32, p indexedProperty) {
	dense := o.elems.slice()
	var sparse *sparseElements
	if o.ext != nil {
		sparse = o.ext.sparse
	}
	inSparse := sparse != nil && sparse.props[i] != nil
	if p.attrs == AttrDefault && !p.v.IsInternal() && !inSparse &&
		(int64(i) < int64(len(dense)) || o.growsDensely(int(i)+1, 1)) {
		for int64(len(dense)) <= int64(i) {
			dense = append(dense, value.Hole())
			o.holes++
		}
		if dense[i].IsHole() {
			o.holes--
		}
		dense[i] = p.v
		o.elems.set(dense)
		return
	}
	if int64(i) < int64(len(dense)) && !dense[i].IsHole() {
		dense[i] = value.Hole()
		o.holes++
	}
	if sparse == nil {
		sparse = &sparseElements{props: map[uint32]*indexedProperty{}, weighAt: 1}
		o.extension().sparse = sparse
	}
	sparse.props[i] = &p
	sparse.most = max(sparse.most, len(sparse.props))
	if !inSparse && len(sparse.props) >= sparse.weighAt { // Avoids weighing the map at each element that it gains.
		o.densify()
	}
}

// densify moves into the dense store the sparse elements that it then takes no more memory for.
func (o *Object) densify() {
	sparse := o.ext.sparse
	if end, moving := o.weighSparse(); moving != 0 {
		o.moveSparse(end)
	}
	if len(sparse.props) == 0 && sparse.most > mapGroupSlots {
		o.ext.sparse = nil
		return
	}
	sparse.weighAt = 2 * len(sparse.props) //nolint:mnd // twice as many elements pay for the next weighing
}

// weighSparse returns where the dense store would end with the sparse elements of default attributes that it then takes
// no more memory for, and how many they are.
func (o *Object) weighSparse() (int, int) {
	start := int(o.elems.n)
	var count, reach [33]int // By the bit length of the distance, which a 32-bit index bounds.
	for i, p := range o.ext.sparse.props {
		if p.attrs == AttrDefault && !p.v.IsInternal() {
			distance := max(int(i)+1-start, 0)
			group := bits.Len(uint(distance))
			count[group]++
			reach[group] = max(reach[group], distance)
		}
	}
	end, moving := start, 0
	for group, total, farthest := 0, 0, 0; group < len(count); group++ {
		total, farthest = total+count[group], max(farthest, reach[group])
		if o.growsDensely(start+farthest, total) {
			end, moving = start+farthest, total
		}
	}
	return end, moving
}

// growsDensely reports whether the dense store may grow to length slots for adding more elements. The slots it adds
// take no more memory than those elements would sparse, and the whole store no more than all its elements would.
func (o *Object) growsDensely(length, adding int) bool {
	start, held := int(o.elems.n), int(o.elems.n)-int(o.holes)
	return fitsDensely(length-start, adding) && fitsDensely(length, held+adding)
}

// fitsDensely reports whether n elements take no more memory in a dense store of length slots than in the sparse map.
func fitsDensely(length, n int) bool {
	return length*int(unsafe.Sizeof(value.Value{})) <= n*sparseElementBytes
}

// moveSparse moves the sparse elements with default attributes below end into the dense store.
func (o *Object) moveSparse(end int) {
	sparse := o.ext.sparse
	dense := o.elems.slice()
	dense = slices.Grow(dense, end-len(dense)) // Avoids growing the store again for each hole.
	for len(dense) < end {
		dense = append(dense, value.Hole())
		o.holes++
	}
	for i, p := range sparse.props {
		if p.attrs == AttrDefault && !p.v.IsInternal() && int(i) < end {
			dense[i] = p.v
			o.holes--
			delete(sparse.props, i)
		}
	}
	o.elems.set(dense)
}

// deleteIndexed trims the holes that the removal leaves at the end of the dense store.
func (o *Object) deleteIndexed(i uint32) {
	if dense := o.elems.slice(); int64(i) < int64(len(dense)) {
		if !dense[i].IsHole() {
			dense[i] = value.Hole()
			o.holes++
		}
		for len(dense) > 0 && dense[len(dense)-1].IsHole() {
			dense = dense[:len(dense)-1]
			o.holes--
		}
		o.elems.set(dense)
	}
	if o.ext != nil && o.ext.sparse != nil {
		sparse := o.ext.sparse
		delete(sparse.props, i)
		// Keeps a delete and an add in turn from making a map of one group again.
		if len(sparse.props) == 0 && sparse.most > mapGroupSlots {
			o.ext.sparse = nil
		}
	}
}

// indexKeys returns the own indexes in ascending order.
func (o *Object) indexKeys() []uint32 { return o.indexKeysFrom(0) }

// indexKeysFrom returns the own indexes that are not below start, in ascending order.
func (o *Object) indexKeysFrom(start uint32) []uint32 {
	dense := o.elems.slice()
	var keys []uint32
	if int(start) < len(dense) {
		keys = make([]uint32, 0, len(dense)-int(start))
		for i := int(start); i < len(dense); i++ {
			if !dense[i].IsHole() {
				keys = append(keys, uint32(i&maxUint32))
			}
		}
	}
	if o.ext == nil || o.ext.sparse == nil || len(o.ext.sparse.props) == 0 {
		return keys
	}
	for i := range o.ext.sparse.props {
		if i >= start {
			keys = append(keys, i)
		}
	}
	slices.Sort(keys)
	return keys
}
