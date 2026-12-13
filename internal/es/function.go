// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import (
	"unsafe"

	"github.com/tom96da/esgo/internal/value"
)

// functionSlots is how many named properties a function holds inline, enough for length, name and prototype.
const functionSlots = 3

// Cell is a box for one binding, shared by the closures that capture it and by module records.
type Cell struct {
	V value.Value
}

// Code is the code slot of a source function in one agent, which all its closures share. Replacing code stores new
// entries here. An arity entry is nil when the code has none, and then callers take CallN. Every entry that runs
// JavaScript or a builtin counts the call depth and switches the realm on the callee side.
type Code struct {
	Call0     func(c *Agent, f *Function, this value.Value) value.Value
	Call1     func(c *Agent, f *Function, this, a0 value.Value) value.Value
	Call2     func(c *Agent, f *Function, this, a0, a1 value.Value) value.Value
	Call3     func(c *Agent, f *Function, this, a0, a1, a2 value.Value) value.Value
	CallN     func(c *Agent, f *Function, this value.Value, args []value.Value) value.Value
	Construct func(c *Agent, f *Function, args []value.Value, newTarget *Object) value.Value
}

type Function struct {
	Object

	Code     *Code
	Realm    *Realm
	Captures []*Cell
	Home     *Object
	inline   [functionSlots]value.Value
}

//nolint:gochecknoglobals // A kind is a fixed table that every agent shares.
var (
	functionKind    = &ObjectKind{Name: "Function", Call: callFunction}
	constructorKind = &ObjectKind{Name: "Function", Call: callFunction, Construct: constructFunction}
)

func callFunction(c *Agent, o *Object, this value.Value, args []value.Value) value.Value {
	f := (*Function)(unsafe.Pointer(o))
	return f.Code.CallN(c, f, this, args)
}

func constructFunction(c *Agent, o *Object, args []value.Value, newTarget *Object) value.Value {
	f := (*Function)(unsafe.Pointer(o))
	return f.Code.Construct(c, f, args, newTarget)
}

// NewFunction returns a function object of the realm r with the prototype proto, which is a constructor when code
// has a Construct entry.
func NewFunction(c *Agent, proto *Object, code *Code, r *Realm) *Function {
	f := &Function{Code: code, Realm: r}
	kind := functionKind
	if code.Construct != nil {
		kind = constructorKind
	}
	f.shape = rootShape(c, proto, kind)
	f.slots = f.inline[:0:functionSlots]
	return f
}

// FunctionOf returns o as a function object, and nil if it is not one.
func FunctionOf(o *Object) *Function {
	if k := o.shape.kind; k != functionKind && k != constructorKind {
		return nil
	}
	return (*Function)(unsafe.Pointer(o))
}

// Native is the Go code of a builtin function.
type Native func(c *Agent, this value.Value, args []value.Value) value.Value

// NativeConstructor is the Go code of a builtin constructor, which newTarget is nil for when it is called.
type NativeConstructor func(c *Agent, this value.Value, args []value.Value, newTarget *Object) value.Value

// NewNative returns a builtin function of the realm r with its length and name properties.
func NewNative(c *Agent, r *Realm, name value.Value, length int, native Native) *Function {
	code := &Code{CallN: func(c *Agent, f *Function, this value.Value, args []value.Value) value.Value {
		saved := c.Enter(f.Realm)
		v := native(c, this, args)
		c.Leave(saved) // Avoids a defer per call, as Catch restores the depth and the realm after a throw.
		return v
	}}
	f := NewFunction(c, r.Intrinsic(FunctionPrototype), code, r)
	defineLengthAndName(c, &f.Object, name, length)
	return f
}

// NewNativeConstructor returns a builtin constructor of the realm r with its length and name properties.
func NewNativeConstructor(c *Agent, r *Realm, name value.Value, length int, native NativeConstructor) *Function {
	code := &Code{
		CallN: func(c *Agent, f *Function, this value.Value, args []value.Value) value.Value {
			saved := c.Enter(f.Realm)
			v := native(c, this, args, nil)
			c.Leave(saved) // Avoids a defer per call, as Catch restores the depth and the realm after a throw.
			return v
		},
		Construct: func(c *Agent, f *Function, args []value.Value, newTarget *Object) value.Value {
			saved := c.Enter(f.Realm)
			v := native(c, value.Undefined(), args, newTarget)
			c.Leave(saved) // Avoids a defer per call, as Catch restores the depth and the realm after a throw.
			return v
		},
	}
	f := NewFunction(c, r.Intrinsic(FunctionPrototype), code, r)
	defineLengthAndName(c, &f.Object, name, length)
	return f
}

func defineLengthAndName(c *Agent, o *Object, name value.Value, length int) {
	o.DefineOwnProperty(c, keyLength, DataDescriptor(value.Number(float64(length)), AttrConfigurable))
	o.DefineOwnProperty(c, keyName, DataDescriptor(name, AttrConfigurable))
}

// GetFunctionRealm returns the realm of the function object o, and the current realm for a function object that has
// none of its own.
func GetFunctionRealm(c *Agent, o *Object) *Realm {
	if f := FunctionOf(o); f != nil {
		return f.Realm
	}
	return c.realm
}

// Call calls f, and throws TypeError if f is not callable.
func Call(c *Agent, f, this value.Value, args ...value.Value) value.Value {
	o := ObjectOf(f)
	if o == nil || !o.IsCallable() {
		c.ThrowTypeError(DescribeValue(f) + " is not a function")
	}
	return o.shape.kind.Call(c, o, this, args)
}

// Construct requires that f is a constructor, and takes f itself as the new target when newTarget is nil.
func Construct(c *Agent, f *Object, args []value.Value, newTarget *Object) value.Value {
	if newTarget == nil {
		newTarget = f
	}
	return f.shape.kind.Construct(c, f, args, newTarget)
}
