// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package test262

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/tom96da/esgo/internal/feature"
)

var (
	// ErrNoCheckout reports a Test262 checkout without a test directory.
	ErrNoCheckout = errors.New("no Test262 checkout with a test directory")
	// ErrNoWorkerCommand reports a process pool without a command that starts its workers.
	ErrNoWorkerCommand = errors.New("no command that starts a worker")
)

type Outcome int

const (
	Expected    Outcome = iota // Every case ended as the baseline expects, or the baseline was rewritten.
	Unexpected                 // A case did not end as the baseline expects.
	NoTests                    // No test file matched the patterns.
	Interrupted                // The context ended the run.
)

// Run selects the cases, runs them in a pool of workers and reports them, until ctx ends. It returns an error when
// the run cannot go on, with Interrupted when ctx ended it, and how the run ended otherwise.
func Run(ctx context.Context, engine Engine, opts *Options) (Outcome, error) {
	began := time.Now()
	run, err := newRunSetup(opts)
	if err != nil {
		return Unexpected, err
	}
	planned, err := plan(ctx, engine, run)
	if err != nil {
		if errors.Is(err, context.Cause(ctx)) {
			return Interrupted, err
		}
		return Unexpected, err
	}
	if len(planned.cases) == 0 {
		return NoTests, nil
	}
	input, err := readInputs(run)
	if err != nil {
		return Unexpected, err
	}
	p, err := newPool(engine, run)
	if err != nil {
		return Unexpected, err
	}
	rep := newReporter(run.Options, len(planned.groups) > 0)
	order(planned.cases, input.cache)
	rep.start(began, planned.cases)
	results, stopped := runCases(ctx, run, p, planned.cases, input.known, rep)
	sortResults(results)
	s := &summary{cases: planned.cases, results: results, began: began, elapsed: time.Since(began), stopped: stopped}
	if len(planned.groups) > 0 {
		s.groups = append([]string{standardGroup}, planned.groups...)
	}
	if input.earlier != nil {
		s.compared, s.changes = run.Compare, compare(input.earlier, s.results)
	}
	// Written before the report, whose reader may close it early. What failed is told after the report.
	err, warning := input.write(run, s)
	err = errors.Join(rep.finish(s), err)
	if warning != nil {
		run.warn(warning)
	}
	if err != nil {
		if s.stopped == interrupted {
			return Interrupted, err
		}
		return Unexpected, err
	}
	return s.outcome(), nil
}

// runSetup is the options of a run with the Test262 checkout as an absolute path and the proposals as flags.
type runSetup struct {
	*Options

	features feature.Set
}

func newRunSetup(opts *Options) (*runSetup, error) {
	root, err := filepath.Abs(opts.Root)
	if err != nil {
		return nil, fmt.Errorf("find the Test262 checkout: %w", err)
	}
	if info, err := os.Stat(filepath.Join(root, "test")); err != nil || !info.IsDir() {
		return nil, fmt.Errorf("%w: %s", ErrNoCheckout, root)
	}
	features, err := feature.Parse(strings.Join(opts.Features, ","))
	if err != nil {
		return nil, fmt.Errorf("parse the proposals: %w", err)
	}
	copied := *opts
	copied.Root = root
	if copied.MaxWorkers == 0 {
		copied.MaxWorkers = runtime.GOMAXPROCS(0)
	}
	if copied.Stdout == nil {
		copied.Stdout = io.Discard
	}
	if copied.Stderr == nil {
		copied.Stderr = io.Discard
	}
	return &runSetup{Options: &copied, features: features}, nil
}

func (run *runSetup) warn(err error) {
	if run.Warn != nil {
		run.Warn(err)
	}
}

type planned struct {
	// The cases of the selected test files, in the order of their paths.
	cases []*testCase
	// The enabled proposals by their group names, in the order of Test262's features.txt.
	groups []string
}

func plan(ctx context.Context, engine Engine, run *runSetup) (*planned, error) {
	sel, err := newSelection(run.Patterns)
	if err != nil {
		return nil, err
	}
	paths, err := findTests(run.Root, sel)
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return &planned{}, nil
	}
	cat, err := readCatalog(run.Root)
	if err != nil {
		return nil, err
	}
	cases, err := planCases(ctx, run.Root, paths, run.features, cat, engine)
	if err != nil {
		return nil, err
	}
	return &planned{cases: cases, groups: cat.proposalGroups(run.features)}, nil
}

