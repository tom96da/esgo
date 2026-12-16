// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import "github.com/tom96da/esgo/internal/value"

// ErrorType names a native error constructor.
type ErrorType uint8

const (
	Error ErrorType = iota
	EvalError
	RangeError
	ReferenceError
	SyntaxError
	TypeError
	URIError
	AggregateError
	SuppressedError
)

func (t ErrorType) prototype() Intrinsic {
	switch t {
	case Error:
		return ErrorPrototype
	case EvalError:
		return EvalErrorPrototype
	case RangeError:
		return RangeErrorPrototype
	case ReferenceError:
		return ReferenceErrorPrototype
	case SyntaxError:
		return SyntaxErrorPrototype
	case TypeError:
		return TypeErrorPrototype
	case URIError:
		return URIErrorPrototype
	case AggregateError:
		return AggregateErrorPrototype
	case SuppressedError:
		return SuppressedErrorPrototype
	}
	return ErrorPrototype
}

//nolint:gochecknoglobals // a kind is a fixed table that every agent shares
var errorKind = &ObjectKind{Name: "Error"}

// NewError returns an error object of the type t in the current realm, with message as its message property unless
// it is empty, and with the call stack when the agent records one.
func NewError(c *Agent, t ErrorType, message string) *Object {
	return NewErrorWithPrototype(c, c.realm.Intrinsic(t.prototype()), message)
}

// NewErrorWithPrototype returns an error object with the prototype proto, which the Error constructors use for a
// subclass.
func NewErrorWithPrototype(c *Agent, proto *Object, message string) *Object {
	errObj := &ordinary{}
	InitHeader(c, &errObj.Object, proto, errorKind)
	errObj.slots = errObj.inline[:0:inlineSlots]
	if message != "" {
		s, _ := value.FromGo(message)
		errObj.DefineOwnProperty(c, keyMessage, DataDescriptor(s.Value(), AttrWritable|AttrConfigurable))
	}
	if c.CaptureStack != nil {
		c.CaptureStack(c, &errObj.Object)
	}
	return &errObj.Object
}

// IsError reports whether o has the [[ErrorData]] internal slot.
func IsError(o *Object) bool { return o.shape.kind == errorKind }

// ConstructorName returns the name of the constructor of v, which is the own string name property of the first
// constructor property on the prototype chain of v. It reads only objects whose prototype and own properties are
// ordinary, so that no JavaScript runs, and reports false when it finds no name that way.
func ConstructorName(c *Agent, v value.Value) (string, bool) {
	for obj := ObjectOf(v); obj != nil; obj = obj.shape.proto {
		if obj.shape.kind.GetOwnProperty != nil {
			return "", false
		}
		if d, ok := obj.OrdinaryGetOwnProperty(c, keyConstructor); ok {
			ctor := ObjectOf(d.Value)
			if !d.IsData() || ctor == nil || ctor.shape.kind.GetOwnProperty != nil {
				return "", false
			}
			name, ok := ctor.OrdinaryGetOwnProperty(c, keyName)
			if !ok || !name.IsData() || !name.Value.IsString() {
				return "", false
			}
			return name.Value.Str().ToGo(), true
		}
		if obj.shape.kind.GetPrototypeOf != nil {
			return "", false
		}
	}
	return "", false
}

// OwnMessage returns the string of the own message property of v, and "" when v has none. It reads only an object
// whose own properties are ordinary, so that no JavaScript runs.
func OwnMessage(c *Agent, v value.Value) string {
	o := ObjectOf(v)
	if o == nil || o.shape.kind.GetOwnProperty != nil {
		return ""
	}
	if d, ok := o.OrdinaryGetOwnProperty(c, keyMessage); ok && d.Value.IsString() {
		return d.Value.Str().ToGo()
	}
	return ""
}
