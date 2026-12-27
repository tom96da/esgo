// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import (
	"context"
	"errors"
	"math"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/tom96da/esgo/internal/value"
)

// DefaultDepthLimit is the weighted call depth at which a call throws RangeError.
const DefaultDepthLimit = 10_000

const (
	numberCacheBits         = 12
	numberCacheMaxEntries   = 1 << numberCacheBits
	numberCacheFirstEntries = 1 << 6
	numberCacheGrowth       = 4
	fibonacciHash           = 0x9E37_79B9_7F4A_7C15
	float64Bits             = 64
)

// yieldEvery is how many loop back edges run between two yields of the processor, which keep CPU-bound agents from
// starving other goroutines.
const yieldEvery = 1 << 12

// Job is work that an agent runs, from its microtask queue or at a safepoint.
type Job func(a *Agent)

// ScriptOrModule is a Script Record or a Module Record of the code that the agent's tier runs.
type ScriptOrModule any

// pendingJob is a job with the realm that it runs in and the ScriptOrModule that is active meanwhile, both nil for a
// job that runs in the current realm.
type pendingJob struct {
	job            Job
	realm          *Realm
	scriptOrModule ScriptOrModule
}

// jobQueue holds the jobs that wait in a ring whose length is a power of two, which shrinks as well as grows so that it
// takes memory in proportion to the jobs that wait.
type jobQueue struct {
	ring  []pendingJob
	head  int
	count int
}

func (q *jobQueue) push(job pendingJob) {
	if q.count == len(q.ring) {
		q.resize(max(2*q.count, 1)) //nolint:mnd // a doubling
	}
	q.ring[(q.head+q.count)&(len(q.ring)-1)] = job // Avoids a division by masking with a length that is a power of two.
	q.count++
}

func (q *jobQueue) pop() pendingJob {
	job := q.ring[q.head]
	q.ring[q.head] = pendingJob{} // Keeps what the job holds from staying alive in the ring.
	q.head = (q.head + 1) & (len(q.ring) - 1)
	q.count--
	if 4*q.count == len(q.ring) { // Avoids resizing back and forth around one length.
		q.resize(2 * q.count) //nolint:mnd // twice the jobs that wait
	}
	return job
}

func (q *jobQueue) resize(n int) {
	ring := make([]pendingJob, n)
	moved := copy(ring, q.ring[q.head:min(q.head+q.count, len(q.ring))])
	copy(ring[moved:], q.ring[:q.count-moved])
	q.ring, q.head = ring, 0
}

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
	yieldIn    int // The back edges left until the next yield.

	// The work for the next safepoint, which any goroutine may add. The flag spares a safepoint the lock when nothing
	// waits.
	safepointMu      sync.Mutex
	safepointWork    []Job
	safepointPending atomic.Bool

	safepointFunc func() // Nil until its first use.

	Stack Stack
	// CaptureStack records the call stack on a new error object, and nil records none.
	CaptureStack func(a *Agent, e *Object)
	// ReleaseFrames frees what the calls deeper than d and not deeper than last kept, when a throw ended them. It is nil
	// in an agent whose calls keep nothing outside of Stack.
	ReleaseFrames func(d, last int)
	// ActiveScriptOrModule is GetActiveScriptOrModule over the calls that the tier runs, and nil when none of them has a
	// script or a module. It is nil in an agent that runs no code of its own.
	ActiveScriptOrModule func(a *Agent) ScriptOrModule
	// PerformEval is PerformEval for an indirect eval of x. It is nil in an agent that cannot evaluate source
	// text.
	PerformEval func(a *Agent, x value.Value) value.Value
	// CreateDynamicFunction is the part of CreateDynamicFunction that parses the parameters and the body of a function
	// of the kind and creates it with the prototype that newTarget gives. It is nil in an agent that cannot evaluate
	// source text.
	CreateDynamicFunction func(a *Agent, newTarget *Object, kind DynamicFunctionKind, params, body value.String) *Object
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

	microtasks jobQueue
	// The ScriptOrModule that was active when the running job was queued.
	jobScriptOrModule ScriptOrModule

	// The context that the agent runs under, which only the agent's goroutine reads, and the function that ends the
	// agent's own context, which any goroutine may call.
	//
	//nolint:containedctx // the safepoints read the context that the agent runs under
	ctx    context.Context
	cancel context.CancelCauseFunc
}

// DynamicFunctionKind is the kind of a function that CreateDynamicFunction makes.
type DynamicFunctionKind uint8

const (
	NormalFunction DynamicFunctionKind = iota
	GeneratorFunction
	AsyncFunction
	AsyncGeneratorFunction
)

