// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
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
	next(c *es.Agent, helper *iteratorHelper) (value.Value, bool)
}

// createIteratorHelper is CreateIteratorFromClosure for an Iterator Helper.
func createIteratorHelper(c *es.Agent, steps helperSteps, underlying ...*es.IteratorRecord) value.Value {
	body := &iteratorHelper{realm: c.Realm(), steps: steps, open: underlying}
	gen := es.NewGenerator(c, c.Realm().Intrinsic(es.IteratorHelperPrototype), body, false)
	gen.Brand = iteratorHelperBrand
	return gen.Value()
}

func (helper *iteratorHelper) Resume(c *es.Agent, t es.CompletionType, _ value.Value) (value.Value, bool) {
	saved := c.Enter(helper.realm, 1)
	result, done := value.Undefined(), true
	if t == es.CompletionReturn {
		es.IteratorCloseAll(c, helper.open, nil)
	} else if v, ok := helper.steps.next(c, helper); ok {
		result, done = es.CreateIteratorResultObject(c, v, false).Value(), false
	}
	c.Leave(saved, 1)
	return result, done
}

type iteratorHelperObject struct{ *es.Generator }

// asIteratorHelperObject returns the Iterator Helper in v, and false when v is none.
func asIteratorHelperObject(_ *es.Agent, v value.Value) (iteratorHelperObject, bool) {
	gen := es.GeneratorOf(v)
	return iteratorHelperObject{gen}, gen != nil && gen.Brand == iteratorHelperBrand
}

var iteratorHelperPrototypeBuiltin = es.BuiltinObject[iteratorHelperObject]{
	Name:      "%IteratorHelperPrototype%",
	Intrinsic: es.IteratorHelperPrototype,
	Proto:     es.IteratorPrototype,
	This:      asIteratorHelperObject,
	What:      "an Iterator Helper",
	Properties: []es.Property[iteratorHelperObject]{
		{Name: "next", Method: iteratorHelperObject.next},
		{Name: "return", Method: iteratorHelperObject.returnValue},
		{Symbol: value.SymbolToStringTag, Value: iteratorHelperBrand, Attrs: es.ConfigurableOnly},
	},
}

func (recv iteratorHelperObject) next(c *es.Agent, _ []value.Value) value.Value {
	return es.GeneratorResume(c, recv.Value(), value.Undefined(), iteratorHelperBrand)
}

// returnValue is the return method.
func (recv iteratorHelperObject) returnValue(c *es.Agent, _ []value.Value) value.Value {
	gen := recv.Generator
	if helper, ok := gen.Body.(*iteratorHelper); ok && gen.State == es.GeneratorSuspendedStart {
		gen.State, gen.Body = es.GeneratorCompleted, nil
		es.IteratorCloseAll(c, helper.open, nil)
	}
	return es.GeneratorResumeAbrupt(c, gen.Value(), es.CompletionReturn, value.Undefined(), iteratorHelperBrand)
}

type concatSteps struct {
	iterables []iterableToOpen
	inner     *es.IteratorRecord // It is nil when the next iterable is to be opened.
}

type iterableToOpen struct{ openMethod, iterable value.Value }

func (iteratorConstructor) concat(c *es.Agent, args []value.Value) value.Value {
	iterables := make([]iterableToOpen, len(args))
	for i, item := range args {
		c.Safepoint()
		requireObject(c, item, "the argument of Iterator.concat")
		method := es.GetMethod(c, item, keyIterator)
		if method.IsUndefined() {
			c.ThrowTypeError(es.NotA("the argument of Iterator.concat", item, "iterable"))
		}
		iterables[i] = iterableToOpen{method, item}
	}
	return createIteratorHelper(c, &concatSteps{iterables: iterables})
}

