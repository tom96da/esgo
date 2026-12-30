// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import "slices"

// The List and Record Specification Types (6.2.2).

const (
	oneSliceElements = 1 << 10 // A List of up to this many elements grows as one slice.
	maxChunkElements = 1 << 16 // The most elements of a chunk of a longer List.
)

// List holds the elements of a List of the specification while they are gathered, before its length is known. Its
// zero value is an empty List.
type List[T any] struct {
	last []T
	full *listChunks[T] // Avoids the room of the chunks in a short List.
}

// listChunks are the full chunks of a long List.
type listChunks[T any] struct {
	chunks [][]T
	count  int // The elements in chunks.
}

func (list *List[T]) Append(element T) {
	// Avoids copying many elements again each time that one slice of them grows, and chunks for a short List.
	if len(list.last) == cap(list.last) && len(list.last) >= oneSliceElements {
		list.startChunk() // Avoids a call for each element. Go inlines Append only without these steps.
	}
	list.last = append(list.last, element)
}

func (list *List[T]) Len() int {
	if list.full == nil {
		return len(list.last)
	}
	return list.full.count + len(list.last)
}

// Slice returns the elements in one slice. The List is not used after it.
func (list *List[T]) Slice() []T {
	if list.full == nil { // Avoids a copy of a List that never left its first slice.
		return list.last
	}
	return slices.Concat(append(list.full.chunks, list.last)...)
}

// startChunk moves the full last slice to the chunks.
func (list *List[T]) startChunk() {
	if list.full == nil {
		list.full = &listChunks[T]{}
	}
	list.full.chunks = append(list.full.chunks, list.last)
	list.full.count += len(list.last)
	list.last = make([]T, 0, min(list.full.count, maxChunkElements)) // Avoids leaving much room of a long List unused.
}
