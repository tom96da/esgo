// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import (
	"slices"
	"strings"

	"github.com/tom96da/esgo/internal/value"
)

// The operations on objects, in the order of their section (7.3).

// GetV reads the property k of val, which may be a primitive. The source names val name unless it is empty.
func GetV(c *Agent, val value.Value, k value.Key, name string) value.Value {
	if val.IsNullish() {
		throwReadNullish(c, k, val, name)
	}
	return ToObject(c, val).Get(c, k, val)
}

func throwReadNullish(c *Agent, k value.Key, val value.Value, name string) {
	c.ThrowTypeError("cannot read the property " + QuoteKey(k) + " of " + Described(name, val))
}

// Set throws TypeError when [[Set]] fails and throw is set.
func Set(c *Agent, o *Object, k value.Key, v value.Value, throw bool) {
	if !o.Set(c, k, v, o.Value()) && throw {
		ThrowReadOnly(c, k)
	}
}

// CreateDataProperty defines a writable, enumerable and configurable data property, and reports whether o took it.
func CreateDataProperty(c *Agent, o *Object, k value.Key, v value.Value) bool {
	if o.addsFreely(k) {
		o.store(k, DataDescriptor(v, AttrDefault), false) // Avoids the validation, which has nothing to compare with.
		return true
	}
	return o.DefineOwnProperty(c, k, DataDescriptor(v, AttrDefault))
}

// CreateDataPropertyOrThrow defines a writable, enumerable and configurable data property, and throws TypeError
// when o refuses it.
func CreateDataPropertyOrThrow(c *Agent, o *Object, k value.Key, v value.Value) {
	if !CreateDataProperty(c, o, k, v) {
		c.ThrowTypeError("cannot define the property " + QuoteKey(k))
	}
}

// CreateNonEnumerableDataPropertyOrThrow defines a writable and configurable property that is not enumerable.
func CreateNonEnumerableDataPropertyOrThrow(c *Agent, o *Object, k value.Key, v value.Value) {
	DefinePropertyOrThrow(c, o, k, DataDescriptor(v, AttrWritable|AttrConfigurable))
}

// DefinePropertyOrThrow defines the property k of o as d says, and throws TypeError when o refuses it.
func DefinePropertyOrThrow(c *Agent, o *Object, k value.Key, d PropertyDescriptor) {
	if !o.DefineOwnProperty(c, k, d) {
		c.ThrowTypeError("cannot redefine the property " + QuoteKey(k))
	}
}

// DeletePropertyOrThrow deletes the property k of o, and throws TypeError when o refuses.
func DeletePropertyOrThrow(c *Agent, o *Object, k value.Key) {
	if !o.Delete(c, k) {
		ThrowNotDeletable(c, k)
	}
}

// GetMethod returns the method k of val, undefined when it is undefined or null, and throws TypeError if it is not
// callable.
func GetMethod(c *Agent, val value.Value, k value.Key) value.Value {
	f := GetV(c, val, k, "")
	if f.IsNullish() {
		return value.Undefined()
	}
	if !IsCallable(f) {
		ThrowNotCallable(c, "", f)
	}
	return f
}

// HasOwnProperty reports whether o has the own property k, which [[GetOwnProperty]] of o decides.
func HasOwnProperty(c *Agent, o *Object, k value.Key) bool {
	_, ok := o.GetOwnProperty(c, k)
	return ok
}

// IntegrityLevel is the level of SetIntegrityLevel and TestIntegrityLevel.
type IntegrityLevel uint8

const (
	Sealed IntegrityLevel = iota
	Frozen
)

