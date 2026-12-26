// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import (
	"slices"

	"github.com/tom96da/esgo/internal/value"
)

// Fields that a property descriptor has.
const (
	HasValue uint8 = 1 << iota
	HasWritable
	HasGetter
	HasSetter
	HasEnumerable
	HasConfigurable

	hasAccessorFields = HasGetter | HasSetter
	hasDataFields     = HasValue | HasWritable
)

// PropertyDescriptor is the specification's Property Descriptor. Has records which fields are present, and Attrs
// holds the writable, enumerable and configurable fields that are.
type PropertyDescriptor struct {
	Value  value.Value
	Getter value.Value
	Setter value.Value
	Attrs  uint8
	Has    uint8
}

// DataDescriptor returns a complete data descriptor.
func DataDescriptor(v value.Value, attrs uint8) PropertyDescriptor {
	return PropertyDescriptor{
		Value: v, Attrs: attrs &^ AttrAccessor,
		Has: HasValue | HasWritable | HasEnumerable | HasConfigurable,
	}
}

// AccessorDescriptor returns a complete accessor descriptor. An absent function is undefined.
func AccessorDescriptor(get, set value.Value, attrs uint8) PropertyDescriptor {
	return PropertyDescriptor{
		Getter: get, Setter: set, Attrs: attrs&(AttrEnumerable|AttrConfigurable) | AttrAccessor,
		Has: HasGetter | HasSetter | HasEnumerable | HasConfigurable,
	}
}

func (d *PropertyDescriptor) IsAccessor() bool { return d.Has&hasAccessorFields != 0 }
func (d *PropertyDescriptor) IsData() bool     { return d.Has&hasDataFields != 0 }

func (d *PropertyDescriptor) has(field uint8) bool { return d.Has&field != 0 }

//nolint:gochecknoglobals // the fields of a property descriptor object, interned once for the process
var (
	keyWritable     = value.KeyFromGo("writable")
	keyGet          = value.KeyFromGo("get")
	keySet          = value.KeyFromGo("set")
	keyEnumerable   = value.KeyFromGo("enumerable")
	keyConfigurable = value.KeyFromGo("configurable")
)

// FromPropertyDescriptor returns an object with a property for each field of desc.
func FromPropertyDescriptor(a *Agent, desc PropertyDescriptor) *Object {
	obj := OrdinaryObjectCreate(a, a.realm.Intrinsic(ObjectPrototype))
	if desc.has(HasValue) {
		CreateDataPropertyOrThrow(a, obj, keyValue, desc.Value)
	}
	if desc.has(HasWritable) {
		CreateDataPropertyOrThrow(a, obj, keyWritable, value.Bool(desc.Attrs&AttrWritable != 0))
	}
	if desc.has(HasGetter) {
		CreateDataPropertyOrThrow(a, obj, keyGet, desc.Getter)
	}
	if desc.has(HasSetter) {
		CreateDataPropertyOrThrow(a, obj, keySet, desc.Setter)
	}
	if desc.has(HasEnumerable) {
		CreateDataPropertyOrThrow(a, obj, keyEnumerable, value.Bool(desc.Attrs&AttrEnumerable != 0))
	}
	if desc.has(HasConfigurable) {
		CreateDataPropertyOrThrow(a, obj, keyConfigurable, value.Bool(desc.Attrs&AttrConfigurable != 0))
	}
	return obj
}

