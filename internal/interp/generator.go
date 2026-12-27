// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package interp

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// suspendKind is why a body suspended.
type suspendKind uint8

const (
	suspendAwait    suspendKind = iota // At an await, with the value it awaits.
	suspendYield                       // With a value, which the generator wraps in an iterator result.
	suspendYieldRaw                    // With the iterator result of the inner iterator of a sync yield*.
)

// activation is the suspended state of a generator, an async function or a module with top-level await. Its frame
// lives on the heap.
type activation struct {
	frm      *frame
	body     stmt
	realm    *es.Realm
	weight   int // The weight of the function's calls, kept as the frame goes once the body ends.
	started  bool
	resuming bool
	stack    []int // The positions of the statements around the suspension, outermost last.
	saved    []any // The states of finally blocks and yield* delegations around the suspension.
	mode     es.CompletionType
	sent     value.Value
	out      value.Value
	kind     suspendKind
	caught   value.Value // The value that a catch block that suspends binds when it starts.

	gen        *es.Generator         // A generator object, sync or async.
	async      bool                  // An async function, async generator or module.
	capability *es.PromiseCapability // The promise of an async function or a module.
	caller     *es.Realm             // The realm current when an async generator was resumed.
}

// Resume runs the body of a generator. A sync generator returns its iterator result or its return value, and an
// async one settles its requests itself.
func (act *activation) Resume(a *es.Agent, t es.CompletionType, v value.Value) (value.Value, bool) {
	saved := a.Enter(act.realm, act.weight)
	if act.async {
		act.caller = saved
		act.step(a, t, v)
		a.Leave(saved, act.weight) // Avoids a defer per call, as the catch of a throw restores the depth and the realm.
		return value.Undefined(), false
	}
	act.mode, act.sent = t, v
	act.resuming, act.started = act.started, true
	result, done := value.Undefined(), true
	depth := a.Depth()
	// A throw skips the restore, which the catch that ends the call makes instead.
	act.frm.fn.in.place(depth, act.frm)
	switch act.body(act.frm) {
	case ctlSuspend:
		result, done = act.out, false
		if act.kind == suspendYield {
			result = es.CreateIteratorResultObject(a, act.out, false).Value()
		}
	case ctlReturn:
		result = act.frm.ret
	case ctlNormal, ctlBreak, ctlContinue:
	}
	act.frm.fn.in.restore(depth)
	a.Leave(saved, act.weight) // Avoids a defer per call, as the catch of a throw restores the depth and the realm.
	return result, done
}

func (act *activation) push(i int) { act.stack = append(act.stack, i) }

func (act *activation) pop() int {
	i := act.stack[len(act.stack)-1]
	act.stack = act.stack[:len(act.stack)-1]
	return i
}

func (act *activation) popSaved() any {
	x := act.saved[len(act.saved)-1]
	act.saved = act.saved[:len(act.saved)-1]
	return x
}

func (act *activation) suspend(kind suspendKind, v value.Value) { act.kind, act.out = kind, v }

func (fn *function) newActivation(a *es.Agent, f *es.Function, realm *es.Realm) *activation {
	act := &activation{body: fn.body, realm: realm, weight: fn.weight, async: fn.src.Async}
	frm := &frame{agent: a, fn: fn, obj: f, slots: make([]value.Value, fn.layout.Slots), ret: value.Undefined(), act: act}
	if f != nil {
		frm.caps = f.Captures
	}
	act.frm = frm
	return act
}