// SetIntegrityLevel makes obj non-extensible and its properties non-configurable, and data properties also read-only
// at the frozen level. It reports false when obj refuses to become non-extensible.
func SetIntegrityLevel(c *Agent, obj *Object, level IntegrityLevel) bool {
	if !obj.PreventExtensions(c) {
		return false
	}
	keys := obj.OwnPropertyKeys(c)
	if level == Sealed {
		for _, k := range keys {
			DefinePropertyOrThrow(c, obj, k, PropertyDescriptor{Has: HasConfigurable})
		}
		return true
	}
	for _, k := range keys {
		current, ok := obj.GetOwnProperty(c, k)
		if !ok {
			continue
		}
		if current.IsAccessor() {
			DefinePropertyOrThrow(c, obj, k, PropertyDescriptor{Has: HasConfigurable})
		} else {
			DefinePropertyOrThrow(c, obj, k, PropertyDescriptor{Has: HasConfigurable | HasWritable})
		}
	}
	return true
}

// TestIntegrityLevel reports whether obj is at the level, or at a stricter one.
func TestIntegrityLevel(c *Agent, obj *Object, level IntegrityLevel) bool {
	if obj.IsExtensible(c) {
		return false
	}
	for _, k := range obj.OwnPropertyKeys(c) {
		c.Safepoint()
		current, ok := obj.GetOwnProperty(c, k)
		if !ok {
			continue
		}
		if current.Attrs&AttrConfigurable != 0 {
			return false
		}
		if level == Frozen && current.IsData() && current.Attrs&AttrWritable != 0 {
			return false
		}
	}
	return true
}

// LengthOfArrayLike returns the length property of obj as a length.
func LengthOfArrayLike(c *Agent, obj *Object) float64 {
	return ToLength(c, obj.Get(c, keyLength, obj.Value()))
}

// CreateListFromArrayLike returns the elements of an array-like object, and throws TypeError if obj is not an
// object.
func CreateListFromArrayLike(c *Agent, obj value.Value) []value.Value {
	o := ObjectOf(obj)
	if o == nil {
		c.ThrowTypeError(NotA("the list of arguments", obj, "an object"))
	}
	n := LengthOfArrayLike(c, o)
	list := o.NewElementList(n)
	for i := float64(0); i < n; i++ {
		c.Safepoint()
		list = append(list, o.Get(c, value.KeyFromNumber(i), obj))
	}
	return list
}

// Invoke calls the method k of val with args, and throws TypeError if it is not callable.
func Invoke(c *Agent, val value.Value, k value.Key, args ...value.Value) value.Value {
	return Call(c, GetV(c, val, k, ""), val, args...)
}

// OrdinaryHasInstance throws TypeError when the prototype property of ctor is not an object. The source names ctor
// name unless it is empty.
func OrdinaryHasInstance(c *Agent, ctor, val value.Value, name string) bool {
	cobj := ObjectOf(ctor)
	if cobj == nil || !cobj.IsCallable() {
		return false
	}
	// InstanceofOperator for each target of a chain of bound functions, in a loop that keeps a long chain from taking
	// Go stack.
	for bound := boundOf(cobj); bound != nil; bound = boundOf(cobj) {
		cobj, ctor = bound.target, bound.target.Value()
		if handler := GetMethod(c, ctor, keyHasInstance); !handler.IsUndefined() && !isOrdinaryHasInstance(c, handler) {
			return ToBoolean(Call(c, handler, ctor, val))
		}
	}
	obj := ObjectOf(val)
	if obj == nil {
		return false
	}
	protoValue := cobj.Get(c, keyPrototype, ctor)
	proto := ObjectOf(protoValue)
	if proto == nil {
		c.ThrowTypeError(NotA("the prototype property of "+NameOr(name, "the constructor"), protoValue, "an object"))
	}
	for {
		obj = obj.GetPrototypeOf(c)
		if obj == nil {
			return false
		}
		if obj == proto {
			return true
		}
	}
}