// ToPropertyDescriptor reads a property descriptor from the fields of val, and throws TypeError if val is not an
// object or has the fields of both a data and an accessor descriptor.
// ToPropertyDescriptor names val in a message by role, or as the property key of what role names when key is not nil.
func ToPropertyDescriptor(a *Agent, val value.Value, role string, key *value.Key) PropertyDescriptor {
	obj := ObjectOf(val)
	if obj == nil {
		a.ThrowTypeError(NotA(propertyOr(key, role), val, "an object"))
	}
	var desc PropertyDescriptor
	readFlag := func(k value.Key, has, attr uint8) {
		if obj.HasProperty(a, k) {
			desc.Has |= has
			if ToBoolean(obj.Get(a, k, val)) {
				desc.Attrs |= attr
			}
		}
	}
	readFunction := func(k value.Key, has uint8) value.Value {
		if !obj.HasProperty(a, k) {
			return value.Undefined()
		}
		desc.Has |= has
		f := obj.Get(a, k, val)
		if !f.IsUndefined() && !IsCallable(f) {
			a.ThrowTypeError(NotA("the property "+QuoteKey(k)+" of "+propertyOr(key, role), f, "a function"))
		}
		return f
	}
	readFlag(keyEnumerable, HasEnumerable, AttrEnumerable)
	readFlag(keyConfigurable, HasConfigurable, AttrConfigurable)
	if obj.HasProperty(a, keyValue) {
		desc.Has |= HasValue
		desc.Value = obj.Get(a, keyValue, val)
	}
	readFlag(keyWritable, HasWritable, AttrWritable)
	desc.Getter = readFunction(keyGet, HasGetter)
	desc.Setter = readFunction(keySet, HasSetter)
	if desc.IsAccessor() && desc.IsData() {
		a.ThrowTypeError(propertyOr(key, role) + " cannot have both a value or writable and a getter or setter")
	}
	return desc
}

// completePropertyDescriptor fills the absent fields of a descriptor for a new property with their defaults.
func completePropertyDescriptor(desc PropertyDescriptor) PropertyDescriptor {
	attrs := desc.Attrs & (AttrEnumerable | AttrConfigurable)
	if desc.IsAccessor() {
		get, set := value.Undefined(), value.Undefined()
		if desc.has(HasGetter) {
			get = desc.Getter
		}
		if desc.has(HasSetter) {
			set = desc.Setter
		}
		return AccessorDescriptor(get, set, attrs)
	}
	v := value.Undefined()
	if desc.has(HasValue) {
		v = desc.Value
	}
	return DataDescriptor(v, attrs|desc.Attrs&AttrWritable)
}

// describe returns the complete descriptor of a property stored as v with attrs.
func describe(v value.Value, attrs uint8) PropertyDescriptor {
	if attrs&AttrAccessor != 0 {
		p := pairOf(v)
		return AccessorDescriptor(p.getter, p.setter, attrs)
	}
	return DataDescriptor(v, attrs)
}

func (o *Object) OrdinarySetPrototypeOf(a *Agent, proto *Object) bool {
	current := o.shape.proto
	if proto == current {
		return true
	}
	if !o.shape.extensible() {
		return false
	}
	for p := proto; p != nil; p = p.shape.proto {
		if p == o {
			return false
		}
		if p.shape.kind.GetPrototypeOf != nil {
			break
		}
	}
	o.shape = o.shape.withProto(a, proto)
	return true
}

func (o *Object) OrdinaryPreventExtensions(a *Agent) {
	o.materialize(a) // The lazy installation defines properties, which a non-extensible object would refuse.
	if o.shape.extensible() {
		o.shape = o.shape.withoutExtensions()
	}
}

func (o *Object) OrdinaryGetOwnProperty(a *Agent, k value.Key) (PropertyDescriptor, bool) {
	o.materialize(a)
	if k.IsIndex() {
		p, ok := o.getIndexed(k.Index())
		if !ok {
			return PropertyDescriptor{}, false
		}
		return describe(p.v, p.attrs), true
	}
	i := o.shape.find(k.Atom())
	if i < 0 {
		return PropertyDescriptor{}, false
	}
	return describe(o.slots[i], o.shape.props[i].attrs), true
}

func (o *Object) OrdinaryDefineOwnProperty(a *Agent, k value.Key, desc PropertyDescriptor) bool {
	current, found := o.GetOwnProperty(a, k)
	extensible := o.IsExtensible(a)
	return o.validateAndApplyPropertyDescriptor(k, extensible, desc, current, found)
}

// isCompatiblePropertyDescriptor is IsCompatiblePropertyDescriptor, where found tells whether there is a current
// property.
func isCompatiblePropertyDescriptor(extensible bool, desc, current PropertyDescriptor, found bool) bool {
	if !found {
		return extensible
	}
	return compatible(desc, current)
}

func (o *Object) validateAndApplyPropertyDescriptor(
	k value.Key, extensible bool, desc, current PropertyDescriptor, found bool,
) bool {
	if !found { // Avoids passing both descriptors on for a new property.
		if !extensible {
			return false
		}
		o.store(k, completePropertyDescriptor(desc), false)
		return true
	}
	if !compatible(desc, current) {
		return false
	}
	o.store(k, merged(desc, current), true)
	return true
}

