// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package interp

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/exec"
	"github.com/tom96da/esgo/internal/ir"
	"github.com/tom96da/esgo/internal/value"
)

//nolint:gochecknoglobals // a key interned once for the process
var keyLength = value.KeyFromGo("length")

// propKey compiles a property key, which ToPropertyKey converts.
func (cp *compiler) propKey(e ir.Expr) func(frm *frame) value.Key {
	if k, ok := propertyKey(e); ok {
		return func(*frame) value.Key { return k }
	}
	x := cp.expr(e)
	return func(frm *frame) value.Key { return es.ToPropertyKey(frm.agent, x(frm)) }
}

// propValue compiles the value of a property, which a method or an anonymous function takes its name from.
func (cp *compiler) propValue(p *ir.Prop) func(frm *frame, obj *es.Object, k value.Key) value.Value {
	prefix := ""
	switch p.Kind {
	case ir.PropGetter:
		prefix = "get"
	case ir.PropSetter:
		prefix = "set"
	case ir.PropInit, ir.PropProto, ir.PropSpread:
	}
	if clo, ok := p.Value.(*ir.Closure); ok && (p.SetName || clo.Fn.Kind != ir.FuncNormal && clo.Fn.Kind != ir.FuncArrow) {
		src := clo.Fn
		method := src.Kind == ir.FuncMethod || src.Kind == ir.FuncGetter || src.Kind == ir.FuncSetter
		return func(frm *frame, obj *es.Object, k value.Key) value.Value {
			var home *es.Object
			if method {
				home = obj
			}
			f := frm.closure(src, home)
			exec.FinishFunction(frm.agent, f, src, k.Value(), prefix)
			return f.Value()
		}
	}
	if class, ok := p.Value.(*ir.Class); ok && p.SetName {
		def := cp.classDefinition(class)
		return func(frm *frame, _ *es.Object, k value.Key) value.Value { return def(frm, k.Value()) }
	}
	x := cp.expr(p.Value)
	return func(frm *frame, _ *es.Object, _ value.Key) value.Value { return x(frm) }
}

func (cp *compiler) objectLit(node *ir.ObjectLit) expr {
	props := make([]func(frm *frame, obj *es.Object), len(node.Props))
	for i := range node.Props {
		props[i] = cp.prop(&node.Props[i])
	}
	return func(frm *frame) value.Value {
		obj := es.OrdinaryObjectCreate(frm.agent, frm.agent.Realm().Intrinsic(es.ObjectPrototype))
		for _, p := range props {
			p(frm, obj)
		}
		return obj.Value()
	}
}

func (cp *compiler) prop(p *ir.Prop) func(frm *frame, obj *es.Object) {
	switch p.Kind {
	case ir.PropSpread:
		x := cp.expr(p.Value)
		return func(frm *frame, obj *es.Object) { es.CopyDataProperties(frm.agent, obj, x(frm), nil) }
	case ir.PropProto:
		x := cp.expr(p.Value)
		return func(frm *frame, obj *es.Object) {
			v := x(frm)
			if v.IsObject() || v.IsNull() {
				obj.SetPrototypeOf(frm.agent, es.ObjectOf(v))
			}
		}
	case ir.PropGetter, ir.PropSetter:
		key, val, getter := cp.propKey(p.Key), cp.propValue(p), p.Kind == ir.PropGetter
		return func(frm *frame, obj *es.Object) {
			k := key(frm)
			f := val(frm, obj, k)
			desc := es.PropertyDescriptor{
				Attrs: es.AttrEnumerable | es.AttrConfigurable, Has: es.HasEnumerable | es.HasConfigurable,
			}
			if getter {
				desc.Getter, desc.Has = f, desc.Has|es.HasGetter
			} else {
				desc.Setter, desc.Has = f, desc.Has|es.HasSetter
			}
			es.DefinePropertyOrThrow(frm.agent, obj, k, desc)
		}
	case ir.PropInit:
	}
	key, val := cp.propKey(p.Key), cp.propValue(p)
	return func(frm *frame, obj *es.Object) {
		k := key(frm)
		es.CreateDataPropertyOrThrow(frm.agent, obj, k, val(frm, obj, k))
	}
}

func (cp *compiler) arrayLit(node *ir.ArrayLit) expr {
	elems := cp.args(node.Elems)
	holes := false
	for _, e := range node.Elems {
		holes = holes || e == nil
	}
	if !holes {
		elems.plain = false // The array keeps the list, which the value stack must not hold.
		return func(frm *frame) value.Value { return es.CreateArrayFromList(frm.agent, elems.eval(frm)).Value() }
	}
	return func(frm *frame) value.Value { return elems.withHoles(frm).Value() }
}

// withHoles evaluates the elements of an array literal with elisions.
func (args *argList) withHoles(frm *frame) *es.Object {
	a := frm.agent
	array := es.ArrayCreate(a, 0, nil)
	index := uint32(0)
	add := func(v value.Value) {
		es.CreateDataPropertyOrThrow(a, array, value.IndexKey(index), v)
		index++
	}
	for i, elem := range args.exprs {
		switch {
		case elem == nil:
			index++
		case args.spread[i] == spreadIterate:
			rec := es.GetIterator(a, elem(frm), es.IteratorSync, args.names[i], "")
			for {
				v, ok := es.IteratorStepValue(a, rec)
				if !ok {
					break
				}
				add(v)
			}
		case args.spread[i] == spreadList:
			for _, v := range internalList(elem(frm)) {
				add(v)
			}
		default:
			add(elem(frm))
		}
	}
	es.Set(a, array, keyLength, value.Number(float64(index)), true)
	return array
}

func (*compiler) closure(node *ir.Closure) expr {
	src := node.Fn
	name := nameValue(src.Name)
	return func(frm *frame) value.Value {
		f := frm.closure(src, nil)
		exec.FinishFunction(frm.agent, f, src, name, "")
		return f.Value()
	}
}
