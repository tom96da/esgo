// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import "github.com/tom96da/esgo/internal/value"

// executorLength is the length of the executor that NewPromiseCapability makes.
const executorLength = 2

// PromiseCapability is a PromiseCapability Record.
type PromiseCapability struct {
	Promise *Object
	Resolve value.Value
	Reject  value.Value
}

// ReactionType is the [[Type]] of a PromiseReaction Record.
type ReactionType uint8

const (
	ReactionFulfill ReactionType = iota
	ReactionReject
)

// PromiseReaction is a PromiseReaction Record. Handler is undefined for ~empty~. A reaction that the engine adds for
// itself, such as the one of an await, has a Native handler instead, which no program can reach and which has no
// capability.
type PromiseReaction struct {
	Capability *PromiseCapability
	Type       ReactionType
	Handler    value.Value
	Native     func(c *Agent, arg value.Value)
	Realm      *Realm // The realm that Native runs in.
}

// CreateResolvingFunctions returns the resolve and reject functions of promise, which share whether one of them ran.
func CreateResolvingFunctions(c *Agent, promise *Object) (*Function, *Function) {
	pending := &promise // The specification's promiseOrEmpty, nil once either function ran.
	resolve := NewNative(c, c.realm, value.Empty().Value(), 1, resolvingSteps(pending, resolvePromise))
	reject := NewNative(c, c.realm, value.Empty().Value(), 1, resolvingSteps(pending, RejectPromise))
	return resolve, reject
}

// resolvingSteps returns the steps of a resolving function, which settle the pending promise with step once.
func resolvingSteps(pending **Object, step func(c *Agent, promise *Object, v value.Value)) Native {
	return func(c *Agent, _ value.Value, args []value.Value) value.Value {
		if promise := *pending; promise != nil {
			*pending = nil
			step(c, promise, Argument(args, 0))
		}
		return value.Undefined()
	}
}

// resolvePromise is the steps of a resolve function after its first call.
func resolvePromise(c *Agent, promise *Object, resolution value.Value) {
	if value.SameValue(resolution, promise.Value()) {
		RejectPromise(c, promise, NewError(c, TypeError, "a promise cannot be resolved with itself").Value())
		return
	}
	thenable := ObjectOf(resolution)
	if thenable == nil {
		FulfillPromise(c, promise, resolution)
		return
	}
	var then value.Value
	if thrown := c.Catch(func() { then = thenable.Get(c, keyThen, resolution) }); thrown != nil {
		RejectPromise(c, promise, thrown.Value)
		return
	}
	if !IsCallable(then) {
		FulfillPromise(c, promise, resolution)
		return
	}
	job, realm := NewPromiseResolveThenableJob(c, promise, resolution, then)
	c.enqueuePromiseJob(job, realm)
}

// FulfillPromise requires a pending promise.
func FulfillPromise(c *Agent, promise *Object, v value.Value) {
	p := promiseOf(promise)
	reactions := p.fulfillReactions
	p.result = v
	p.fulfillReactions, p.rejectReactions = nil, nil
	p.state = PromiseFulfilled
	TriggerPromiseReactions(c, reactions, v)
}

// NewPromiseCapability throws TypeError if ctor is not a constructor or does not hand its executor two functions.
func NewPromiseCapability(c *Agent, ctor value.Value) *PromiseCapability {
	ctorObject := ObjectOf(ctor)
	if ctorObject != nil && ctorObject == c.realm.Intrinsic(PromiseConstructor) {
		return NewPromiseCapabilityIntrinsic(c) // Avoids an executor, which no program would see.
	}
	if ctorObject == nil || !ctorObject.IsConstructor() {
		ThrowNotConstructor(c, "", ctor)
	}
	resolve, reject := value.Undefined(), value.Undefined()
	executor := NewNative(c, c.realm, value.Empty().Value(), executorLength, executorSteps(&resolve, &reject))
	promise := Construct(c, ctorObject, []value.Value{executor.Value()}, nil)
	if !IsCallable(resolve) || !IsCallable(reject) {
		c.ThrowTypeError("the promise executor did not receive functions")
	}
	return &PromiseCapability{Promise: ObjectOf(promise), Resolve: resolve, Reject: reject}
}

// executorSteps returns the steps of the executor of NewPromiseCapability, which take the resolving functions once.
func executorSteps(resolve, reject *value.Value) Native {
	return func(c *Agent, _ value.Value, args []value.Value) value.Value {
		if !resolve.IsUndefined() || !reject.IsUndefined() {
			c.ThrowTypeError("the promise executor was called twice")
		}
		*resolve, *reject = Argument(args, 0), Argument(args, 1)
		return value.Undefined()
	}
}