// hasOrdinaryProperties reports whether the kind of o leaves its own properties to the ordinary internal methods.
func (o *Object) hasOrdinaryProperties() bool {
	kind := o.shape.kind
	return kind.GetOwnProperty == nil && kind.DefineOwnProperty == nil && kind.OwnPropertyKeys == nil
}

// addsFreely reports whether k is a named property that o lacks and takes without a check.
func (o *Object) addsFreely(k value.Key) bool {
	return !k.IsIndex() && o.flags&objectLazy == 0 && o.hasOrdinaryProperties() && o.shape.kind.IsExtensible == nil &&
		o.shape.extensible() && o.shape.find(k.Atom()) < 0
}

// compatible reports whether desc may change the existing property current, with the checks of
// ValidateAndApplyPropertyDescriptor for a non-configurable property.
func compatible(desc, current PropertyDescriptor) bool {
	if current.Attrs&AttrConfigurable != 0 {
		return true
	}
	if desc.has(HasConfigurable) && desc.Attrs&AttrConfigurable != 0 {
		return false
	}
	if desc.has(HasEnumerable) && desc.Attrs&AttrEnumerable != current.Attrs&AttrEnumerable {
		return false
	}
	if !desc.IsAccessor() && !desc.IsData() {
		return true
	}
	if desc.IsAccessor() != current.IsAccessor() {
		return false
	}
	return sameFields(desc, current)
}

// sameFields reports whether desc leaves the fields of the non-configurable property current as they are, where a
// writable data property may still change its value and become read-only.
func sameFields(desc, current PropertyDescriptor) bool {
	if current.IsAccessor() {
		return (!desc.has(HasGetter) || value.SameValue(desc.Getter, current.Getter)) &&
			(!desc.has(HasSetter) || value.SameValue(desc.Setter, current.Setter))
	}
	if current.Attrs&AttrWritable != 0 {
		return true
	}
	return (!desc.has(HasWritable) || desc.Attrs&AttrWritable == 0) &&
		(!desc.has(HasValue) || value.SameValue(desc.Value, current.Value))
}

// merged returns the complete descriptor that applying desc to current gives.
func merged(desc, current PropertyDescriptor) PropertyDescriptor {
	attrs := current.Attrs & (AttrEnumerable | AttrConfigurable)
	if desc.has(HasEnumerable) {
		attrs = attrs&^AttrEnumerable | desc.Attrs&AttrEnumerable
	}
	if desc.has(HasConfigurable) {
		attrs = attrs&^AttrConfigurable | desc.Attrs&AttrConfigurable
	}
	switch {
	case desc.IsAccessor() && current.IsData():
		accessor := PropertyDescriptor{
			Getter: desc.Getter, Setter: desc.Setter, Attrs: attrs, Has: desc.Has & hasAccessorFields,
		}
		return completePropertyDescriptor(accessor)
	case desc.IsData() && current.IsAccessor():
		data := PropertyDescriptor{Value: desc.Value, Attrs: attrs | desc.Attrs&AttrWritable, Has: desc.Has & hasDataFields}
		return completePropertyDescriptor(data)
	case current.IsAccessor():
		get, set := current.Getter, current.Setter
		if desc.has(HasGetter) {
			get = desc.Getter
		}
		if desc.has(HasSetter) {
			set = desc.Setter
		}
		return AccessorDescriptor(get, set, attrs)
	}
	v, writable := current.Value, current.Attrs&AttrWritable
	if desc.has(HasValue) {
		v = desc.Value
	}
	if desc.has(HasWritable) {
		writable = desc.Attrs & AttrWritable
	}
	return DataDescriptor(v, attrs|writable)
}

// DefineAtCreation adds the property k to an object that its kind is still creating, without asking the kind's
// internal methods, which may refuse additions.
func (o *Object) DefineAtCreation(k value.Key, desc PropertyDescriptor) {
	o.store(k, completePropertyDescriptor(desc), false)
}

