// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package datetime

import (
	"math"
	"slices"
	"strings"
	"sync"
	"time"
)

// The names of the time zone of the system.

//go:generate go run ./gen -version 49 -out zones.go -windows zones_windows.go

// zone is a time zone of CLDR with the place of its periods.
type zone struct {
	id           string
	first, count uint16
}

// zonePeriod is a time between seconds of UTC in which a zone has the same names. A name is empty when CLDR has none.
type zonePeriod struct {
	from, to           int64
	standard, daylight string
	// Where CLDR gives the offset of daylight time, the offset alone decides daylight time.
	dstOffset    int32
	hasDSTOffset bool
}

const (
	noStart = math.MinInt64
	noEnd   = math.MaxInt64
)

// localPeriods returns the periods of the names of the time zone of the system, which are none when CLDR has no names
// for it. Finding them once keeps the search out of every string.
//
//nolint:gochecknoglobals // found once
var localPeriods = sync.OnceValue(func() []zonePeriod {
	id := systemTimeZoneIdentifier()
	i, found := slices.BinarySearchFunc(zones[:], id, func(z zone, id string) int { return strings.Compare(z.id, id) })
	if !found {
		return nil
	}
	return zonePeriods[zones[i].first : zones[i].first+zones[i].count]
})

// zoneName returns the long English name of the time zone of the system at an instant, or its offset from GMT when
// CLDR has no name for it.
func zoneName(t time.Time) string {
	_, offset := t.Zone()
	seconds := t.Unix()
	periods := localPeriods()
	i := slices.IndexFunc(periods, func(p zonePeriod) bool { return p.from <= seconds && seconds < p.to })
	if i < 0 {
		return gmtOffset(offset)
	}
	p, daylight := periods[i], t.IsDST()
	if p.hasDSTOffset {
		daylight = offset == int(p.dstOffset)
	}
	name := p.standard
	if daylight {
		name = p.daylight
	}
	if name == "" {
		return gmtOffset(offset)
	}
	return name
}

// gmtOffset is the long localized GMT format of CLDR.
func gmtOffset(offset int) string {
	text := []byte("GMT+")
	if offset < 0 {
		text[len(text)-1], offset = '-', -offset
	}
	text = appendPadded(text, offset/secondsPerHour, twoDigits)
	text = appendPadded(append(text, ':'), offset/secondsPerMinute%minutesPerHour, twoDigits)
	if seconds := offset % secondsPerMinute; seconds != 0 {
		text = appendPadded(append(text, ':'), seconds, twoDigits)
	}
	return string(text)
}
