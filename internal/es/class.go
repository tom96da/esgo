// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import "github.com/tom96da/esgo/internal/value"

// GetSuperConstructor returns the [[Prototype]] of the active function f, the constructor that super() calls.
func GetSuperConstructor(c *Agent, f value.Value) value.Value {
	if proto := ObjectOf(f).GetPrototypeOf(c); proto != nil {
		return proto.Value()
	}
	return value.Null()
}

// CheckSuperConstructor returns the constructor that super() calls, and throws TypeError if f is not one.
func CheckSuperConstructor(c *Agent, f value.Value) *Object {
	o := ObjectOf(f)
	if o == nil || !o.IsConstructor() {
		c.ThrowTypeError(NotA("the super constructor", f, "a constructor"))
	}
	return o
}

// ThrowSuperCalledTwice throws ReferenceError for a super() call after the this binding was initialized.
func ThrowSuperCalledTwice(c *Agent) {
	c.ThrowReferenceError("the super constructor is called twice")
}

// ThrowThisBeforeSuper throws ReferenceError for a use of this in a derived constructor before super().
func ThrowThisBeforeSuper(c *Agent) {
	c.ThrowReferenceError("this is accessed before the super constructor is called")
}

// ClassParents are the prototype parent and the constructor parent of a class.
type ClassParents struct {
	Proto, Constructor *Object
}

// ClassHeritage checks the superclass of a class definition and returns the parents of the class that extends it.
// The source names the superclass name unless it is empty.
func ClassHeritage(c *Agent, superclass value.Value, name string) ClassParents {
	if superclass.IsNull() {
		return ClassParents{Constructor: c.Realm().Intrinsic(FunctionPrototype)}
	}
	subject := NameOr(name, "the class heritage")
	o := ObjectOf(superclass)
	if o == nil || !o.IsConstructor() {
		c.ThrowTypeError(NotA(subject, superclass, "a constructor"))
	}
	protoParent := o.Get(c, keyPrototype, superclass)
	if !protoParent.IsObject() && !protoParent.IsNull() {
		c.ThrowTypeError(NotA("the prototype property of "+subject, protoParent, "an object or null"))
	}
	return ClassParents{Proto: ObjectOf(protoParent), Constructor: o}
}

// DerivedDefaultConstructor is the default constructor of the derived class f, which passes its arguments on to the
// constructor of the parent class.
func DerivedDefaultConstructor(c *Agent, f *Function, args []value.Value, newTarget *Object) value.Value {
	saved := c.Enter(f.Realm, 1)
	parent := CheckSuperConstructor(c, GetSuperConstructor(c, f.Value()))
	result := Construct(c, parent, args, newTarget)
	InitializeInstanceElements(c, ObjectOf(result), f)
	c.Leave(saved, 1)
	return result
}

// ThrowClassConstructorCall throws TypeError for a call of the class constructor of the class name without new.
func ThrowClassConstructorCall(c *Agent, name string) {
	if name == "" {
		c.ThrowTypeError("a class constructor cannot be called without new")
	}
	c.ThrowTypeError("the class constructor " + QuoteName(name) + " cannot be called without new")
}

// DerivedConstructResult is the end of [[Construct]] of a derived constructor, which returns the object that the
// body returned, or else the this value that super() bound.
func DerivedConstructResult(c *Agent, result, this value.Value) value.Value {
	switch {
	case result.IsObject():
		return result
	case !result.IsUndefined():
		c.ThrowTypeError(NotA("the result of a derived constructor", result, "an object or undefined"))
	case this.IsUninitialized():
		c.ThrowReferenceError("the derived constructor did not call super")
	}
	return this
}