type inputs struct {
	known   *baseline
	cache   record // The record of the last runs, which orders the cases.
	earlier record // The record to compare with, or nil.
}

func readInputs(run *runSetup) (*inputs, error) {
	input := &inputs{known: newBaseline(), cache: record{}}
	var err error
	if run.Baseline != "" {
		if input.known, err = readBaseline(run.Baseline, run.UpdateBaseline); err != nil {
			return nil, err
		}
	}
	if run.Compare != "" {
		if input.earlier, err = readRecord(run.Compare, "the record"); err != nil {
			return nil, err
		}
	}
	if run.CacheFile != "" {
		if input.cache, err = readCache(run.CacheFile); err != nil {
			input.cache = record{}
			run.warn(err)
		}
	}
	return input, nil
}

// write writes what the options ask for, and merges the results into the cache. The cache only speeds up later runs,
// so a failure to write it is the second value, a warning.
func (input *inputs) write(run *runSetup, s *summary) (error, error) {
	var err, warning error
	if run.OutputFile != "" {
		rec := record{}
		rec.add(s.results)
		err = rec.write(run.OutputFile, "the record")
	}
	if run.CacheFile != "" {
		warning = writeCache(run.CacheFile, input.cache, s.results)
	}
	if run.UpdateBaseline && s.stopped != interrupted {
		err = errors.Join(err, input.known.update(run.Baseline, s.results))
	}
	return err, warning
}

func newPool(engine Engine, run *runSetup) (pool, error) {
	if run.Pool == PoolGoroutine {
		return &goroutinePool{
			engine: engine, root: run.Root, features: run.features, workers: run.MaxWorkers, timeout: run.Timeout,
		}, nil
	}
	if len(run.WorkerCommand) == 0 {
		return nil, ErrNoWorkerCommand
	}
	return &processPool{
		command: run.WorkerCommand, env: run.WorkerEnv, config: run.workerConfig(),
		workers: run.MaxWorkers, timeout: run.Timeout, workerLimit: run.WorkerMemoryLimit, memoryLimit: run.MemoryLimit,
	}, nil
}

// workerConfig is what every worker of the run needs before its first case.
func (run *runSetup) workerConfig() *workerConfig {
	return &workerConfig{Root: run.Root, Features: run.Features, MemoryLimit: run.MemoryLimit}
}

// interrupted is why a run stopped when its context ended.
const interrupted = "interrupted"

// runCases runs the cases that are not skipped and returns the results with the reason the run stopped early, if
// it did on the bail limit or the end of ctx.
func runCases(ctx context.Context, run *runSetup, p pool, cases []*testCase, known *baseline,
	rep *reporter,
) ([]*result, string) {
	running, cancel := context.WithCancel(ctx)
	defer cancel()
	results := make([]*result, 0, len(cases))
	var runnable []*testCase
	for _, c := range cases {
		if c.skipReason == "" {
			runnable = append(runnable, c)
			continue
		}
		r := c.result()
		r.Status, r.Message = Skip, c.skipReason
		results = append(results, r)
		rep.report(r)
	}
	events := make(chan event)
	go p.run(running, runnable, events)
	stopped, failures := "", 0
	for e := range rep.follow(events) {
		r := e.result
		if !run.UpdateBaseline { // Every outcome is what the new baseline expects.
			known.judge(r)
		}
		results = append(results, r)
		rep.report(r)
		if r.unexpected {
			failures++
		}
		if run.Bail > 0 && failures >= run.Bail && stopped == "" {
			stopped = fmt.Sprintf("at the bail limit of %d", run.Bail)
			cancel()
		}
	}
	if ctx.Err() != nil {
		stopped = interrupted
	}
	return results, stopped
}

func (s *summary) outcome() Outcome {
	switch {
	case s.stopped == interrupted:
		return Interrupted
	case slices.ContainsFunc(s.results, func(r *result) bool { return r.unexpected }):
		return Unexpected
	}
	return Expected
}
