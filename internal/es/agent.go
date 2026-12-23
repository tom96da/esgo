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
type Job func(a *Agent)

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
	CaptureStack func(a *Agent, e *Object)
	// ReleaseFrames lets go of what the calls deeper than d, down to the depth last, used when a throw ended them. It is
	// nil in an agent whose calls keep nothing outside of Stack.
	ReleaseFrames func(d, last int)
	// PerformEval is PerformEval for an indirect eval of x. It is nil in an agent that cannot evaluate source
	// text.
	PerformEval func(a *Agent, x value.Value) value.Value
	// CreateDynamicFunction is the part of CreateDynamicFunction that parses the parameters and the body of a function
	// and creates it with the prototype that newTarget gives. It is nil in an agent that cannot evaluate
	// source text.
	CreateDynamicFunction func(a *Agent, params, body value.String, newTarget *Object) *Object
	// RegExpCreate is RegExpCreate for the literal at a site, which keeps what the first evaluation compiled. It
	// is nil in an agent without regular expressions.
	RegExpCreate func(a *Agent, pattern, flags value.String, site *any) *Object
	// RejectionTracker is HostPromiseRejectionTracker, which the host installs, and nil tracks nothing.
	RejectionTracker func(a *Agent, promise *Object, operation RejectionOperation)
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

func (a *Agent) CanBlock() bool             { return a.canBlock }
func (a *Agent) SetCanBlock(b bool)         { a.canBlock = b }
func (a *Agent) Realm() *Realm              { return a.realm }
func (a *Agent) SetRealm(r *Realm)          { a.realm = r }
func (a *Agent) SetDepthLimit(n int)        { a.depthLimit = n }
func (a *Agent) Depth() int                 { return a.depth }
func (a *Agent) EnqueueMicrotask(job Job)   { a.microtasks = append(a.microtasks, job) }
func (a *Agent) HasPendingMicrotasks() bool { return len(a.microtasks) > 0 }

// Enter counts a call of the given weight into code of the realm r and makes r current. It throws RangeError past
// the depth limit, and returns the realm that was current, which the end of the call makes current again.
func (a *Agent) Enter(r *Realm, weight int) *Realm {
	if a.weight+weight > a.depthLimit {
		a.ThrowRangeError("maximum call stack size exceeded")
	}
	a.weight += weight
	a.depth++
	saved := a.realm
	a.realm = r
	return saved
}

// Leave uncounts a call and makes saved current again. A throw skips it, and the catching side restores the depth
// and the realm.
func (a *Agent) Leave(saved *Realm, weight int) {
	a.weight -= weight
	a.depth--
	a.realm = saved
}

// RequestSafepoint makes the agent run job at its next safepoint. Any goroutine may call it.
func (a *Agent) RequestSafepoint(job Job) {
	a.safepointMu.Lock()
	a.safepointWork = append(a.safepointWork, job)
	a.safepointPending.Store(true)
	a.safepointMu.Unlock()
}

// Interrupt terminates the agent at its next safepoint. Any goroutine may call it.
func (a *Agent) Interrupt() { a.RequestSafepoint(func(a *Agent) { a.Terminate() }) }

// SafepointFunc returns Safepoint as a function. Avoids making the function again each time that it is passed on.
func (a *Agent) SafepointFunc() func() {
	if a.safepointFunc == nil {
		a.safepointFunc = a.Safepoint
	}
	return a.safepointFunc
}

// Safepoint runs the work that other goroutines asked for. What runs for long calls it from time to time.
func (a *Agent) Safepoint() {
	if a.safepointPending.Load() {
		a.runSafepoint() // Avoids a call when nothing waits.
	}
}

// BackEdge is the safepoint of a loop back edge, which also yields the processor now and then.
func (a *Agent) BackEdge() {
	a.yieldIn--
	if a.yieldIn <= 0 || a.safepointPending.Load() {
		a.backEdgeSlow() // Avoids a call on every iteration when nothing is due.
	}
}

// RunMicrotasks runs the microtask queue until it is empty, or until a job throws, which it returns. The jobs after
// a throw stay queued, so the caller decides whether to go on.
func (a *Agent) RunMicrotasks() *Throw {
	for len(a.microtasks) > 0 {
		job := a.microtasks[0]
		a.microtasks[0] = nil
		a.microtasks = a.microtasks[1:]
		if t := a.Catch(func() { job(a) }); t != nil {
			return t
		}
	}
	return nil
}

// NumberToString returns Number::toString(f) through the agent's cache of recent results.
func (a *Agent) NumberToString(f float64) value.String {
	bits := math.Float64bits(f)
	if len(a.numbers) > 0 {
		if e := &a.numbers[numberSlot(f, bits, len(a.numbers))]; e.bits == bits && e.s.Len() > 0 {
			return e.s
		}
	}
	s := value.NumberToString(f)
	a.rememberNumber(f, s)
	return s
}

func (a *Agent) rememberNumber(num float64, s value.String) {
	switch n := len(a.numbers); {
	case n == 0:
		a.numbers = make([]numberEntry, numberCacheFirst)
	case a.numbersReplaced >= n && n < numberCacheSize:
		old := a.numbers
		a.numbers, a.numbersReplaced = make([]numberEntry, n*numberCacheGrowth), 0
		for _, e := range old {
			if e.s.Len() > 0 {
				a.numbers[numberSlot(math.Float64frombits(e.bits), e.bits, len(a.numbers))] = e
			}
		}
	}
	bits := math.Float64bits(num)
	e := &a.numbers[numberSlot(num, bits, len(a.numbers))]
	if e.s.Len() > 0 {
		a.numbersReplaced++
	}
	*e = numberEntry{bits: bits, s: s}
}

func (a *Agent) backEdgeSlow() {
	if a.yieldIn <= 0 {
		a.yieldIn = yieldEvery
		runtime.Gosched()
	}
	a.Safepoint()
}

// runSafepoint takes the jobs one at a time, so that the jobs after one that throws stay queued for the next
// safepoint.
func (a *Agent) runSafepoint() {
	for {
		a.safepointMu.Lock()
		if len(a.safepointWork) == 0 {
			a.safepointPending.Store(false)
			a.safepointMu.Unlock()
			return
		}
		job := a.safepointWork[0]
		a.safepointWork[0] = nil
		a.safepointWork = a.safepointWork[1:]
		a.safepointMu.Unlock()
		job(a)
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
