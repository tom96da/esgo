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
			{Name: "__proto__", Getter: objectPrototype.proto, Setter: objectPrototype.setProto},
			{Name: "__defineGetter__", Length: 2, Method: objectPrototype.defineGetter},
			{Name: "__defineSetter__", Length: 2, Method: objectPrototype.defineSetter},
			{Name: "__lookupGetter__", Length: 1, Method: objectPrototype.lookupGetter},
			{Name: "__lookupSetter__", Length: 1, Method: objectPrototype.lookupSetter},
		},
	},
}

func (objectConstructor) construct(a *es.Agent, args []value.Value, newTarget *es.Object) value.Value {
	if newTarget != nil && newTarget != a.Realm().Intrinsic(es.ObjectConstructor) {
		return es.OrdinaryCreateFromConstructor(a, newTarget, es.ObjectPrototype).Value()
	}
	v := es.Argument(args, 0)
	if v.IsNullish() {
		return es.OrdinaryObjectCreate(a, a.Realm().Intrinsic(es.ObjectPrototype)).Value()
	}
	return es.ToObject(a, v, "").Value()
}

func (objectConstructor) assign(a *es.Agent, args []value.Value) value.Value {
	target := es.ToObject(a, es.Argument(args, 0), "the target of Object.assign")
	for _, source := range args[min(1, len(args)):] {
		if source.IsNullish() {
			continue
		}
		from := es.ToObject(a, source, "")
		for _, k := range from.OwnPropertyKeys(a) {
			a.Safepoint()
			if desc, ok := from.GetOwnProperty(a, k); ok && desc.Attrs&es.AttrEnumerable != 0 {
				es.Set(a, target, k, from.Get(a, k, from.Value()), true)
			}
		}
	}
	return target.Value()
}

func (objectConstructor) create(a *es.Agent, args []value.Value) value.Value {
	proto := es.Argument(args, 0)
	requirePrototype(a, proto, "Object.create")
	obj := es.OrdinaryObjectCreate(a, es.ObjectOf(proto))
	if properties := es.Argument(args, 1); !properties.IsUndefined() {
		objectDefineProperties(a, obj, properties, "the properties of Object.create")
	}
	return obj.Value()
}

func (objectConstructor) defineProperties(a *es.Agent, args []value.Value) value.Value {
	obj := requireObject(a, es.Argument(args, 0), "the obj of Object.defineProperties")
	objectDefineProperties(a, obj, es.Argument(args, 1), "the properties of Object.defineProperties")
	return obj.Value()
}

// objectDefineProperties is ObjectDefineProperties, which defines on obj the properties that the enumerable own
// properties of properties describe.
func objectDefineProperties(a *es.Agent, obj *es.Object, properties value.Value, role string) {
	props := es.ToObject(a, properties, role)
	type definition struct {
		key  value.Key
		desc es.PropertyDescriptor
	}
	var descriptors []definition
	for _, k := range props.OwnPropertyKeys(a) {
		a.Safepoint()
		if propDesc, ok := props.GetOwnProperty(a, k); ok && propDesc.Attrs&es.AttrEnumerable != 0 {
			descObj := props.Get(a, k, props.Value())
			descriptors = append(descriptors, definition{key: k, desc: es.ToPropertyDescriptor(a, descObj, role, &k)})
		}
	}
	for _, d := range descriptors {
		a.Safepoint()
		es.DefinePropertyOrThrow(a, obj, d.key, d.desc)
	}
}

func (objectConstructor) defineProperty(a *es.Agent, args []value.Value) value.Value {
	obj := requireObject(a, es.Argument(args, 0), "the obj of Object.defineProperty")
	k := es.ToPropertyKey(a, es.Argument(args, 1))
	desc := es.ToPropertyDescriptor(a, es.Argument(args, 2), "the attrs of Object.defineProperty", nil)
	es.DefinePropertyOrThrow(a, obj, k, desc)
	return obj.Value()
}

func (objectConstructor) entries(a *es.Agent, args []value.Value) value.Value {
	keys, values := es.EnumerableOwnProperties(a, es.ToObject(a, es.Argument(args, 0), "the obj of Object.entries"), true)
	entries := make([]value.Value, len(keys))
	for i, k := range keys {
		entries[i] = es.CreateArrayFromList(a, []value.Value{k.Value(), values[i]}).Value()
	}
	return es.CreateArrayFromList(a, entries).Value()
}

