// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package test262

import (
	"fmt"
	"os"
	"path/filepath"
)

const filePerm = 0o644

// writeFile replaces a file with text, so that a reader never sees it half written.
func writeFile(file, text string) error {
	tmp, err := os.CreateTemp(filepath.Dir(file), filepath.Base(file)+".*")
	if err != nil {
		return fmt.Errorf("writing %s: %w", file, err)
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
		return fmt.Errorf("writing %s: %w", file, err)
	}
	return nil
}
