// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"math"
	"slices"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// Iterator Helper Objects (27.1.2), and the functions of Iterator that return them.

const iteratorHelperBrand = "Iterator Helper"

// iteratorHelper is the body of an Iterator Helper, which is a generator whose steps are Go.
type iteratorHelper struct {
	realm *es.Realm
	steps helperSteps
	// The iterators to close when the steps end early, the last one first, unless they are done. Before the first step
	// they are the [[UnderlyingIterators]].
	open []*es.IteratorRecord
}

type helperSteps interface {
	// The value is that of the next yield, and the report is false when the steps have ended.
	next(a *es.Agent, helper *iteratorHelper) (value.Value, bool)
}

// createIteratorHelper is CreateIteratorFromClosure for an Iterator Helper.
func createIteratorHelper(a *es.Agent, steps helperSteps, underlying ...*es.IteratorRecord) value.Value {
	body := &iteratorHelper{realm: a.Realm(), steps: steps, open: underlying}
	gen := es.NewGenerator(a, a.Realm().Intrinsic(es.IteratorHelperPrototype), body, false)
	gen.Brand = iteratorHelperBrand
	return gen.Value()
}

func (helper *iteratorHelper) Resume(a *es.Agent, t es.CompletionType, _ value.Value) (value.Value, bool) {
	saved := a.Enter(helper.realm, 1)
	result, done := value.Undefined(), true
	if t == es.CompletionReturn {
		es.IteratorCloseAll(a, helper.open, nil)
	} else if v, ok := helper.steps.next(a, helper); ok {
		result, done = es.CreateIteratorResultObject(a, v, false).Value(), false
	}
	a.Leave(saved, 1)
	return result, done
}

type iteratorHelperPrototype struct{ *es.Generator }

// asIteratorHelperPrototype returns the Iterator Helper in v, and false when v is none.
func asIteratorHelperPrototype(_ *es.Agent, v value.Value) (iteratorHelperPrototype, bool) {
	gen := es.GeneratorOf(v)
	return iteratorHelperPrototype{gen}, gen != nil && gen.Brand == iteratorHelperBrand
}

var iteratorHelperPrototypeBuiltin = es.BuiltinObject[iteratorHelperPrototype]{
	Name:      "%IteratorHelperPrototype%",
	Intrinsic: es.IteratorHelperPrototype,
	Proto:     es.IteratorPrototype,
	This:      asIteratorHelperPrototype,
	What:      "an Iterator Helper",
	Properties: []es.Property[iteratorHelperPrototype]{
		{Name: "next", Method: iteratorHelperPrototype.next},
		{Name: "return", Method: iteratorHelperPrototype.returnValue},
		{Symbol: value.SymbolToStringTag, Value: iteratorHelperBrand, Attrs: es.ConfigurableAttrs},
	},
}

func (recv iteratorHelperPrototype) next(a *es.Agent, _ []value.Value) value.Value {
	return es.GeneratorResume(a, recv.Value(), value.Undefined(), iteratorHelperBrand)
}

// returnValue is the return method.
func (recv iteratorHelperPrototype) returnValue(a *es.Agent, _ []value.Value) value.Value {
	gen := recv.Generator
	if helper, ok := gen.Body.(*iteratorHelper); ok && gen.State == es.GeneratorSuspendedStart {
		gen.State, gen.Body = es.GeneratorCompleted, nil
		es.IteratorCloseAll(a, helper.open, nil)
	}
	return es.GeneratorResumeAbrupt(a, gen.Value(), es.CompletionReturn, value.Undefined(), iteratorHelperBrand)
}

type concatSteps struct {
	iterables []iterableToOpen
	inner     *es.IteratorRecord // It is nil when the next iterable is to be opened.
}

type iterableToOpen struct{ openMethod, iterable value.Value }

func (iteratorConstructor) concat(a *es.Agent, args []value.Value) value.Value {
	iterables := make([]iterableToOpen, len(args))
	for i, item := range args {
		a.Safepoint()
		requireObject(a, item, "an element of the items of Iterator.concat")
		method := es.GetMethod(a, item, keyIterator, "", "an element of the items of Iterator.concat", nil)
		if method.IsUndefined() {
			a.ThrowTypeError(es.NotA("an element of the items of Iterator.concat", item, "iterable"))
		}
		iterables[i] = iterableToOpen{method, item}
	}
	return createIteratorHelper(a, &concatSteps{iterables: iterables})
}

func (s *concatSteps) next(a *es.Agent, helper *iteratorHelper) (value.Value, bool) {
	for {
		a.Safepoint()
		if s.inner == nil {
			if len(s.iterables) == 0 {
				return value.Undefined(), false
			}
			s.inner = es.GetIteratorFromMethod(a, s.iterables[0].iterable, s.iterables[0].openMethod)
			s.iterables = s.iterables[1:]
			helper.open = append(helper.open[:0], s.inner)
		}
		if v, ok := es.IteratorStepValue(a, s.inner); ok {
			return v, true
		}
		s.inner = nil
	}
}

