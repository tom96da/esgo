// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package test262

import (
	"fmt"
	"os"
	"path/filepath"
)

const filePerm = 0o644

// writeFile replaces a file with text in one step. A reader never sees the file half written. It names the file in
// its error by role.
func writeFile(file, text, role string) error {
	tmp, err := os.CreateTemp(filepath.Dir(file), filepath.Base(file)+".*")
	if err != nil {
		return fmt.Errorf("write %s: %w", role, err)
	}
	// Removes nothing once the file is renamed.
	defer os.Remove(tmp.Name())
	err = tmp.Chmod(filePerm)
	if err == nil {
		_, err = tmp.WriteString(text)
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), file)
	}
	if err != nil {
		return fmt.Errorf("write %s: %w", role, err)
	}
	return nil
}
