// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import "github.com/tom96da/esgo/internal/value"

// Throw is the panic value of an ECMAScript throw. Any other panic value is a bug of the engine, which no catch
// handles.
type Throw struct {
	Value value.Value
}

// Terminate is the panic value that ends an agent. No catch handles it, so finally blocks do not run.
type Terminate struct{}

func (*Agent) Throw(v value.Value) {
	panic(&Throw{Value: v})
}

func (c *Agent) ThrowError(t ErrorType, message string) {
	panic(&Throw{Value: NewError(c, t, message).Value()})
}

func (c *Agent) ThrowTypeError(message string)      { c.ThrowError(TypeError, message) }
func (c *Agent) ThrowRangeError(message string)     { c.ThrowError(RangeError, message) }
func (c *Agent) ThrowReferenceError(message string) { c.ThrowError(ReferenceError, message) }
func (c *Agent) ThrowSyntaxError(message string)    { c.ThrowError(SyntaxError, message) }

func (*Agent) Terminate() {
	panic(&Terminate{})
}

// Catch runs body and returns what it throws, and nil if it returns normally. It restores the call depth, the value
// stack and the realm that a throw left behind and releases the frames of the calls that it ended, as calls do so only
// on a normal return. Termination and panics of the engine pass through.
//
//nolint:nonamedreturns // only a named result lets recover return a value
func (c *Agent) Catch(body func()) (thrown *Throw) {
	depth, weight, top, realm := c.depth, c.weight, c.Stack.Mark(), c.realm
	defer func() {
		r := recover()
		if r == nil {
			return
		}
		t, ok := r.(*Throw)
		if !ok {
			panic(r)
		}
		if c.ReleaseFrames != nil {
			c.ReleaseFrames(depth, c.depth)
		}
		c.depth, c.weight, c.realm = depth, weight, realm
		c.Stack.Release(top)
		thrown = t
	}()
	body()
	return nil
}

// CatchTerminate runs body and reports whether the agent was terminated during it. Throws and panics of the engine
// pass through.
//
//nolint:nonamedreturns // only a named result lets recover return a value
func (*Agent) CatchTerminate(body func()) (terminated bool) {
	defer func() {
		r := recover()
		if r == nil {
			return
		}
		if _, ok := r.(*Terminate); !ok {
			panic(r)
		}
		terminated = true
	}()
	body()
	return false
}
