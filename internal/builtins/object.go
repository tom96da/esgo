// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"slices"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// Object Objects (20.1).

var keyToString = value.KeyFromGo("toString")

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
			{Name: "assign", Length: 2, Method: objectConstructor.assign},
			{Name: "create", Length: 2, Method: objectConstructor.create},
			{Name: "defineProperties", Length: 2, Method: objectConstructor.defineProperties},
			{Name: "defineProperty", Length: 3, Method: objectConstructor.defineProperty},
			{Name: "entries", Length: 1, Method: objectConstructor.entries},
			{Name: "freeze", Length: 1, Method: objectConstructor.freeze},
			{Name: "fromEntries", Length: 1, Method: objectConstructor.fromEntries},
			{Name: "getOwnPropertyDescriptor", Length: 2, Method: objectConstructor.getOwnPropertyDescriptor},
			{Name: "getOwnPropertyDescriptors", Length: 1, Method: objectConstructor.getOwnPropertyDescriptors},
			{Name: "getOwnPropertyNames", Length: 1, Method: objectConstructor.getOwnPropertyNames},
			{Name: "getOwnPropertySymbols", Length: 1, Method: objectConstructor.getOwnPropertySymbols},
			{Name: "getPrototypeOf", Length: 1, Method: objectConstructor.getPrototypeOf},
			{Name: "groupBy", Length: 2, Method: objectConstructor.groupBy},
			{Name: "hasOwn", Length: 2, Method: objectConstructor.hasOwn},
			{Name: "is", Length: 2, Method: objectConstructor.is},
			{Name: "isExtensible", Length: 1, Method: objectConstructor.isExtensible},
			{Name: "isFrozen", Length: 1, Method: objectConstructor.isFrozen},
			{Name: "isSealed", Length: 1, Method: objectConstructor.isSealed},
			{Name: "keys", Length: 1, Method: objectConstructor.keys},
			{Name: "preventExtensions", Length: 1, Method: objectConstructor.preventExtensions},
			{Name: "prototype", Value: es.ObjectPrototype, Attrs: es.ConstantAttrs},
			{Name: "seal", Length: 1, Method: objectConstructor.seal},
			{Name: "setPrototypeOf", Length: 2, Method: objectConstructor.setPrototypeOf},
			{Name: "values", Length: 1, Method: objectConstructor.values},
		},
	},
	Prototype: &es.BuiltinObject[objectPrototype]{
		Intrinsic: es.ObjectPrototype,
		Proto:     es.NullProto,
		This:      asObjectPrototype,
		Properties: []es.Property[objectPrototype]{
			{Name: "constructor", Value: es.ObjectConstructor},
			{Name: "hasOwnProperty", Length: 1, Method: objectPrototype.hasOwnProperty},
			{Name: "isPrototypeOf", Length: 1, Method: objectPrototype.isPrototypeOf},
			{Name: "propertyIsEnumerable", Length: 1, Method: objectPrototype.propertyIsEnumerable},
			{Name: "toLocaleString", Method: objectPrototype.toLocaleString},
			{Name: "toString", Method: objectPrototype.toString},
			{Name: "valueOf", Method: objectPrototype.valueOf},
			{Name: "__proto__", Getter: objectPrototype.getProto, Setter: objectPrototype.setProto},
			{Name: "__defineGetter__", Length: 2, Method: objectPrototype.defineGetter},
			{Name: "__defineSetter__", Length: 2, Method: objectPrototype.defineSetter},
			{Name: "__lookupGetter__", Length: 1, Method: objectPrototype.lookupGetter},
			{Name: "__lookupSetter__", Length: 1, Method: objectPrototype.lookupSetter},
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

func (objectConstructor) assign(c *es.Agent, args []value.Value) value.Value {
	target := es.ToObject(c, es.Argument(args, 0))
	for _, source := range args[min(1, len(args)):] {
		if source.IsNullish() {
			continue
		}
		from := es.ToObject(c, source)
		for _, k := range from.OwnPropertyKeys(c) {
			c.Safepoint()
			if desc, ok := from.GetOwnProperty(c, k); ok && desc.Attrs&es.AttrEnumerable != 0 {
				es.Set(c, target, k, from.Get(c, k, from.Value()), true)
			}
		}
	}
	return target.Value()
}

func (objectConstructor) create(c *es.Agent, args []value.Value) value.Value {
	proto := es.Argument(args, 0)
	requirePrototype(c, proto, "Object.create")
	obj := es.NewObject(c, es.ObjectOf(proto))
	if properties := es.Argument(args, 1); !properties.IsUndefined() {
		objectDefineProperties(c, obj, properties)
	}
	return obj.Value()
}

func (objectConstructor) defineProperties(c *es.Agent, args []value.Value) value.Value {
	obj := requireObject(c, es.Argument(args, 0), "the target of Object.defineProperties")
	objectDefineProperties(c, obj, es.Argument(args, 1))
	return obj.Value()
}

// objectDefineProperties is ObjectDefineProperties, which defines on obj the properties that the enumerable own
// properties of properties describe.
func objectDefineProperties(c *es.Agent, obj *es.Object, properties value.Value) {
	props := es.ToObject(c, properties)
	type definition struct {
		key  value.Key
		desc es.PropertyDescriptor
	}
	var descriptors []definition
	for _, k := range props.OwnPropertyKeys(c) {
		c.Safepoint()
		if propDesc, ok := props.GetOwnProperty(c, k); ok && propDesc.Attrs&es.AttrEnumerable != 0 {
			descObj := props.Get(c, k, props.Value())
			descriptors = append(descriptors, definition{key: k, desc: es.ToPropertyDescriptor(c, descObj)})
		}
	}
	for _, d := range descriptors {
		c.Safepoint()
		es.DefinePropertyOrThrow(c, obj, d.key, d.desc)
	}
}

func (objectConstructor) defineProperty(c *es.Agent, args []value.Value) value.Value {
	obj := requireObject(c, es.Argument(args, 0), "the target of Object.defineProperty")
	k := es.ToPropertyKey(c, es.Argument(args, 1))
	es.DefinePropertyOrThrow(c, obj, k, es.ToPropertyDescriptor(c, es.Argument(args, 2)))
	return obj.Value()
}

func (objectConstructor) entries(c *es.Agent, args []value.Value) value.Value {
	keys, values := es.EnumerableOwnProperties(c, es.ToObject(c, es.Argument(args, 0)), true)
	entries := make([]value.Value, len(keys))
	for i, k := range keys {
		entries[i] = es.CreateArrayFromList(c, []value.Value{k.Value(), values[i]}).Value()
	}
	return es.CreateArrayFromList(c, entries).Value()
}

func (objectConstructor) freeze(c *es.Agent, args []value.Value) value.Value {
	return setIntegrityLevelOrThrow(c, es.Argument(args, 0), es.Frozen)
}

// setIntegrityLevelOrThrow brings v to the level when it is an object, and returns v. It throws TypeError if v refuses.
func setIntegrityLevelOrThrow(c *es.Agent, v value.Value, level es.IntegrityLevel) value.Value {
	if obj := es.ObjectOf(v); obj != nil && !es.SetIntegrityLevel(c, obj, level) {
		throwStillExtensible(c)
	}
	return v
}

func throwStillExtensible(c *es.Agent) {
	c.ThrowTypeError("the object cannot be made non-extensible")
}

func (objectConstructor) fromEntries(c *es.Agent, args []value.Value) value.Value {
	iterable := es.RequireObjectCoercible(c, es.Argument(args, 0), "")
	obj := es.NewObject(c, c.Realm().Intrinsic(es.ObjectPrototype))
	addEntriesFromIterable(c, iterable, func(k, v value.Value) {
		es.CreateDataPropertyOrThrow(c, obj, es.ToPropertyKey(c, k), v)
	})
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

func (objectConstructor) getOwnPropertyDescriptors(c *es.Agent, args []value.Value) value.Value {
	obj := es.ToObject(c, es.Argument(args, 0))
	descriptors := es.NewObject(c, c.Realm().Intrinsic(es.ObjectPrototype))
	for _, k := range obj.OwnPropertyKeys(c) {
		c.Safepoint()
		if desc, ok := obj.GetOwnProperty(c, k); ok {
			es.CreateDataPropertyOrThrow(c, descriptors, k, es.FromPropertyDescriptor(c, desc).Value())
		}
	}
	return descriptors.Value()
}

func (objectConstructor) getOwnPropertyNames(c *es.Agent, args []value.Value) value.Value {
	keys := es.ToObject(c, es.Argument(args, 0)).OwnPropertyKeys(c)
	return arrayOfKeys(c, slices.DeleteFunc(keys, value.Key.IsSymbol))
}

func (objectConstructor) getOwnPropertySymbols(c *es.Agent, args []value.Value) value.Value {
	keys := es.ToObject(c, es.Argument(args, 0)).OwnPropertyKeys(c)
	return arrayOfKeys(c, slices.DeleteFunc(keys, func(k value.Key) bool { return !k.IsSymbol() }))
}

func (objectConstructor) getPrototypeOf(c *es.Agent, args []value.Value) value.Value {
	return orNull(es.ToObject(c, es.Argument(args, 0)).GetPrototypeOf(c))
}

func (objectConstructor) groupBy(c *es.Agent, args []value.Value) value.Value {
	var keys []value.Key
	groups := map[value.Key][]value.Value{}
	es.GroupBy(c, es.Argument(args, 0), es.Argument(args, 1), "Object.groupBy", func(key, v value.Value) {
		k := es.ToPropertyKey(c, key)
		if _, ok := groups[k]; !ok {
			keys = append(keys, k)
		}
		groups[k] = append(groups[k], v)
	})
	obj := es.NewObject(c, nil)
	for _, k := range keys {
		es.CreateDataPropertyOrThrow(c, obj, k, es.CreateArrayFromList(c, groups[k]).Value())
	}
	return obj.Value()
}

func (objectConstructor) hasOwn(c *es.Agent, args []value.Value) value.Value {
	obj := es.ToObject(c, es.Argument(args, 0))
	return value.Bool(es.HasOwnProperty(c, obj, es.ToPropertyKey(c, es.Argument(args, 1))))
}

func (objectConstructor) is(_ *es.Agent, args []value.Value) value.Value {
	return value.Bool(value.SameValue(es.Argument(args, 0), es.Argument(args, 1)))
}

func (objectConstructor) isExtensible(c *es.Agent, args []value.Value) value.Value {
	obj := es.ObjectOf(es.Argument(args, 0))
	return value.Bool(obj != nil && obj.IsExtensible(c))
}

func (objectConstructor) isFrozen(c *es.Agent, args []value.Value) value.Value {
	obj := es.ObjectOf(es.Argument(args, 0))
	return value.Bool(obj == nil || es.TestIntegrityLevel(c, obj, es.Frozen))
}

func (objectConstructor) isSealed(c *es.Agent, args []value.Value) value.Value {
	obj := es.ObjectOf(es.Argument(args, 0))
	return value.Bool(obj == nil || es.TestIntegrityLevel(c, obj, es.Sealed))
}

func (objectConstructor) keys(c *es.Agent, args []value.Value) value.Value {
	keys, _ := es.EnumerableOwnProperties(c, es.ToObject(c, es.Argument(args, 0)), false)
	return arrayOfKeys(c, keys)
}

func (objectConstructor) preventExtensions(c *es.Agent, args []value.Value) value.Value {
	v := es.Argument(args, 0)
	if obj := es.ObjectOf(v); obj != nil && !obj.PreventExtensions(c) {
		throwStillExtensible(c)
	}
	return v
}

func (objectConstructor) seal(c *es.Agent, args []value.Value) value.Value {
	return setIntegrityLevelOrThrow(c, es.Argument(args, 0), es.Sealed)
}

func (objectConstructor) setPrototypeOf(c *es.Agent, args []value.Value) value.Value {
	v, proto := es.RequireObjectCoercible(c, es.Argument(args, 0), ""), es.Argument(args, 1)
	requirePrototype(c, proto, "Object.setPrototypeOf")
	if obj := es.ObjectOf(v); obj != nil && !obj.SetPrototypeOf(c, es.ObjectOf(proto)) {
		throwFixedPrototype(c)
	}
	return v
}

func throwFixedPrototype(c *es.Agent) {
	c.ThrowTypeError("the prototype of the object cannot be changed")
}

func (objectConstructor) values(c *es.Agent, args []value.Value) value.Value {
	_, values := es.EnumerableOwnProperties(c, es.ToObject(c, es.Argument(args, 0)), true)
	return es.CreateArrayFromList(c, values).Value()
}

func (recv objectPrototype) hasOwnProperty(c *es.Agent, args []value.Value) value.Value {
	k := es.ToPropertyKey(c, es.Argument(args, 0))
	return value.Bool(es.HasOwnProperty(c, es.ToObject(c, recv.this), k))
}

func (recv objectPrototype) isPrototypeOf(c *es.Agent, args []value.Value) value.Value {
	target := es.ObjectOf(es.Argument(args, 0))
	if target == nil {
		return value.False()
	}
	obj := es.ToObject(c, recv.this)
	for {
		c.Safepoint()
		if target = target.GetPrototypeOf(c); target == nil {
			return value.False()
		}
		if target == obj {
			return value.True()
		}
	}
}

func (recv objectPrototype) propertyIsEnumerable(c *es.Agent, args []value.Value) value.Value {
	k := es.ToPropertyKey(c, es.Argument(args, 0))
	desc, ok := es.ToObject(c, recv.this).GetOwnProperty(c, k)
	return value.Bool(ok && desc.Attrs&es.AttrEnumerable != 0)
}

func (recv objectPrototype) toLocaleString(c *es.Agent, _ []value.Value) value.Value {
	return es.Invoke(c, recv.this, keyToString)
}

func (recv objectPrototype) toString(c *es.Agent, _ []value.Value) value.Value {
	switch {
	case recv.this.IsUndefined():
		return goValue("[object Undefined]")
	case recv.this.IsNull():
		return goValue("[object Null]")
	}
	obj := es.ToObject(c, recv.this)
	isArray := es.IsArray(c, obj.Value()) // Throws for a revoked proxy before the tag is read.
	tag := obj.Get(c, keyToStringTag, obj.Value())
	if !tag.IsString() {
		tag = goValue(builtinTag(obj, isArray))
	}
	return es.Concat(c, es.GoString("[object "), tag.Str(), es.GoString("]")).Value()
}

// builtinTag is the tag that Object.prototype.toString gives obj by its internal slots.
func builtinTag(obj *es.Object, isArray bool) string {
	p, wrapped := es.PrimitiveOf(obj)
	switch {
	case isArray:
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
	case obj.Kind() == dateKind, obj.Kind() == regExpKind:
		return obj.Kind().Name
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
		throwFixedPrototype(c)
	}
}

// defineGetter is __defineGetter__.
func (recv objectPrototype) defineGetter(c *es.Agent, args []value.Value) value.Value {
	obj := es.ToObject(c, recv.this)
	getter := callable(c, es.Argument(args, 1), "the getter of Object.prototype.__defineGetter__")
	es.DefinePropertyOrThrow(c, obj, es.ToPropertyKey(c, es.Argument(args, 0)), es.PropertyDescriptor{
		Get: getter.Value(), Attrs: es.AttrEnumerable | es.AttrConfigurable,
		Has: es.HasGet | es.HasEnumerable | es.HasConfigurable,
	})
	return value.Undefined()
}

// defineSetter is __defineSetter__.
func (recv objectPrototype) defineSetter(c *es.Agent, args []value.Value) value.Value {
	obj := es.ToObject(c, recv.this)
	setter := callable(c, es.Argument(args, 1), "the setter of Object.prototype.__defineSetter__")
	es.DefinePropertyOrThrow(c, obj, es.ToPropertyKey(c, es.Argument(args, 0)), es.PropertyDescriptor{
		Set: setter.Value(), Attrs: es.AttrEnumerable | es.AttrConfigurable,
		Has: es.HasSet | es.HasEnumerable | es.HasConfigurable,
	})
	return value.Undefined()
}

// lookupGetter is __lookupGetter__.
func (recv objectPrototype) lookupGetter(c *es.Agent, args []value.Value) value.Value {
	if desc, ok := recv.lookupProperty(c, es.Argument(args, 0)); ok && desc.IsAccessor() {
		return desc.Get
	}
	return value.Undefined()
}

// lookupSetter is __lookupSetter__.
func (recv objectPrototype) lookupSetter(c *es.Agent, args []value.Value) value.Value {
	if desc, ok := recv.lookupProperty(c, es.Argument(args, 0)); ok && desc.IsAccessor() {
		return desc.Set
	}
	return value.Undefined()
}

// lookupProperty returns the property key of the this value, its own or the first that it inherits.
func (recv objectPrototype) lookupProperty(c *es.Agent, key value.Value) (es.PropertyDescriptor, bool) {
	obj := es.ToObject(c, recv.this)
	k := es.ToPropertyKey(c, key)
	for ; obj != nil; obj = obj.GetPrototypeOf(c) {
		c.Safepoint()
		if desc, ok := obj.GetOwnProperty(c, k); ok {
			return desc, true
		}
	}
	return es.PropertyDescriptor{}, false
}
