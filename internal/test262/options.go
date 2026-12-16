// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package test262

import (
	"io"
	"time"
)

// Options configure a run. A memory limit of 0 is none.
type Options struct {
	Root              string   // The Test262 checkout, which holds test/ and harness/.
	Patterns          []string // The patterns that select the test files by their paths. One after "!" excludes.
	Features          []string // The Test262 names of the proposals to enable, each alone or in a list with commas.
	Pool              Pool
	MaxWorkers        int           // 0 for as many as Go runs threads at once.
	Timeout           time.Duration // How long a case may run before it counts as a timeout, and 0 for no limit.
	WorkerMemoryLimit uint64        // The memory after a case from which a worker process is replaced.
	MemoryLimit       uint64        // The memory at which a worker process is stopped during a case.
	Bail              int           // The unexpected cases after which the run stops, and 0 for none.
	Baseline          string        // The file of the cases not expected to pass, or "" for none.
	UpdateBaseline    bool          // Rewrite the baseline from the run instead of judging against it.
	OutputFile        string        // Where the record of results goes, or "" for nowhere.
	Compare           string        // The record of an earlier run to compare with, or "".
	CacheFile         string        // The record of the last runs that orders the cases, or "" for none.
	Reporter          Reporter
	Color             Color
	NoProgress        bool        // For a terminal that cannot move its cursor.
	Stdout            io.Writer   // The reports.
	Stderr            io.Writer   // The progress.
	Warn              func(error) // Receives the problems that do not stop the run, and may be nil.
	// WorkerCommand is the program and the arguments that start a worker process of the process pool, which serves
	// the driver on its standard input and output.
	WorkerCommand []string
	WorkerEnv     []string // Added to the environment of a worker process.
}

// Pool is where the cases run.
type Pool int

const (
	PoolProcess   Pool = iota // In worker processes, each running one case at a time.
	PoolGoroutine             // On goroutines of the runner's own process.
)

// Reporter is the form of the report.
type Reporter int

const (
	ReporterDefault Reporter = iota // A line for each folder of tests, the cases of those that failed and a summary.
	ReporterJSON                    // The whole run as one JSON value at its end.
)

// Color is whether the report is colored.
type Color int

const (
	ColorAuto Color = iota // On a terminal only.
	ColorOn                // Always.
	ColorOff               // Never.
)