type chunksSteps struct {
	iterated  *es.IteratorRecord
	chunkSize int
	capacity  int // Avoids growing the list of a chunk again after the first one.
}

func (iter *anyIterator) chunks(a *es.Agent, args []value.Value) value.Value {
	var size int
	es.IfAbruptCloseIterator(a, &iter.IteratorRecord, func() {
		size = requireSize(a, es.Argument(args, 0), "the chunk size of Iterator.prototype.chunks")
	})
	iter.readNextMethod(a)
	return createIteratorHelper(a, &chunksSteps{iterated: &iter.IteratorRecord, chunkSize: size}, &iter.IteratorRecord)
}

// requireSize returns v as the number of values in a chunk or a window. A message names it by role.
func requireSize(a *es.Agent, v value.Value, role string) int {
	if !isIntegralNumber(v) {
		a.ThrowTypeError(es.NotA(role, v, "an integer"))
	}
	if size := v.Float(); size < 1 || size > math.MaxUint32 {
		a.ThrowRangeError(role + " must be from 1 to 2^32 - 1")
	}
	return int(v.Float())
}

func (s *chunksSteps) next(a *es.Agent, _ *iteratorHelper) (value.Value, bool) {
	if s.iterated.Done {
		return value.Undefined(), false
	}
	buffer := make([]value.Value, 0, s.capacity)
	for len(buffer) < s.chunkSize {
		a.Safepoint()
		v, ok := es.IteratorStepValue(a, s.iterated)
		if !ok {
			break
		}
		buffer = append(buffer, v)
	}
	if len(buffer) == 0 {
		return value.Undefined(), false
	}
	s.capacity = len(buffer)
	return es.CreateArrayFromList(a, buffer).Value(), true
}

type dropSteps struct {
	iterated  *es.IteratorRecord
	remaining float64
}

func (iter *anyIterator) drop(a *es.Agent, args []value.Value) value.Value {
	limit := iter.readLimit(a, args, "the limit of Iterator.prototype.drop")
	return createIteratorHelper(a, &dropSteps{&iter.IteratorRecord, limit}, &iter.IteratorRecord)
}

// readLimit returns the first argument as the number of values to take or drop, and reads the next method after it.
func (iter *anyIterator) readLimit(a *es.Agent, args []value.Value, role string) float64 {
	var limit float64
	es.IfAbruptCloseIterator(a, &iter.IteratorRecord, func() {
		limit = es.ToNumber(a, es.Argument(args, 0))
		if !math.IsNaN(limit) {
			limit = math.Trunc(limit)
		}
		if math.IsNaN(limit) || limit < 0 || limit > value.MaxSafeInteger && !math.IsInf(limit, 1) {
			a.ThrowRangeError(role + " must be Infinity or an integer from 0 to 2^53 - 1")
		}
	})
	iter.readNextMethod(a)
	return limit
}

func (s *dropSteps) next(a *es.Agent, _ *iteratorHelper) (value.Value, bool) {
	for ; s.remaining > 0; s.remaining-- {
		a.Safepoint()
		if es.IteratorStep(a, s.iterated) == nil {
			return value.Undefined(), false
		}
	}
	return es.IteratorStepValue(a, s.iterated)
}

type filterSteps struct {
	iterated  *es.IteratorRecord
	predicate value.Value
	counter   float64
}

func (iter *anyIterator) filter(a *es.Agent, args []value.Value) value.Value {
	predicate := iter.readCallback(a, args, "the predicate of Iterator.prototype.filter")
	steps := &filterSteps{iterated: &iter.IteratorRecord, predicate: predicate}
	return createIteratorHelper(a, steps, &iter.IteratorRecord)
}

func (s *filterSteps) next(a *es.Agent, _ *iteratorHelper) (value.Value, bool) {
	var result value.Value
	ok := true
	es.IfAbruptCloseIterator(a, s.iterated, func() {
		for selected := false; ok && !selected; s.counter++ {
			a.Safepoint()
			if result, ok = es.IteratorStepValue(a, s.iterated); ok {
				selected = es.ToBoolean(es.Call(a, s.predicate, value.Undefined(), result, value.Number(s.counter)))
			}
		}
	})
	return result, ok
}

type flatMapSteps struct {
	iterated *es.IteratorRecord
	mapper   value.Value
	counter  float64
	inner    *es.IteratorRecord // It is nil when the next value is to be mapped.
}

