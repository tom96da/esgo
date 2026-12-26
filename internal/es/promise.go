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

// IfAbruptRejectPromise is IfAbruptRejectPromise for what steps throw, and reports whether they ran to their end.
func IfAbruptRejectPromise(a *Agent, capability *PromiseCapability, steps func()) bool {
	thrown := a.Catch(steps)
	if thrown != nil {
		Call(a, capability.Reject, value.Undefined(), thrown.Value)
	}
	return thrown == nil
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
	Native     func(a *Agent, arg value.Value)
	Realm      *Realm // The realm that Native runs in.
}

// CreateResolvingFunctions returns the resolve and reject functions of promise, which share whether one of them ran.
func CreateResolvingFunctions(a *Agent, promise *Object) (*Function, *Function) {
	pending := &promise // The specification's promiseOrEmpty, nil once either function ran.
	resolve := CreateBuiltinFunction(a, resolvingSteps(pending, resolvePromise), 1, value.Empty().Value(), a.realm)
	reject := CreateBuiltinFunction(a, resolvingSteps(pending, RejectPromise), 1, value.Empty().Value(), a.realm)
	return resolve, reject
}

// resolvingSteps returns the steps of a resolving function, which settle the pending promise with step once.
func resolvingSteps(
	pending **Object, step func(a *Agent, promise *Object, v value.Value),
) Behaviour { //nolint:misspell // a name of the specification
	return func(a *Agent, _ value.Value, args []value.Value) value.Value {
		if promise := *pending; promise != nil {
			*pending = nil
			step(a, promise, Argument(args, 0))
		}
		return value.Undefined()
	}
}

// resolvePromise is the steps of a resolve function after its first call.
func resolvePromise(a *Agent, promise *Object, resolution value.Value) {
	if value.SameValue(resolution, promise.Value()) {
		RejectPromise(a, promise, NewError(a, TypeError, "a promise cannot be resolved with itself").Value())
		return
	}
	thenable := ObjectOf(resolution)
	if thenable == nil {
		FulfillPromise(a, promise, resolution)
		return
	}
	var then value.Value
	if thrown := a.Catch(func() { then = thenable.Get(a, keyThen, resolution) }); thrown != nil {
		RejectPromise(a, promise, thrown.Value)
		return
	}
	if !IsCallable(then) {
		FulfillPromise(a, promise, resolution)
		return
	}
	job, realm := NewPromiseResolveThenableJob(a, promise, resolution, then)
	a.hostEnqueuePromiseJob(job, realm)
}

// FulfillPromise requires a pending promise.
func FulfillPromise(a *Agent, promise *Object, v value.Value) {
	p := promiseOf(promise)
	reactions := p.fulfillReactions
	p.result = v
	p.fulfillReactions, p.rejectReactions = nil, nil
	p.state = PromiseFulfilled
	TriggerPromiseReactions(a, reactions, v)
}

// NewPromiseCapability throws TypeError if ctor is not a constructor or does not hand its executor two functions.
func NewPromiseCapability(a *Agent, ctor value.Value) *PromiseCapability {
	ctorObject := ObjectOf(ctor)
	if ctorObject != nil && ctorObject == a.realm.Intrinsic(PromiseConstructor) {
		return NewPromiseCapabilityIntrinsic(a) // Avoids an executor, which no program would see.
	}
	if ctorObject == nil || !ctorObject.IsConstructor() {
		ThrowNotConstructor(a, "", "the constructor of the new promise", ctor)
	}
	resolve, reject := value.Undefined(), value.Undefined()
	executor := CreateBuiltinFunction(a, executorSteps(&resolve, &reject), executorLength, value.Empty().Value(), a.realm)
	promise := Construct(a, ctorObject, []value.Value{executor.Value()}, nil)
	if !IsCallable(resolve) || !IsCallable(reject) {
		a.ThrowTypeError("the promise executor did not receive functions")
	}
	return &PromiseCapability{Promise: ObjectOf(promise), Resolve: resolve, Reject: reject}
}

