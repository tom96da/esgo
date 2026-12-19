// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import "slices"

// A powersort (J. Ian Munro and Sebastian Wild, Nearly-Optimal Mergesorts, 2018) with the galloping merges of Timsort
// (Tim Peters, listsort.txt of CPython, 2002). Avoids package slices, which compares more often for most arrays, as
// each comparison may run code of a program. The item that came first is always the first argument of compare.

const (
	minSortedRun = 24 // A run shorter than about this is made longer by inserting the items after it.
	nearShare    = 8  // An item is sought from the end of its run after one that moved less than this share of it.
	minGallop    = 7  // The items in a row from one run after which a merge first searches for the end of the row.
	mergeStep    = 2  // The step of the searches of a merge.
	bufferShare  = 8  // The buffer holds one item in this many, as a smaller one made small arrays slower.
	maxRuns      = 64 // Bounds the runs that wait for a merge, as their powers grow and have at most the bits of an int.
)

// sortStable sorts the items in place.
func sortStable[T any](items []T, compare func(x, y T) int) {
	if len(items) <= 1 {
		return
	}
	minLength, rest := len(items), 0
	for minLength >= minSortedRun {
		minLength, rest = minLength/2, rest|minLength%2
	}
	minLength += rest // Leaves a count of runs that is a power of 2 or just below one, for which merges are balanced.

	middle := sortRun(items, minLength, compare)
	if middle == len(items) {
		return
	}
	var waiting [maxRuns]struct{ start, power int }
	merging := merger[T]{buffer: make([]T, len(items)/bufferShare), gallopAfter: minGallop}
	count, start := 0, 0
	for middle < len(items) {
		end := middle + sortRun(items[middle:], minLength, compare)
		power := mergePower(start, middle, end, len(items))
		for count > 0 && waiting[count-1].power > power {
			count--
			previous := waiting[count].start
			merging.mergeRuns(items[previous:middle], start-previous, compare)
			start = previous
		}
		waiting[count].start, waiting[count].power = start, power
		count++
		start, middle = middle, end
	}
	for count > 0 {
		count--
		previous := waiting[count].start
		merging.mergeRuns(items[previous:], start-previous, compare)
		start = previous
	}
}

// mergePower returns the depth, in a balanced tree of merges over n items, of the merge of the run from start to middle
// with the run from middle to end.
func mergePower(start, middle, end, n int) int {
	left, right := start+middle, middle+end // Twice the middles of the runs.
	for power := 1; ; power++ {
		switch {
		case left >= n:
			left, right = left-n, right-n
		case right >= n:
			return power
		}
		left, right = 2*left, 2*right
	}
}

// sortRun puts the first items in order, at least minLength of them unless there are fewer, and returns how many.
func sortRun[T any](items []T, minLength int, compare func(x, y T) int) int {
	end, descending := sortedPrefix(items, compare)
	limit := min(minLength, len(items))
	if end >= limit {
		return end
	}
	// The comparison that ended the prefix told that the next item is below the last one, or not below the first.
	least, most := 1, end
	if descending {
		least, most = 0, end-1
	}
	above := 0 // How many of the items before it an item moves below.
	for prefix := end; end < limit; end++ {
		item := items[end]
		isAbove := func(i int) bool { return compare(items[end-1-i], item) > 0 }
		switch {
		case end == prefix:
			above = countPassing(least, most, isAbove)
		case above <= max(end/nearShare, 1):
			above = gallop(end, 1, isAbove)
		default:
			above = countPassing(0, end, isAbove)
		}
		copy(items[end-above+1:], items[end-above:end])
		items[end-above] = item
	}
	return end
}

// sortedPrefix returns how many of the first items are in order, after reversing them when each was above the next, and
// whether they were reversed.
func sortedPrefix[T any](items []T, compare func(x, y T) int) (int, bool) {
	if len(items) == 1 {
		return 1, false
	}
	end := 2
	descending := compare(items[0], items[1]) > 0
	for end < len(items) && compare(items[end-1], items[end]) > 0 == descending {
		end++
	}
	if descending {
		slices.Reverse(items[:end])
	}
	return end, descending
}

