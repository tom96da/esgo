// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package test262

import (
	"context"
	"fmt"
	"time"

	"github.com/tom96da/esgo/internal/feature"
)

// goroutinePool runs cases on goroutines of the runner's own process. A case that times out cannot be stopped and
// is left running, a Go fatal error ends the whole run, and the memory of one case cannot be told apart.
type goroutinePool struct {
	engine   Engine
	root     string
	features feature.Set
	workers  int
	timeout  time.Duration // 0 for none.
}

func (p *goroutinePool) run(ctx context.Context, cases []*testCase, events chan<- event) {
	runWorkers(p.workers, cases, events, func(plan *schedule) { p.work(ctx, plan, events) })
}

func (p *goroutinePool) work(ctx context.Context, plan *schedule, events chan<- event) {
	w := newWorker(p.engine, p.root, p.features)
	for c := range plan.worker(ctx) {
		events <- event{testCase: c}
		began := time.Now()
		done := make(chan response, 1)
		go func(w *worker) {
			var resp response
			w.run(&request{Path: c.path, Mode: c.mode}, &resp)
			done <- resp
		}(w)
		r := c.result()
		expired, stopTimer := timeoutAfter(p.timeout)
		select {
		case resp := <-done:
			r.Status, r.Message, r.Detail, r.stages = resp.Status, resp.Message, resp.Detail, resp.stages
		case <-expired:
			r.Status, r.Message = Timeout, fmt.Sprintf("no result within %v", p.timeout)
			// The case left running keeps the worker's state.
			w = newWorker(p.engine, p.root, p.features)
		case <-ctx.Done():
			stopTimer()
			return
		}
		stopTimer()
		r.took(time.Since(began), r.stages)
		events <- event{testCase: c, result: r}
	}
}
