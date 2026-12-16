// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

//go:build !linux && !darwin

package test262

import "io"

// terminalSize does not read the size of a terminal on this system.
func terminalSize(io.Writer) (int, int) { return unknownHeight, unknownWidth }
