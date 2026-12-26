// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package interp

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/exec"
	"github.com/tom96da/esgo/internal/ir"
	"github.com/tom96da/esgo/internal/value"
)

// classHeritage is the result of %ClassHeritage, kept in an internal value until the class definition reads it.
func classHeritage(a *es.Agent, superclass value.Value, name string) *es.ClassParents {
	parents := es.ClassHeritage(a, superclass, name)
	return &parents
}

func (cp *compiler) class(node *ir.Class) expr {
	def := cp.classDefinition(node)
	name := nameValue(node.Name)
	return func(frm *frame) value.Value { return def(frm, name) }
}

// classElem is a compiled class element, which defines itself on the prototype or the constructor, or adds a private
// method to a list.
type classElem func(frm *frame, cls *classState)

// classState is the state of one ClassDefinitionEvaluation.
type classState struct {
	proto, f *es.Object
	instance []es.PrivateElement
	static   []es.PrivateElement
}

// classDefinition compiles ClassDefinitionEvaluation, which takes the class name at run time.
func (cp *compiler) classDefinition(node *ir.Class) func(frm *frame, name value.Value) value.Value {
	var entry scopeEntry
	if !node.ScopeEntered {
		entry = cp.scope(node.Scope)
	}
	var superclass expr
	if node.Heritage != nil {
		superclass = cp.expr(node.Heritage)
	}
	elems := make([]classElem, len(node.Elems))
	for i := range node.Elems {
		elems[i] = cp.classElem(&node.Elems[i])
	}
	var inner func(frm *frame, v value.Value)
	if node.Inner != nil {
		inner = cp.binding(ir.LocalRef(node.Inner)).write
	}
	ctor, instanceInit, staticInit := node.Ctor, node.InstanceInit, node.StaticInit
	return func(frm *frame, name value.Value) value.Value {
		entry.enter(frm)
		parents := classParents(frm, superclass, node.HeritageName)
		cls := &classState{proto: es.OrdinaryObjectCreate(frm.agent, parents.Proto)}
		ctorObj := frm.classConstructor(ctor, parents.Constructor, cls.proto, name)
		cls.f = &ctorObj.Object
		for _, el := range elems {
			el(frm, cls)
		}
		if inner != nil {
			inner(frm, ctorObj.Value())
		}
		cls.finish(frm, ctorObj, instanceInit, staticInit)
		return ctorObj.Value()
	}
}

// classParents evaluates the heritage of a class, which the normal form may have checked already.
func classParents(frm *frame, superclass expr, name string) *es.ClassParents {
	a := frm.agent
	if superclass == nil {
		r := a.Realm()
		return &es.ClassParents{Proto: r.Intrinsic(es.ObjectPrototype), Constructor: r.Intrinsic(es.FunctionPrototype)}
	}
	v := superclass(frm)
	if v.IsInternal() {
		parents, _ := es.InternalOf(v).V.(*es.ClassParents)
		return parents
	}
	return classHeritage(a, v, name)
}

// finish gives the constructor its fields and private methods, adds the static private methods and runs the static
// initializer.
func (cls *classState) finish(frm *frame, ctor *es.Function, instanceInit, staticInit *ir.Function) {
	if instanceInit != nil || len(cls.instance) > 0 {
		ctor.Class = &es.ClassFields{PrivateMethods: cls.instance}
		if instanceInit != nil {
			ctor.Class.Init = frm.closure(instanceInit, cls.proto)
		}
	}
	for i := range cls.static {
		es.PrivateMethodOrAccessorAdd(frm.agent, &ctor.Object, &cls.static[i])
	}
	if staticInit != nil {
		es.Call(frm.agent, frm.closure(staticInit, &ctor.Object).Value(), ctor.Value())
	}
}

