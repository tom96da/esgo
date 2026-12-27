// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

//go:build !(darwin || dragonfly || freebsd || linux || netbsd || openbsd || windows)

package system

import "runtime"

// Go's heap takes the addresses of whole arenas of this size on these systems.
const heapArenaBytes = 64 << 20

// takenMemory returns all the memory that Go has mapped, and false when Go does not tell it. Pages that Go gave back
// stay mapped and keep their addresses and their commitment.
func takenMemory() (float64, bool) { return readMetric(metricTotal) }

// mappable knows only how many addresses a process can have. An allocation for which the memory is missing ends the
// process.
func mappable(size int, _ bool) bool {
	const addresses, addressesOnWasm = 1 << 47, 1 << 32
	if runtime.GOARCH == "wasm" {
		return size < addressesOnWasm
	}
	return size < addresses
}
