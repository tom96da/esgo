// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import (
	"math"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/tom96da/esgo/internal/value"
)

const (
	// DefaultDepthLimit is the weighted call depth at which a call throws RangeError.
	DefaultDepthLimit = 10_000
	numberCacheBits   = 12
	numberCacheSize   = 1 << numberCacheBits // The most entries of the cache.
	numberCacheFirst  = 64                   // The entries of a new cache.
	numberCacheGrowth = 4
	fibonacciHash     = 0x9E37_79B9_7F4A_7C15
	float64Bits       = 64
	// The loop back edges between two yields of the processor, which keep CPU-bound agents from starving other
	// goroutines.
	yieldEvery = 4096
)

// Job is work that an agent runs, from its microtask queue or at a safepoint.
type Job func(c *Agent)

// numberEntry is a number with its string, which is empty in an entry without a number.
type numberEntry struct {
	bits uint64
	s    value.String
}

// Agent is the running state of one agent. Only the agent's goroutine touches it, apart from the safepoint queue.
// Every operation that can run JavaScript, throw or allocate an object takes it first.
type Agent struct {
	canBlock bool
	realm    *Realm
	depth    int // The calls running.
	// The sum of the weights of the calls running, which depthLimit bounds. A call whose code takes more Go stack
	// weighs more, so that the limit keeps the Go stack bounded.
	weight     int
	depthLimit int
	microtasks []Job
	yieldIn    int // The back edges left until the next yield.

	// The work for the next safepoint, which any goroutine may add. The flag lets a safepoint with nothing to do
	// take one atomic load.
	safepointMu      sync.Mutex
	safepointWork    []Job
	safepointPending atomic.Bool

	safepointFunc func() // Nil until SafepointFunc makes it.

	// Stack holds the call frames of the agent.
	Stack Stack
	// CaptureStack records the call stack on a new error object, and nil records none.
	CaptureStack func(c *Agent, e *Object)
	// ReleaseFrames lets go of what the calls deeper than d, down to the depth last, used when a throw ended them. It is
	// nil in an agent whose calls keep nothing outside of Stack.
	ReleaseFrames func(d, last int)
	// PerformEval is PerformEval for an indirect eval of x. It is nil in an agent that cannot evaluate source
	// text.
	PerformEval func(c *Agent, x value.Value) value.Value
	// CreateDynamicFunction is the part of CreateDynamicFunction that parses the parameters and the body of a function
	// and creates it with the prototype that newTarget gives. It is nil in an agent that cannot evaluate
	// source text.
	CreateDynamicFunction func(c *Agent, params, body value.String, newTarget *Object) *Object
	// RegExpCreate is RegExpCreate for the literal at a site, which keeps what the first evaluation compiled. It
	// is nil in an agent without regular expressions.
	RegExpCreate func(c *Agent, pattern, flags value.String, site *any) *Object
	// RejectionTracker is HostPromiseRejectionTracker, which the host installs, and nil tracks nothing.
	RejectionTracker func(c *Agent, promise *Object, operation RejectionOperation)
	// CodeRan is set each time a getter or a trap of a proxy ended, for a reader that clears it before a read. Avoids a
	// count of every call.
	CodeRan bool

	// The cache of NumberToString, made by the first number. It grows once as many entries were replaced as it has.
	numbers         []numberEntry
	numbersReplaced int

	weakRounds weakRounds

	nullRoots map[*ObjectKind]*Shape // The root shapes of objects without a prototype.

	globalSymbolRegistry map[value.Key]*value.Atom // The symbols by the strings that registered them.
}

// NewAgent returns an agent record without a realm.
func NewAgent() *Agent {
	return &Agent{canBlock: true, depthLimit: DefaultDepthLimit}
}

func (c *Agent) CanBlock() bool             { return c.canBlock }
func (c *Agent) SetCanBlock(b bool)         { c.canBlock = b }
func (c *Agent) Realm() *Realm              { return c.realm }
func (c *Agent) SetRealm(r *Realm)          { c.realm = r }
func (c *Agent) SetDepthLimit(n int)        { c.depthLimit = n }
func (c *Agent) Depth() int                 { return c.depth }
func (c *Agent) EnqueueMicrotask(job Job)   { c.microtasks = append(c.microtasks, job) }
func (c *Agent) HasPendingMicrotasks() bool { return len(c.microtasks) > 0 }

// Enter counts a call of the given weight into code of the realm r and makes r current. It throws RangeError past
// the depth limit, and returns the realm that was current, which the end of the call makes current again.
func (c *Agent) Enter(r *Realm, weight int) *Realm {
	if c.weight+weight > c.depthLimit {
		c.ThrowRangeError("maximum call stack size exceeded")
	}
	c.weight += weight
	c.depth++
	saved := c.realm
	c.realm = r
	return saved
}

