// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package interp

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/ir"
	"github.com/tom96da/esgo/internal/value"
)

// spreadKind is how an element of a list is evaluated.
type spreadKind uint8

const (
	spreadNone    spreadKind = iota // Not a spread.
	spreadIterate                   // A spread of an iterable.
	spreadList                      // A spread of the internal list that %IteratorToList made.
)

// argList evaluates an argument list. Without spreads it takes the values from the value stack, which the caller
// releases after the call, so a callee that keeps the list copies it.
type argList struct {
	exprs  []expr
	spread []spreadKind
	names  []string // The source name of each spread, which a value that is not iterable is reported by.
	plain  bool
}

func (cp *compiler) args(list []ir.Expr) *argList {
	compiled := &argList{
		exprs: make([]expr, len(list)), spread: make([]spreadKind, len(list)), names: make([]string, len(list)),
		plain: true,
	}
	for i, arg := range list {
		if arg == nil {
			continue
		}
		if sp, ok := arg.(*ir.Spread); ok {
			compiled.exprs[i], compiled.names[i] = cp.expr(sp.X), sp.SourceName
			compiled.spread[i] = spreadIterate
			if sp.List {
				compiled.spread[i] = spreadList
			}
			compiled.plain = false
			continue
		}
		compiled.exprs[i] = cp.expr(arg)
	}
	return compiled
}

func (args *argList) eval(frm *frame) []value.Value {
	if args.plain {
		values := frm.agent.Stack.Alloc(len(args.exprs))
		for i, x := range args.exprs {
			values[i] = x(frm)
		}
		return values
	}
	var values es.List[value.Value]
	for i, x := range args.exprs {
		arg := x(frm)
		switch args.spread[i] {
		case spreadNone:
			values.Append(arg)
		case spreadIterate:
			rec := es.GetIterator(frm.agent, arg, es.IteratorSync, args.names[i], "")
			es.AppendIteratorValues(frm.agent, rec, &values)
		case spreadList:
			for _, next := range internalList(arg) {
				values.Append(next)
			}
		}
	}
	return values.Slice()
}

func internalList(v value.Value) []value.Value {
	list, _ := es.InternalOf(v).V.([]value.Value)
	return list
}

// callee compiles the callee of a call, which gives the function and the this value.
func (cp *compiler) callee(target ir.Expr) func(frm *frame) (value.Value, value.Value) {
	switch node := target.(type) {
	case *ir.Member:
		obj, name := cp.expr(node.Obj), node.SourceName // Avoids a read through the node at each evaluation.
		if k, ok := propertyKey(node.Key); ok {
			return func(frm *frame) (value.Value, value.Value) {
				base := obj(frm)
				if o := es.ObjectOf(base); o != nil { // Avoids ToObject for a base that is an object.
					return o.Get(frm.agent, k, base), base
				}
				return es.GetV(frm.agent, base, k, name), base
			}
		}
	case *ir.Ident:
		if node.Ref.Kind != ir.RefDynamic {
			get := cp.expr(node)
			return func(frm *frame) (value.Value, value.Value) { return get(frm), value.Undefined() }
		}
	case *ir.SuperMember, *ir.PrivateMember:
	default:
		get := cp.expr(target)
		return func(frm *frame) (value.Value, value.Value) { return get(frm), value.Undefined() }
	}
	ref := cp.reference(target)
	return func(frm *frame) (value.Value, value.Value) {
		r := ref(frm)
		return r.getValue(frm), r.thisValue()
	}
}

func (cp *compiler) call(node *ir.Call) expr {
	args := cp.args(node.Args)
	name := node.SourceName // Avoids a read through the node at each evaluation.
	if node.This != nil {
		this, f := cp.expr(node.This), cp.expr(node.Callee)
		return func(frm *frame) value.Value {
			t := this(frm)
			return callWith(frm, f(frm), t, args, name)
		}
	}
	callee := cp.callee(node.Callee)
	return func(frm *frame) value.Value {
		f, this := callee(frm)
		return callWith(frm, f, this, args, name)
	}
}

func callWith(frm *frame, f, this value.Value, args *argList, name string) value.Value {
	a := frm.agent
	mark := a.Stack.Mark()
	list := args.eval(frm)
	o := es.ObjectOf(f)
	if o == nil || !o.IsCallable() {
		es.ThrowNotCallable(a, name, "", f)
	}
	var v value.Value
	if fn := es.FunctionOf(o); fn != nil { // Avoids the call through the kind for a function object.
		v = fn.Code.CallN(a, fn, this, list)
	} else {
		v = o.Kind().Call(a, o, this, list)
	}
	a.Stack.Release(mark)
	return v
}

func (cp *compiler) newExpr(node *ir.New) expr {
	// Avoids a read through the node at each evaluation.
	callee, args, name := cp.expr(node.Callee), cp.args(node.Args), node.SourceName
	return func(frm *frame) value.Value {
		a := frm.agent
		f := callee(frm)
		mark := a.Stack.Mark()
		list := args.eval(frm)
		o := es.ObjectOf(f)
		if o == nil || !o.IsConstructor() {
			es.ThrowNotConstructor(a, name, "", f)
		}
		v := es.Construct(a, o, list, nil)
		a.Stack.Release(mark)
		return v
	}
}

func (cp *compiler) superCall(node *ir.SuperCall) expr {
	self, newTarget, this := cp.binding(node.Self), cp.binding(node.NewTarget), cp.binding(node.This)
	args := cp.args(node.Args)
	var early expr
	if node.Func != nil {
		early = cp.expr(node.Func)
	}
	return func(frm *frame) value.Value {
		a := frm.agent
		newTargetValue := newTarget.read(frm)
		var ctor value.Value
		if early != nil {
			ctor = early(frm)
		} else {
			ctor = es.GetSuperConstructor(a, self.read(frm))
		}
		mark := a.Stack.Mark()
		list := args.eval(frm)
		o := es.CheckSuperConstructor(a, ctor)
		result := es.Construct(a, o, list, es.ObjectOf(newTargetValue))
		a.Stack.Release(mark)
		if !this.read(frm).IsUninitialized() {
			es.ThrowSuperCalledTwice(a)
		}
		this.write(frm, result)
		es.InitializeInstanceElements(a, es.ObjectOf(result), es.FunctionOf(es.ObjectOf(self.read(frm))))
		return result
	}
}
