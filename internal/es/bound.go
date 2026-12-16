// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import "github.com/tom96da/esgo/internal/value"

// Bound Function Exotic Objects (10.4.1).

// boundFunction is a bound function exotic object. Its target may be one too, and what goes through a chain of them
// loops over it, which keeps a long chain from taking Go stack.
type boundFunction struct {
	Object

	target *Object
	this   value.Value
	args   []value.Value
}

//nolint:gochecknoglobals // a kind is a fixed table that every agent shares
var (
	boundFunctionKind    = &ObjectKind{Name: "Bound Function", Call: callBound, bound: true}
	boundConstructorKind = &ObjectKind{
		Name: "Bound Function", Call: callBound, Construct: constructBound, bound: true,
	}
)

// boundOf returns o as a bound function, and nil if it is not one.
func boundOf(o *Object) *boundFunction {
	if !o.shape.kind.bound {
		return nil
	}
	return As[boundFunction](o)
}

// unbind returns the function at the end of the chain that starts with first, the bound function before it, and args
// after the arguments that the chain binds.
func unbind(first *Object, args []value.Value) (*Object, *boundFunction, []value.Value) {
	last, n := boundOf(first), len(args)
	for bound := last; bound != nil; bound = boundOf(bound.target) {
		last, n = bound, n+len(bound.args)
	}
	if n == len(args) {
		return last.target, last, args
	}
	all := make([]value.Value, n)
	end := n - copy(all[n-len(args):], args)
	for bound := boundOf(first); bound != nil; bound = boundOf(bound.target) {
		end -= copy(all[end-len(bound.args):], bound.args)
	}
	return last.target, last, all
}

// callBound is [[Call]] of a bound function.
func callBound(c *Agent, o *Object, _ value.Value, args []value.Value) value.Value {
	target, last, args := unbind(o, args)
	return Call(c, target.Value(), last.this, args...)
}

// constructBound is [[Construct]] of a bound function.
func constructBound(c *Agent, o *Object, args []value.Value, newTarget *Object) value.Value {
	for bound := boundOf(o); bound != nil; bound = boundOf(bound.target) {
		if newTarget == &bound.Object {
			newTarget = bound.target
		}
	}
	target, _, args := unbind(o, args)
	return Construct(c, target, args, newTarget)
}

// BoundFunctionCreate returns a constructor when target is one.
func BoundFunctionCreate(c *Agent, target *Object, this value.Value, args []value.Value) *Object {
	kind := boundFunctionKind
	if target.IsConstructor() {
		kind = boundConstructorKind
	}
	return &Create(c, target.GetPrototypeOf(c), kind, &boundFunction{target: target, this: this, args: args}).Object
}
