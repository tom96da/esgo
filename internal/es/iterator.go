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
func GetIteratorDirect(a *Agent, obj *Object) *IteratorRecord {
	return &IteratorRecord{Iterator: obj, NextMethod: obj.Get(a, keyNext, obj.Value())}
}

// GetIteratorFromMethod calls method on obj and checks that it returns an object.
func GetIteratorFromMethod(a *Agent, obj, method value.Value) *IteratorRecord {
	result := Call(a, method, obj)
	iterator := ObjectOf(result)
	if iterator == nil {
		a.ThrowTypeError(NotA("the iterator", result, "an object"))
	}
	return GetIteratorDirect(a, iterator)
}

// GetIterator returns the iterator of obj, an async one made from a sync one if obj has no async iterator. A message
// names obj by its source name, or by its role when the source gives it none.
func GetIterator(a *Agent, obj value.Value, kind IteratorKind, name, role string) *IteratorRecord {
	if obj.IsNullish() {
		// Throws where GetMethod would throw, with the message of a value that is not iterable.
		throwNotIterable(a, obj, kind, NameOr(name, role))
	}
	if kind == IteratorAsync {
		method := GetMethod(a, obj, value.AtomKey(value.SymbolAsyncIterator.Symbol()), name, role, nil)
		if !method.IsUndefined() {
			return GetIteratorFromMethod(a, obj, method)
		}
	}
	method := GetMethod(a, obj, keyIterator, name, role, nil)
	switch {
	case method.IsUndefined():
		throwNotIterable(a, obj, kind, NameOr(name, role))
	case kind == IteratorAsync:
		return CreateAsyncFromSyncIterator(a, GetIteratorFromMethod(a, obj, method))
	}
	return GetIteratorFromMethod(a, obj, method)
}

func throwNotIterable(a *Agent, obj value.Value, kind IteratorKind, subject string) {
	if kind == IteratorAsync {
		a.ThrowTypeError(NotA(subject, obj, "async iterable"))
	}
	a.ThrowTypeError(NotA(subject, obj, "iterable"))
}

type PrimitiveHandling uint8

const (
	IterateStringPrimitives PrimitiveHandling = iota
	RejectPrimitives
)

// GetIteratorFlattenable returns the iterator of obj, or obj itself as an iterator when it has no iterator method. A
// message names obj by role, or as the property key of what role names when key is not nil.
func GetIteratorFlattenable(
	a *Agent, obj value.Value, primitiveHandling PrimitiveHandling, role string, key *value.Key,
) *IteratorRecord {
	if !obj.IsObject() && (primitiveHandling == RejectPrimitives || !obj.IsString()) {
		a.ThrowTypeError(NotA(propertyOr(key, role), obj, "an iterator or iterable"))
	}
	method := GetMethod(a, obj, keyIterator, "", role, key)
	if method.IsUndefined() && obj.IsObject() {
		return GetIteratorDirect(a, ObjectOf(obj))
	}
	if method.IsUndefined() {
		a.ThrowTypeError(NotA(propertyOr(key, role), obj, "an iterator or iterable"))
	}
	return GetIteratorFromMethod(a, obj, method)
}

// IteratorNext calls the next method, with v as its argument unless v is nil, and checks that it returns an object.
func IteratorNext(a *Agent, rec *IteratorRecord, v *value.Value) *Object {
	var result value.Value
	if v == nil {
		result = Call(a, rec.NextMethod, rec.Iterator.Value())
	} else {
		result = Call(a, rec.NextMethod, rec.Iterator.Value(), *v)
	}
	return CheckIteratorResult(a, result)
}

// CheckIteratorResult returns the result of the next method of an iterator as an object, and throws TypeError if
// it is not one.
func CheckIteratorResult(a *Agent, result value.Value) *Object {
	o := ObjectOf(result)
	if o == nil {
		a.ThrowTypeError(NotA("the iterator result", result, "an object"))
	}
	return o
}

// IteratorComplete reads the done property of an iterator result as a boolean.
func IteratorComplete(a *Agent, result *Object) bool {
	return ToBoolean(result.Get(a, keyDone, result.Value()))
}

// IteratorValue reads the value property of an iterator result.
func IteratorValue(a *Agent, result *Object) value.Value {
	return result.Get(a, keyValue, result.Value())
}

