// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package interp

import (
	"slices"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/exec"
	"github.com/tom96da/esgo/internal/ir"
	"github.com/tom96da/esgo/internal/value"
)

type (
	expr func(frm *frame) value.Value
	stmt func(frm *frame) ctl
)

// ctl is how a statement completes.
type ctl uint8

const (
	ctlNormal   ctl = iota // To the next statement.
	ctlBreak               // To the Loop or Label whose ID is in the frame's label.
	ctlContinue            // To the Loop whose ID is in the frame's label.
	ctlReturn              // With the value in the frame's ret.
	ctlSuspend             // At a yield or an await, which the frame's activation describes.
)

// frame is the activation of a function, or of top-level code.
type frame struct {
	agent *es.Agent
	fn    *function
	obj   *es.Function // The running function object, nil for top-level code.
	slots []value.Value
	caps  []*es.Cell
	label int
	ret   value.Value
	act   *activation // The suspended state of a generator or an async function.
	// The names that functions in blocks declared as vars (B.3.2) in the declaration instantiation of script or eval
	// code.
	defs map[string]bool
}

// function is the compiled code of an IR function in one agent.
type function struct {
	in       *Interp
	src      *ir.Function
	unit     *unit
	code     *es.Code
	compiled bool

	layout     exec.Layout
	mapped     []int // The slot that index i of a mapped arguments object aliases, and -1 for none.
	paramScope scopeEntry
	paramInit  stmt
	body       stmt
	resumable  bool // The body is a generator or async, compiled to resumable closures.
	weight     int  // The weight of a call in the depth limit.
}

// function returns the record of src, a function of the unit, creating it on first need.
func (u *unit) function(src *ir.Function) *function {
	fn := u.funcs[src]
	if fn == nil {
		fn = &function{in: u.in, src: src, unit: u}
		fn.code = u.codes.Of(src)
		u.funcs[src] = fn
	}
	return fn
}

// stub fills the code slot of src with entries that compile it on the first call.
func (u *unit) stub(src *ir.Function, code *es.Code) {
	code.CallN = func(a *es.Agent, f *es.Function, this value.Value, args []value.Value) value.Value {
		return u.compiled(src).callN(a, f, this, args)
	}
	if isConstructor(src) {
		code.Construct = func(a *es.Agent, f *es.Function, args []value.Value, newTarget *es.Object) value.Value {
			return u.compiled(src).construct(a, f, args, newTarget)
		}
	}
}

func isConstructor(src *ir.Function) bool {
	switch src.Kind {
	case ir.FuncNormal:
		return !src.Generator && !src.Async
	case ir.FuncClassCtor, ir.FuncDerivedCtor:
		return true
	case ir.FuncArrow, ir.FuncMethod, ir.FuncGetter, ir.FuncSetter, ir.FuncClassInit, ir.FuncScript, ir.FuncModule,
		ir.FuncEval:
	}
	return false
}

// compiled returns the compiled record of src, and replaces the stub entries of its code slot.
func (u *unit) compiled(src *ir.Function) *function {
	fn := u.function(src)
	if !fn.compiled {
		fn.compile()
		fn.code.CallN = fn.callN
		if fn.code.Construct != nil {
			fn.code.Construct = fn.construct
		}
	}
	return fn
}

// push takes the frame of a call at the current depth with its slots on the value stack. The function object f is nil
// for top-level code.
func (fn *function) push(a *es.Agent, f *es.Function, caps []*es.Cell) (*frame, es.StackMark) {
	frm := fn.in.frameAt(a.Depth()) // Avoids allocating a frame per call.
	mark := a.Stack.Mark()
	// Avoids writing the whole frame, whose other fields are empty or written before they are read.
	frm.fn, frm.obj, frm.caps, frm.ret = fn, f, caps, value.Undefined()
	frm.slots = a.Stack.Alloc(fn.layout.Slots)
	return frm, mark
}

// release keeps a frame whose call ended from holding what the call used until another call takes the frame. The slots
// are cleared with the value stack.
func (frm *frame) release() {
	frm.fn, frm.obj, frm.caps, frm.ret, frm.defs = nil, nil, nil, value.Undefined(), nil
}