// classConstructor creates the constructor F of a class with its prototype property.
func (frm *frame) classConstructor(src *ir.Function, parent, proto *es.Object, name value.Value) *es.Function {
	a := frm.agent
	r := a.Realm()
	ctor := es.NewFunction(a, parent, frm.fn.unit.codes.Of(src), r)
	if len(src.Captures) > 0 {
		ctor.Captures = make([]*es.Cell, len(src.Captures))
		for i, capture := range src.Captures {
			ctor.Captures[i] = frm.capture(capture.From)
		}
	}
	ctor.HomeObject = proto
	es.SetFunctionLength(a, &ctor.Object, float64(src.Length))
	es.SetFunctionName(a, &ctor.Object, name, "")
	es.MakeConstructor(a, &ctor.Object, false, proto)
	proto.DefineOwnProperty(a, value.KeyFromGo("constructor"),
		es.DataDescriptor(ctor.Value(), es.AttrWritable|es.AttrConfigurable))
	return ctor
}

func (cp *compiler) classElem(elem *ir.ClassElem) classElem {
	if elem.Kind == ir.ClassFieldKey {
		key, temp := cp.propKey(elem.Key), cp.binding(*elem.KeyTemp)
		return func(frm *frame, _ *classState) { temp.write(frm, key(frm).Value()) }
	}
	src, static, kind := elem.Fn, elem.Static, elem.Kind
	prefix := ""
	switch kind {
	case ir.ClassGetter:
		prefix = "get"
	case ir.ClassSetter:
		prefix = "set"
	case ir.ClassMethod, ir.ClassFieldKey:
	}
	if elem.Private != nil {
		name := cp.binding(*elem.Private)
		return func(frm *frame, cls *classState) {
			pn := es.PrivateNameOf(name.read(frm))
			home := cls.homeFor(static)
			method := frm.closure(src, home)
			exec.FinishFunction(frm.agent, method, src, pn.Description.Value(), prefix)
			addPrivateMethod(cls.privateList(static), pn, kind, method.Value())
		}
	}
	key := cp.propKey(elem.Key)
	return func(frm *frame, cls *classState) {
		k := key(frm)
		home := cls.homeFor(static)
		method := frm.closure(src, home)
		exec.FinishFunction(frm.agent, method, src, k.Value(), prefix)
		desc := es.PropertyDescriptor{Attrs: es.AttrConfigurable, Has: es.HasEnumerable | es.HasConfigurable}
		switch kind {
		case ir.ClassGetter:
			desc.Getter, desc.Has = method.Value(), desc.Has|es.HasGetter
		case ir.ClassSetter:
			desc.Setter, desc.Has = method.Value(), desc.Has|es.HasSetter
		case ir.ClassMethod, ir.ClassFieldKey:
			desc = es.DataDescriptor(method.Value(), es.AttrWritable|es.AttrConfigurable)
		}
		es.DefinePropertyOrThrow(frm.agent, home, k, desc)
	}
}

func (cls *classState) homeFor(static bool) *es.Object {
	if static {
		return cls.f
	}
	return cls.proto
}

func (cls *classState) privateList(static bool) *[]es.PrivateElement {
	if static {
		return &cls.static
	}
	return &cls.instance
}

// addPrivateMethod adds a private method, or a getter or setter that it pairs with an accessor of the same name.
func addPrivateMethod(list *[]es.PrivateElement, name *es.PrivateName, kind ir.ClassElemKind, method value.Value) {
	if kind == ir.ClassMethod {
		*list = append(*list, es.PrivateElement{Key: name, Kind: es.PrivateMethod, Value: method})
		return
	}
	for i := range *list {
		if el := &(*list)[i]; el.Key == name {
			if kind == ir.ClassGetter {
				el.Getter = method
			} else {
				el.Setter = method
			}
			return
		}
	}
	el := es.PrivateElement{Key: name, Kind: es.PrivateAccessor, Getter: value.Undefined(), Setter: value.Undefined()}
	if kind == ir.ClassGetter {
		el.Getter = method
	} else {
		el.Setter = method
	}
	*list = append(*list, el)
}
