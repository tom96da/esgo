// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import (
	"slices"

	"github.com/tom96da/esgo/internal/value"
)

//nolint:gochecknoglobals // keys that the iterator protocol uses, interned once for the process
var (
	keyNext   = value.KeyFromGo("next")
	keyDone   = value.KeyFromGo("done")
	keyValue  = value.KeyFromGo("value")
	keyReturn = value.KeyFromGo("return")
	keyThrow  = value.KeyFromGo("throw")
)

// IteratorRecord steps an iterator through the next method read when the record was made.
type IteratorRecord struct {
	Iterator   *Object
	NextMethod value.Value
	Done       bool
}

// IteratorKind is the kind of GetIterator.
type IteratorKind uint8

const (
	IteratorSync IteratorKind = iota
	IteratorAsync
)

// The operations on iterator objects, in the order of their section (7.4).

// GetIteratorDirect returns the record of an object that is an iterator.
func GetIteratorDirect(c *Agent, obj *Object) *IteratorRecord {
	return &IteratorRecord{Iterator: obj, NextMethod: obj.Get(c, keyNext, obj.Value())}
}

// GetIteratorFromMethod calls method on obj and checks that it returns an object.
func GetIteratorFromMethod(c *Agent, obj, method value.Value) *IteratorRecord {
	result := Call(c, method, obj)
	iterator := ObjectOf(result)
	if iterator == nil {
		c.ThrowTypeError(NotA("the iterator", result, "an object"))
	}
	return GetIteratorDirect(c, iterator)
}

// GetIterator returns the iterator of obj, an async one made from a sync one if obj has no async iterator. The source
// names obj name unless it is empty.
func GetIterator(c *Agent, obj value.Value, kind IteratorKind, name string) *IteratorRecord {
	if obj.IsNullish() {
		// Throws where GetMethod would throw, with the message of a value that is not iterable.
		throwNotIterable(c, obj, kind, name)
	}
	if kind == IteratorAsync {
		if method := GetMethod(c, obj, value.AtomKey(value.SymbolAsyncIterator.Symbol())); !method.IsUndefined() {
			return GetIteratorFromMethod(c, obj, method)
		}
	}
	method := GetMethod(c, obj, keyIterator)
	switch {
	case method.IsUndefined():
		throwNotIterable(c, obj, kind, name)
	case kind == IteratorAsync:
		return CreateAsyncFromSyncIterator(c, GetIteratorFromMethod(c, obj, method))
	}
	return GetIteratorFromMethod(c, obj, method)
}

func throwNotIterable(c *Agent, obj value.Value, kind IteratorKind, name string) {
	if kind == IteratorAsync {
		c.ThrowTypeError(NotA(NameOr(name, ""), obj, "async iterable"))
	}
	c.ThrowTypeError(NotA(NameOr(name, ""), obj, "iterable"))
}

type PrimitiveHandling uint8

const (
	IterateStringPrimitives PrimitiveHandling = iota
	RejectPrimitives
)

// GetIteratorFlattenable returns the iterator of obj, or obj itself as an iterator when it has no iterator method.
func GetIteratorFlattenable(c *Agent, obj value.Value, primitiveHandling PrimitiveHandling) *IteratorRecord {
	if !obj.IsObject() && (primitiveHandling == RejectPrimitives || !obj.IsString()) {
		c.ThrowTypeError(NotA("", obj, "an iterator or iterable"))
	}
	method := GetMethod(c, obj, keyIterator)
	if method.IsUndefined() && obj.IsObject() {
		return GetIteratorDirect(c, ObjectOf(obj))
	}
	if method.IsUndefined() {
		c.ThrowTypeError(NotA("", obj, "an iterator or iterable"))
	}
	return GetIteratorFromMethod(c, obj, method)
}

// IteratorNext calls the next method, with v as its argument unless v is nil, and checks that it returns an object.
func IteratorNext(c *Agent, rec *IteratorRecord, v *value.Value) *Object {
	var result value.Value
	if v == nil {
		result = Call(c, rec.NextMethod, rec.Iterator.Value())
	} else {
		result = Call(c, rec.NextMethod, rec.Iterator.Value(), *v)
	}
	return CheckIteratorResult(c, result)
}

// CheckIteratorResult returns the result of the next method of an iterator as an object, and throws TypeError if
// it is not one.
func CheckIteratorResult(c *Agent, result value.Value) *Object {
	o := ObjectOf(result)
	if o == nil {
		c.ThrowTypeError(NotA("the iterator result", result, "an object"))
	}
	return o
}

// IteratorComplete reads the done property of an iterator result as a boolean.
func IteratorComplete(c *Agent, result *Object) bool {
	return ToBoolean(result.Get(c, keyDone, result.Value()))
}

