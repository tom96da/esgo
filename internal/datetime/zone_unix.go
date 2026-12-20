// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

//go:build unix

package datetime

import (
	"encoding/binary"
	"os"
	"strings"
	"time"
)

// loadSystemTimeZone returns the time zone that TZ or the link of the system names, with its identifier, and no time
// zone when it finds none to load.
func loadSystemTimeZone() (*time.Location, string) {
	setting, set := os.LookupEnv("TZ")
	id := systemTimeZoneIdentifier()
	switch {
	case set && setting == "":
		return time.UTC, ""
	case id == "":
		return nil, ""
	}
	if location, err := time.LoadLocation(id); err == nil {
		return location, id
	}
	if name := strings.TrimPrefix(setting, ":"); set && !strings.HasPrefix(name, "/") {
		return posixZone(name), ""
	}
	return nil, id
}

// systemTimeZoneIdentifier returns the identifier that TZ or the link of the system names, and none for an empty TZ.
func systemTimeZoneIdentifier() string {
	if setting, ok := os.LookupEnv("TZ"); ok {
		return zoneIDOf(strings.TrimPrefix(setting, ":"))
	}
	target, err := os.Readlink("/etc/localtime")
	if err != nil {
		return ""
	}
	return zoneIDOf(target)
}

// zoneIDOf returns the identifier in the path of a file of the database of time zones, or the text itself when it is
// no such path.
func zoneIDOf(path string) string {
	if _, id, ok := strings.Cut(path, "zoneinfo/"); ok {
		path = id
	}
	for _, kind := range []string{"posix/", "right/"} {
		path = strings.TrimPrefix(path, kind)
	}
	return path
}

// posixZone returns the time zone of a rule of POSIX for TZ, which Go reads at the end of a file of the database of
// time zones, and UTC for a rule that is wrong or that has an offset past the 24 hours of POSIX.
func posixZone(rule string) *time.Location {
	if !posixOffsetsFit(rule) {
		return time.UTC
	}
	const header, version, unused = "TZif", '2', 15
	// No transitions and one type of UTC, for the data of the first version and of the second.
	counts := []uint32{0, 0, 0, 0, 1, 1}
	var data []byte
	for range 2 {
		data = append(append(data, header...), version)
		data = append(data, make([]byte, unused)...)
		for _, count := range counts {
			data = binary.BigEndian.AppendUint32(data, count)
		}
		data = append(data, make([]byte, utcTypeSize)...)
	}
	data = append(append(append(data, '\n'), rule...), '\n')
	location, err := time.LoadLocationFromTZData("", data)
	if err != nil {
		return time.UTC
	}
	return location
}

// utcTypeSize is the size of a type of time with its abbreviation, both zero.
const utcTypeSize = 6 + 1

// posixOffsetsFit reports whether the offsets of the standard time and the daylight time of a rule stay within a day.
func posixOffsetsFit(rule string) bool {
	rest := rule
	for range 2 {
		rest = afterPOSIXName(rest)
		if rest == "" || rest[0] == ',' {
			return true
		}
		var fits bool
		if rest, fits = afterPOSIXOffset(rest); !fits {
			return false
		}
	}
	return true
}

// afterPOSIXName returns the text after a name of a zone, which is letters or any text in angle brackets.
func afterPOSIXName(text string) string {
	if strings.HasPrefix(text, "<") {
		if _, rest, ok := strings.Cut(text, ">"); ok {
			return rest
		}
		return ""
	}
	return strings.TrimLeft(text, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz")
}

// afterPOSIXOffset returns the text after an offset of hours with optional minutes and seconds, and whether the offset
// is at most a day.
func afterPOSIXOffset(text string) (string, bool) {
	const decimal = 10
	rest := strings.TrimLeft(text, "+-")
	seconds := 0
	for _, unit := range [...]int{secondsPerHour, secondsPerMinute, 1} {
		digits := len(rest) - len(strings.TrimLeft(rest, "0123456789"))
		if digits == 0 || digits > twoDigits {
			return rest, digits == 0 && unit != secondsPerHour
		}
		n := 0
		for _, c := range rest[:digits] {
			n = n*decimal + int(c-'0')
		}
		seconds += n * unit
		rest = rest[digits:]
		if !strings.HasPrefix(rest, ":") {
			break
		}
		rest = rest[1:]
	}
	return rest, seconds <= hoursPerDay*secondsPerHour
}
