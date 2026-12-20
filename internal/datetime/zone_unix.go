// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

//go:build unix

package datetime

import (
	"os"
	"strings"
)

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
