// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package test262

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
)

const (
	percent    = 100
	leastShare = 0.5 // The percentage under which a stage is left out, as it would read as 0 %.
)

// stages are the parts of the time that a case takes.
type stages struct {
	Load  time.Duration `json:"load,omitempty"`  // Reading the test and its harness files.
	Setup time.Duration `json:"setup,omitempty"` // What the engine does before the test's own code.
	Tests time.Duration `json:"tests,omitempty"` // The test's own code.
	// Starting the worker and exchanging messages with it, which the driver tells from the time that is left.
	worker time.Duration
}

// take makes t the stages of a case that took elapsed in all. A case that gave no response spent it on the test.
func (t *stages) take(told stages, elapsed time.Duration) {
	*t = told
	rest := max(elapsed-t.Load-t.Setup-t.Tests, 0)
	if told == (stages{}) {
		t.Tests = rest
		return
	}
	t.worker = rest
}

// stageShares formats the share that each stage has of the time of all the cases, the largest first, or "" when no
// case took any. The shares are of the sum of the cases, which overlap, and not of the time that passed.
func stageShares(results []*result) string {
	type part struct {
		name string
		time time.Duration
	}
	parts := []part{{name: "tests"}, {name: "setup"}, {name: "worker"}, {name: "load"}}
	var sum time.Duration
	for _, r := range results {
		for i, t := range []time.Duration{r.stages.Tests, r.stages.Setup, r.stages.worker, r.stages.Load} {
			parts[i].time += t
			sum += t
		}
	}
	slices.SortStableFunc(parts, func(a, b part) int { return cmp.Compare(b.time, a.time) })
	var shares []string
	for _, s := range parts {
		if share := percent * float64(s.time) / float64(sum); share >= leastShare {
			shares = append(shares, fmt.Sprintf("%s %.0f%%", s.name, share))
		}
	}
	return strings.Join(shares, ", ")
}