// Leave uncounts a call and makes saved current again. A throw skips it, and the catching side restores the depth
// and the realm.
func (c *Agent) Leave(saved *Realm, weight int) {
	c.weight -= weight
	c.depth--
	c.realm = saved
}

// RequestSafepoint makes the agent run job at its next safepoint. Any goroutine may call it.
func (c *Agent) RequestSafepoint(job Job) {
	c.safepointMu.Lock()
	c.safepointWork = append(c.safepointWork, job)
	c.safepointPending.Store(true)
	c.safepointMu.Unlock()
}

// Interrupt terminates the agent at its next safepoint. Any goroutine may call it.
func (c *Agent) Interrupt() { c.RequestSafepoint(func(c *Agent) { c.Terminate() }) }

// SafepointFunc returns Safepoint as a function. Avoids making the function again each time that it is passed on.
func (c *Agent) SafepointFunc() func() {
	if c.safepointFunc == nil {
		c.safepointFunc = c.Safepoint
	}
	return c.safepointFunc
}

// Safepoint runs the work that other goroutines asked for. What runs for long calls it from time to time.
func (c *Agent) Safepoint() {
	if c.safepointPending.Load() {
		c.runSafepoint() // Avoids a call when nothing waits.
	}
}

// BackEdge is the safepoint of a loop back edge, which also yields the processor now and then.
func (c *Agent) BackEdge() {
	c.yieldIn--
	if c.yieldIn <= 0 || c.safepointPending.Load() {
		c.backEdgeSlow() // Avoids a call on every iteration when nothing is due.
	}
}

// RunMicrotasks runs the microtask queue until it is empty, or until a job throws, which it returns. The jobs after
// a throw stay queued, so the caller decides whether to go on.
func (c *Agent) RunMicrotasks() *Throw {
	for len(c.microtasks) > 0 {
		job := c.microtasks[0]
		c.microtasks[0] = nil
		c.microtasks = c.microtasks[1:]
		if t := c.Catch(func() { job(c) }); t != nil {
			return t
		}
	}
	return nil
}

// NumberToString returns Number::toString(f) through the agent's cache of recent results.
func (c *Agent) NumberToString(f float64) value.String {
	bits := math.Float64bits(f)
	if len(c.numbers) > 0 {
		if e := &c.numbers[numberSlot(f, bits, len(c.numbers))]; e.bits == bits && e.s.Len() > 0 {
			return e.s
		}
	}
	s := value.NumberToString(f)
	c.rememberNumber(f, s)
	return s
}

func (c *Agent) rememberNumber(num float64, s value.String) {
	switch n := len(c.numbers); {
	case n == 0:
		c.numbers = make([]numberEntry, numberCacheFirst)
	case c.numbersReplaced >= n && n < numberCacheSize:
		old := c.numbers
		c.numbers, c.numbersReplaced = make([]numberEntry, n*numberCacheGrowth), 0
		for _, e := range old {
			if e.s.Len() > 0 {
				c.numbers[numberSlot(math.Float64frombits(e.bits), e.bits, len(c.numbers))] = e
			}
		}
	}
	bits := math.Float64bits(num)
	e := &c.numbers[numberSlot(num, bits, len(c.numbers))]
	if e.s.Len() > 0 {
		c.numbersReplaced++
	}
	*e = numberEntry{bits: bits, s: s}
}

func (c *Agent) backEdgeSlow() {
	if c.yieldIn <= 0 {
		c.yieldIn = yieldEvery
		runtime.Gosched()
	}
	c.Safepoint()
}

// runSafepoint takes the jobs one at a time, so that the jobs after one that throws stay queued for the next
// safepoint.
func (c *Agent) runSafepoint() {
	for {
		c.safepointMu.Lock()
		if len(c.safepointWork) == 0 {
			c.safepointPending.Store(false)
			c.safepointMu.Unlock()
			return
		}
		job := c.safepointWork[0]
		c.safepointWork[0] = nil
		c.safepointWork = c.safepointWork[1:]
		c.safepointMu.Unlock()
		job(c)
	}
}

// numberSlot maps an int32 by its value, so that consecutive integers never collide, and other numbers by a hash of
// their bits. The size is a power of two up to numberCacheSize.
func numberSlot(f float64, bits uint64, size int) int {
	if i := int32(f); float64(i) == f {
		return int(i) & (size - 1)
	}
	return int((bits*fibonacciHash)>>(float64Bits-numberCacheBits)) & (size - 1)
}