// NewAgent returns an agent record without a realm.
func NewAgent() *Agent {
	a := &Agent{}
	a.Init()
	return a
}

// Init sets up the zero agent record in place, without a realm.
func (a *Agent) Init() {
	a.canBlock, a.depthLimit = true, DefaultDepthLimit
	a.ctx, a.cancel = context.WithCancelCause(context.Background())
}

func (a *Agent) CanBlock() bool           { return a.canBlock }
func (a *Agent) SetCanBlock(b bool)       { a.canBlock = b }
func (a *Agent) Realm() *Realm            { return a.realm }
func (a *Agent) SetRealm(r *Realm)        { a.realm = r }
func (a *Agent) SetDepthLimit(n int)      { a.depthLimit = n }
func (a *Agent) Depth() int               { return a.depth }
func (a *Agent) EnqueueMicrotask(job Job) { a.microtasks.push(pendingJob{job: job}) }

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

// WithContext makes the agent run under a context made from parent, which also ends with the context that the agent
// ran under before, and returns it with a function that goes back to that context.
func (a *Agent) WithContext(parent context.Context) (context.Context, func()) {
	saved := a.ctx
	ctx, cancel := context.WithCancelCause(parent)
	stop := context.AfterFunc(saved, func() { cancel(context.Cause(saved)) })
	if saved.Err() != nil {
		cancel(context.Cause(saved)) // Avoids the delay of AfterFunc, which cancels from a goroutine of its own.
	}
	a.ctx = ctx
	return ctx, func() {
		stop()
		cancel(nil)
		a.ctx = saved
	}
}

// Context returns the context that the agent runs under. Only the agent's goroutine may call it.
func (a *Agent) Context() context.Context { return a.ctx }

// Interrupt ends the agent's own context, and a moment later every context that the agent runs under. The agent then
// terminates at its next safepoint. Any goroutine may call it.
func (a *Agent) Interrupt() { a.cancel(ErrInterrupted) }

// ErrInterrupted is the cause of the end of the contexts that Interrupt ends.
var ErrInterrupted = errors.New("the agent was interrupted")

// SafepointFunc returns Safepoint as a function. Avoids making the function again each time that it is passed on.
func (a *Agent) SafepointFunc() func() {
	if a.safepointFunc == nil {
		a.safepointFunc = a.Safepoint
	}
	return a.safepointFunc
}

// Safepoint terminates the agent when its context has ended, and runs the work that other goroutines asked for. A long
// run needs to call it from time to time.
func (a *Agent) Safepoint() {
	if a.safepointPending.Load() || a.ctx.Err() != nil {
		a.runSafepoint() // Avoids the lock of the queue when nothing waits.
	}
}

// BackEdge is the safepoint of a loop back edge, which also yields the processor now and then.
func (a *Agent) BackEdge() {
	a.yieldIn--
	if a.yieldIn <= 0 || a.safepointPending.Load() || a.ctx.Err() != nil {
		a.backEdgeSlow() // Avoids the slow path on every iteration when nothing is due.
	}
}

// RunMicrotasks runs the microtask queue until it is empty, or until a job throws, which it returns. The jobs after
// a throw stay queued, so the caller decides whether to go on.
func (a *Agent) RunMicrotasks() *Throw {
	a.Safepoint() // Keeps a terminated agent from running jobs that reach no other safepoint.
	for a.microtasks.count > 0 {
		pending := a.microtasks.pop()
		saved := a.realm
		if pending.realm != nil {
			a.realm, a.jobScriptOrModule = pending.realm, pending.scriptOrModule
		}
		t := a.Catch(func() { pending.job(a) })
		a.realm, a.jobScriptOrModule = saved, nil
		if t != nil {
			return t
		}
	}
	return nil
}

// GetActiveScriptOrModule returns nil for null.
func (a *Agent) GetActiveScriptOrModule() ScriptOrModule {
	if a.ActiveScriptOrModule != nil {
		if s := a.ActiveScriptOrModule(a); s != nil {
			return s
		}
	}
	return a.jobScriptOrModule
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
		a.numbers = make([]numberEntry, numberCacheFirstEntries)
	case a.numbersReplaced >= n && n < numberCacheMaxEntries:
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
	if a.ctx.Err() != nil {
		a.Terminate()
	}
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
// their bits. The size is a power of two.
func numberSlot(f float64, bits uint64, size int) int {
	if i := int32(f); float64(i) == f {
		return int(i) & (size - 1)
	}
	return int((bits*fibonacciHash)>>(float64Bits-numberCacheBits)) & (size - 1)
}
