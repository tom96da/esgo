// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// Iterator.zip, Iterator.zipKeyed and IteratorZip.

var (
	keyMode    = value.KeyFromGo("mode")
	keyPadding = value.KeyFromGo("padding")
)

const (
	zipShortest = "shortest"
	zipLongest  = "longest"
	zipStrict   = "strict"
)

type zipSteps struct {
	iters         []*es.IteratorRecord
	mode          string
	padding       []value.Value
	finishResults func(c *es.Agent, results []value.Value) value.Value
}

// zipOptions returns the iterables and the options of a zip, whose padding is undefined or an object.
func zipOptions(c *es.Agent, args []value.Value, name string) (*es.Object, string, value.Value) {
	iterables := requireObject(c, es.Argument(args, 0), "the argument of "+name)
	options := es.GetOptionsObject(c, es.Argument(args, 1))
	mode := es.GetStringOption(c, options, keyMode, zipShortest, zipLongest, zipStrict)
	padding := value.Undefined()
	if mode == zipLongest {
		padding = options.Get(c, keyPadding, options.Value())
		if !padding.IsUndefined() {
			requireObject(c, padding, "the padding of "+name)
		}
	}
	return iterables, mode, padding
}

func (iteratorConstructor) zip(c *es.Agent, args []value.Value) value.Value {
	iterables, mode, paddingOption := zipOptions(c, args, "Iterator.zip")
	steps := &zipSteps{mode: mode, finishResults: func(c *es.Agent, results []value.Value) value.Value {
		return es.CreateArrayFromList(c, results).Value()
	}}
	inputIter := es.GetIterator(c, iterables.Value(), es.IteratorSync, "")
	open := []*es.IteratorRecord{inputIter}
	thrown := c.Catch(func() {
		for {
			c.Safepoint()
			next, ok := es.IteratorStepValue(c, inputIter)
			if !ok {
				break
			}
			open = append(open, es.GetIteratorFlattenable(c, next, es.RejectPrimitives))
		}
		if mode == zipLongest {
			steps.padding = paddingFromIterable(c, paddingOption, len(open)-1)
		}
	})
	if thrown != nil {
		es.IteratorCloseAll(c, open, thrown)
	}
	return createIteratorZip(c, steps, open[1:])
}

// paddingFromIterable returns count values of an iterable, with undefined for those that it lacks.
func paddingFromIterable(c *es.Agent, iterable value.Value, count int) []value.Value {
	padding := make([]value.Value, count)
	for i := range padding {
		padding[i] = value.Undefined()
	}
	if iterable.IsUndefined() {
		return padding
	}
	rec := es.GetIterator(c, iterable, es.IteratorSync, "")
	for i := range padding {
		c.Safepoint()
		next, ok := es.IteratorStepValue(c, rec)
		if !ok {
			return padding
		}
		padding[i] = next
	}
	es.IteratorClose(c, rec)
	return padding
}

func (iteratorConstructor) zipKeyed(c *es.Agent, args []value.Value) value.Value {
	iterables, mode, paddingOption := zipOptions(c, args, "Iterator.zipKeyed")
	var keys []value.Key
	steps := &zipSteps{mode: mode, finishResults: func(c *es.Agent, results []value.Value) value.Value {
		obj := es.NewObject(c, nil)
		for i, k := range keys {
			es.CreateDataPropertyOrThrow(c, obj, k, results[i])
		}
		return obj.Value()
	}}
	var open []*es.IteratorRecord
	allKeys := iterables.OwnPropertyKeys(c)
	thrown := c.Catch(func() {
		for _, k := range allKeys {
			c.Safepoint()
			if desc, ok := iterables.GetOwnProperty(c, k); !ok || desc.Attrs&es.AttrEnumerable == 0 {
				continue
			}
			v := iterables.Get(c, k, iterables.Value())
			if v.IsUndefined() {
				continue
			}
			keys = append(keys, k)
			open = append(open, es.GetIteratorFlattenable(c, v, es.RejectPrimitives))
		}
		if mode == zipLongest {
			steps.padding = paddingFromObject(c, paddingOption, keys)
		}
	})
	if thrown != nil {
		es.IteratorCloseAll(c, open, thrown)
	}
	return createIteratorZip(c, steps, open)
}

// paddingFromObject returns the values of the keys in an object, with undefined for all when there is no object.
func paddingFromObject(c *es.Agent, source value.Value, keys []value.Key) []value.Value {
	padding := make([]value.Value, len(keys))
	for i, k := range keys {
		c.Safepoint()
		if source.IsUndefined() {
			padding[i] = value.Undefined()
		} else {
			padding[i] = es.ObjectOf(source).Get(c, k, source)
		}
	}
	return padding
}

// createIteratorZip is IteratorZip.
func createIteratorZip(c *es.Agent, steps *zipSteps, iters []*es.IteratorRecord) value.Value {
	steps.iters = iters
	return createIteratorHelper(c, steps, iters...)
}

func (s *zipSteps) next(c *es.Agent, helper *iteratorHelper) (value.Value, bool) {
	if len(s.iters) == 0 {
		return value.Undefined(), false
	}
	var results []value.Value
	thrown := c.Catch(func() { results = s.stepAll(c) })
	if thrown != nil || results == nil {
		es.IteratorCloseAll(c, helper.open, thrown)
		return value.Undefined(), false
	}
	return s.finishResults(c, results), true
}

// stepAll returns a value of each iterator, and nil when the zip has ended.
func (s *zipSteps) stepAll(c *es.Agent) []value.Value {
	results, ended := make([]value.Value, len(s.iters)), 0
	for i, iter := range s.iters {
		c.Safepoint()
		if !iter.Done {
			v, ok := es.IteratorStepValue(c, iter)
			if ok {
				results[i] = v
				continue
			}
			if s.mode == zipStrict {
				s.requireAllDone(c, i)
			}
			if s.mode != zipLongest {
				return nil
			}
		}
		results[i] = s.padding[i]
		ended++
	}
	if ended == len(s.iters) {
		return nil
	}
	return results
}

// requireAllDone throws TypeError unless the iterator at i, which is done, is the first one and all others are done.
func (s *zipSteps) requireAllDone(c *es.Agent, i int) {
	allDone := i == 0
	for _, iter := range s.iters[1:] {
		if !allDone {
			break
		}
		c.Safepoint()
		allDone = es.IteratorStep(c, iter) == nil
	}
	if !allDone {
		c.ThrowTypeError("the iterators of a strict zip do not all have the same number of values")
	}
}