func (s *concatSteps) next(c *es.Agent, helper *iteratorHelper) (value.Value, bool) {
	for {
		c.Safepoint()
		if s.inner == nil {
			if len(s.iterables) == 0 {
				return value.Undefined(), false
			}
			s.inner = es.GetIteratorFromMethod(c, s.iterables[0].iterable, s.iterables[0].openMethod)
			s.iterables = s.iterables[1:]
			helper.open = append(helper.open[:0], s.inner)
		}
		if v, ok := es.IteratorStepValue(c, s.inner); ok {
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

func (iter *anyIterator) chunks(c *es.Agent, args []value.Value) value.Value {
	var size int
	es.IfAbruptCloseIterator(c, &iter.IteratorRecord, func() {
		size = requireSize(c, es.Argument(args, 0), "the size of a chunk")
	})
	iter.readNextMethod(c)
	return createIteratorHelper(c, &chunksSteps{iterated: &iter.IteratorRecord, chunkSize: size}, &iter.IteratorRecord)
}

func (s *chunksSteps) next(c *es.Agent, _ *iteratorHelper) (value.Value, bool) {
	if s.iterated.Done {
		return value.Undefined(), false
	}
	buffer := make([]value.Value, 0, s.capacity)
	for len(buffer) < s.chunkSize {
		c.Safepoint()
		v, ok := es.IteratorStepValue(c, s.iterated)
		if !ok {
			break
		}
		buffer = append(buffer, v)
	}
	if len(buffer) == 0 {
		return value.Undefined(), false
	}
	s.capacity = len(buffer)
	return es.CreateArrayFromList(c, buffer).Value(), true
}

type dropSteps struct {
	iterated  *es.IteratorRecord
	remaining float64
}

func (iter *anyIterator) drop(c *es.Agent, args []value.Value) value.Value {
	limit := iter.readLimit(c, args)
	return createIteratorHelper(c, &dropSteps{&iter.IteratorRecord, limit}, &iter.IteratorRecord)
}

func (s *dropSteps) next(c *es.Agent, _ *iteratorHelper) (value.Value, bool) {
	for ; s.remaining > 0; s.remaining-- {
		c.Safepoint()
		if es.IteratorStep(c, s.iterated) == nil {
			return value.Undefined(), false
		}
	}
	return es.IteratorStepValue(c, s.iterated)
}

type filterSteps struct {
	iterated  *es.IteratorRecord
	predicate value.Value
	counter   float64
}

func (iter *anyIterator) filter(c *es.Agent, args []value.Value) value.Value {
	predicate := iter.readCallback(c, args, "the callback of Iterator.prototype.filter")
	steps := &filterSteps{iterated: &iter.IteratorRecord, predicate: predicate}
	return createIteratorHelper(c, steps, &iter.IteratorRecord)
}

func (s *filterSteps) next(c *es.Agent, _ *iteratorHelper) (value.Value, bool) {
	var result value.Value
	ok := true
	es.IfAbruptCloseIterator(c, s.iterated, func() {
		for selected := false; ok && !selected; s.counter++ {
			c.Safepoint()
			if result, ok = es.IteratorStepValue(c, s.iterated); ok {
				selected = es.ToBoolean(es.Call(c, s.predicate, value.Undefined(), result, value.Number(s.counter)))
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

func (iter *anyIterator) flatMap(c *es.Agent, args []value.Value) value.Value {
	mapper := iter.readCallback(c, args, "the callback of Iterator.prototype.flatMap")
	steps := &flatMapSteps{iterated: &iter.IteratorRecord, mapper: mapper}
	return createIteratorHelper(c, steps, &iter.IteratorRecord)
}

func (s *flatMapSteps) next(c *es.Agent, helper *iteratorHelper) (value.Value, bool) {
	var result value.Value
	ok := false
	es.IfAbruptCloseIterator(c, s.iterated, func() {
		for !ok {
			c.Safepoint()
			if s.inner == nil {
				outer, more := es.IteratorStepValue(c, s.iterated)
				if !more {
					return
				}
				mapped := es.Call(c, s.mapper, value.Undefined(), outer, value.Number(s.counter))
				s.counter++
				s.inner = es.GetIteratorFlattenable(c, mapped, es.RejectPrimitives)
				helper.open = append(helper.open[:1], s.inner)
			}
			if result, ok = es.IteratorStepValue(c, s.inner); !ok {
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
func (iter *anyIterator) mapValues(c *es.Agent, args []value.Value) value.Value {
	mapper := iter.readCallback(c, args, "the callback of Iterator.prototype.map")
	steps := &mapSteps{iterated: &iter.IteratorRecord, mapper: mapper}
	return createIteratorHelper(c, steps, &iter.IteratorRecord)
}

func (s *mapSteps) next(c *es.Agent, _ *iteratorHelper) (value.Value, bool) {
	v, ok := es.IteratorStepValue(c, s.iterated)
	if !ok {
		return v, false
	}
	var mapped value.Value
	es.IfAbruptCloseIterator(c, s.iterated, func() {
		mapped = es.Call(c, s.mapper, value.Undefined(), v, value.Number(s.counter))
	})
	s.counter++
	return mapped, true
}

type takeSteps struct {
	iterated  *es.IteratorRecord
	remaining float64
}

func (iter *anyIterator) take(c *es.Agent, args []value.Value) value.Value {
	limit := iter.readLimit(c, args)
	return createIteratorHelper(c, &takeSteps{&iter.IteratorRecord, limit}, &iter.IteratorRecord)
}

func (s *takeSteps) next(c *es.Agent, _ *iteratorHelper) (value.Value, bool) {
	if s.remaining == 0 {
		es.IteratorClose(c, s.iterated)
		return value.Undefined(), false
	}
	s.remaining--
	return es.IteratorStepValue(c, s.iterated)
}

type windowsSteps struct {
	iterated     *es.IteratorRecord
	windowSize   int
	allowPartial bool
	buffer       []value.Value
}

func (iter *anyIterator) windows(c *es.Agent, args []value.Value) value.Value {
	steps := &windowsSteps{iterated: &iter.IteratorRecord}
	es.IfAbruptCloseIterator(c, &iter.IteratorRecord, func() {
		steps.windowSize = requireSize(c, es.Argument(args, 0), "the size of a window")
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
			c.ThrowTypeError("the second argument of Iterator.prototype.windows must be only-full or allow-partial")
		}
	})
	iter.readNextMethod(c)
	return createIteratorHelper(c, steps, &iter.IteratorRecord)
}

func (s *windowsSteps) next(c *es.Agent, _ *iteratorHelper) (value.Value, bool) {
	if s.iterated.Done {
		return value.Undefined(), false
	}
	for {
		c.Safepoint()
		next, ok := es.IteratorStepValue(c, s.iterated)
		if !ok {
			if !s.allowPartial || len(s.buffer) == 0 || len(s.buffer) == s.windowSize {
				return value.Undefined(), false
			}
			return s.window(c), true
		}
		if len(s.buffer) == s.windowSize {
			copy(s.buffer, s.buffer[1:])
			s.buffer = s.buffer[:s.windowSize-1]
		}
		s.buffer = append(s.buffer, next)
		if len(s.buffer) == s.windowSize {
			return s.window(c), true
		}
	}
}

func (s *windowsSteps) window(c *es.Agent) value.Value {
	return es.CreateArrayFromList(c, slices.Clone(s.buffer)).Value()
}