// merger is what one merge leaves to the next. Keeps compare out, which would move it to the heap.
type merger[T any] struct {
	buffer      []T
	gallopAfter int // Grows while searches for the end of a row find short ones.
}

// mergeRuns merges the runs before and after middle in place.
func (m *merger[T]) mergeRuns(items []T, middle int, compare func(x, y T) int) {
	x, y := items[:middle], items[middle:]
	if len(x) == 0 || len(y) == 0 {
		return
	}
	first := gallop(len(x), mergeStep, func(i int) bool { return compare(x[i], y[0]) <= 0 })
	if first == len(x) {
		return
	}
	last := x[len(x)-1]
	count := len(y) - gallop(len(y), mergeStep, func(i int) bool { return compare(last, y[len(y)-1-i]) <= 0 })
	// What is left moves. The rest is where it belongs.
	items, x, y = items[first:middle+count], x[first:], y[:count]
	if len(x) > len(m.buffer) {
		m.mergeHalves(items, len(x), compare)
		return
	}
	m.merge(items, m.buffer[:copy(m.buffer, x)], y, compare)
}

// mergeHalves is mergeRuns for a first run that the buffer cannot hold. It changes the places of the upper half of the
// first run and of the items of the second run below that half, which leaves two smaller merges.
func (m *merger[T]) mergeHalves(items []T, middle int, compare func(x, y T) int) {
	half, y := middle/2, items[middle:]
	above := items[half]
	count := countPassing(0, len(y), func(i int) bool { return compare(above, y[i]) > 0 })
	slices.Reverse(items[half:middle])
	slices.Reverse(y[:count])
	slices.Reverse(items[half : middle+count])
	m.mergeRuns(items[:half+count], half, compare)
	m.mergeRuns(items[half+count:], middle-half, compare)
}

// merge merges x with y, which is the end of merged.
//
//nolint:gocognit // the two ways to take items hand each other what is left of both runs
func (m *merger[T]) merge(merged, x, y []T, compare func(x, y T) int) {
	row, rowOfY := 0, false
	for len(x) > 0 && len(y) > 0 {
		if row < m.gallopAfter {
			ofY := compare(x[0], y[0]) > 0
			if ofY {
				merged[0], y = y[0], y[1:]
			} else {
				merged[0], x = x[0], x[1:]
			}
			merged = merged[1:]
			if ofY != rowOfY {
				row, rowOfY = 0, ofY
			}
			row++
			continue
		}
		countX := gallop(len(x), mergeStep, func(i int) bool { return compare(x[i], y[0]) <= 0 })
		copy(merged, x[:countX])
		merged, x = merged[countX:], x[countX:]
		if len(x) == 0 {
			return
		}
		countY := 1 + gallop(len(y)-1, mergeStep, func(i int) bool { return compare(x[0], y[i+1]) > 0 })
		copy(merged, y[:countY])
		merged, y = merged[countY:], y[countY:]
		if countX < minGallop && countY < minGallop {
			row = 0
			m.gallopAfter++
		} else {
			m.gallopAfter = max(m.gallopAfter-1, 1)
		}
	}
	copy(merged, x)
}

// gallop returns how many of the first n indices pass, all of which come before those that do not. It asks for the
// fewer the sooner they end. A smaller step finds an end near the start with fewer, and a later one with more.
func gallop(n, step int, passes func(i int) bool) int {
	low, high := 0, 0
	for high < n && passes(high) {
		low, high = high+1, 2*high+step
	}
	return countPassing(low, min(high, n), passes)
}

// countPassing is gallop for a count from low to high, all of which are as likely.
func countPassing(low, high int, passes func(i int) bool) int {
	for low < high {
		middle := int(uint(low+high) / 2)
		if passes(middle) {
			low = middle + 1
		} else {
			high = middle
		}
	}
	return low
}
