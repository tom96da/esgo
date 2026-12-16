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

// Value returns the cell as an internal value, which a frame slot of a boxed local holds.
func (cell *Cell) Value() value.Value { return value.FromInternal(unsafe.Pointer(cell)) }

// CellOf requires that v holds a cell.
func CellOf(v value.Value) *Cell { return (*Cell)(v.Pointer()) }

// Internal holds a record of the engine, such as an Iterator Record, as a value that no program sees.
type Internal struct {
	V any
}

func (x *Internal) Value() value.Value { return value.FromInternal(unsafe.Pointer(x)) }

// InternalOf requires that v holds an Internal.
func InternalOf(v value.Value) *Internal { return (*Internal)(v.Pointer()) }

// Code is the code slot of a source function in one agent, which all its closures share. Replacing code stores new
// entries here. An arity entry is nil when the code has none, and then callers take CallN. Every entry that runs
// JavaScript or a built-in counts the call depth and switches the realm on the callee side. The args of CallN and
// Construct may lie on the value stack and stay valid only during the call, so an entry that keeps them copies them.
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
	Class    *ClassFields // The [[Fields]] and [[PrivateMethods]] of a class constructor, nil for other functions.
	inline   [functionSlots]value.Value
}

// ClassFields holds what a class constructor adds to every instance.
type ClassFields struct {
	Init           *Function // The initializer of the instance fields, nil when there are none.
	PrivateMethods []PrivateElement
}

//nolint:gochecknoglobals // a kind is a fixed table that every agent shares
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

// MakeConstructor defines the prototype property of f, which takes a new object with a constructor property when
// proto is nil.
func MakeConstructor(c *Agent, function *Object, writable bool, proto *Object) {
	attrs := uint8(0)
	if writable {
		attrs = AttrWritable
	}
	if proto == nil {
		proto = NewObject(c, c.realm.Intrinsic(ObjectPrototype))
		proto.DefineOwnProperty(c, keyConstructor, DataDescriptor(function.Value(), attrs|AttrConfigurable))
	}
	function.DefineOwnProperty(c, keyPrototype, DataDescriptor(proto.Value(), attrs))
}

// SetFunctionName defines the name property of function from a property key value and a prefix.
func SetFunctionName(c *Agent, function *Object, name value.Value, prefix string) {
	function.DefineOwnProperty(c, keyName, DataDescriptor(functionName(c, name, prefix).Value(), AttrConfigurable))
}

// functionName returns the name of a function from a property key value, a symbol becoming its description in
// brackets, with prefix and a space before it when prefix is not empty.
func functionName(c *Agent, name value.Value, prefix string) value.String {
	s := value.Empty()
	switch {
	case name.IsSymbol():
		if desc := name.Symbol().Description(); !desc.IsUndefined() {
			s = concat(c, GoString("["), desc.Str(), GoString("]"))
		}
	case name.IsString():
		s = name.Str()
	default:
		s = ToString(c, name)
	}
	if prefix != "" {
		s = concat(c, GoString(prefix+" "), s)
	}
	return s
}

// concat joins strings and throws RangeError past the maximum length.
func concat(c *Agent, parts ...value.String) value.String {
	s, ok := value.ConcatN(parts...)
	if !ok {
		ThrowInvalidStringLength(c)
	}
	return s
}

// ThrowInvalidStringLength throws RangeError for a string past the maximum length.
func ThrowInvalidStringLength(c *Agent) { c.ThrowRangeError("invalid string length") }

// SetFunctionLength defines the length property of f, which is only configurable.
func SetFunctionLength(c *Agent, f *Object, length float64) {
	f.DefineOwnProperty(c, keyLength, DataDescriptor(value.Number(length), AttrConfigurable))
}

// Native is the Go code of a built-in function. Its args stay valid only during the call, as they may lie on the
// value stack, so a native that keeps them copies them.
type Native func(c *Agent, this value.Value, args []value.Value) value.Value

// NativeConstructor is the Go code of a builtin constructor, which newTarget is nil for when it is called. Its args
// stay valid only during the call, as they may lie on the value stack, so a constructor that keeps them copies them.
type NativeConstructor func(c *Agent, this value.Value, args []value.Value, newTarget *Object) value.Value

// NewNative returns a builtin function of the realm r with its length and name properties.
func NewNative(c *Agent, r *Realm, name value.Value, length int, native Native) *Function {
	code := &Code{CallN: func(c *Agent, f *Function, this value.Value, args []value.Value) value.Value {
		saved := c.Enter(f.Realm, 1)
		c.Safepoint() // Lets a loop that calls only built-ins be interrupted.
		v := native(c, this, args)
		c.Leave(saved, 1) // Avoids a defer per call, as Catch restores the depth and the realm after a throw.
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
			saved := c.Enter(f.Realm, 1)
			c.Safepoint() // Lets a loop that calls only builtins be interrupted.
			v := native(c, this, args, nil)
			c.Leave(saved, 1) // Avoids a defer per call, as Catch restores the depth and the realm after a throw.
			return v
		},
		Construct: func(c *Agent, f *Function, args []value.Value, newTarget *Object) value.Value {
			saved := c.Enter(f.Realm, 1)
			c.Safepoint() // Lets a loop that calls only builtins be interrupted.
			v := native(c, value.Undefined(), args, newTarget)
			c.Leave(saved, 1) // Avoids a defer per call, as Catch restores the depth and the realm after a throw.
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

// Argument returns the argument at i, and undefined when the call passed fewer.
func Argument(args []value.Value, i int) value.Value {
	if i < len(args) {
		return args[i]
	}
	return value.Undefined()
}

func IsCallable(v value.Value) bool {
	o := ObjectOf(v)
	return o != nil && o.IsCallable()
}

// Call calls f, and throws TypeError if f is not callable.
func Call(c *Agent, f, this value.Value, args ...value.Value) value.Value {
	o := ObjectOf(f)
	if o == nil || !o.IsCallable() {
		ThrowNotCallable(c, "", f)
	}
	return o.shape.kind.Call(c, o, this, args)
}

// ThrowNotCallable throws TypeError for a callee f that is not callable, which the source names name unless it is
// empty.
func ThrowNotCallable(c *Agent, name string, f value.Value) {
	c.ThrowTypeError(NotA(NameOr(name, ""), f, "a function"))
}

// ThrowNotConstructor throws TypeError for a callee f that is not a constructor, which the source names name unless
// it is empty.
func ThrowNotConstructor(c *Agent, name string, f value.Value) {
	c.ThrowTypeError(NotA(NameOr(name, ""), f, "a constructor"))
}

// Construct requires that f is a constructor, and takes f itself as the new target when newTarget is nil.
func Construct(c *Agent, f *Object, args []value.Value, newTarget *Object) value.Value {
	if newTarget == nil {
		newTarget = f
	}
	return f.shape.kind.Construct(c, f, args, newTarget)
}
