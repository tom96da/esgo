// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

// Package system holds what esgo asks of the operating system and of Go's runtime.
package system

import (
	"runtime/metrics"
	"sync"
	"unsafe"
)

// The constants of Go's runtime that its heap is laid out by.
const (
	maxSmallSize     = 32 << 10
	mallocHeaderSize = 8
	pageSize         = 8 << 10
)

// The names of the metrics of Go's runtime that the question reads.
const (
	metricTotal    = "/memory/classes/total:bytes"
	metricReleased = "/memory/classes/heap/released:bytes"
)

// question keeps what the system's last yes covers.
//
//nolint:gochecknoglobals // the system's last yes covers the one heap of the whole process
var question struct {
	mu       sync.Mutex
	granted  float64 // The memory that Go may have taken before the system is asked again.
	reserved float64 // The memory that allocations under way may take within the last yes.
}

// Allocate returns a slice of T with length elements and room for capacity when the system has the memory for it,
// and false otherwise.
func Allocate[T any](length, capacity int) ([]T, bool) {
	var element T
	size := capacity * int(unsafe.Sizeof(element))
	need, ok := reserve(size)
	if !ok {
		return nil, false
	}
	s := make([]T, length, capacity)
	if need > 0 { // Avoids the lock for an allocation that reserved nothing.
		question.mu.Lock()
		question.reserved -= need
		question.mu.Unlock()
	}
	return s, true
}

// AddressesAvailable reports whether the system has size addresses to give.
func AddressesAvailable(size int) bool {
	if size <= maxSmallSize-mallocHeaderSize { // Avoids a question for an object that takes no pages of its own.
		return true
	}
	taken, known := takenMemory()
	question.mu.Lock()
	// Avoids a question that the last yes answers.
	ok := known && taken+question.reserved+float64(size) <= question.granted
	question.mu.Unlock()
	return ok || mappable(size, false)
}

// reserve reports whether the system has the memory for an allocation of size bytes and keeps the memory that the
// allocation may take for it until the allocation is made.
func reserve(size int) (float64, bool) {
	if size <= maxSmallSize-mallocHeaderSize { // Avoids a question for an object that takes no pages of its own.
		return 0, true
	}
	pages := size/pageSize + 1
	// Go's heap keeps a span pointer and four bits for each page, counted as nine bytes.
	records := pages * (int(unsafe.Sizeof(uintptr(0))) + 1)
	need := float64(size + heapArenaBytes + records)
	taken, known := takenMemory()
	question.mu.Lock()
	// Avoids a question while the last yes still covers the growth and the allocations under way.
	ok := known && taken+question.reserved+need <= question.granted
	if !ok {
		ok = mappable(int(question.reserved+need), true)
		if ok && known {
			question.granted = taken + question.reserved + need
		}
	}
	if ok {
		question.reserved += need
	}
	question.mu.Unlock()
	return need, ok
}

// readMetric returns the value of a metric of Go's runtime, and false when Go does not give it.
func readMetric(name string) (float64, bool) {
	sample := [1]metrics.Sample{{Name: name}}
	metrics.Read(sample[:])
	if sample[0].Value.Kind() != metrics.KindUint64 {
		return 0, false
	}
	return float64(sample[0].Value.Uint64()), true
}