// store writes the complete descriptor desc as the own property k, which already exists when exists is set.
func (o *Object) store(k value.Key, desc PropertyDescriptor, exists bool) {
	val, attrs := desc.Value, desc.Attrs
	if desc.IsAccessor() {
		val = pairValue(desc.Getter, desc.Setter)
	}
	if k.IsIndex() {
		o.putIndexed(k.Index(), indexedProperty{v: val, attrs: attrs})
		return
	}
	if !exists {
		o.shape = o.shape.withAdded(k.Atom(), attrs)
		o.slots = append(o.slots, val)
		return
	}
	i := o.shape.find(k.Atom())
	if o.shape.props[i].attrs != attrs {
		o.shape = o.shape.withAttrs(i, attrs)
	}
	o.slots[i] = val
}

func (o *Object) OrdinaryHasProperty(a *Agent, k value.Key) bool {
	for obj := o; ; {
		if HasOwnProperty(a, obj, k) {
			return true
		}
		parent := obj.GetPrototypeOf(a)
		if parent == nil {
			return false
		}
		if parent.shape.kind.HasProperty != nil && !parent.shape.kind.ordinaryAsPrototype(k) {
			return parent.HasProperty(a, k)
		}
		obj = parent
	}
}

// OrdinaryGet walks the prototypes in a loop, which keeps a long chain of them from overflowing the Go stack.
//
//nolint:gocognit // avoids a call for each object of the chain
func (o *Object) OrdinaryGet(a *Agent, k value.Key, receiver value.Value) value.Value {
	for obj := o; ; {
		switch { // Avoids a descriptor for the most common reads.
		case !obj.plain():
			if desc, ok := obj.GetOwnProperty(a, k); ok {
				return getFrom(a, desc, receiver)
			}
		case k.IsIndex():
			if dense := obj.elems.slice(); int64(k.Index()) < int64(len(dense)) && !dense[k.Index()].IsHole() {
				return dense[k.Index()] // Avoids the attributes, which a dense element does not need.
			}
			if stored, ok := obj.getIndexed(k.Index()); ok {
				return readStored(a, stored.v, stored.attrs, receiver)
			}
		default:
			if i := obj.shape.find(k.Atom()); i >= 0 {
				return readStored(a, obj.slots[i], obj.shape.props[i].attrs, receiver)
			}
		}
		parent := obj.GetPrototypeOf(a)
		if parent == nil {
			return value.Undefined()
		}
		if parent.shape.kind.Get != nil && !parent.shape.kind.ordinaryAsPrototype(k) {
			return parent.Get(a, k, receiver)
		}
		obj = parent
	}
}

// plain reports whether the shape and the elements of o tell all its own properties.
func (o *Object) plain() bool { return o.flags&objectLazy == 0 && o.shape.kind.GetOwnProperty == nil }

func readStored(a *Agent, v value.Value, attrs uint8, receiver value.Value) value.Value {
	if attrs&AttrAccessor == 0 {
		return v
	}
	return getFrom(a, describe(v, attrs), receiver)
}

// getFrom returns the value that the complete descriptor desc gives a read with the receiver.
func getFrom(a *Agent, desc PropertyDescriptor, receiver value.Value) value.Value {
	if desc.IsData() {
		return desc.Value
	}
	if desc.Getter.IsUndefined() {
		return value.Undefined()
	}
	result := Call(a, desc.Getter, receiver)
	a.CodeRan = true
	return result
}

// OrdinarySet walks the prototypes in a loop, which keeps a long chain of them from overflowing the Go stack.
func (o *Object) OrdinarySet(a *Agent, k value.Key, val, receiver value.Value) bool {
	for obj := o; ; {
		if own, ok := obj.GetOwnProperty(a, k); ok {
			return ordinarySetWithOwnDescriptor(a, k, val, receiver, own)
		}
		parent := obj.GetPrototypeOf(a)
		if parent == nil {
			return ordinarySetWithOwnDescriptor(a, k, val, receiver, DataDescriptor(value.Undefined(), AttrDefault))
		}
		if parent.shape.kind.Set != nil && !parent.shape.kind.ordinaryAsPrototype(k) {
			return parent.Set(a, k, val, receiver)
		}
		obj = parent
	}
}

