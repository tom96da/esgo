// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package datetime

import (
	"syscall/js"
	"time"
	_ "time/tzdata" // The host gives no database of time zones.
)

// loadSystemTimeZone returns the time zone that Intl of the host names, from the database of time zones, with its
// identifier, and no time zone when the host names none.
func loadSystemTimeZone() (*time.Location, string) {
	id := systemTimeZoneIdentifier()
	if id == "" {
		return nil, ""
	}
	location, err := time.LoadLocation(id)
	if err != nil {
		return nil, id
	}
	return location, id
}

// systemTimeZoneIdentifier returns the identifier that Intl of the host gives, and none when the host has no Intl or
// when it throws.
func systemTimeZoneIdentifier() string {
	id := ""
	func() {
		defer func() { _ = recover() }()
		format := js.Global().Get("Intl")
		if format.Type() != js.TypeObject {
			return
		}
		format = format.Get("DateTimeFormat")
		if format.Type() != js.TypeFunction {
			return
		}
		if name := format.New().Call("resolvedOptions").Get("timeZone"); name.Type() == js.TypeString {
			id = name.String()
		}
	}()
	return id
}