func (objectConstructor) freeze(a *es.Agent, args []value.Value) value.Value {
	return setIntegrityLevelOrThrow(a, es.Argument(args, 0), es.Frozen)
}

// setIntegrityLevelOrThrow brings v to the level when it is an object, and returns v. It throws TypeError if v refuses.
func setIntegrityLevelOrThrow(a *es.Agent, v value.Value, level es.IntegrityLevel) value.Value {
	if obj := es.ObjectOf(v); obj != nil && !es.SetIntegrityLevel(a, obj, level) {
		throwStillExtensible(a)
	}
	return v
}

func throwStillExtensible(a *es.Agent) {
	a.ThrowTypeError("the object cannot be made non-extensible")
}

func (objectConstructor) fromEntries(a *es.Agent, args []value.Value) value.Value {
	iterable := es.RequireObjectCoercible(a, es.Argument(args, 0), "", "the iterable of Object.fromEntries")
	obj := es.OrdinaryObjectCreate(a, a.Realm().Intrinsic(es.ObjectPrototype))
	addEntriesFromIterable(a, iterable, func(k, v value.Value) {
		es.CreateDataPropertyOrThrow(a, obj, es.ToPropertyKey(a, k), v)
	}, "the iterable of Object.fromEntries", "an element of the iterable of Object.fromEntries")
	return obj.Value()
}

func (objectConstructor) getOwnPropertyDescriptor(a *es.Agent, args []value.Value) value.Value {
	obj := es.ToObject(a, es.Argument(args, 0), "the obj of Object.getOwnPropertyDescriptor")
	k := es.ToPropertyKey(a, es.Argument(args, 1))
	desc, ok := obj.GetOwnProperty(a, k)
	if !ok {
		return value.Undefined()
	}
	return es.FromPropertyDescriptor(a, desc).Value()
}

func (objectConstructor) getOwnPropertyDescriptors(a *es.Agent, args []value.Value) value.Value {
	obj := es.ToObject(a, es.Argument(args, 0), "the obj of Object.getOwnPropertyDescriptors")
	descriptors := es.OrdinaryObjectCreate(a, a.Realm().Intrinsic(es.ObjectPrototype))
	for _, k := range obj.OwnPropertyKeys(a) {
		a.Safepoint()
		if desc, ok := obj.GetOwnProperty(a, k); ok {
			es.CreateDataPropertyOrThrow(a, descriptors, k, es.FromPropertyDescriptor(a, desc).Value())
		}
	}
	return descriptors.Value()
}

func (objectConstructor) getOwnPropertyNames(a *es.Agent, args []value.Value) value.Value {
	keys := es.ToObject(a, es.Argument(args, 0), "the obj of Object.getOwnPropertyNames").OwnPropertyKeys(a)
	return arrayOfKeys(a, slices.DeleteFunc(keys, value.Key.IsSymbol))
}

func (objectConstructor) getOwnPropertySymbols(a *es.Agent, args []value.Value) value.Value {
	keys := es.ToObject(a, es.Argument(args, 0), "the obj of Object.getOwnPropertySymbols").OwnPropertyKeys(a)
	return arrayOfKeys(a, slices.DeleteFunc(keys, func(k value.Key) bool { return !k.IsSymbol() }))
}

func (objectConstructor) getPrototypeOf(a *es.Agent, args []value.Value) value.Value {
	return orNull(es.ToObject(a, es.Argument(args, 0), "the obj of Object.getPrototypeOf").GetPrototypeOf(a))
}

func (objectConstructor) groupBy(a *es.Agent, args []value.Value) value.Value {
	var keys []value.Key
	groups := map[value.Key][]value.Value{}
	es.GroupBy(a, es.Argument(args, 0), es.Argument(args, 1), func(key, v value.Value) {
		k := es.ToPropertyKey(a, key)
		if _, ok := groups[k]; !ok {
			keys = append(keys, k)
		}
		groups[k] = append(groups[k], v)
	}, "the items of Object.groupBy", "the callback of Object.groupBy")
	obj := es.OrdinaryObjectCreate(a, nil)
	for _, k := range keys {
		es.CreateDataPropertyOrThrow(a, obj, k, es.CreateArrayFromList(a, groups[k]).Value())
	}
	return obj.Value()
}