// NewPromiseCapabilityIntrinsic is NewPromiseCapability(%Promise%), which makes the promise directly, as running the
// intrinsic constructor is unobservable.
func NewPromiseCapabilityIntrinsic(c *Agent) *PromiseCapability {
	promise := NewPromise(c, c.realm.Intrinsic(PromisePrototype))
	resolve, reject := CreateResolvingFunctions(c, promise)
	return &PromiseCapability{Promise: promise, Resolve: resolve.Value(), Reject: reject.Value()}
}

// IfAbruptRejectPromise is IfAbruptRejectPromise for what steps throw, and reports whether they ran to their end.
func IfAbruptRejectPromise(c *Agent, capability *PromiseCapability, steps func()) bool {
	thrown := c.Catch(steps)
	if thrown != nil {
		Call(c, capability.Reject, value.Undefined(), thrown.Value)
	}
	return thrown == nil
}

// IsPromise reports whether v has the [[PromiseState]] internal slot.
func IsPromise(v value.Value) bool {
	o := ObjectOf(v)
	return o != nil && o.shape.kind == promiseKind
}

// RejectPromise requires a pending promise.
func RejectPromise(c *Agent, promise *Object, reason value.Value) {
	p := promiseOf(promise)
	reactions := p.rejectReactions
	p.result = reason
	p.fulfillReactions, p.rejectReactions = nil, nil
	p.state = PromiseRejected
	if !p.isHandled {
		c.hostPromiseRejectionTracker(promise, RejectionReject)
	}
	TriggerPromiseReactions(c, reactions, reason)
}

// TriggerPromiseReactions enqueues the job of each reaction in order.
func TriggerPromiseReactions(c *Agent, reactions []*PromiseReaction, arg value.Value) {
	for _, reaction := range reactions {
		job, realm := NewPromiseReactionJob(c, reaction, arg)
		c.enqueuePromiseJob(job, realm)
	}
}

// RejectionOperation is the operation that HostPromiseRejectionTracker reports.
type RejectionOperation uint8

const (
	RejectionReject RejectionOperation = iota
	RejectionHandle
)

func (c *Agent) hostPromiseRejectionTracker(promise *Object, operation RejectionOperation) {
	if c.RejectionTracker != nil {
		c.RejectionTracker(c, promise, operation)
	}
}

// NewPromiseReactionJob returns the job of reaction and the realm it runs in, nil for the current one.
func NewPromiseReactionJob(c *Agent, reaction *PromiseReaction, arg value.Value) (Job, *Realm) {
	job := func(c *Agent) {
		if reaction.Native != nil {
			// Avoids the closure for each await that returning the realm would take.
			saved := c.realm
			c.realm = reaction.Realm
			reaction.Native(c, arg)
			c.realm = saved // Avoids a defer per job, as Catch restores the realm after a throw.
			return
		}
		result, rejected := arg, reaction.Type == ReactionReject
		if !reaction.Handler.IsUndefined() {
			rejected = false
			if thrown := c.Catch(func() { result = Call(c, reaction.Handler, value.Undefined(), arg) }); thrown != nil {
				result, rejected = thrown.Value, true
			}
		}
		if reaction.Capability == nil {
			return
		}
		if rejected {
			Call(c, reaction.Capability.Reject, value.Undefined(), result)
			return
		}
		Call(c, reaction.Capability.Resolve, value.Undefined(), result)
	}
	if reaction.Handler.IsUndefined() {
		return job, nil
	}
	return job, GetFunctionRealm(c, ObjectOf(reaction.Handler))
}

// NewPromiseResolveThenableJob returns the job that resolves promise through the then method of thenable, and the
// realm it runs in.
func NewPromiseResolveThenableJob(c *Agent, promise *Object, thenable, then value.Value) (Job, *Realm) {
	job := func(c *Agent) {
		resolve, reject := CreateResolvingFunctions(c, promise)
		if thrown := c.Catch(func() { Call(c, then, thenable, resolve.Value(), reject.Value()) }); thrown != nil {
			Call(c, reject.Value(), value.Undefined(), thrown.Value)
		}
	}
	return job, GetFunctionRealm(c, ObjectOf(then))
}

