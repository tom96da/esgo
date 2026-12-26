// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package datetime

import (
	"math"
	"sync"
	"time"
)

// The time zone of the system.

// systemTimeZone returns the time zone of the system with its identifier. Finding it once keeps the search out of every
// date.
//
//nolint:gochecknoglobals // found once
var systemTimeZone = sync.OnceValues(func() (*time.Location, string) {
	location, id := loadSystemTimeZone()
	if location == nil {
		location = time.Local //nolint:gosmopolitan // the local time zone of Go is the only one left
	}
	return location, id
})

func timeAt(tv float64) time.Time {
	location, _ := systemTimeZone()
	return time.UnixMilli(int64(tv)).In(location)
}

// offsetAt returns the offset from UTC at an instant, in milliseconds.
func offsetAt(tv float64) float64 {
	_, offset := timeAt(tv).Zone()
	return float64(offset * millisecondsPerSecond)
}

func LocalTime(tv float64) float64 {
	if math.IsNaN(tv) {
		return tv
	}
	return tv + offsetAt(tv)
}

func UTC(t float64) float64 {
	if !isFinite(t) {
		return math.NaN()
	}
	if math.Abs(t) > maxTimeValue+millisecondsPerDay {
		// The rules of a zone do not reach so far, so those at the nearest end of the range of time values stand for them.
		return t - offsetAt(math.Copysign(maxTimeValue, t))
	}
	before := offsetAt(t - millisecondsPerDay)
	atBefore := offsetAt(t - before)
	if atBefore == before {
		return t - before
	}
	after := offsetAt(t + millisecondsPerDay)
	if after != before && atBefore == after {
		// With the two offsets of one change t comes after the change, or the clocks skip it and it takes the offset
		// before the change.
		if atAfter := offsetAt(t - after); atAfter == after || atAfter == before {
			return t - atAfter
		}
	}
	// A rule of POSIX in TZ may change the offset twice within two days, so the offsets come from both sides of t and
	// from the instants that those give. Each offset is looked up once.
	var probes offsetProbes
	probes.add(before, atBefore)
	candidates := [...]float64{before, after, atBefore, probes.lookup(t, after)}
	found, largest := math.Inf(-1), math.Inf(-1)
	for _, offset := range candidates {
		largest = max(largest, offset)
		// The largest offset that fits gives the earlier instant of a time that the clocks repeat.
		if offset > found && probes.lookup(t, offset) == offset {
			found = offset
		}
	}
	if !math.IsInf(found, -1) {
		return t - found
	}
	// The clocks skip t, which takes the offset before the change, the one at the earliest instant.
	return t - probes.lookup(t, largest)
}

// offsetProbes holds the offsets at t minus each of a few offsets.
type offsetProbes struct {
	offsets, results [4]float64
	n                int
}

func (probes *offsetProbes) add(offset, result float64) {
	probes.offsets[probes.n], probes.results[probes.n] = offset, result
	probes.n++
}

// lookup returns the offset at t minus offset, and looks it up only the first time.
func (probes *offsetProbes) lookup(t, offset float64) float64 {
	for i := range probes.n {
		if probes.offsets[i] == offset {
			return probes.results[i]
		}
	}
	result := offsetAt(t - offset)
	probes.add(offset, result)
	return result
}
