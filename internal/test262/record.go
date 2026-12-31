// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package test262

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"
)

const cacheDirPerm = 0o755

// result is the outcome of a case, as the record of results holds it.
type result struct {
	Path       string    `json:"path"`
	Mode       Mode      `json:"mode"`
	Status     Status    `json:"status"`
	Message    string    `json:"message,omitempty"` // Why the case failed or was skipped.
	Detail     string    `json:"detail,omitempty"`  // More on a failure, which may differ from run to run.
	MS         float64   `json:"ms,omitempty"`      // The time the case took, in milliseconds.
	Memory     uint64    `json:"memory,omitempty"`  // What the worker process held after the case, in bytes.
	expected   []Status  // The outcomes that the baseline expects, or nil when it expects a pass.
	unexpected bool      // Whether the outcome is not one that the baseline expects.
	testCase   *testCase // Nil for a result that was read from a record.
	stages     stages
}

// took records how long a case took, with the stages that the worker told.
func (r *result) took(elapsed time.Duration, told stages) {
	r.MS = milliseconds(elapsed.Round(time.Microsecond))
	r.stages.take(told, elapsed)
}

func (r *result) id() caseID { return caseID{path: r.Path, mode: r.Mode} }

func milliseconds(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }

// record holds results by their cases, as the record of results that a run writes.
type record map[caseID]*result

// readRecord names the file in its error by role.
func readRecord(file, role string) (record, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", role, err)
	}
	rec := record{}
	n := 0
	for line := range bytes.Lines(data) {
		n++
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		r := &result{}
		if err := json.Unmarshal(line, r); err != nil {
			return nil, fmt.Errorf("read %s: %s:%d: %w", role, file, n, err)
		}
		rec[r.id()] = r
	}
	return rec, nil
}

func (rec record) add(results []*result) {
	for _, r := range results {
		rec[r.id()] = r
	}
}

// write names the file in its error by role.
func (rec record) write(file, role string) error {
	results := make([]*result, 0, len(rec))
	for _, r := range rec {
		results = append(results, r)
	}
	sortResults(results)
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	for _, r := range results {
		if err := enc.Encode(r); err != nil {
			return fmt.Errorf("write %s: %w", role, err)
		}
	}
	return writeFile(file, b.String(), role)
}

func sortResults(results []*result) {
	slices.SortFunc(results, func(a, b *result) int { return a.id().compare(b.id()) })
}

// readCache reads the cache of the last runs. A cache that does not exist reads as empty.
func readCache(file string) (record, error) {
	rec, err := readRecord(file, "the cache")
	if errors.Is(err, fs.ErrNotExist) {
		return record{}, nil
	}
	return rec, err
}

// writeCache merges the results of a run into the cache, where the cases that did not run keep their results.
func writeCache(file string, cache record, results []*result) error {
	cache.add(results)
	if err := os.MkdirAll(filepath.Dir(file), cacheDirPerm); err != nil {
		return fmt.Errorf("write the cache: %w", err)
	}
	return cache.write(file, "the cache")
}

// change is a case whose status or message differs from an earlier record. Before is nil for a case that the earlier
// record does not hold.
type change struct {
	before *result
	after  *result
}

// compare returns the cases whose status or message differs from an earlier record, in the order of results.
func compare(earlier record, results []*result) []change {
	var changes []change
	for _, r := range results {
		before := earlier[r.id()]
		if before == nil || before.Status != r.Status || before.Message != r.Message {
			changes = append(changes, change{before: before, after: r})
		}
	}
	return changes
}