func (iter *anyIterator) flatMap(a *es.Agent, args []value.Value) value.Value {
	mapper := iter.readCallback(a, args, "the mapper of Iterator.prototype.flatMap")
	steps := &flatMapSteps{iterated: &iter.IteratorRecord, mapper: mapper}
	return createIteratorHelper(a, steps, &iter.IteratorRecord)
}

func (s *flatMapSteps) next(a *es.Agent, helper *iteratorHelper) (value.Value, bool) {
	var result value.Value
	ok := false
	es.IfAbruptCloseIterator(a, s.iterated, func() {
		for !ok {
			a.Safepoint()
			if s.inner == nil {
				outer, more := es.IteratorStepValue(a, s.iterated)
				if !more {
					return
				}
				mapped := es.Call(a, s.mapper, value.Undefined(), outer, value.Number(s.counter))
				s.counter++
				s.inner = es.GetIteratorFlattenable(a, mapped, es.RejectPrimitives,
					"the result of the mapper of Iterator.prototype.flatMap", nil)
				helper.open = append(helper.open[:1], s.inner)
			}
			if result, ok = es.IteratorStepValue(a, s.inner); !ok {
				s.inner = nil
			}
		}
	})
	return result, ok
}

type mapSteps struct {
	iterated *es.IteratorRecord
	mapper   value.Value
	counter  float64
}

// mapValues is the map method.
func (iter *anyIterator) mapValues(a *es.Agent, args []value.Value) value.Value {
	mapper := iter.readCallback(a, args, "the mapper of Iterator.prototype.map")
	steps := &mapSteps{iterated: &iter.IteratorRecord, mapper: mapper}
	return createIteratorHelper(a, steps, &iter.IteratorRecord)
}

func (s *mapSteps) next(a *es.Agent, _ *iteratorHelper) (value.Value, bool) {
	v, ok := es.IteratorStepValue(a, s.iterated)
	if !ok {
		return v, false
	}
	var mapped value.Value
	es.IfAbruptCloseIterator(a, s.iterated, func() {
		mapped = es.Call(a, s.mapper, value.Undefined(), v, value.Number(s.counter))
	})
	s.counter++
	return mapped, true
}

type takeSteps struct {
	iterated  *es.IteratorRecord
	remaining float64
}

func (iter *anyIterator) take(a *es.Agent, args []value.Value) value.Value {
	limit := iter.readLimit(a, args, "the limit of Iterator.prototype.take")
	return createIteratorHelper(a, &takeSteps{&iter.IteratorRecord, limit}, &iter.IteratorRecord)
}

func (s *takeSteps) next(a *es.Agent, _ *iteratorHelper) (value.Value, bool) {
	if s.remaining == 0 {
		es.IteratorClose(a, s.iterated)
		return value.Undefined(), false
	}
	s.remaining--
	return es.IteratorStepValue(a, s.iterated)
}

type windowsSteps struct {
	iterated     *es.IteratorRecord
	windowSize   int
	allowPartial bool
	buffer       []value.Value
}

func (iter *anyIterator) windows(a *es.Agent, args []value.Value) value.Value {
	steps := &windowsSteps{iterated: &iter.IteratorRecord}
	es.IfAbruptCloseIterator(a, &iter.IteratorRecord, func() {
		steps.windowSize = requireSize(a, es.Argument(args, 0), "the window size of Iterator.prototype.windows")
		undersized := es.Argument(args, 1)
		if undersized.IsUndefined() {
			return
		}
		text := ""
		if undersized.IsString() {
			text = undersized.Str().ToGo()
		}
		steps.allowPartial = text == "allow-partial"
		if !steps.allowPartial && text != "only-full" {
			a.ThrowTypeError("the undersized of Iterator.prototype.windows must be only-full or allow-partial")
		}
	})
	iter.readNextMethod(a)
	return createIteratorHelper(a, steps, &iter.IteratorRecord)
}

func (s *windowsSteps) next(a *es.Agent, _ *iteratorHelper) (value.Value, bool) {
	if s.iterated.Done {
		return value.Undefined(), false
	}
	for {
		a.Safepoint()
		next, ok := es.IteratorStepValue(a, s.iterated)
		if !ok {
			if !s.allowPartial || len(s.buffer) == 0 || len(s.buffer) == s.windowSize {
				return value.Undefined(), false
			}
			return s.window(a), true
		}
		if len(s.buffer) == s.windowSize {
			copy(s.buffer, s.buffer[1:])
			s.buffer = s.buffer[:s.windowSize-1]
		}
		s.buffer = append(s.buffer, next)
		if len(s.buffer) == s.windowSize {
			return s.window(a), true
		}
	}
}

func (s *windowsSteps) window(a *es.Agent) value.Value {
	return es.CreateArrayFromList(a, slices.Clone(s.buffer)).Value()
}
