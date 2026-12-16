// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package test262

import (
	"context"
	"sync"
	"time"
)

// pool runs cases and sends an event when one starts and when it ends, then closes events. When ctx ends, it stops,
// and the cases that were running do not end.
type pool interface {
	run(ctx context.Context, cases []*testCase, events chan<- event)
}

// event is the start of a case, or its end when it has a result.
type event struct {
	testCase *testCase
	result   *result
}

// runWorkers runs work in as many goroutines as there are workers, each with the same schedule of cases, and closes
// events when all have ended.
func runWorkers(workers int, cases []*testCase, events chan<- event, work func(plan *schedule)) {
	plan := newSchedule(cases)
	var running sync.WaitGroup
	for range min(workers, len(cases)) {
		running.Go(func() { work(plan) })
	}
	running.Wait()
	close(events)
}

// timeoutAfter returns a channel that tells the end of the timeout of a case, which never comes for a timeout of 0.
func timeoutAfter(timeout time.Duration) (<-chan time.Time, func()) {
	if timeout == 0 {
		return nil, func() {}
	}
	timer := time.NewTimer(timeout)
	return timer.C, func() { timer.Stop() }
}