// SpeciesConstructor returns defaultConstructor when the constructor of o names no other.
func SpeciesConstructor(c *Agent, o, defaultConstructor *Object) *Object {
	ctorValue := o.Get(c, keyConstructor, o.Value())
	if ctorValue.IsUndefined() {
		return defaultConstructor
	}
	ctor := ObjectOf(ctorValue)
	if ctor == nil {
		c.ThrowTypeError(NotA("the constructor property", ctorValue, "an object"))
	}
	speciesValue := ctor.Get(c, keySpecies, ctorValue)
	if speciesValue.IsNullish() {
		return defaultConstructor
	}
	species := ObjectOf(speciesValue)
	if species == nil || !species.IsConstructor() {
		c.ThrowTypeError(NotA("the species of the constructor", speciesValue, "a constructor"))
	}
	return species
}

// EnumerableOwnProperties returns the enumerable own properties of obj that have string keys, in the order of
// [[OwnPropertyKeys]], with their values when values is set.
func EnumerableOwnProperties(c *Agent, obj *Object, values bool) ([]value.Key, []value.Value) {
	if !values && obj.hasOrdinaryProperties() {
		return obj.enumerableKeys(c), nil // Avoids a list of all keys and a descriptor for each.
	}
	var keys []value.Key
	var vals []value.Value
	for _, k := range obj.OwnPropertyKeys(c) {
		if k.IsSymbol() {
			continue
		}
		if desc, ok := obj.GetOwnProperty(c, k); ok && desc.Attrs&AttrEnumerable != 0 {
			keys = append(keys, k)
			if values {
				vals = append(vals, obj.Get(c, k, obj.Value()))
			}
		}
	}
	return keys, vals
}

// CopyDataProperties copies the own enumerable properties of source to target, apart from the keys in excluded.
func CopyDataProperties(c *Agent, target *Object, source value.Value, excluded []value.Key) {
	if source.IsNullish() {
		return
	}
	from := ToObject(c, source)
	for _, k := range from.OwnPropertyKeys(c) {
		if slices.Contains(excluded, k) {
			continue
		}
		if desc, ok := from.GetOwnProperty(c, k); ok && desc.Attrs&AttrEnumerable != 0 {
			CreateDataPropertyOrThrow(c, target, k, from.Get(c, k, from.Value()))
		}
	}
}

// GroupBy gives add each item with the key that callback returns for it. The function called name does the grouping.
func GroupBy(c *Agent, items, callback value.Value, name string, add func(key, item value.Value)) {
	RequireObjectCoercible(c, items, "")
	if !IsCallable(callback) {
		c.ThrowTypeError(NotA("the callback of "+name, callback, "a function"))
	}
	rec := GetIterator(c, items, IteratorSync, "")
	for k := float64(0); ; k++ {
		c.Safepoint()
		if k >= value.MaxSafeInteger {
			IteratorCloseOnThrow(c, rec)
			c.ThrowTypeError("too many items to group")
		}
		item, ok := IteratorStepValue(c, rec)
		if !ok {
			return
		}
		thrown := c.Catch(func() { add(Call(c, callback, value.Undefined(), item, value.Number(k)), item) })
		if thrown != nil {
			IteratorCloseOnThrow(c, rec)
			c.Throw(thrown.Value)
		}
	}
}

// GetOptionsObject throws TypeError for options that are neither undefined nor an object.
func GetOptionsObject(c *Agent, options value.Value) *Object {
	if options.IsUndefined() {
		return NewObject(c, nil)
	}
	obj := ObjectOf(options)
	if obj == nil {
		c.ThrowTypeError(NotA("the options argument", options, "an object"))
	}
	return obj
}

// GetStringOption returns the option k, which must be one of the allowed strings or undefined, where the first one
// stands for undefined. It throws TypeError for another value.
func GetStringOption(c *Agent, options *Object, k value.Key, allowed ...string) string {
	option := options.Get(c, k, options.Value())
	if option.IsUndefined() {
		return allowed[0]
	}
	if option.IsString() {
		if text := option.Str().ToGo(); slices.Contains(allowed, text) {
			return text
		}
	}
	c.ThrowTypeError("the option " + QuoteKey(k) + " must be one of " + strings.Join(allowed, ", "))
	return ""
}