func (objectConstructor) hasOwn(a *es.Agent, args []value.Value) value.Value {
	obj := es.ToObject(a, es.Argument(args, 0), "the obj of Object.hasOwn")
	return value.Bool(es.HasOwnProperty(a, obj, es.ToPropertyKey(a, es.Argument(args, 1))))
}

func (objectConstructor) is(_ *es.Agent, args []value.Value) value.Value {
	return value.Bool(value.SameValue(es.Argument(args, 0), es.Argument(args, 1)))
}

func (objectConstructor) isExtensible(a *es.Agent, args []value.Value) value.Value {
	obj := es.ObjectOf(es.Argument(args, 0))
	return value.Bool(obj != nil && obj.IsExtensible(a))
}

func (objectConstructor) isFrozen(a *es.Agent, args []value.Value) value.Value {
	obj := es.ObjectOf(es.Argument(args, 0))
	return value.Bool(obj == nil || es.TestIntegrityLevel(a, obj, es.Frozen))
}

func (objectConstructor) isSealed(a *es.Agent, args []value.Value) value.Value {
	obj := es.ObjectOf(es.Argument(args, 0))
	return value.Bool(obj == nil || es.TestIntegrityLevel(a, obj, es.Sealed))
}

func (objectConstructor) keys(a *es.Agent, args []value.Value) value.Value {
	keys, _ := es.EnumerableOwnProperties(a, es.ToObject(a, es.Argument(args, 0), "the obj of Object.keys"), false)
	return arrayOfKeys(a, keys)
}

func (objectConstructor) preventExtensions(a *es.Agent, args []value.Value) value.Value {
	v := es.Argument(args, 0)
	if obj := es.ObjectOf(v); obj != nil && !obj.PreventExtensions(a) {
		throwStillExtensible(a)
	}
	return v
}

func (objectConstructor) seal(a *es.Agent, args []value.Value) value.Value {
	return setIntegrityLevelOrThrow(a, es.Argument(args, 0), es.Sealed)
}

func (objectConstructor) setPrototypeOf(a *es.Agent, args []value.Value) value.Value {
	v := es.RequireObjectCoercible(a, es.Argument(args, 0), "", "the obj of Object.setPrototypeOf")
	proto := es.Argument(args, 1)
	requirePrototype(a, proto, "Object.setPrototypeOf")
	if obj := es.ObjectOf(v); obj != nil && !obj.SetPrototypeOf(a, es.ObjectOf(proto)) {
		throwFixedPrototype(a)
	}
	return v
}

func throwFixedPrototype(a *es.Agent) {
	a.ThrowTypeError("the prototype of the object cannot be changed")
}

func (objectConstructor) values(a *es.Agent, args []value.Value) value.Value {
	_, values := es.EnumerableOwnProperties(a, es.ToObject(a, es.Argument(args, 0), "the obj of Object.values"), true)
	return es.CreateArrayFromList(a, values).Value()
}

func (recv objectPrototype) hasOwnProperty(a *es.Agent, args []value.Value) value.Value {
	k := es.ToPropertyKey(a, es.Argument(args, 0))
	obj := es.ToObject(a, recv.this, "the this value of Object.prototype.hasOwnProperty")
	return value.Bool(es.HasOwnProperty(a, obj, k))
}

func (recv objectPrototype) isPrototypeOf(a *es.Agent, args []value.Value) value.Value {
	target := es.ObjectOf(es.Argument(args, 0))
	if target == nil {
		return value.False()
	}
	obj := es.ToObject(a, recv.this, "the this value of Object.prototype.isPrototypeOf")
	for {
		a.Safepoint()
		if target = target.GetPrototypeOf(a); target == nil {
			return value.False()
		}
		if target == obj {
			return value.True()
		}
	}
}

func (recv objectPrototype) propertyIsEnumerable(a *es.Agent, args []value.Value) value.Value {
	k := es.ToPropertyKey(a, es.Argument(args, 0))
	desc, ok := es.ToObject(a, recv.this, "the this value of Object.prototype.propertyIsEnumerable").GetOwnProperty(a, k)
	return value.Bool(ok && desc.Attrs&es.AttrEnumerable != 0)
}

func (recv objectPrototype) toLocaleString(a *es.Agent, _ []value.Value) value.Value {
	return es.Invoke(a, recv.this, keyToString)
}

