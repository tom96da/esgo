// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"slices"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// Object Objects (20.1).

// objectConstructor is the Object constructor. Its methods are the functions of Object.
type objectConstructor struct{}

// objectPrototype is the this value of the methods of Object.prototype, which take any value.
type objectPrototype struct{ this value.Value }

func asObjectPrototype(_ *es.Agent, v value.Value) (objectPrototype, bool) {
	return objectPrototype{v}, true
}

var objectBuiltin = es.BuiltinClass{
	Name: "Object",
	Constructor: &es.BuiltinConstructor[objectConstructor]{
		Intrinsic: es.ObjectConstructor,
		Length:    1,
		Construct: objectConstructor.construct,
		Properties: []es.Property[objectConstructor]{
			{Name: "defineProperty", Length: 3, Method: objectConstructor.defineProperty},
			{Name: "getOwnPropertyDescriptor", Length: 2, Method: objectConstructor.getOwnPropertyDescriptor},
			{Name: "getOwnPropertyNames", Length: 1, Method: objectConstructor.getOwnPropertyNames},
			{Name: "getPrototypeOf", Length: 1, Method: objectConstructor.getPrototypeOf},
			{Name: "prototype", Value: es.ObjectPrototype, Attrs: es.ConstantAttrs},
		},
	},
	Prototype: &es.BuiltinObject[objectPrototype]{
		Intrinsic: es.ObjectPrototype,
		Proto:     es.NullProto,
		This:      asObjectPrototype,
		Properties: []es.Property[objectPrototype]{
			{Name: "constructor", Value: es.ObjectConstructor},
			{Name: "hasOwnProperty", Length: 1, Method: objectPrototype.hasOwnProperty},
			{Name: "propertyIsEnumerable", Length: 1, Method: objectPrototype.propertyIsEnumerable},
			{Name: "toString", Method: objectPrototype.toString},
			{Name: "valueOf", Method: objectPrototype.valueOf},
			{Name: "__proto__", Getter: objectPrototype.getProto, Setter: objectPrototype.setProto},
		},
	},
}

func (objectConstructor) construct(c *es.Agent, args []value.Value, newTarget *es.Object) value.Value {
	if newTarget != nil && newTarget != c.Realm().Intrinsic(es.ObjectConstructor) {
		return es.OrdinaryCreateFromConstructor(c, newTarget, es.ObjectPrototype).Value()
	}
	v := es.Argument(args, 0)
	if v.IsNullish() {
		return es.NewObject(c, c.Realm().Intrinsic(es.ObjectPrototype)).Value()
	}
	return es.ToObject(c, v).Value()
}

func (objectConstructor) defineProperty(c *es.Agent, args []value.Value) value.Value {
	obj := es.ObjectOf(es.Argument(args, 0))
	if obj == nil {
		c.ThrowTypeError(es.NotA("the target of Object.defineProperty", es.Argument(args, 0), "an object"))
	}
	k := es.ToPropertyKey(c, es.Argument(args, 1))
	es.DefinePropertyOrThrow(c, obj, k, es.ToPropertyDescriptor(c, es.Argument(args, 2)))
	return obj.Value()
}

func (objectConstructor) getOwnPropertyDescriptor(c *es.Agent, args []value.Value) value.Value {
	obj := es.ToObject(c, es.Argument(args, 0))
	k := es.ToPropertyKey(c, es.Argument(args, 1))
	desc, ok := obj.GetOwnProperty(c, k)
	if !ok {
		return value.Undefined()
	}
	return es.FromPropertyDescriptor(c, desc).Value()
}

func (objectConstructor) getOwnPropertyNames(c *es.Agent, args []value.Value) value.Value {
	keys := es.ToObject(c, es.Argument(args, 0)).OwnPropertyKeys(c)
	return arrayOfKeys(c, slices.DeleteFunc(keys, value.Key.IsSymbol))
}

func (objectConstructor) getPrototypeOf(c *es.Agent, args []value.Value) value.Value {
	return orNull(es.ToObject(c, es.Argument(args, 0)).GetPrototypeOf(c))
}

func (recv objectPrototype) hasOwnProperty(c *es.Agent, args []value.Value) value.Value {
	k := es.ToPropertyKey(c, es.Argument(args, 0))
	return value.Bool(es.HasOwnProperty(c, es.ToObject(c, recv.this), k))
}

func (recv objectPrototype) propertyIsEnumerable(c *es.Agent, args []value.Value) value.Value {
	k := es.ToPropertyKey(c, es.Argument(args, 0))
	desc, ok := es.ToObject(c, recv.this).GetOwnProperty(c, k)
	return value.Bool(ok && desc.Attrs&es.AttrEnumerable != 0)
}

func (recv objectPrototype) toString(c *es.Agent, _ []value.Value) value.Value {
	switch {
	case recv.this.IsUndefined():
		return goValue("[object Undefined]")
	case recv.this.IsNull():
		return goValue("[object Null]")
	}
	obj := es.ToObject(c, recv.this)
	tag := obj.Get(c, keyToStringTag, obj.Value())
	if !tag.IsString() {
		tag = goValue(builtinTag(obj))
	}
	return es.Concat(c, es.GoString("[object "), tag.Str(), es.GoString("]")).Value()
}

// builtinTag is the tag that Object.prototype.toString gives obj by its internal slots.
func builtinTag(obj *es.Object) string {
	p, wrapped := es.PrimitiveOf(obj)
	switch {
	case es.IsArray(obj.Value()):
		return "Array"
	case es.IsArguments(obj):
		return "Arguments"
	case obj.IsCallable():
		return "Function"
	case es.IsError(obj):
		return "Error"
	case wrapped && p.IsBoolean():
		return "Boolean"
	case wrapped && p.IsNumber():
		return "Number"
	case wrapped && p.IsString():
		return "String"
	case obj.Kind() == dateKind:
		return dateKind.Name
	}
	return "Object"
}

func (recv objectPrototype) valueOf(c *es.Agent, _ []value.Value) value.Value {
	return es.ToObject(c, recv.this).Value()
}

// getProto is the getter of __proto__.
func (recv objectPrototype) getProto(c *es.Agent) value.Value {
	return orNull(es.ToObject(c, recv.this).GetPrototypeOf(c))
}

// setProto is the setter of __proto__.
func (recv objectPrototype) setProto(c *es.Agent, proto value.Value) {
	if recv.this.IsNullish() {
		c.ThrowTypeError(
			es.NotA("the this value of Object.prototype.__proto__", recv.this, "a value that converts to an object"))
	}
	obj := es.ObjectOf(recv.this)
	if obj == nil || !proto.IsObject() && !proto.IsNull() {
		return
	}
	if !obj.SetPrototypeOf(c, es.ObjectOf(proto)) {
		c.ThrowTypeError("the prototype of the object cannot be changed")
	}
}