func ordinarySetWithOwnDescriptor(a *Agent, k value.Key, val, receiver value.Value, own PropertyDescriptor) bool {
	if own.IsAccessor() {
		if own.Setter.IsUndefined() {
			return false
		}
		Call(a, own.Setter, receiver, val)
		return true
	}
	if own.Attrs&AttrWritable == 0 {
		return false
	}
	target := ObjectOf(receiver)
	if target == nil {
		return false
	}
	existing, ok := target.GetOwnProperty(a, k)
	if !ok {
		return target.DefineOwnProperty(a, k, DataDescriptor(val, AttrDefault))
	}
	if existing.IsAccessor() || existing.Attrs&AttrWritable == 0 {
		return false
	}
	return target.DefineOwnProperty(a, k, PropertyDescriptor{Value: val, Has: HasValue})
}

func (o *Object) OrdinaryDelete(a *Agent, k value.Key) bool {
	desc, ok := o.GetOwnProperty(a, k)
	if !ok {
		return true
	}
	if desc.Attrs&AttrConfigurable == 0 {
		return false
	}
	if k.IsIndex() {
		o.deleteIndexed(k.Index())
		return true
	}
	i := o.shape.find(k.Atom())
	o.shape = o.shape.withRemoved(i)
	if s := o.shape; s.dictionary() {
		o.slots[i] = value.Undefined() // Keeps the deleted value from staying reachable.
		// Keeps props within twice the live properties, and each compaction is paid for by as many deletions.
		if s.holes() > len(s.props)/2 {
			o.compact()
		}
		return true
	}
	o.slots = slices.Delete(o.slots, i, i+1)
	return true
}

// compact drops the holes from the dictionary shape of o and from the slots.
func (o *Object) compact() {
	s, n := o.shape, 0
	for i, p := range s.props {
		if p.key != nil {
			s.props[n], o.slots[n] = p, o.slots[i]
			s.index[p.key] = n
			n++
		}
	}
	clear(s.props[n:])
	clear(o.slots[n:])
	s.props, o.slots = s.props[:n], o.slots[:n]
}

func (o *Object) OrdinaryOwnPropertyKeys(a *Agent) []value.Key {
	o.materialize(a)
	indexes := o.indexKeys()
	keys := make([]value.Key, 0, len(indexes)+len(o.shape.props)-o.shape.holes())
	for _, i := range indexes {
		keys = append(keys, value.IndexKey(i))
	}
	for _, p := range o.shape.props {
		if p.key != nil && !p.key.IsSymbol() {
			keys = append(keys, value.AtomKey(p.key))
		}
	}
	for _, p := range o.shape.props {
		if p.key != nil && p.key.IsSymbol() {
			keys = append(keys, value.AtomKey(p.key))
		}
	}
	return keys
}

// enumerableKeys returns the string keys of the enumerable own properties of o, whose properties are ordinary.
func (o *Object) enumerableKeys(a *Agent) []value.Key {
	o.materialize(a)
	indexes := o.indexKeys()
	keys := make([]value.Key, 0, len(indexes)+len(o.shape.props)-o.shape.holes())
	for _, i := range indexes {
		if p, _ := o.getIndexed(i); p.attrs&AttrEnumerable != 0 {
			keys = append(keys, value.IndexKey(i))
		}
	}
	for _, p := range o.shape.props {
		if p.key != nil && !p.key.IsSymbol() && p.attrs&AttrEnumerable != 0 {
			keys = append(keys, value.AtomKey(p.key))
		}
	}
	return keys
}

// EnumerableKeyCache gives the keys of EnumerableOwnProperties, and the same list for objects of one shape. The list
// must not be changed.
type EnumerableKeyCache [keyCacheSize]struct {
	shape *Shape
	keys  []value.Key
}

const keyCacheSize = 8

// Keys returns the string keys of the enumerable own properties of obj.
func (cache *EnumerableKeyCache) Keys(a *Agent, obj *Object) []value.Key {
	shape := obj.shape
	// Avoids a list of its own for each object that has private elements or is a key of a weak collection.
	hasElements := obj.elems.n != 0 || obj.ext != nil && len(obj.ext.sparse) != 0
	isOfShape := obj.flags&objectLazy == 0 && !hasElements && !shape.dictionary()
	if !isOfShape || !obj.hasOrdinaryProperties() {
		keys, _ := EnumerableOwnProperties(a, obj, false)
		return keys
	}
	entry := &cache[shape.id%keyCacheSize]
	if entry.shape != shape {
		entry.shape, entry.keys = shape, obj.enumerableKeys(a)
	}
	return entry.keys
}
