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
