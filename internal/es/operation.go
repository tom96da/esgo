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
func GetV(a *Agent, val value.Value, k value.Key, name string) value.Value {
	if val.IsNullish() {
		throwReadNullish(a, k, val, name)
	}
	return ToObject(a, val, "").Get(a, k, val)
}

func throwReadNullish(a *Agent, k value.Key, val value.Value, name string) {
	a.ThrowTypeError("cannot read the property " + QuoteKey(k) + " of " + Described(name, val))
}

// Set throws TypeError when [[Set]] fails and throw is set.
func Set(a *Agent, o *Object, k value.Key, v value.Value, throw bool) {
	if !o.Set(a, k, v, o.Value()) && throw {
		ThrowReadOnly(a, k)
	}
}

// CreateDataProperty defines a writable, enumerable and configurable data property, and reports whether o took it.
func CreateDataProperty(a *Agent, o *Object, k value.Key, v value.Value) bool {
	if o.addsFreely(k) {
		o.store(k, DataDescriptor(v, AttrDefault), false) // Avoids the validation, which has nothing to compare with.
		return true
	}
	return o.DefineOwnProperty(a, k, DataDescriptor(v, AttrDefault))
}

// CreateDataPropertyOrThrow defines a writable, enumerable and configurable data property, and throws TypeError
// when o refuses it.
func CreateDataPropertyOrThrow(a *Agent, o *Object, k value.Key, v value.Value) {
	if !CreateDataProperty(a, o, k, v) {
		a.ThrowTypeError("cannot define the property " + QuoteKey(k))
	}
}

// CreateNonEnumerableDataPropertyOrThrow defines a writable and configurable property that is not enumerable.
func CreateNonEnumerableDataPropertyOrThrow(a *Agent, o *Object, k value.Key, v value.Value) {
	DefinePropertyOrThrow(a, o, k, DataDescriptor(v, AttrWritable|AttrConfigurable))
}

// DefinePropertyOrThrow defines the property k of o as d says, and throws TypeError when o refuses it.
func DefinePropertyOrThrow(a *Agent, o *Object, k value.Key, d PropertyDescriptor) {
	if !o.DefineOwnProperty(a, k, d) {
		a.ThrowTypeError("cannot redefine the property " + QuoteKey(k))
	}
}

// DeletePropertyOrThrow deletes the property k of o, and throws TypeError when o refuses.
func DeletePropertyOrThrow(a *Agent, o *Object, k value.Key) {
	if !o.Delete(a, k) {
		ThrowNotDeletable(a, k)
	}
}

// GetMethod returns the method k of val, undefined when it is undefined or null, and throws TypeError if it is not
// callable. A message names val by its source name, else by role, or as the property key of what role names.
func GetMethod(a *Agent, val value.Value, k value.Key, name, role string, key *value.Key) value.Value {
	if name == "" && role != "" && val.IsNullish() {
		RequireObjectCoercible(a, val, "", propertyOr(key, role))
	}
	f := GetV(a, val, k, name)
	if f.IsNullish() {
		return value.Undefined()
	}
	if !IsCallable(f) {
		subject := "the property " + QuoteKey(k)
		if owner := NameOr(name, propertyOr(key, role)); owner != "" {
			subject += " of " + owner
		}
		ThrowNotCallable(a, "", subject, f)
	}
	return f
}

