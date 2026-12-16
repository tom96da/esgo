// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package test262

import (
	"io"
	"os"
)

// The size taken for a terminal that does not tell its own.
const (
	unknownHeight = 15
	unknownWidth  = 80
)

func isTerminal(out io.Writer) bool {
	f, ok := out.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}
