// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

//go:build !unix && !windows && !js

package datetime

import "time"

// loadSystemTimeZone returns no time zone and no identifier where Go has no name for the local time zone.
func loadSystemTimeZone() (*time.Location, string) { return nil, "" }
