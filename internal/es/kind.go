// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import "github.com/tom96da/esgo/internal/value"

// ObjectKind is the table of the internal methods in which a kind of object differs from an ordinary object. A nil
// entry means the ordinary algorithm, so ordinary objects take direct calls and only exotic objects pay an indirect
// one. A kind without Call is not callable, and one without Construct is not a constructor.
type ObjectKind struct {
	Name string

	GetPrototypeOf    func(c *Agent, o *Object) *Object
	SetPrototypeOf    func(c *Agent, o, proto *Object) bool
	IsExtensible      func(c *Agent, o *Object) bool
	PreventExtensions func(c *Agent, o *Object) bool
	GetOwnProperty    func(c *Agent, o *Object, k value.Key) (PropertyDescriptor, bool)
	DefineOwnProperty func(c *Agent, o *Object, k value.Key, d PropertyDescriptor) bool
	HasProperty       func(c *Agent, o *Object, k value.Key) bool
	Get               func(c *Agent, o *Object, k value.Key, receiver value.Value) value.Value
	Set               func(c *Agent, o *Object, k value.Key, v, receiver value.Value) bool
	Delete            func(c *Agent, o *Object, k value.Key) bool
	OwnPropertyKeys   func(c *Agent, o *Object) []value.Key
	Call              func(c *Agent, o *Object, this value.Value, args []value.Value) value.Value
	Construct         func(c *Agent, o *Object, args []value.Value, newTarget *Object) value.Value

	// OrdinaryAsPrototype marks a kind whose HasProperty, Get and Set act as the ordinary ones on an object that is not
	// the receiver, so a walk up the prototype chain goes on through it in a loop.
	OrdinaryAsPrototype bool

	bound      bool // Whether the objects are bound functions.
	proxy      bool // Whether the objects are proxies.
	typedArray bool // Whether the objects are TypedArrays.
}

// ordinaryAsPrototype reports whether the internal methods of a kind that has its own act as the ordinary ones for k on
// an object that is not the receiver.
func (kind *ObjectKind) ordinaryAsPrototype(k value.Key) bool {
	if !kind.typedArray || k.IsIndex() {
		return kind.OrdinaryAsPrototype
	}
	_, numeric := k.Atom().CanonicalNumeric()
	return !numeric
}

//nolint:gochecknoglobals // a kind is a fixed table that every agent shares
var ordinaryKind = &ObjectKind{Name: "Object"}

func (o *Object) GetPrototypeOf(c *Agent) *Object {
	if f := o.shape.kind.GetPrototypeOf; f != nil {
		return f(c, o)
	}
	return o.shape.proto
}

func (o *Object) SetPrototypeOf(c *Agent, proto *Object) bool {
	if f := o.shape.kind.SetPrototypeOf; f != nil {
		return f(c, o, proto)
	}
	return o.OrdinarySetPrototypeOf(c, proto)
}

func (o *Object) IsExtensible(c *Agent) bool {
	if f := o.shape.kind.IsExtensible; f != nil {
		return f(c, o)
	}
	return o.shape.extensible()
}

func (o *Object) PreventExtensions(c *Agent) bool {
	if f := o.shape.kind.PreventExtensions; f != nil {
		return f(c, o)
	}
	o.OrdinaryPreventExtensions(c)
	return true
}

func (o *Object) GetOwnProperty(c *Agent, k value.Key) (PropertyDescriptor, bool) {
	if f := o.shape.kind.GetOwnProperty; f != nil {
		return f(c, o, k)
	}
	return o.OrdinaryGetOwnProperty(c, k)
}

func (o *Object) DefineOwnProperty(c *Agent, k value.Key, d PropertyDescriptor) bool {
	if f := o.shape.kind.DefineOwnProperty; f != nil {
		return f(c, o, k, d)
	}
	return o.OrdinaryDefineOwnProperty(c, k, d)
}

func (o *Object) HasProperty(c *Agent, k value.Key) bool {
	if f := o.shape.kind.HasProperty; f != nil {
		return f(c, o, k)
	}
	return o.OrdinaryHasProperty(c, k)
}

func (o *Object) Get(c *Agent, k value.Key, receiver value.Value) value.Value {
	if f := o.shape.kind.Get; f != nil {
		return f(c, o, k, receiver)
	}
	return o.OrdinaryGet(c, k, receiver)
}

func (o *Object) Set(c *Agent, k value.Key, v, receiver value.Value) bool {
	if f := o.shape.kind.Set; f != nil {
		return f(c, o, k, v, receiver)
	}
	return o.OrdinarySet(c, k, v, receiver)
}

func (o *Object) Delete(c *Agent, k value.Key) bool {
	if f := o.shape.kind.Delete; f != nil {
		return f(c, o, k)
	}
	return o.OrdinaryDelete(c, k)
}

func (o *Object) OwnPropertyKeys(c *Agent) []value.Key {
	if f := o.shape.kind.OwnPropertyKeys; f != nil {
		return f(c, o)
	}
	return o.OrdinaryOwnPropertyKeys(c)
}

func (o *Object) IsCallable() bool    { return o.shape.kind.Call != nil }
func (o *Object) IsConstructor() bool { return o.shape.kind.Construct != nil }