func (recv objectPrototype) toString(a *es.Agent, _ []value.Value) value.Value {
	switch {
	case recv.this.IsUndefined():
		return goValue("[object Undefined]")
	case recv.this.IsNull():
		return goValue("[object Null]")
	}
	obj := es.ToObject(a, recv.this, "")
	isArray := es.IsArray(a, obj.Value()) // Throws for a revoked proxy before the tag is read.
	tag := obj.Get(a, keyToStringTag, obj.Value())
	if !tag.IsString() {
		tag = goValue(builtinTag(obj, isArray))
	}
	return es.Concat(a, es.GoString("[object "), tag.Str(), es.GoString("]")).Value()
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

func (recv objectPrototype) valueOf(a *es.Agent, _ []value.Value) value.Value {
	return es.ToObject(a, recv.this, "the this value of Object.prototype.valueOf").Value()
}

// getProto is the getter of __proto__.
func (recv objectPrototype) proto(a *es.Agent) value.Value {
	return orNull(es.ToObject(a, recv.this, "the this value of Object.prototype.__proto__").GetPrototypeOf(a))
}

// setProto is the setter of __proto__.
func (recv objectPrototype) setProto(a *es.Agent, proto value.Value) {
	if recv.this.IsNullish() {
		a.ThrowTypeError(
			es.NotA("the this value of Object.prototype.__proto__", recv.this, "a value that converts to an object"))
	}
	obj := es.ObjectOf(recv.this)
	if obj == nil || !proto.IsObject() && !proto.IsNull() {
		return
	}
	if !obj.SetPrototypeOf(a, es.ObjectOf(proto)) {
		throwFixedPrototype(a)
	}
}

// defineGetter is __defineGetter__.
func (recv objectPrototype) defineGetter(a *es.Agent, args []value.Value) value.Value {
	obj := es.ToObject(a, recv.this, "the this value of Object.prototype.__defineGetter__")
	getter := callable(a, es.Argument(args, 1), "the getter of Object.prototype.__defineGetter__")
	es.DefinePropertyOrThrow(a, obj, es.ToPropertyKey(a, es.Argument(args, 0)), es.PropertyDescriptor{
		Getter: getter.Value(), Attrs: es.AttrEnumerable | es.AttrConfigurable,
		Has: es.HasGetter | es.HasEnumerable | es.HasConfigurable,
	})
	return value.Undefined()
}

// defineSetter is __defineSetter__.
func (recv objectPrototype) defineSetter(a *es.Agent, args []value.Value) value.Value {
	obj := es.ToObject(a, recv.this, "the this value of Object.prototype.__defineSetter__")
	setter := callable(a, es.Argument(args, 1), "the setter of Object.prototype.__defineSetter__")
	es.DefinePropertyOrThrow(a, obj, es.ToPropertyKey(a, es.Argument(args, 0)), es.PropertyDescriptor{
		Setter: setter.Value(), Attrs: es.AttrEnumerable | es.AttrConfigurable,
		Has: es.HasSetter | es.HasEnumerable | es.HasConfigurable,
	})
	return value.Undefined()
}

// lookupGetter is __lookupGetter__.
func (recv objectPrototype) lookupGetter(a *es.Agent, args []value.Value) value.Value {
	desc, ok := recv.lookupProperty(a, es.Argument(args, 0), "the this value of Object.prototype.__lookupGetter__")
	if ok && desc.IsAccessor() {
		return desc.Getter
	}
	return value.Undefined()
}

// lookupSetter is __lookupSetter__.
func (recv objectPrototype) lookupSetter(a *es.Agent, args []value.Value) value.Value {
	desc, ok := recv.lookupProperty(a, es.Argument(args, 0), "the this value of Object.prototype.__lookupSetter__")
	if ok && desc.IsAccessor() {
		return desc.Setter
	}
	return value.Undefined()
}

// lookupProperty returns the property key of the this value, its own or the first that it inherits.
func (recv objectPrototype) lookupProperty(a *es.Agent, key value.Value, role string) (es.PropertyDescriptor, bool) {
	obj := es.ToObject(a, recv.this, role)
	k := es.ToPropertyKey(a, key)
	for ; obj != nil; obj = obj.GetPrototypeOf(a) {
		a.Safepoint()
		if desc, ok := obj.GetOwnProperty(a, k); ok {
			return desc, true
		}
	}
	return es.PropertyDescriptor{}, false
}