// HasOwnProperty reports whether obj has the own property k, which [[GetOwnProperty]] of obj decides.
func HasOwnProperty(a *Agent, obj *Object, k value.Key) bool {
	if !obj.plain() {
		_, ok := obj.GetOwnProperty(a, k)
		return ok
	}
	if !k.IsIndex() {
		return obj.shape.find(k.Atom()) >= 0 // Avoids a descriptor.
	}
	_, ok := obj.getIndexed(k.Index())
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
func SetIntegrityLevel(a *Agent, obj *Object, level IntegrityLevel) bool {
	if !obj.PreventExtensions(a) {
		return false
	}
	keys := obj.OwnPropertyKeys(a)
	if level == Sealed {
		for _, k := range keys {
			DefinePropertyOrThrow(a, obj, k, PropertyDescriptor{Has: HasConfigurable})
		}
		return true
	}
	for _, k := range keys {
		current, ok := obj.GetOwnProperty(a, k)
		if !ok {
			continue
		}
		if current.IsAccessor() {
			DefinePropertyOrThrow(a, obj, k, PropertyDescriptor{Has: HasConfigurable})
		} else {
			DefinePropertyOrThrow(a, obj, k, PropertyDescriptor{Has: HasConfigurable | HasWritable})
		}
	}
	return true
}

// TestIntegrityLevel reports whether obj is at the level, or at a stricter one.
func TestIntegrityLevel(a *Agent, obj *Object, level IntegrityLevel) bool {
	if obj.IsExtensible(a) {
		return false
	}
	for _, k := range obj.OwnPropertyKeys(a) {
		a.Safepoint()
		current, ok := obj.GetOwnProperty(a, k)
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
func LengthOfArrayLike(a *Agent, obj *Object) float64 {
	return ToLength(a, obj.Get(a, keyLength, obj.Value()))
}

// CreateListFromArrayLike returns the elements of an array-like object, and throws TypeError if obj is not an
// object.
func CreateListFromArrayLike(a *Agent, obj value.Value, role string) []value.Value {
	o := ObjectOf(obj)
	if o == nil {
		a.ThrowTypeError(NotA(role, obj, "an object"))
	}
	n := LengthOfArrayLike(a, o)
	list := o.NewElementList(n)
	for i := float64(0); i < n; i++ {
		a.Safepoint()
		list = append(list, o.Get(a, value.KeyFromNumber(i), obj))
	}
	return list
}

// Invoke calls the method k of val with args, and throws TypeError if it is not callable.
func Invoke(a *Agent, val value.Value, k value.Key, args ...value.Value) value.Value {
	return Call(a, GetV(a, val, k, ""), val, args...)
}

// OrdinaryHasInstance throws TypeError when the prototype property of ctor is not an object. The source names ctor
// name unless it is empty.
func OrdinaryHasInstance(a *Agent, ctor, val value.Value, name string) bool {
	cobj := ObjectOf(ctor)
	if cobj == nil || !cobj.IsCallable() {
		return false
	}
	// InstanceofOperator for each target of a chain of bound functions, in a loop that keeps a long chain from taking
	// Go stack.
	for bound := boundOf(cobj); bound != nil; bound = boundOf(cobj) {
		cobj, ctor = bound.target, bound.target.Value()
		handler := GetMethod(a, ctor, keyHasInstance, "", "", nil)
		if !handler.IsUndefined() && !isOrdinaryHasInstance(a, handler) {
			return ToBoolean(Call(a, handler, ctor, val))
		}
	}
	obj := ObjectOf(val)
	if obj == nil {
		return false
	}
	protoValue := cobj.Get(a, keyPrototype, ctor)
	proto := ObjectOf(protoValue)
	if proto == nil {
		a.ThrowTypeError(NotA("the prototype property of "+NameOr(name, "the constructor"), protoValue, "an object"))
	}
	for {
		obj = obj.GetPrototypeOf(a)
		if obj == nil {
			return false
		}
		if obj == proto {
			return true
		}
	}
}

// SpeciesConstructor returns defaultConstructor when the constructor of o names no other.
func SpeciesConstructor(a *Agent, o, defaultConstructor *Object) *Object {
	ctorValue := o.Get(a, keyConstructor, o.Value())
	if ctorValue.IsUndefined() {
		return defaultConstructor
	}
	ctor := ObjectOf(ctorValue)
	if ctor == nil {
		a.ThrowTypeError(NotA("the constructor property", ctorValue, "an object"))
	}
	speciesValue := ctor.Get(a, keySpecies, ctorValue)
	if speciesValue.IsNullish() {
		return defaultConstructor
	}
	species := ObjectOf(speciesValue)
	if species == nil || !species.IsConstructor() {
		a.ThrowTypeError(NotA("the species of the constructor", speciesValue, "a constructor"))
	}
	return species
}

// EnumerableOwnProperties returns the enumerable own properties of obj that have string keys, in the order of
// [[OwnPropertyKeys]], with their values when values is set.
func EnumerableOwnProperties(a *Agent, obj *Object, values bool) ([]value.Key, []value.Value) {
	if !values && obj.hasOrdinaryProperties() {
		return obj.enumerableKeys(a), nil // Avoids a list of all keys and a descriptor for each.
	}
	var keys []value.Key
	var vals []value.Value
	for _, k := range obj.OwnPropertyKeys(a) {
		if k.IsSymbol() {
			continue
		}
		if desc, ok := obj.GetOwnProperty(a, k); ok && desc.Attrs&AttrEnumerable != 0 {
			keys = append(keys, k)
			if values {
				vals = append(vals, obj.Get(a, k, obj.Value()))
			}
		}
	}
	return keys, vals
}

// CopyDataProperties copies the own enumerable properties of source to target, apart from the keys in excluded.
func CopyDataProperties(a *Agent, target *Object, source value.Value, excluded []value.Key) {
	if source.IsNullish() {
		return
	}
	from := ToObject(a, source, "")
	for _, k := range from.OwnPropertyKeys(a) {
		if slices.Contains(excluded, k) {
			continue
		}
		if desc, ok := from.GetOwnProperty(a, k); ok && desc.Attrs&AttrEnumerable != 0 {
			CreateDataPropertyOrThrow(a, target, k, from.Get(a, k, from.Value()))
		}
	}
}

// GroupBy calls add with each item and the key that callback returns for it.
func GroupBy(a *Agent, items, callback value.Value, add func(key, item value.Value), itemsRole, callbackRole string) {
	RequireObjectCoercible(a, items, "", itemsRole)
	if !IsCallable(callback) {
		a.ThrowTypeError(NotA(callbackRole, callback, "a function"))
	}
	rec := GetIterator(a, items, IteratorSync, "", itemsRole)
	EachIteratorValue(a, rec, func(item value.Value, k float64) bool {
		add(Call(a, callback, value.Undefined(), item, value.Number(k)), item)
		if k+1 >= value.MaxSafeInteger {
			a.ThrowTypeError("too many items to group")
		}
		return true
	})
}

func GetOptionsObject(a *Agent, options value.Value, name string) *Object {
	if options.IsUndefined() {
		return OrdinaryObjectCreate(a, nil)
	}
	obj := ObjectOf(options)
	if obj == nil {
		a.ThrowTypeError(NotA("the options of "+name, options, "an object"))
	}
	return obj
}

// GetStringOption returns the option k as one of the allowed strings, the first one for undefined. It throws TypeError
// for another value.
func GetStringOption(a *Agent, options *Object, k value.Key, allowed []string, name string) string {
	option := options.Get(a, k, options.Value())
	if option.IsUndefined() {
		return allowed[0]
	}
	if option.IsString() {
		if text := option.Str().ToGo(); slices.Contains(allowed, text) {
			return text
		}
	}
	subject := "the " + k.Value().Str().ToGo() + " option of " + name
	a.ThrowTypeError(subject + " must be one of " + strings.Join(allowed, ", "))
	return ""
}
