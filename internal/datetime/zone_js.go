// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package datetime

import "syscall/js"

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