// IteratorStep returns the next result, and nil when the iterator is done. A throw marks the record done.
func IteratorStep(a *Agent, rec *IteratorRecord) *Object {
	rec.Done = true // Avoids a defer to set it after a throw.
	result := IteratorNext(a, rec, nil)
	if IteratorComplete(a, result) {
		return nil
	}
	rec.Done = false
	return result
}

// IteratorStepValue returns the next value, and false when the iterator is done. A throw marks the record done.
func IteratorStepValue(a *Agent, rec *IteratorRecord) (value.Value, bool) {
	result := IteratorStep(a, rec)
	if result == nil {
		return value.Undefined(), false
	}
	rec.Done = true // Avoids a defer to set it after a throw.
	v := IteratorValue(a, result)
	rec.Done = false
	return v, true
}

// IteratorClose is IteratorClose for a normal completion, whose errors propagate.
func IteratorClose(a *Agent, rec *IteratorRecord) {
	iterator := rec.Iterator.Value()
	ret := GetMethod(a, iterator, keyReturn, "", "", nil)
	if ret.IsUndefined() {
		return
	}
	CheckReturnResult(a, Call(a, ret, iterator))
}

// CheckReturnResult throws TypeError if the result of the return method of an iterator is not an object.
func CheckReturnResult(a *Agent, result value.Value) {
	if !result.IsObject() {
		a.ThrowTypeError(NotA("the result of the return method of an iterator", result, "an object"))
	}
}

// ThrowNoThrowMethod throws TypeError for an iterator that has no throw method to receive a throw.
func ThrowNoThrowMethod(a *Agent) {
	a.ThrowTypeError("the iterator has no throw method")
}

// IteratorCloseOnThrow is IteratorClose for a throw completion, which the caller throws again, so the errors of
// closing are dropped.
func IteratorCloseOnThrow(a *Agent, rec *IteratorRecord) {
	a.Catch(func() {
		iterator := rec.Iterator.Value()
		if ret := GetMethod(a, iterator, keyReturn, "", "", nil); !ret.IsUndefined() {
			Call(a, ret, iterator)
		}
	})
}

// IteratorCloseAll closes the iterators that are not done yet, from the last to the first, and then throws thrown again
// unless it is nil.
func IteratorCloseAll(a *Agent, iterators []*IteratorRecord, thrown *Throw) {
	for _, rec := range slices.Backward(iterators) {
		switch {
		case rec.Done:
		case thrown != nil:
			IteratorCloseOnThrow(a, rec)
		default:
			thrown = a.Catch(func() { IteratorClose(a, rec) })
		}
	}
	if thrown != nil {
		a.Throw(thrown.Value)
	}
}

// IfAbruptCloseIterator is IfAbruptCloseIterator for what steps throw, unless it is the iterator that throws.
func IfAbruptCloseIterator(a *Agent, rec *IteratorRecord, steps func()) {
	if thrown := a.Catch(steps); thrown != nil {
		IteratorCloseAll(a, []*IteratorRecord{rec}, thrown)
	}
}

// EachIteratorValue calls visit with each value that is left and its number, counted from 0. It closes the iterator
// when visit throws or returns false, and returns true in the second case.
func EachIteratorValue(a *Agent, rec *IteratorRecord, visit func(v value.Value, counter float64) bool) bool {
	stopped := false
	IfAbruptCloseIterator(a, rec, func() { // Avoids a Catch for each value.
		for counter := float64(0); !stopped; counter++ {
			a.Safepoint()
			v, ok := IteratorStepValue(a, rec)
			if !ok {
				return
			}
			stopped = !visit(v, counter)
		}
	})
	if stopped {
		IteratorClose(a, rec)
	}
	return stopped
}

// CreateIteratorResultObject returns a new object whose value and done properties hold v and done.
func CreateIteratorResultObject(a *Agent, v value.Value, done bool) *Object {
	o := OrdinaryObjectCreate(a, a.realm.Intrinsic(ObjectPrototype))
	o.store(keyValue, DataDescriptor(v, AttrDefault), false)
	o.store(keyDone, DataDescriptor(value.Bool(done), AttrDefault), false)
	return o
}

// IteratorToList returns the remaining values.
func IteratorToList(a *Agent, rec *IteratorRecord) []value.Value {
	var list []value.Value
	for {
		v, ok := IteratorStepValue(a, rec)
		if !ok {
			return list
		}
		list = append(list, v)
	}
}
