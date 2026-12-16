// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package test262

import (
	"fmt"
	"runtime/metrics"
)

const mebi = 1 << 20

// formatSize formats a number of bytes in MiB.
func formatSize(n uint64) string { return fmt.Sprintf("%.0f MiB", float64(n)/mebi) }

// heldMemory returns the memory that the Go runtime of this process holds, which is what it mapped and has not
// returned to the system.
func heldMemory() uint64 {
	samples := []metrics.Sample{{Name: "/memory/classes/total:bytes"}, {Name: "/memory/classes/heap/released:bytes"}}
	metrics.Read(samples)
	return samples[0].Value.Uint64() - samples[1].Value.Uint64()
}
