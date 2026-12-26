// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package exec

import (
	"slices"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// Evaluate returns the promise of the evaluation of mod.
func Evaluate(a *es.Agent, state *State, mod *Module, tier Tier) *es.Object {
	if !mod.isCyclic() {
		return evaluateSynthetic(a, mod)
	}
	if mod.Status == StatusEvaluatingAsync || mod.Status == StatusEvaluated {
		if mod.CycleRoot != nil {
			mod = mod.CycleRoot
		}
	}
	if mod.TopLevelCapability != nil {
		return mod.TopLevelCapability.Promise
	}
	var stack []*Module
	capability := es.NewPromiseCapabilityIntrinsic(a)
	mod.TopLevelCapability = capability
	thrown := a.Catch(func() { innerModuleEvaluation(a, state, mod, &stack, 0, tier) })
	if thrown != nil {
		for _, required := range stack {
			required.Status = StatusEvaluated
			required.EvaluationError = thrown
		}
		es.Call(a, capability.Reject, value.Undefined(), thrown.Value)
		return capability.Promise
	}
	if mod.Status == StatusEvaluated {
		es.Call(a, capability.Resolve, value.Undefined(), value.Undefined())
	}
	return capability.Promise
}

// innerModuleEvaluation is InnerModuleEvaluation.
func innerModuleEvaluation(a *es.Agent, state *State, mod *Module, stack *[]*Module, index int, tier Tier) int {
	if !mod.isCyclic() {
		mod.EvaluationSteps(mod) // Avoids a promise that nothing reads, as the steps do not throw.
		return index
	}
	switch mod.Status {
	case StatusEvaluatingAsync, StatusEvaluated:
		if mod.EvaluationError != nil {
			a.Throw(mod.EvaluationError.Value)
		}
		return index
	case StatusEvaluating:
		return index
	case StatusNew, StatusUnlinked, StatusLinking, StatusLinked:
	}
	mod.Status = StatusEvaluating
	moduleIndex := index
	mod.DFSAncestorIndex = index
	mod.PendingAsyncDependencies = 0
	index++
	*stack = append(*stack, mod)
	for _, required := range mod.LoadedModules {
		index = innerModuleEvaluation(a, state, required, stack, index, tier)
		depend(a, mod, required)
	}
	if mod.HasTLA() || mod.PendingAsyncDependencies > 0 {
		mod.AsyncEvaluationOrder = state.IncrementModuleAsyncEvaluationCount()
		if mod.PendingAsyncDependencies == 0 {
			executeAsyncModule(a, state, mod, tier)
		}
	} else {
		tier.ExecuteModule(a, mod, nil)
	}
	if mod.DFSAncestorIndex == moduleIndex {
		popComponent(mod, stack)
	}
	return index
}

// depend records what the evaluation of required means for mod, which requests it, as the loop over the requests of
// InnerModuleEvaluation does.
func depend(a *es.Agent, mod, required *Module) {
	if !required.isCyclic() {
		return
	}
	if required.Status == StatusEvaluating {
		mod.DFSAncestorIndex = min(mod.DFSAncestorIndex, required.DFSAncestorIndex)
	} else {
		required = required.CycleRoot
		if required.EvaluationError != nil {
			a.Throw(required.EvaluationError.Value)
		}
	}
	if required.AsyncEvaluationOrder > 0 {
		mod.PendingAsyncDependencies++
		required.AsyncParentModules = append(required.AsyncParentModules, mod)
	}
}

// popComponent takes the strongly connected component that mod roots off the stack, which ends its evaluation.
func popComponent(mod *Module, stack *[]*Module) {
	for {
		required := (*stack)[len(*stack)-1]
		*stack = (*stack)[:len(*stack)-1]
		if required.AsyncEvaluationOrder == AsyncEvaluationUnset {
			required.Status = StatusEvaluated
		} else {
			required.Status = StatusEvaluatingAsync
		}
		required.CycleRoot = mod
		if required == mod {
			return
		}
	}
}

// executeAsyncModule is ExecuteAsyncModule. Its reactions are Go functions, which no program can reach.
func executeAsyncModule(a *es.Agent, state *State, mod *Module, tier Tier) {
	capability := es.NewPromiseCapabilityIntrinsic(a)
	es.PerformPromiseThenNative(a, capability.Promise,
		func(a *es.Agent, _ value.Value) { asyncModuleExecutionFulfilled(a, state, mod, tier) },
		func(a *es.Agent, err value.Value) { asyncModuleExecutionRejected(a, mod, err) })
	tier.ExecuteModule(a, mod, capability)
}

// gatherAvailableAncestors is GatherAvailableAncestors, which skips an ancestor with an evaluation error of its own
// first, since a module that failed before its strongly connected component was done has no cycle root to read.
func gatherAvailableAncestors(mod *Module, execList *[]*Module) {
	for _, ancestor := range mod.AsyncParentModules {
		if slices.Contains(*execList, ancestor) || ancestor.EvaluationError != nil ||
			ancestor.CycleRoot.EvaluationError != nil {
			continue
		}
		ancestor.PendingAsyncDependencies--
		if ancestor.PendingAsyncDependencies == 0 {
			*execList = append(*execList, ancestor)
			if !ancestor.HasTLA() {
				gatherAvailableAncestors(ancestor, execList)
			}
		}
	}
}

// asyncModuleExecutionFulfilled is AsyncModuleExecutionFulfilled.
func asyncModuleExecutionFulfilled(a *es.Agent, state *State, mod *Module, tier Tier) {
	if mod.Status == StatusEvaluated {
		return
	}
	mod.AsyncEvaluationOrder = AsyncEvaluationDone
	mod.Status = StatusEvaluated
	if mod.TopLevelCapability != nil {
		es.Call(a, mod.TopLevelCapability.Resolve, value.Undefined(), value.Undefined())
	}
	var execList []*Module
	gatherAvailableAncestors(mod, &execList)
	slices.SortFunc(execList, func(x, y *Module) int { return x.AsyncEvaluationOrder - y.AsyncEvaluationOrder })
	for _, ancestor := range execList {
		switch {
		case ancestor.Status == StatusEvaluated:
		case ancestor.HasTLA():
			executeAsyncModule(a, state, ancestor, tier)
		default:
			if thrown := a.Catch(func() { tier.ExecuteModule(a, ancestor, nil) }); thrown != nil {
				asyncModuleExecutionRejected(a, ancestor, thrown.Value)
				continue
			}
			ancestor.AsyncEvaluationOrder = AsyncEvaluationDone
			ancestor.Status = StatusEvaluated
			if ancestor.TopLevelCapability != nil {
				es.Call(a, ancestor.TopLevelCapability.Resolve, value.Undefined(), value.Undefined())
			}
		}
	}
}

// asyncModuleExecutionRejected is AsyncModuleExecutionRejected.
func asyncModuleExecutionRejected(a *es.Agent, mod *Module, err value.Value) {
	if mod.Status == StatusEvaluated {
		return
	}
	mod.EvaluationError = &es.Throw{Value: err}
	mod.Status = StatusEvaluated
	mod.AsyncEvaluationOrder = AsyncEvaluationDone
	if mod.TopLevelCapability != nil {
		es.Call(a, mod.TopLevelCapability.Reject, value.Undefined(), err)
	}
	for _, ancestor := range mod.AsyncParentModules {
		asyncModuleExecutionRejected(a, ancestor, err)
	}
}