func (fn *function) callN(a *es.Agent, fobj *es.Function, this value.Value, args []value.Value) value.Value {
	a.Safepoint()
	saved := a.Enter(fobj.Realm, fn.weight)
	if kind := fn.src.Kind; kind == ir.FuncClassCtor || kind == ir.FuncDerivedCtor {
		es.ThrowClassConstructorCall(a, fn.src.Name)
	}
	if fn.resumable {
		v := fn.start(a, fobj, fn.ordinaryCallBindThis(a, this), args)
		a.Leave(saved, fn.weight) // Avoids a defer per call, as the catch of a throw restores the depth and the realm.
		return v
	}
	frm, mark := fn.push(a, fobj, fobj.Captures)
	fn.prologue(frm, fn.ordinaryCallBindThis(a, this), args, value.Undefined())
	v := value.Undefined()
	if fn.body(frm) == ctlReturn {
		v = frm.ret
	}
	frm.release()
	a.Stack.Release(mark)
	a.Leave(saved, fn.weight) // Avoids a defer per call, as the catch of a throw restores the depth and the realm.
	return v
}

// ordinaryCallBindThis runs in the callee's realm.
func (fn *function) ordinaryCallBindThis(a *es.Agent, this value.Value) value.Value {
	switch {
	case fn.layout.Special.This < 0 || fn.src.Strict:
		return this
	case this.IsNullish():
		return a.Realm().GlobalObject().Value()
	}
	return es.ToObject(a, this, "").Value()
}

func (fn *function) construct(a *es.Agent, fobj *es.Function, args []value.Value, newTarget *es.Object) value.Value {
	a.Safepoint()
	derived := fn.src.Kind == ir.FuncDerivedCtor
	if derived && fn.src.DefaultCtor {
		return es.DerivedDefaultConstructor(a, fobj, args, newTarget)
	}
	this := value.Uninitialized()
	if !derived {
		this = es.OrdinaryCreateFromConstructor(a, newTarget, es.ObjectPrototype).Value()
	}
	saved := a.Enter(fobj.Realm, fn.weight)
	if !derived {
		es.InitializeInstanceElements(a, es.ObjectOf(this), fobj)
	}
	frm, mark := fn.push(a, fobj, fobj.Captures)
	fn.prologue(frm, this, args, newTarget.Value())
	result := value.Undefined()
	if fn.body(frm) == ctlReturn {
		result = frm.ret
	}
	if derived {
		this = frm.get(fn.layout.Special.This)
	}
	frm.release()
	a.Stack.Release(mark)
	a.Leave(saved, fn.weight) // Avoids a defer per call, as the catch of a throw restores the depth and the realm.
	if derived {
		return es.DerivedConstructResult(a, result, this)
	}
	if result.IsObject() {
		return result
	}
	return this
}

// prologue binds the parameters and the special bindings, as FunctionDeclarationInstantiation does.
func (fn *function) prologue(frm *frame, this value.Value, args []value.Value, newTarget value.Value) {
	fn.paramScope.enterLocals(frm)
	special := &fn.layout.Special
	if special.This >= 0 {
		frm.init(special.This, this)
	}
	if special.NewTarget >= 0 {
		frm.init(special.NewTarget, newTarget)
	}
	if special.Home >= 0 {
		home := value.Undefined()
		if frm.obj.HomeObject != nil {
			home = frm.obj.HomeObject.Value()
		}
		frm.init(special.Home, home)
	}
	if special.Self >= 0 {
		frm.init(special.Self, frm.obj.Value())
	}
	if special.Arguments >= 0 {
		frm.init(special.Arguments, fn.arguments(frm, args).Value())
	}
	for i, slot := range fn.layout.Params {
		v := value.Undefined()
		if i < len(args) {
			v = args[i]
		}
		frm.init(slot, v)
	}
	if fn.layout.Rest >= 0 {
		var rest []value.Value
		if len(args) > len(fn.layout.Params) {
			rest = slices.Clone(args[len(fn.layout.Params):]) // The array keeps the list, and args may be on the value stack.
		}
		frm.init(fn.layout.Rest, es.CreateArrayFromList(frm.agent, rest).Value())
	}
	fn.paramScope.enterFuncs(frm)
	if fn.paramInit != nil {
		fn.paramInit(frm)
	}
}

func (fn *function) arguments(frm *frame, args []value.Value) *es.Object {
	if !fn.src.MappedArguments {
		return es.CreateUnmappedArgumentsObject(frm.agent, args)
	}
	cells := make([]*es.Cell, len(fn.mapped))
	for i, slot := range fn.mapped {
		if slot >= 0 {
			cells[i] = es.CellOf(frm.slots[slot])
		}
	}
	return es.CreateMappedArgumentsObject(frm.agent, frm.obj, cells, args)
}

// get reads a local without a check.
func (frm *frame) get(slot int) value.Value {
	if frm.fn.layout.Boxed[slot] {
		return es.CellOf(frm.slots[slot]).V
	}
	return frm.slots[slot]
}

// init writes a local without a check.
func (frm *frame) init(slot int, v value.Value) {
	if frm.fn.layout.Boxed[slot] {
		es.CellOf(frm.slots[slot]).V = v
		return
	}
	frm.slots[slot] = v
}
