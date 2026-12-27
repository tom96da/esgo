// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import (
	"slices"
	"unsafe"

	"github.com/tom96da/esgo/internal/system"
	"github.com/tom96da/esgo/internal/value"
)

// denseGapMax is how far past the dense end an index may be added and still stay dense.
const denseGapMax = 1024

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
	if o.ext != nil {
		if p := o.ext.sparse[i]; p != nil {
			return *p, true
		}
	}
	return indexedProperty{}, false
}

// putIndexed stores the own indexed property i, which must be absent or redefined by the caller's checks.
func (o *Object) putIndexed(i uint32, p indexedProperty) {
	dense := o.elems.slice()
	sparse := o.ext != nil && o.ext.sparse[i] != nil
	if p.attrs == AttrDefault && !p.v.IsInternal() && !sparse && int64(i) <= int64(len(dense))+denseGapMax {
		for int64(len(dense)) <= int64(i) {
			dense = append(dense, value.Hole())
		}
		dense[i] = p.v
		o.elems.set(dense)
		return
	}
	if int64(i) < int64(len(dense)) {
		dense[i] = value.Hole()
	}
	ext := o.extension()
	if ext.sparse == nil {
		ext.sparse = map[uint32]*indexedProperty{}
	}
	ext.sparse[i] = &p
}

// deleteIndexed trims the holes that the removal leaves at the end of the dense store.
func (o *Object) deleteIndexed(i uint32) {
	if dense := o.elems.slice(); int64(i) < int64(len(dense)) {
		dense[i] = value.Hole()
		for len(dense) > 0 && dense[len(dense)-1].IsHole() {
			dense = dense[:len(dense)-1]
		}
		o.elems.set(dense)
	}
	if o.ext != nil {
		delete(o.ext.sparse, i)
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
	if o.ext == nil || len(o.ext.sparse) == 0 {
		return keys
	}
	for i := range o.ext.sparse {
		if i >= start {
			keys = append(keys, i)
		}
	}
	slices.Sort(keys)
	return keys
}
