// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package esgo

import (
	"github.com/tom96da/esgo/internal/es"
)

// UncaughtError is an ECMAScript throw that no code caught. Name and Msg are the name of the constructor and the
// message of the value, read without running JavaScript, and empty when it has none that way.
type UncaughtError struct {
	Value Value
	Name  string
	Msg   string
}

func (e *UncaughtError) Error() string {
	if e.Name == "" && e.Msg == "" {
		return "esgo: uncaught " + es.DescribeValue(e.Value.v)
	}
	text := "esgo: uncaught exception"
	if e.Name != "" {
		text = "esgo: uncaught " + e.Name
	}
	if e.Msg != "" {
		text += ": " + e.Msg
	}
	return text
}

func (a *Agent) Throw(v Value)                      { a.setup().Throw(v.v) }
func (a *Agent) ThrowRangeError(message string)     { a.setup().ThrowRangeError(message) }
func (a *Agent) ThrowReferenceError(message string) { a.setup().ThrowReferenceError(message) }
func (a *Agent) ThrowSyntaxError(message string)    { a.setup().ThrowSyntaxError(message) }
func (a *Agent) ThrowTypeError(message string)      { a.setup().ThrowTypeError(message) }

// Catch returns the value that body throws, and false when body returns normally. A termination passes through.
func (a *Agent) Catch(body func()) (Value, bool) {
	if thrown := a.setup().Catch(body); thrown != nil {
		return Value{thrown.Value}, true
	}
	return Value{}, false
}

// throwError returns thrown as an UncaughtError, and nil for no throw.
func throwError(agent *es.Agent, thrown *es.Throw) error {
	if thrown == nil {
		return nil
	}
	name, _ := es.ConstructorName(agent, thrown.Value)
	return &UncaughtError{Value: Value{thrown.Value}, Name: name, Msg: es.OwnMessage(agent, thrown.Value)}
}
