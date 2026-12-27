// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package system

import "syscall"

// Go's heap takes the addresses of whole arenas of this size on Windows.
const heapArenaBytes = 4 << 20

// takenMemory returns the memory that Go has committed, and false when Go does not tell it. It leaves out the pages
// that Go gave back. Go commits them again before it uses them.
func takenMemory() (float64, bool) {
	total, totalKnown := readMetric(metricTotal)
	released, releasedKnown := readMetric(metricReleased)
	return total - released, totalKnown && releasedKnown
}

//nolint:gochecknoglobals // the functions of the system are looked up once
var (
	kernel32     = syscall.NewLazyDLL("kernel32.dll")
	virtualAlloc = kernel32.NewProc("VirtualAlloc")
	virtualFree  = kernel32.NewProc("VirtualFree")
)

// mappable reports whether the system has size addresses to give, with memory behind them when memory is set.
func mappable(size int, memory bool) bool {
	const (
		memCommit, memReserve, memRelease = 0x1000, 0x2000, 0x8000
		pageNoAccess, pageReadWrite       = 0x01, 0x04
	)
	if virtualAlloc.Find() != nil || virtualFree.Find() != nil {
		const addresses = 1 << 47
		return size < addresses // Without the calls only the addresses of a process are known.
	}
	kind, protection := uintptr(memReserve), uintptr(pageNoAccess)
	if memory {
		kind, protection = memReserve|memCommit, pageReadWrite
	}
	address, _, _ := virtualAlloc.Call(0, uintptr(size), kind, protection)
	if address == 0 {
		return false
	}
	freed, _, _ := virtualFree.Call(address, 0, memRelease)
	return freed != 0
}
