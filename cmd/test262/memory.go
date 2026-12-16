// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package main

import (
	"errors"
	"fmt"
	"os"
	"path"
	"strconv"
	"strings"
)

var (
	errNotSize       = errors.New("not a size")
	errNoTotalMemory = errors.New("the total memory is not known")
)

// The units of size.
const (
	kilo = 1e3
	mega = 1e6
	giga = 1e9
	kibi = 1 << 10
	mebi = 1 << 20
	gibi = 1 << 30
)

// unitScale returns the bytes in a unit of size.
func unitScale(unit string) (float64, bool) {
	switch unit {
	case "k", "kb":
		return kilo, true
	case "kib":
		return kibi, true
	case "m", "mb":
		return mega, true
	case "mib":
		return mebi, true
	case "g", "gb":
		return giga, true
	case "gib":
		return gibi, true
	}
	return 0, false
}

const percent = 100

// parseSize reads a size. A number with a unit such as MiB or GB is that many bytes, a percentage or a number up to 1
// without a unit is that share of the total memory, and a larger number without a unit is bytes.
func parseSize(s string) (uint64, error) {
	i := strings.LastIndexAny(s, "0123456789.") + 1
	number, err := strconv.ParseFloat(s[:i], 64)
	if err != nil || number <= 0 {
		return 0, fmt.Errorf("%w: %q", errNotSize, s)
	}
	var share float64
	switch unit := strings.ToLower(s[i:]); {
	case unit == "%":
		share = number / percent
	case unit == "" && number <= 1:
		share = number
	case unit == "":
		return uint64(number), nil
	default:
		scale, ok := unitScale(unit)
		if !ok {
			return 0, fmt.Errorf("%w: %q", errNotSize, s)
		}
		return uint64(number * scale), nil
	}
	total := totalMemory()
	if total == 0 {
		return 0, errNoTotalMemory
	}
	return uint64(share * float64(total)), nil
}

// totalMemory returns the memory that the runner may use, which is the memory limit of its cgroup or else the total
// physical memory. It returns 0 when neither is known.
func totalMemory() uint64 {
	if limit := cgroupMemoryLimit(); limit > 0 {
		return limit
	}
	return physicalMemory()
}

// The files that hold the memory limit of a cgroup, in version 2 and in version 1, under its directory.
const (
	cgroupRoot   = "/sys/fs/cgroup"
	cgroup2Limit = "memory.max"
	cgroup1Limit = "memory/memory.limit_in_bytes"
)

// cgroup1NoLimit lies above any real memory limit and below the value near 2^63 that cgroup version 1 reports for a
// cgroup without one, so a limit from it on means none.
const cgroup1NoLimit = 1 << 62

// cgroupFields is the number of fields of a line of /proc/self/cgroup, which are the hierarchy, the controllers and
// the path.
const cgroupFields = 3

// cgroupMemoryLimit reads the memory limit of the process's cgroup on Linux, and returns 0 when there is none.
func cgroupMemoryLimit() uint64 {
	b, err := os.ReadFile("/proc/self/cgroup")
	if err != nil {
		return 0
	}
	for line := range strings.Lines(string(b)) {
		fields := strings.SplitN(strings.TrimSpace(line), ":", cgroupFields)
		if len(fields) != cgroupFields {
			continue
		}
		var file string
		switch {
		case fields[0] == "0" && fields[1] == "":
			file = path.Join(fields[2], cgroup2Limit)
		case strings.Contains(","+fields[1]+",", ",memory,"):
			file = cgroup1Limit
		default:
			continue
		}
		limit, err := readNumber(file)
		if err == nil && limit < cgroup1NoLimit {
			return limit
		}
	}
	return 0
}

// readNumber reads a number from a file of the cgroup file system, through a root that keeps the path from leaving it.
func readNumber(file string) (uint64, error) {
	root, err := os.OpenRoot(cgroupRoot)
	if err != nil {
		return 0, fmt.Errorf("reading %s: %w", file, err)
	}
	defer root.Close()
	b, err := root.ReadFile(strings.TrimPrefix(file, "/"))
	if err != nil {
		return 0, fmt.Errorf("reading %s: %w", file, err)
	}
	n, err := strconv.ParseUint(strings.TrimSpace(string(b)), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("reading %s: %w", file, err)
	}
	return n, nil
}

// physicalMemory reads the total physical memory on Linux, and returns 0 elsewhere.
func physicalMemory() uint64 {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0
	}
	for line := range strings.Lines(string(data)) {
		if rest, ok := strings.CutPrefix(strings.TrimSuffix(line, "\n"), "MemTotal:"); ok {
			kib, _ := strings.CutSuffix(strings.TrimSpace(rest), " kB")
			n, err := strconv.ParseUint(kib, 10, 64)
			if err != nil {
				return 0
			}
			return n * kibi
		}
	}
	return 0
}