// executorSteps returns the steps of the executor of NewPromiseCapability, which take the resolving functions once.
func executorSteps(resolve, reject *value.Value) Behaviour { //nolint:misspell // a name of the specification
	return func(a *Agent, _ value.Value, args []value.Value) value.Value {
		if !resolve.IsUndefined() || !reject.IsUndefined() {
			a.ThrowTypeError("the promise executor was called twice")
		}
		*resolve, *reject = Argument(args, 0), Argument(args, 1)
		return value.Undefined()
	}
}

// NewPromiseCapabilityIntrinsic is NewPromiseCapability(%Promise%), which makes the promise directly, as running the
// intrinsic constructor is unobservable.
func NewPromiseCapabilityIntrinsic(a *Agent) *PromiseCapability {
	promise := NewPromise(a, a.realm.Intrinsic(PromisePrototype))
	resolve, reject := CreateResolvingFunctions(a, promise)
	return &PromiseCapability{Promise: promise, Resolve: resolve.Value(), Reject: reject.Value()}
}

// IsPromise reports whether v has the [[PromiseState]] internal slot.
func IsPromise(v value.Value) bool {
	o := ObjectOf(v)
	return o != nil && o.shape.kind == promiseKind
}

// RejectPromise requires a pending promise.
func RejectPromise(a *Agent, promise *Object, reason value.Value) {
	p := promiseOf(promise)
	reactions := p.rejectReactions
	p.result = reason
	p.fulfillReactions, p.rejectReactions = nil, nil
	p.state = PromiseRejected
	if !p.isHandled {
		a.hostPromiseRejectionTracker(promise, RejectionReject)
	}
	TriggerPromiseReactions(a, reactions, reason)
}

// TriggerPromiseReactions enqueues the job of each reaction in order.
func TriggerPromiseReactions(a *Agent, reactions []*PromiseReaction, arg value.Value) {
	for _, reaction := range reactions {
		job, realm := NewPromiseReactionJob(a, reaction, arg)
		a.hostEnqueuePromiseJob(job, realm)
	}
}

// RejectionOperation is the operation that HostPromiseRejectionTracker reports.
type RejectionOperation uint8

const (
	RejectionReject RejectionOperation = iota
	RejectionHandle
)

func (a *Agent) hostPromiseRejectionTracker(promise *Object, operation RejectionOperation) {
	if a.RejectionTracker != nil {
		a.RejectionTracker(a, promise, operation)
	}
}

// NewPromiseReactionJob returns the job of reaction and the realm it runs in, nil for the current one.
func NewPromiseReactionJob(a *Agent, reaction *PromiseReaction, arg value.Value) (Job, *Realm) {
	job := func(a *Agent) {
		if reaction.Native != nil {
			// Avoids the closure for each await that returning the realm would take.
			saved := a.realm
			a.realm = reaction.Realm
			reaction.Native(a, arg)
			a.realm = saved // Avoids a defer per job, as Catch restores the realm after a throw.
			return
		}
		result, rejected := arg, reaction.Type == ReactionReject
		if !reaction.Handler.IsUndefined() {
			rejected = false
			if thrown := a.Catch(func() { result = Call(a, reaction.Handler, value.Undefined(), arg) }); thrown != nil {
				result, rejected = thrown.Value, true
			}
		}
		if reaction.Capability == nil {
			return
		}
		if rejected {
			Call(a, reaction.Capability.Reject, value.Undefined(), result)
			return
		}
		Call(a, reaction.Capability.Resolve, value.Undefined(), result)
	}
	if reaction.Handler.IsUndefined() {
		return job, nil
	}
	return job, promiseJobRealm(a, ObjectOf(reaction.Handler))
}

// NewPromiseResolveThenableJob returns the job that resolves promise through the then method of thenable, and the
// realm it runs in.
func NewPromiseResolveThenableJob(a *Agent, promise *Object, thenable, then value.Value) (Job, *Realm) {
	job := func(a *Agent) {
		resolve, reject := CreateResolvingFunctions(a, promise)
		if thrown := a.Catch(func() { Call(a, then, thenable, resolve.Value(), reject.Value()) }); thrown != nil {
			Call(a, reject.Value(), value.Undefined(), thrown.Value)
		}
	}
	return job, promiseJobRealm(a, ObjectOf(then))
}

// promiseJobRealm is the realm of callback for a promise job, and the current realm when callback is a revoked proxy.
func promiseJobRealm(a *Agent, callback *Object) *Realm {
	if realm, revoked := functionRealm(a, callback); revoked == nil {
		return realm
	}
	return a.realm
}

