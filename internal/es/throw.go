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

func (a *Agent) ThrowError(t ErrorType, message string) {
	panic(&Throw{Value: NewError(a, t, message).Value()})
}

func (a *Agent) ThrowRangeError(message string)     { a.ThrowError(RangeError, message) }
func (a *Agent) ThrowReferenceError(message string) { a.ThrowError(ReferenceError, message) }
func (a *Agent) ThrowSyntaxError(message string)    { a.ThrowError(SyntaxError, message) }
func (a *Agent) ThrowTypeError(message string)      { a.ThrowError(TypeError, message) }

func (*Agent) Terminate() {
	panic(&Terminate{})
}

// Catch runs body and returns what it throws, and nil if it returns normally. It restores the call depth, the value
// stack and the realm that a panic left behind and releases the frames of the calls that it ended, as calls do so only
// on a normal return. Termination and panics of the engine pass through after that.
//
//nolint:nonamedreturns // only a named result lets recover return a value
func (a *Agent) Catch(body func()) (thrown *Throw) {
	depth, weight, top, realm := a.depth, a.weight, a.Stack.Mark(), a.realm
	defer func() {
		r := recover()
		if r == nil {
			return
		}
		if a.ReleaseFrames != nil {
			a.ReleaseFrames(depth, a.depth)
		}
		a.depth, a.weight, a.realm = depth, weight, realm
		a.Stack.Release(top)
		t, ok := r.(*Throw)
		if !ok {
			panic(r)
		}
		thrown = t
	}()
	body()
	return nil
}

// CatchTerminate runs body and reports whether the agent was terminated during it. It restores the call depth, the
// value stack and the realm that a panic left behind and releases the frames of the calls that it ended. Throws and
// panics of the engine pass through after that.
//
//nolint:nonamedreturns // only a named result lets recover return a value
func (a *Agent) CatchTerminate(body func()) (terminated bool) {
	depth, weight, top, realm := a.depth, a.weight, a.Stack.Mark(), a.realm
	defer func() {
		r := recover()
		if r == nil {
			return
		}
		if a.ReleaseFrames != nil {
			a.ReleaseFrames(depth, a.depth)
		}
		a.depth, a.weight, a.realm = depth, weight, realm
		a.Stack.Release(top)
		if _, ok := r.(*Terminate); !ok {
			panic(r)
		}
		terminated = true
	}()
	body()
	return false
}