// IteratorValue reads the value property of an iterator result.
func IteratorValue(c *Agent, result *Object) value.Value {
	return result.Get(c, keyValue, result.Value())
}

// IteratorStep returns the next result, and nil when the iterator is done. A throw marks the record done.
func IteratorStep(c *Agent, rec *IteratorRecord) *Object {
	rec.Done = true // Avoids a defer to set it after a throw.
	result := IteratorNext(c, rec, nil)
	if IteratorComplete(c, result) {
		return nil
	}
	rec.Done = false
	return result
}

// IteratorStepValue returns the next value, and false when the iterator is done. A throw marks the record done.
func IteratorStepValue(c *Agent, rec *IteratorRecord) (value.Value, bool) {
	result := IteratorStep(c, rec)
	if result == nil {
		return value.Undefined(), false
	}
	rec.Done = true // Avoids a defer to set it after a throw.
	v := IteratorValue(c, result)
	rec.Done = false
	return v, true
}

// IteratorClose is IteratorClose for a normal completion, whose errors propagate.
func IteratorClose(c *Agent, rec *IteratorRecord) {
	iterator := rec.Iterator.Value()
	ret := GetMethod(c, iterator, keyReturn)
	if ret.IsUndefined() {
		return
	}
	CheckReturnResult(c, Call(c, ret, iterator))
}

// CheckReturnResult throws TypeError if the result of the return method of an iterator is not an object.
func CheckReturnResult(c *Agent, result value.Value) {
	if !result.IsObject() {
		c.ThrowTypeError(NotA("the result of the return method of an iterator", result, "an object"))
	}
}

// ThrowNoThrowMethod throws TypeError for an iterator that has no throw method to receive a throw.
func ThrowNoThrowMethod(c *Agent) {
	c.ThrowTypeError("the iterator has no throw method")
}

// IteratorCloseOnThrow is IteratorClose for a throw completion, which the caller throws again, so the errors of
// closing are dropped.
func IteratorCloseOnThrow(c *Agent, rec *IteratorRecord) {
	c.Catch(func() {
		iterator := rec.Iterator.Value()
		if ret := GetMethod(c, iterator, keyReturn); !ret.IsUndefined() {
			Call(c, ret, iterator)
		}
	})
}

// IteratorCloseAll closes the iterators that are not done yet, from the last to the first, and then throws thrown again
// unless it is nil.
func IteratorCloseAll(c *Agent, iterators []*IteratorRecord, thrown *Throw) {
	for _, rec := range slices.Backward(iterators) {
		switch {
		case rec.Done:
		case thrown != nil:
			IteratorCloseOnThrow(c, rec)
		default:
			thrown = c.Catch(func() { IteratorClose(c, rec) })
		}
	}
	if thrown != nil {
		c.Throw(thrown.Value)
	}
}

// IfAbruptCloseIterator is IfAbruptCloseIterator for what steps throw, unless it is the iterator that throws.
func IfAbruptCloseIterator(c *Agent, rec *IteratorRecord, steps func()) {
	if thrown := c.Catch(steps); thrown != nil {
		IteratorCloseAll(c, []*IteratorRecord{rec}, thrown)
	}
}

// EachIteratorValue calls visit with each value that is left and its number, counted from 0. It closes the iterator
// when visit throws or returns false, and returns true in the second case.
func EachIteratorValue(c *Agent, rec *IteratorRecord, visit func(v value.Value, counter float64) bool) bool {
	stopped := false
	IfAbruptCloseIterator(c, rec, func() { // Avoids a Catch for each value.
		for counter := float64(0); !stopped; counter++ {
			c.Safepoint()
			v, ok := IteratorStepValue(c, rec)
			if !ok {
				return
			}
			stopped = !visit(v, counter)
		}
	})
	if stopped {
		IteratorClose(c, rec)
	}
	return stopped
}

// CreateIteratorResultObject returns a new object whose value and done properties hold v and done.
func CreateIteratorResultObject(c *Agent, v value.Value, done bool) *Object {
	o := NewObject(c, c.realm.Intrinsic(ObjectPrototype))
	o.store(keyValue, DataDescriptor(v, AttrDefault), false)
	o.store(keyDone, DataDescriptor(value.Bool(done), AttrDefault), false)
	return o
}

// IteratorToList returns the remaining values.
func IteratorToList(c *Agent, rec *IteratorRecord) []value.Value {
	var list []value.Value
	for {
		v, ok := IteratorStepValue(c, rec)
		if !ok {
			return list
		}
		list = append(list, v)
	}
}
