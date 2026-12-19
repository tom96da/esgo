// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package es

import "syscall"

// mappable reports whether the system has size addresses to give, with memory behind them when memory is set.
func mappable(size int, memory bool) bool {
	protection := syscall.PROT_NONE
	if memory {
		protection = syscall.PROT_READ | syscall.PROT_WRITE
	}
	b, err := syscall.Mmap(-1, 0, size, protection, syscall.MAP_ANON|syscall.MAP_PRIVATE)
	return err == nil && syscall.Munmap(b) == nil
}