// enqueuePromiseJob is HostEnqueuePromiseJob. The job runs with realm as the current realm, or the current one at
// the time it runs when realm is nil.
func (c *Agent) enqueuePromiseJob(job Job, realm *Realm) {
	if realm == nil {
		c.EnqueueMicrotask(job)
		return
	}
	c.EnqueueMicrotask(func(c *Agent) {
		saved := c.realm
		c.realm = realm
		job(c)
		c.realm = saved // Avoids a defer per job, as Catch restores the realm after a throw.
	})
}

// PromiseResolve returns resolution itself when it is a promise whose constructor is ctor.
func PromiseResolve(c *Agent, ctor *Object, resolution value.Value) *Object {
	if IsPromise(resolution) {
		resolutionCtor := ObjectOf(resolution).Get(c, keyConstructor, resolution)
		if value.SameValue(resolutionCtor, ctor.Value()) {
			return ObjectOf(resolution)
		}
	}
	capability := NewPromiseCapability(c, ctor.Value())
	Call(c, capability.Resolve, value.Undefined(), resolution)
	return capability.Promise
}

// PromiseResolveIntrinsic is PromiseResolve(%Promise%, resolution).
func PromiseResolveIntrinsic(c *Agent, resolution value.Value) *Object {
	return PromiseResolve(c, c.realm.Intrinsic(PromiseConstructor), resolution)
}

// PerformPromiseThen returns the promise of resultCapability, and undefined when it is nil.
func PerformPromiseThen(c *Agent, promise *Object, onFulfilled, onRejected value.Value,
	resultCapability *PromiseCapability,
) value.Value {
	if !IsCallable(onFulfilled) {
		onFulfilled = value.Undefined()
	}
	if !IsCallable(onRejected) {
		onRejected = value.Undefined()
	}
	addReactions(c, promise,
		&PromiseReaction{Capability: resultCapability, Type: ReactionFulfill, Handler: onFulfilled},
		&PromiseReaction{Capability: resultCapability, Type: ReactionReject, Handler: onRejected})
	if resultCapability == nil {
		return value.Undefined()
	}
	return resultCapability.Promise.Value()
}

// PerformPromiseThenNative is PerformPromiseThen with Go handlers and no result capability. The handlers run in the
// realm that is current now, as functions made here would.
func PerformPromiseThenNative(c *Agent, promise *Object, onFulfilled, onRejected func(c *Agent, arg value.Value)) {
	addReactions(c, promise,
		&PromiseReaction{Type: ReactionFulfill, Handler: value.Undefined(), Native: onFulfilled, Realm: c.realm},
		&PromiseReaction{Type: ReactionReject, Handler: value.Undefined(), Native: onRejected, Realm: c.realm})
}

// addReactions is the part of PerformPromiseThen after its reactions are made.
func addReactions(c *Agent, promise *Object, fulfill, reject *PromiseReaction) {
	p := promiseOf(promise)
	switch p.state {
	case PromisePending:
		p.fulfillReactions = append(p.fulfillReactions, fulfill)
		p.rejectReactions = append(p.rejectReactions, reject)
	case PromiseFulfilled:
		job, realm := NewPromiseReactionJob(c, fulfill, p.result)
		c.enqueuePromiseJob(job, realm)
	case PromiseRejected:
		if !p.isHandled {
			c.hostPromiseRejectionTracker(promise, RejectionHandle)
		}
		job, realm := NewPromiseReactionJob(c, reject, p.result)
		c.enqueuePromiseJob(job, realm)
	}
	p.isHandled = true
}

// PromiseState is the [[PromiseState]] of a promise.
type PromiseState uint8

const (
	PromisePending PromiseState = iota
	PromiseFulfilled
	PromiseRejected
)

// promise is a Promise instance, whose fields are its internal slots in the specification's order.
type promise struct {
	ordinary

	state            PromiseState
	result           value.Value
	fulfillReactions []*PromiseReaction
	rejectReactions  []*PromiseReaction
	isHandled        bool
}

//nolint:gochecknoglobals // a kind is a fixed table that every agent shares
var promiseKind = &ObjectKind{Name: "Promise"}

// NewPromise returns a pending promise with the prototype proto, as the Promise constructor makes it.
func NewPromise(c *Agent, proto *Object) *Object {
	p := &promise{result: value.Undefined()}
	InitHeader(c, &p.Object, proto, promiseKind)
	p.slots = p.inline[:0:inlineSlots]
	return &p.Object
}

func promiseOf(o *Object) *promise { return As[promise](o) }

// PromiseStateOf returns the state and the result of the promise o.
func PromiseStateOf(o *Object) (PromiseState, value.Value) {
	p := promiseOf(o)
	return p.state, p.result
}