// start is the call of a generator or an async function, after OrdinaryCallBindThis.
func (fn *function) start(a *es.Agent, f *es.Function, this value.Value, args []value.Value) value.Value {
	act := fn.newActivation(a, f, f.Realm)
	depth := a.Depth()
	if fn.src.Generator {
		fn.in.place(depth, act.frm)
		fn.prologue(act.frm, this, args, value.Undefined())
		fn.in.restore(depth)
		fallback := es.GeneratorPrototype
		if fn.src.Async {
			fallback = es.AsyncGeneratorPrototype
		}
		proto := es.GetPrototypeFromConstructor(a, &f.Object, fallback)
		act.gen = es.NewGenerator(a, proto, act, fn.src.Async)
		return act.gen.Value()
	}
	act.capability = es.NewPromiseCapabilityIntrinsic(a)
	fn.in.place(depth, act.frm)
	thrown := a.Catch(func() { fn.prologue(act.frm, this, args, value.Undefined()) })
	fn.in.restore(depth)
	if thrown != nil {
		es.Call(a, act.capability.Reject, value.Undefined(), thrown.Value)
		return act.capability.Promise.Value()
	}
	act.step(a, es.CompletionNormal, value.Undefined())
	return act.capability.Promise.Value()
}

// resumeFromJob continues an async activation from a promise job.
func (act *activation) resumeFromJob(a *es.Agent, t es.CompletionType, v value.Value) {
	saved := a.Enter(act.realm, act.weight)
	act.caller = saved
	act.step(a, t, v)
	a.Leave(saved, act.weight) // Avoids a defer per call, as the catch of a throw restores the depth and the realm.
}

func (act *activation) step(a *es.Agent, t es.CompletionType, val value.Value) {
	for {
		act.mode, act.sent = t, val
		act.resuming, act.started = act.started, true
		var result ctl
		interpreter, depth := act.frm.fn.in, a.Depth()
		interpreter.place(depth, act.frm)
		thrown := a.Catch(func() { result = act.body(act.frm) })
		if thrown != nil || result != ctlSuspend {
			interpreter.restore(depth) // Keeps the settling out of the body's context, as AsyncBlockStart does.
		}
		if thrown != nil {
			act.complete(a, es.CompletionThrow, thrown.Value)
			return
		}
		switch result {
		case ctlSuspend:
		case ctlReturn:
			act.complete(a, es.CompletionNormal, act.frm.ret)
			return
		case ctlNormal, ctlBreak, ctlContinue:
			act.complete(a, es.CompletionNormal, value.Undefined())
			return
		}
		// Keeps the body's frame in the pool through Await and AsyncGeneratorYield, which run with its context.
		if act.kind == suspendYield {
			req, next := act.gen.AsyncGeneratorYield(a, act.out, act.caller)
			interpreter.restore(depth)
			if !next {
				return
			}
			t, val = req.Type, req.Value
			continue
		}
		var promise *es.Object
		if thrown := a.Catch(func() { promise = es.PromiseResolveIntrinsic(a, act.out) }); thrown != nil {
			interpreter.restore(depth)
			t, val = es.CompletionThrow, thrown.Value
			continue
		}
		es.PerformPromiseThenNative(a, promise,
			func(a *es.Agent, val value.Value) { act.resumeFromJob(a, es.CompletionNormal, val) },
			func(a *es.Agent, reason value.Value) { act.resumeFromJob(a, es.CompletionThrow, reason) })
		interpreter.restore(depth)
		return
	}
}

// complete settles an async body that ended.
func (act *activation) complete(a *es.Agent, t es.CompletionType, val value.Value) {
	act.frm, act.body = nil, nil
	if act.gen != nil {
		act.gen.FinishAsyncBody(a, t, val)
		return
	}
	if t == es.CompletionThrow {
		es.Call(a, act.capability.Reject, value.Undefined(), val)
		return
	}
	es.Call(a, act.capability.Resolve, value.Undefined(), val)
}

// The phases of a yield* delegation.
const (
	delegateAwaitInner = iota
	delegateYielded
	delegateAwaitReceived
	delegateAwaitReturnValue
	delegateAwaitClose
)

type delegation struct {
	rec      *es.IteratorRecord
	async    bool
	phase    int
	mode     es.CompletionType
	received value.Value
}

//nolint:gochecknoglobals // keys of the iterator protocol, interned once for the process
var (
	keyThrow  = value.KeyFromGo("throw")
	keyReturn = value.KeyFromGo("return")
)