// hostEnqueuePromiseJob runs the job with realm as the current realm, or the current one at the time it runs when
// realm is nil.
func (a *Agent) hostEnqueuePromiseJob(job Job, realm *Realm) {
	if realm == nil {
		a.EnqueueMicrotask(job)
		return
	}
	a.EnqueueMicrotask(func(a *Agent) {
		saved := a.realm
		a.realm = realm
		job(a)
		a.realm = saved // Avoids a defer per job, as Catch restores the realm after a throw.
	})
}

// PromiseResolve returns resolution itself when it is a promise whose constructor is ctor.
func PromiseResolve(a *Agent, ctor *Object, resolution value.Value) *Object {
	if IsPromise(resolution) {
		resolutionCtor := ObjectOf(resolution).Get(a, keyConstructor, resolution)
		if value.SameValue(resolutionCtor, ctor.Value()) {
			return ObjectOf(resolution)
		}
	}
	capability := NewPromiseCapability(a, ctor.Value())
	Call(a, capability.Resolve, value.Undefined(), resolution)
	return capability.Promise
}

// PromiseResolveIntrinsic is PromiseResolve(%Promise%, resolution).
func PromiseResolveIntrinsic(a *Agent, resolution value.Value) *Object {
	return PromiseResolve(a, a.realm.Intrinsic(PromiseConstructor), resolution)
}

// PerformPromiseThen returns the promise of resultCapability, and undefined when it is nil.
func PerformPromiseThen(a *Agent, promise *Object, onFulfilled, onRejected value.Value,
	resultCapability *PromiseCapability,
) value.Value {
	if !IsCallable(onFulfilled) {
		onFulfilled = value.Undefined()
	}
	if !IsCallable(onRejected) {
		onRejected = value.Undefined()
	}
	addReactions(a, promise,
		&PromiseReaction{Capability: resultCapability, Type: ReactionFulfill, Handler: onFulfilled},
		&PromiseReaction{Capability: resultCapability, Type: ReactionReject, Handler: onRejected})
	if resultCapability == nil {
		return value.Undefined()
	}
	return resultCapability.Promise.Value()
}

// PerformPromiseThenNative is PerformPromiseThen with Go handlers and no result capability. The handlers run in the
// realm that is current now, as functions made here would.
func PerformPromiseThenNative(a *Agent, promise *Object, onFulfilled, onRejected func(a *Agent, arg value.Value)) {
	addReactions(a, promise,
		&PromiseReaction{Type: ReactionFulfill, Handler: value.Undefined(), Native: onFulfilled, Realm: a.realm},
		&PromiseReaction{Type: ReactionReject, Handler: value.Undefined(), Native: onRejected, Realm: a.realm})
}

// addReactions is the part of PerformPromiseThen after its reactions are made.
func addReactions(a *Agent, promise *Object, fulfill, reject *PromiseReaction) {
	p := promiseOf(promise)
	switch p.state {
	case PromisePending:
		p.fulfillReactions = append(p.fulfillReactions, fulfill)
		p.rejectReactions = append(p.rejectReactions, reject)
	case PromiseFulfilled:
		job, realm := NewPromiseReactionJob(a, fulfill, p.result)
		a.hostEnqueuePromiseJob(job, realm)
	case PromiseRejected:
		if !p.isHandled {
			a.hostPromiseRejectionTracker(promise, RejectionHandle)
		}
		job, realm := NewPromiseReactionJob(a, reject, p.result)
		a.hostEnqueuePromiseJob(job, realm)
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
func NewPromise(a *Agent, proto *Object) *Object {
	p := &promise{result: value.Undefined()}
	InitHeader(a, &p.Object, proto, promiseKind)
	p.slots = p.inline[:0:inlineSlots]
	return &p.Object
}

func promiseOf(o *Object) *promise { return As[promise](o) }

// PromiseStateOf returns the state and the result of the promise o.
func PromiseStateOf(o *Object) (PromiseState, value.Value) {
	p := promiseOf(o)
	return p.state, p.result
}

func PromiseIsHandled(o *Object) bool { return promiseOf(o).isHandled }
