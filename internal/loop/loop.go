// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

// Package loop runs one agent on one goroutine with its tasks, timers and host references.
package loop

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/exec"
	"github.com/tom96da/esgo/internal/value"
)

// ErrTerminated is what Run returns when the agent was terminated.
var ErrTerminated = errors.New("esgo: the agent was terminated")

// UncaughtError is an exception that no code caught.
type UncaughtError struct {
	Value value.Value
}

func (*UncaughtError) Error() string { return "esgo: uncaught exception" }

// UnhandledRejectionError is a rejected promise that had no handler after a microtask checkpoint.
type UnhandledRejectionError struct {
	Promise *es.Object
	Reason  value.Value
}

func (*UnhandledRejectionError) Error() string { return "esgo: unhandled promise rejection" }

// Loop is the event loop of one agent. Only Post, Terminate, Ref and Unref may be called from other goroutines.
type Loop struct {
	agent *es.Agent
	state exec.State

	mu    sync.Mutex
	inbox []es.Job
	wake  chan struct{} // Holds one signal at most, so a post never blocks.
	refs  atomic.Int64
	runs  atomic.Uint64 // Counts the calls of Run, so that the end of a context stops only its own run.

	timers   timerHeap
	timerIDs map[int]*timer
	lastID   int
	// The time of the timers that the current pass runs, and zero between passes. A timer set during a pass waits
	// for the next one, so a timer that sets itself again cannot starve posted tasks.
	passNow time.Time

	rejected []*es.Object // The rejected promises without a handler since the last checkpoint, in order.
}

// New returns a loop with a new agent, which the caller gives a realm before Run.
func New() *Loop {
	return &Loop{agent: es.NewAgent(), wake: make(chan struct{}, 1), timerIDs: map[int]*timer{}}
}

func (l *Loop) Agent() *es.Agent   { return l.agent }
func (l *Loop) State() *exec.State { return &l.state }

// Post adds a macrotask.
func (l *Loop) Post(task es.Job) {
	l.mu.Lock()
	l.inbox = append(l.inbox, task)
	l.mu.Unlock()
	l.signal()
}

// Ref keeps the loop running until the matching Unref, for a host operation that will post later.
func (l *Loop) Ref() { l.refs.Add(1) }

// Unref ends what Ref began and wakes the loop to check whether it can end.
func (l *Loop) Unref() {
	l.refs.Add(-1)
	l.signal()
}

// Terminate stops the agent at its next safepoint, and wakes the loop if it waits.
func (l *Loop) Terminate() {
	l.agent.Interrupt()
	l.signal()
}

// Run runs the loop on the calling goroutine until no task, timer or host reference remains. It returns the first
// uncaught exception or unhandled rejection, ErrTerminated when the agent was terminated, and the context's error
// when ctx ends first.
func (l *Loop) Run(ctx context.Context) error {
	l.agent.RejectionTracker = l.track
	run := l.runs.Add(1)
	stop := context.AfterFunc(ctx, func() { l.terminateRun(run) })
	defer stop()
	var err error
	if l.agent.CatchTerminate(func() { err = l.drive(ctx) }) {
		if ctx.Err() != nil {
			return fmt.Errorf("esgo: the loop stopped: %w", ctx.Err())
		}
		return ErrTerminated
	}
	return err
}

// terminateRun stops the agent at its next safepoint if Run has not been called again since the run numbered run.
func (l *Loop) terminateRun(run uint64) {
	l.agent.RequestSafepoint(func(c *es.Agent) {
		if l.runs.Load() == run {
			c.Terminate()
		}
	})
	l.signal()
}

func (l *Loop) drive(ctx context.Context) error {
	for {
		// Lets a task that runs only Go code be terminated between tasks.
		if thrown := l.agent.Catch(l.agent.Safepoint); thrown != nil {
			return &UncaughtError{Value: thrown.Value}
		}
		if task, ok := l.next(); ok {
			if err := l.runTask(task); err != nil {
				return err
			}
			continue
		}
		if l.idle() {
			return nil
		}
		if err := l.wait(ctx); err != nil {
			return err
		}
	}
}

func (l *Loop) signal() {
	select {
	case l.wake <- struct{}{}:
	default:
	}
}

// runTask runs one macrotask and the microtask checkpoint after it.
func (l *Loop) runTask(task es.Job) error {
	c := l.agent
	if thrown := c.Catch(func() { task(c) }); thrown != nil {
		return &UncaughtError{Value: thrown.Value}
	}
	if thrown := c.RunMicrotasks(); thrown != nil {
		return &UncaughtError{Value: thrown.Value}
	}
	if len(l.rejected) > 0 {
		p := l.rejected[0]
		_, reason := es.PromiseStateOf(p)
		return &UnhandledRejectionError{Promise: p, Reason: reason}
	}
	return nil
}

// track is the rejection tracker of the agent.
func (l *Loop) track(_ *es.Agent, promise *es.Object, operation es.RejectionOperation) {
	switch operation {
	case es.RejectionReject:
		l.rejected = append(l.rejected, promise)
	case es.RejectionHandle:
		for i, p := range l.rejected {
			if p == promise {
				l.rejected = append(l.rejected[:i], l.rejected[i+1:]...)
				break
			}
		}
	}
}

// next returns the next macrotask, the timers due at the time of the current pass before a posted task.
func (l *Loop) next() (es.Job, bool) {
	if l.passNow.IsZero() {
		l.passNow = time.Now()
	}
	if t := l.timers.due(l.passNow); t != nil {
		delete(l.timerIDs, t.id)
		return t.task, true
	}
	l.passNow = time.Time{}
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.inbox) == 0 {
		return nil, false
	}
	task := l.inbox[0]
	l.inbox[0] = nil
	l.inbox = l.inbox[1:]
	return task, true
}

func (l *Loop) idle() bool {
	l.mu.Lock()
	empty := len(l.inbox) == 0
	l.mu.Unlock()
	return empty && l.timers.Len() == 0 && l.refs.Load() <= 0
}

// wait blocks until a post, an Unref or Terminate signals, the next timer is due, or ctx ends.
func (l *Loop) wait(ctx context.Context) error {
	var due <-chan time.Time
	if t := l.timers.first(); t != nil {
		timer := time.NewTimer(time.Until(t.at))
		defer timer.Stop()
		due = timer.C
	}
	select {
	case <-l.wake:
	case <-due:
	case <-ctx.Done():
		return fmt.Errorf("esgo: the loop stopped: %w", ctx.Err())
	}
	return nil
}
