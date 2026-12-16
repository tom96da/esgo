// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

//go:build linux || darwin

package test262

import (
	"io"
	"os"
	"syscall"
	"unsafe"
)

// terminalSize returns the lines and the columns of the terminal that out is.
func terminalSize(out io.Writer) (int, int) {
	f, ok := out.(*os.File)
	if !ok {
		return unknownHeight, unknownWidth
	}
	var size struct{ rows, columns, width, height uint16 }
	//nolint:gosec // the system call fills in the structure
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), syscall.TIOCGWINSZ, uintptr(unsafe.Pointer(&size)))
	if errno != 0 || size.rows == 0 || size.columns == 0 {
		return unknownHeight, unknownWidth
	}
	return int(size.rows), int(size.columns)
}
