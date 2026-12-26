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
	finishResults func(a *es.Agent, results []value.Value) value.Value
}

// zipOptions returns the iterables and the options of a zip, whose padding is undefined or an object.
func zipOptions(a *es.Agent, args []value.Value, name string) (*es.Object, string, value.Value) {
	iterables := es.ObjectOf(es.Argument(args, 0))
	if iterables == nil {
		requireObject(a, es.Argument(args, 0), "the iterables of "+name) // Avoids joining a role for a check that passes.
	}
	options := es.GetOptionsObject(a, es.Argument(args, 1), name)
	mode := es.GetStringOption(a, options, keyMode, []string{zipShortest, zipLongest, zipStrict}, name)
	padding := value.Undefined()
	if mode == zipLongest {
		padding = options.Get(a, keyPadding, options.Value())
		if !padding.IsUndefined() && !padding.IsObject() {
			requireObject(a, padding, "the padding option of "+name) // Avoids joining a role for a check that passes.
		}
	}
	return iterables, mode, padding
}

func (iteratorConstructor) zip(a *es.Agent, args []value.Value) value.Value {
	iterables, mode, paddingOption := zipOptions(a, args, "Iterator.zip")
	steps := &zipSteps{mode: mode, finishResults: func(a *es.Agent, results []value.Value) value.Value {
		return es.CreateArrayFromList(a, results).Value()
	}}
	inputIter := es.GetIterator(a, iterables.Value(), es.IteratorSync, "", "the iterables of Iterator.zip")
	open := []*es.IteratorRecord{inputIter}
	thrown := a.Catch(func() {
		for {
			a.Safepoint()
			next, ok := es.IteratorStepValue(a, inputIter)
			if !ok {
				break
			}
			iter := es.GetIteratorFlattenable(a, next, es.RejectPrimitives, "an element of the iterables of Iterator.zip", nil)
			open = append(open, iter)
		}
		if mode == zipLongest {
			steps.padding = paddingFromIterable(a, paddingOption, len(open)-1)
		}
	})
	if thrown != nil {
		es.IteratorCloseAll(a, open, thrown)
	}
	return createIteratorZip(a, steps, open[1:])
}

// paddingFromIterable returns count values of an iterable, with undefined for those that it lacks.
func paddingFromIterable(a *es.Agent, iterable value.Value, count int) []value.Value {
	padding := make([]value.Value, count)
	for i := range padding {
		padding[i] = value.Undefined()
	}
	if iterable.IsUndefined() {
		return padding
	}
	rec := es.GetIterator(a, iterable, es.IteratorSync, "", "the padding option of Iterator.zip")
	for i := range padding {
		a.Safepoint()
		next, ok := es.IteratorStepValue(a, rec)
		if !ok {
			return padding
		}
		padding[i] = next
	}
	es.IteratorClose(a, rec)
	return padding
}

func (iteratorConstructor) zipKeyed(a *es.Agent, args []value.Value) value.Value {
	iterables, mode, paddingOption := zipOptions(a, args, "Iterator.zipKeyed")
	var keys []value.Key
	steps := &zipSteps{mode: mode, finishResults: func(a *es.Agent, results []value.Value) value.Value {
		obj := es.NewObject(a, nil)
		for i, k := range keys {
			es.CreateDataPropertyOrThrow(a, obj, k, results[i])
		}
		return obj.Value()
	}}
	var open []*es.IteratorRecord
	allKeys := iterables.OwnPropertyKeys(a)
	thrown := a.Catch(func() {
		for _, k := range allKeys {
			a.Safepoint()
			if desc, ok := iterables.GetOwnProperty(a, k); !ok || desc.Attrs&es.AttrEnumerable == 0 {
				continue
			}
			v := iterables.Get(a, k, iterables.Value())
			if v.IsUndefined() {
				continue
			}
			keys = append(keys, k)
			iter := es.GetIteratorFlattenable(a, v, es.RejectPrimitives, "the iterables of Iterator.zipKeyed", &k)
			open = append(open, iter)
		}
		if mode == zipLongest {
			steps.padding = paddingFromObject(a, paddingOption, keys)
		}
	})
	if thrown != nil {
		es.IteratorCloseAll(a, open, thrown)
	}
	return createIteratorZip(a, steps, open)
}

// paddingFromObject returns the values of the keys in an object, with undefined for all when there is no object.
func paddingFromObject(a *es.Agent, source value.Value, keys []value.Key) []value.Value {
	padding := make([]value.Value, len(keys))
	for i, k := range keys {
		a.Safepoint()
		if source.IsUndefined() {
			padding[i] = value.Undefined()
		} else {
			padding[i] = es.ObjectOf(source).Get(a, k, source)
		}
	}
	return padding
}

// createIteratorZip is IteratorZip.
func createIteratorZip(a *es.Agent, steps *zipSteps, iters []*es.IteratorRecord) value.Value {
	steps.iters = iters
	return createIteratorHelper(a, steps, iters...)
}

func (s *zipSteps) next(a *es.Agent, helper *iteratorHelper) (value.Value, bool) {
	if len(s.iters) == 0 {
		return value.Undefined(), false
	}
	var results []value.Value
	thrown := a.Catch(func() { results = s.stepAll(a) })
	if thrown != nil || results == nil {
		es.IteratorCloseAll(a, helper.open, thrown)
		return value.Undefined(), false
	}
	return s.finishResults(a, results), true
}

// stepAll returns a value of each iterator, and nil when the zip has ended.
func (s *zipSteps) stepAll(a *es.Agent) []value.Value {
	results, ended := make([]value.Value, len(s.iters)), 0
	for i, iter := range s.iters {
		a.Safepoint()
		if !iter.Done {
			v, ok := es.IteratorStepValue(a, iter)
			if ok {
				results[i] = v
				continue
			}
			if s.mode == zipStrict {
				s.requireAllDone(a, i)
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
func (s *zipSteps) requireAllDone(a *es.Agent, i int) {
	allDone := i == 0
	for _, iter := range s.iters[1:] {
		if !allDone {
			break
		}
		a.Safepoint()
		allDone = es.IteratorStep(a, iter) == nil
	}
	if !allDone {
		a.ThrowTypeError("the iterators of a strict zip do not all have the same number of values")
	}
}
