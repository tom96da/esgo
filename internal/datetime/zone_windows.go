// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package datetime

import (
	"slices"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // Windows has no database of time zones.
	"unsafe"
)

// windowsZone is the zone of CLDR that stands for a time zone of Windows.
type windowsZone struct {
	name, zone string
}

// dynamicTimeZoneInformation is DYNAMIC_TIME_ZONE_INFORMATION.
type dynamicTimeZoneInformation struct {
	Bias                        int32
	StandardName                [32]uint16
	StandardDate                syscall.Systemtime
	StandardBias                int32
	DaylightName                [32]uint16
	DaylightDate                syscall.Systemtime
	DaylightBias                int32
	TimeZoneKeyName             [128]uint16
	DynamicDaylightTimeDisabled uint8
}

const timeZoneIDInvalid = 0xFFFFFFFF

// loadSystemTimeZone returns the time zone of Windows from the database of time zones, with its identifier, and no
// time zone when it finds none to load.
func loadSystemTimeZone() (*time.Location, string) {
	info, ok := timeZoneInformation()
	if !ok {
		return nil, ""
	}
	id := zoneIDOf(info)
	// Go's own local time zone keeps to the setting that turns daylight time off.
	if id == "" || info.DynamicDaylightTimeDisabled != 0 {
		return nil, id
	}
	location, err := time.LoadLocation(id)
	if err != nil {
		return nil, id
	}
	return location, id
}

// timeZoneInformation returns the time zone of Windows, and false when the system gives none.
func timeZoneInformation() (dynamicTimeZoneInformation, bool) {
	var info dynamicTimeZoneInformation
	proc := syscall.NewLazyDLL("kernel32.dll").NewProc("GetDynamicTimeZoneInformation")
	if proc.Find() != nil {
		return info, false
	}
	//nolint:gosec // the system call fills the structure that the pointer points to
	result, _, _ := proc.Call(uintptr(unsafe.Pointer(&info)))
	return info, uint32(result) != timeZoneIDInvalid //nolint:gosec // the call returns a DWORD in the low 32 bits
}

// zoneIDOf returns the identifier of the zone that stands for a time zone of Windows, whose name in the registry does
// not change with the language of the system.
func zoneIDOf(info dynamicTimeZoneInformation) string {
	name := syscall.UTF16ToString(info.TimeZoneKeyName[:])
	i, found := slices.BinarySearchFunc(windowsZones[:], name, func(z windowsZone, name string) int {
		return strings.Compare(z.name, name)
	})
	if !found {
		return ""
	}
	return windowsZones[i].zone
}
