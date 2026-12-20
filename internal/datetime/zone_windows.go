// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package datetime

import (
	"slices"
	"strings"
	"syscall"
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

// systemTimeZoneIdentifier returns the identifier of the zone of the time zone of Windows.
func systemTimeZoneIdentifier() string {
	info, ok := timeZoneInformation()
	if !ok {
		return ""
	}
	return zoneIDOf(info)
}

// timeZoneInformation returns the time zone of Windows, and false when the system gives none.
func timeZoneInformation() (dynamicTimeZoneInformation, bool) {
	var info dynamicTimeZoneInformation
	proc := syscall.NewLazyDLL("kernel32.dll").NewProc("GetDynamicTimeZoneInformation")
	//nolint:gosec // the system call fills the structure that the pointer points to
	result, _, _ := proc.Call(uintptr(unsafe.Pointer(&info)))
	return info, result != timeZoneIDInvalid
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
