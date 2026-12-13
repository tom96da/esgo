// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import (
	"math"
	"sync/atomic"

	"github.com/tom96da/esgo/internal/value"
)

const (
	// DefaultDepthLimit is the call depth at which a call throws RangeError.
	DefaultDepthLimit = 10_000
	numberCacheBits   = 12
	numberCacheSize   = 1 << numberCacheBits
	fibonacciHash     = 0x9E37_79B9_7F4A_7C15
	float64Bits       = 64
)

// Job is a job of the microtask queue.
type Job func(c *Agent)

type numberEntry struct {
	bits uint64
	s    value.String
	set  bool
}

// Agent is the running state of one agent, which only the agent's goroutine touches. Every operation that can run
// JavaScript, throw or allocate an object takes it first.
type Agent struct {
	realm      *Realm
	depth      int
	depthLimit int
	interrupt  atomic.Bool // Set by any goroutine, read by the agent at safepoints.
	microtasks []Job

	// Stack holds the values of interpreted frames. The tiers lay their frames out on it.
	Stack []value.Value
	// CaptureStack records the call stack on a new error object. The running tier installs it, and nil records none.
	CaptureStack func(c *Agent, e *Object)

	numbers   [numberCacheSize]numberEntry
	nullRoots map[*ObjectKind]*Shape // The root shapes of objects without a prototype.
}

// NewAgent returns an agent record without a realm.
func NewAgent() *Agent {
	return &Agent{depthLimit: DefaultDepthLimit}
}

func (c *Agent) Realm() *Realm              { return c.realm }
func (c *Agent) SetRealm(r *Realm)          { c.realm = r }
func (c *Agent) SetDepthLimit(n int)        { c.depthLimit = n }
func (c *Agent) Depth() int                 { return c.depth }
func (c *Agent) Interrupt()                 { c.interrupt.Store(true) }
func (c *Agent) EnqueueMicrotask(job Job)   { c.microtasks = append(c.microtasks, job) }
func (c *Agent) HasPendingMicrotasks() bool { return len(c.microtasks) > 0 }

// Enter counts a call into code of the realm r and makes r current. It throws RangeError past the depth limit, and
// returns the realm that was current, which the end of the call makes current again.
func (c *Agent) Enter(r *Realm) *Realm {
	c.depth++
	if c.depth > c.depthLimit {
		c.depth--
		c.ThrowRangeError("Maximum call stack size exceeded")
	}
	saved := c.realm
	c.realm = r
	return saved
}

// Leave uncounts a call and makes saved current again. A throw skips it, and the catching side restores the depth
// and the realm.
func (c *Agent) Leave(saved *Realm) {
	c.depth--
	c.realm = saved
}

// Safepoint terminates the agent if another goroutine asked for it. The tiers call it at function entries and loop
// back edges.
func (c *Agent) Safepoint() {
	if c.interrupt.Load() {
		c.interrupt.Store(false)
		c.Terminate()
	}
}

// RunMicrotasks runs the microtask queue until it is empty and returns the first value thrown by a job, and nil if
// none threw. A job that throws does not stop the others.
func (c *Agent) RunMicrotasks() *Throw {
	var first *Throw
	for len(c.microtasks) > 0 {
		job := c.microtasks[0]
		c.microtasks[0] = nil
		c.microtasks = c.microtasks[1:]
		if t := c.Catch(func() { job(c) }); t != nil && first == nil {
			first = t
		}
	}
	return first
}

// NumberToString returns Number::toString(f) through the agent's cache of recent results.
func (c *Agent) NumberToString(f float64) value.String {
	bits := math.Float64bits(f)
	e := &c.numbers[numberSlot(f, bits)]
	if e.set && e.bits == bits {
		return e.s
	}
	s := value.NumberToString(f)
	*e = numberEntry{bits: bits, s: s, set: true}
	return s
}

// numberSlot maps an int32 by its value, so that consecutive integers never collide, and other numbers by a hash of
// their bits.
func numberSlot(f float64, bits uint64) int {
	if i := int32(f); float64(i) == f {
		return int(i) & (numberCacheSize - 1)
	}
	return int((bits * fibonacciHash) >> (float64Bits - numberCacheBits))
}
