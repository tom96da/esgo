// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

//go:build !(darwin || dragonfly || freebsd || linux || netbsd || openbsd || windows)

package es

import "runtime"

// mappable knows only how many addresses a process can have. An allocation for which the memory is missing ends the
// process.
func mappable(size int, _ bool) bool {
	const addresses, addressesOnWasm = 1 << 47, 1 << 32
	if runtime.GOARCH == "wasm" {
		return size < addressesOnWasm
	}
	return size < addresses
}
