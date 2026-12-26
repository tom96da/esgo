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

// UnhandledRejectionError is a rejected promise that had no handler after a microtask checkpoint.
type UnhandledRejectionError struct {
	Promise *es.Object
	Reason  value.Value
}

func (*UnhandledRejectionError) Error() string { return "unhandled promise rejection" }

// Loop is the event loop of one agent. Only Post, Terminate, Ref and Unref may be called from other goroutines.
type Loop struct {
	agent *es.Agent
	state exec.State

	mu    sync.Mutex
	inbox []es.Job
	wake  chan struct{} // Holds one signal at most, so a post never blocks.
	refs  atomic.Int64

	timers   timerHeap
	timerIDs map[int]*timer
	lastID   int
	// The time of the timers that the current pass runs, and zero between passes. A timer set during a pass waits
	// for the next one, so a timer that sets itself again cannot starve posted tasks.
	passNow time.Time

	rejected []*es.Object // The promises rejected since the last checkpoint, in order.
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

// Terminate stops the agent at a safepoint soon after and in every later run, and wakes the loop if it waits.
func (l *Loop) Terminate() { l.agent.Interrupt() }

// Run runs the loop on the calling goroutine until no task, timer or host reference remains. It returns the first
// unhandled rejection, and the cause of the end of ctx or of an interrupt when one comes first. A throw passes through.
func (l *Loop) Run(ctx context.Context) error {
	l.agent.RejectionTracker = l.hostPromiseRejectionTracker
	ctx, restore := l.agent.WithContext(ctx)
	defer restore()
	var rejected error
	l.agent.CatchTerminate(func() { rejected = l.drive() })
	// The context decides the end, also when the tasks returned.
	if ctx.Err() == nil {
		return rejected
	}
	err, cause := ctx.Err(), context.Cause(ctx)
	if errors.Is(err, cause) {
		return fmt.Errorf("the loop stopped: %w", err)
	}
	return fmt.Errorf("the loop stopped: %w: %w", err, cause)
}

func (l *Loop) drive() error {
	for {
		// Lets a task that runs only Go code be terminated between tasks.
		l.agent.Safepoint()
		if task, ok := l.next(); ok {
			if err := l.runTask(task); err != nil {
				return err
			}
			continue
		}
		if l.idle() {
			return nil
		}
		l.wait()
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
	a := l.agent
	task(a)
	if thrown := a.RunMicrotasks(); thrown != nil {
		a.Throw(thrown.Value)
	}
	rejected := l.rejected
	l.rejected = nil // Keeps the promises of this task, and what their reasons reach, from staying alive.
	for _, p := range rejected {
		if !es.PromiseIsHandled(p) {
			_, reason := es.PromiseStateOf(p)
			return &UnhandledRejectionError{Promise: p, Reason: reason}
		}
	}
	return nil
}

// hostPromiseRejectionTracker is the rejection tracker of the agent.
func (l *Loop) hostPromiseRejectionTracker(_ *es.Agent, promise *es.Object, operation es.RejectionOperation) {
	if operation == es.RejectionReject { // Avoids searching the list on a handle, which [[PromiseIsHandled]] marks.
		l.rejected = append(l.rejected, promise)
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

// wait blocks until a post or an Unref signals, the next timer is due, or the context that the agent runs under ends.
func (l *Loop) wait() {
	var due <-chan time.Time
	if t := l.timers.first(); t != nil {
		timer := time.NewTimer(time.Until(t.at))
		defer timer.Stop()
		due = timer.C
	}
	select {
	case <-l.wake:
	case <-due:
	case <-l.agent.Context().Done():
	}
}
