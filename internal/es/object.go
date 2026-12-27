// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import (
	"unsafe"

	"github.com/tom96da/esgo/internal/value"
)

// inlineSlots is how many named properties an ordinary object holds without a second allocation.
const inlineSlots = 4

// Object is the header that every object starts with. A kind embeds it as its first field, so a pointer to the
// header converts to a pointer to the kind's struct once the kind is checked.
type Object struct {
	shape *Shape
	slots []value.Value
	elems elements
	flags uint8
	holes uint32 // The holes in elems. Avoids a larger size class by filling the padding after flags.
	ext   *objectExt
}

const objectLazy uint8 = 1 << iota // The own properties are installed on first use.

// objectExt holds the parts that few objects need.
type objectExt struct {
	sparse       *sparseElements        // Nil until the object has a sparse element. A delete may leave it empty.
	ordinaryRoot *Shape                 // The root shape of the ordinary objects whose prototype this is.
	roots        map[*ObjectKind]*Shape // The root shapes of the other kinds.
	lazy         func(a *Agent, o *Object)
	private      []PrivateElement
	weak         *value.WeakEntries // The entries whose key is the object.
}

type indexedProperty struct {
	v     value.Value
	attrs uint8
}

// accessorPair is what the slot of an accessor property holds, as an internal marker.
type accessorPair struct {
	getter, setter value.Value
}

type ordinary struct {
	Object

	inline [inlineSlots]value.Value
}

// OrdinaryObjectCreate accepts a nil prototype.
func OrdinaryObjectCreate(a *Agent, proto *Object) *Object {
	o := &ordinary{}
	o.shape = rootShape(a, proto, ordinaryKind)
	o.slots = o.inline[:0:inlineSlots]
	return &o.Object
}

func OrdinaryCreateFromConstructor(a *Agent, ctor *Object, fallback Intrinsic) *Object {
	return OrdinaryObjectCreate(a, GetPrototypeFromConstructor(a, ctor, fallback))
}

// GetPrototypeFromConstructor returns the prototype property of ctor, or the intrinsic fallback of ctor's realm when
// that is not an object.
func GetPrototypeFromConstructor(a *Agent, ctor *Object, fallback Intrinsic) *Object {
	if proto := ObjectOf(ctor.Get(a, keyPrototype, ctor.Value())); proto != nil {
		return proto
	}
	return GetFunctionRealm(a, ctor).Intrinsic(fallback)
}

// InitHeader prepares the header of a new object of kind with the prototype proto.
func InitHeader(a *Agent, o, proto *Object, kind *ObjectKind) {
	o.shape = rootShape(a, proto, kind)
}

// Create gives o, a new object of kind, its header with the prototype proto, and returns it. It requires that T embeds
// Object as its first field.
func Create[T any](a *Agent, proto *Object, kind *ObjectKind, o *T) *T {
	InitHeader(a, (*Object)(unsafe.Pointer(o)), proto, kind)
	return o
}

func (o *Object) Value() value.Value { return value.FromObject(unsafe.Pointer(o)) }

// ObjectOf returns the object in v, and nil if v is not an object.
func ObjectOf(v value.Value) *Object {
	if !v.IsObject() {
		return nil
	}
	return (*Object)(v.Pointer())
}

func (o *Object) Kind() *ObjectKind { return o.shape.kind }

// As converts o to the struct of its kind. It requires that T embeds Object as its first field and that o was
// created as a T.
func As[T any](o *Object) *T { return (*T)(unsafe.Pointer(o)) }

// OfKind returns v as the struct of its kind, and false when it is no object of kind.
func OfKind[T any](v value.Value, kind *ObjectKind) (*T, bool) {
	obj := ObjectOf(v)
	if obj == nil || obj.shape.kind != kind {
		return nil, false
	}
	return As[T](obj), true
}

// SetLazy makes init install the own properties of o on the first operation that observes them.
func (o *Object) SetLazy(init func(a *Agent, o *Object)) {
	o.extension().lazy = init
	o.flags |= objectLazy
}

// MakePrototype gives o a shape of its own. An object that serves as a prototype gets one, so that a change to it
// never applies to another object through a shared shape.
func (o *Object) MakePrototype() {
	if o.shape.flags&shapeUnique == 0 {
		o.shape = o.shape.unique()
	}
}

// materialize runs a pending lazy installation.
func (o *Object) materialize(a *Agent) {
	if o.flags&objectLazy != 0 {
		init := o.ext.lazy
		o.ext.lazy = nil
		o.flags &^= objectLazy
		init(a, o)
	}
}

func (o *Object) extension() *objectExt {
	if o.ext == nil {
		o.ext = &objectExt{}
	}
	return o.ext
}

func pairOf(v value.Value) *accessorPair { return (*accessorPair)(v.Pointer()) }

func pairValue(get, set value.Value) value.Value {
	return value.FromInternal(unsafe.Pointer(&accessorPair{getter: get, setter: set}))
}