func yieldStar(arg expr, name string, async bool) rexpr {
	return func(frm *frame) (value.Value, ctl) {
		act := frm.act
		if !act.resuming {
			kind := es.IteratorSync
			if async {
				kind = es.IteratorAsync
			}
			d := &delegation{rec: es.GetIterator(frm.agent, arg(frm), kind, name, ""), async: async, received: value.Undefined()}
			return d.call(frm)
		}
		act.resuming = false
		d, _ := act.popSaved().(*delegation)
		return d.resumed(frm)
	}
}

func (d *delegation) resumed(frm *frame) (value.Value, ctl) {
	act, a := frm.act, frm.agent
	if d.phase != delegateYielded && d.phase != delegateAwaitReceived && act.mode == es.CompletionThrow {
		a.Throw(act.sent)
	}
	switch d.phase {
	case delegateAwaitInner:
		return d.check(frm, act.sent)
	case delegateYielded:
		if d.async && act.mode == es.CompletionReturn {
			return d.suspend(frm, delegateAwaitReceived, suspendAwait, act.sent)
		}
		d.mode, d.received = act.mode, act.sent
	case delegateAwaitReceived:
		d.mode, d.received = es.CompletionReturn, act.sent
		if act.mode == es.CompletionThrow {
			d.mode = es.CompletionThrow
		}
	case delegateAwaitReturnValue:
		frm.ret = act.sent
		return value.Undefined(), ctlReturn
	case delegateAwaitClose:
		es.CheckReturnResult(a, act.sent)
		es.ThrowNoThrowMethod(a)
	}
	return d.call(frm)
}

func (d *delegation) suspend(frm *frame, phase int, kind suspendKind, v value.Value) (value.Value, ctl) {
	d.phase = phase
	frm.act.suspend(kind, v)
	frm.act.saved = append(frm.act.saved, d)
	return value.Undefined(), ctlSuspend
}

// call sends the received completion to the inner iterator.
func (d *delegation) call(frm *frame) (value.Value, ctl) {
	a := frm.agent
	iterator := d.rec.Iterator.Value()
	var inner value.Value
	switch d.mode {
	case es.CompletionNormal:
		inner = es.Call(a, d.rec.NextMethod, iterator, d.received)
	case es.CompletionThrow:
		throw := es.GetMethod(a, iterator, keyThrow, "", "", nil)
		if throw.IsUndefined() {
			return d.noThrow(frm)
		}
		inner = es.Call(a, throw, iterator, d.received)
	case es.CompletionReturn:
		ret := es.GetMethod(a, iterator, keyReturn, "", "", nil)
		if ret.IsUndefined() {
			if d.async {
				return d.suspend(frm, delegateAwaitReturnValue, suspendAwait, d.received)
			}
			frm.ret = d.received
			return value.Undefined(), ctlReturn
		}
		inner = es.Call(a, ret, iterator, d.received)
	}
	if d.async {
		return d.suspend(frm, delegateAwaitInner, suspendAwait, inner)
	}
	return d.check(frm, inner)
}

// noThrow closes an inner iterator that has no throw method, and throws TypeError.
func (d *delegation) noThrow(frm *frame) (value.Value, ctl) {
	a := frm.agent
	if d.async {
		iterator := d.rec.Iterator.Value()
		if ret := es.GetMethod(a, iterator, keyReturn, "", "", nil); !ret.IsUndefined() {
			return d.suspend(frm, delegateAwaitClose, suspendAwait, es.Call(a, ret, iterator))
		}
	} else {
		es.IteratorClose(a, d.rec)
	}
	es.ThrowNoThrowMethod(a)
	return value.Undefined(), ctlNormal
}

// check takes the result of the inner iterator.
func (d *delegation) check(frm *frame, inner value.Value) (value.Value, ctl) {
	a := frm.agent
	result := es.CheckIteratorResult(a, inner)
	if es.IteratorComplete(a, result) {
		v := es.IteratorValue(a, result)
		if d.mode == es.CompletionReturn {
			frm.ret = v
			return value.Undefined(), ctlReturn
		}
		return v, ctlNormal
	}
	if d.async {
		return d.suspend(frm, delegateYielded, suspendYield, es.IteratorValue(a, result))
	}
	return d.suspend(frm, delegateYielded, suspendYieldRaw, inner)
}
