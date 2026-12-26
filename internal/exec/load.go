// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package exec

import (
	"slices"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/ir"
	"github.com/tom96da/esgo/internal/value"
)

// moduleRequestsEqual is ModuleRequestsEqual.
func moduleRequestsEqual(x, y ir.ModuleRequest) bool {
	if x.Specifier != y.Specifier || len(x.Attributes) != len(y.Attributes) {
		return false
	}
	for _, attr := range x.Attributes {
		if !slices.Contains(y.Attributes, attr) {
			return false
		}
	}
	return true
}

// graphLoadingState is a GraphLoadingState Record without its [[HostDefined]].
type graphLoadingState struct {
	promiseCapability   *es.PromiseCapability
	isLoading           bool
	pendingModulesCount int
	visited             []*Module
}

// LoadRequestedModules returns the promise that settles when the graph of mod is loaded. The graph of a synthetic
// module is that module alone.
func LoadRequestedModules(a *es.Agent, state *State, mod *Module) *es.Object {
	capability := es.NewPromiseCapabilityIntrinsic(a)
	graph := &graphLoadingState{promiseCapability: capability, isLoading: true, pendingModulesCount: 1}
	innerModuleLoading(a, state, graph, mod)
	return capability.Promise
}

// innerModuleLoading is InnerModuleLoading.
//
//nolint:gocognit // the specification's steps in order, to be checked against it
func innerModuleLoading(a *es.Agent, state *State, graph *graphLoadingState, mod *Module) {
	if mod.isCyclic() && mod.Status == StatusNew && !slices.Contains(graph.visited, mod) {
		graph.visited = append(graph.visited, mod)
		graph.pendingModulesCount += len(mod.ECMAScriptCode.RequestedModules)
		for i, request := range mod.ECMAScriptCode.RequestedModules {
			switch {
			case !allImportAttributesSupported(state, request.Attributes):
				err := es.NewError(a, es.SyntaxError, "an import attribute of "+es.QuoteName(request.Specifier)+
					" is not supported")
				continueModuleLoading(a, state, graph, nil, &es.Throw{Value: err.Value()})
			case mod.LoadedModules[i] != nil:
				innerModuleLoading(a, state, graph, mod.LoadedModules[i])
			default:
				HostLoadImportedModule(a, state, Referrer{Module: mod}, request, &Payload{graph: graph, state: state})
			}
			if !graph.isLoading {
				return
			}
		}
	}
	graph.pendingModulesCount--
	if graph.pendingModulesCount == 0 {
		graph.isLoading = false
		for _, loaded := range graph.visited {
			if loaded.Status == StatusNew {
				loaded.Status = StatusUnlinked
			}
		}
		es.Call(a, graph.promiseCapability.Resolve, value.Undefined(), value.Undefined())
	}
}

// continueModuleLoading is ContinueModuleLoading, with the completion as the module or what was thrown.
func continueModuleLoading(a *es.Agent, state *State, graph *graphLoadingState, mod *Module, thrown *es.Throw) {
	if !graph.isLoading {
		return
	}
	if thrown == nil {
		innerModuleLoading(a, state, graph, mod)
		return
	}
	graph.isLoading = false
	es.Call(a, graph.promiseCapability.Reject, value.Undefined(), thrown.Value)
}

// Payload is the payload of HostLoadImportedModule, which is the loading of a module graph or the promise of an
// import call. The host hands it back unread when the load finishes.
type Payload struct {
	graph      *graphLoadingState
	capability *es.PromiseCapability
	state      *State
	tier       Tier // Links and evaluates the module of an import call.
}

// ImportPayload returns the payload of an import call, whose capability settles with the namespace of the module.
func ImportPayload(capability *es.PromiseCapability, state *State, tier Tier) *Payload {
	return &Payload{capability: capability, state: state, tier: tier}
}

// HostLoadImportedModule calls the host's hook. Without a hook, the load fails with a TypeError.
func HostLoadImportedModule(a *es.Agent, state *State, referrer Referrer, request ir.ModuleRequest, payload *Payload) {
	if state.Hooks.LoadImportedModule == nil {
		err := es.NewError(a, es.TypeError, "the host does not load modules")
		FinishLoadingImportedModule(a, referrer, request, payload, nil, &es.Throw{Value: err.Value()})
		return
	}
	state.Hooks.LoadImportedModule(a, referrer, request, payload)
}

// FinishLoadingImportedModule is FinishLoadingImportedModule, with the result as the module or what was thrown. Only
// the requests of a module's own code are kept, as only the assertion of this step reads the others.
func FinishLoadingImportedModule(a *es.Agent, referrer Referrer, request ir.ModuleRequest, payload *Payload,
	mod *Module, thrown *es.Throw,
) {
	if thrown == nil && referrer.Module != nil {
		for i, requested := range referrer.Module.ECMAScriptCode.RequestedModules {
			if referrer.Module.LoadedModules[i] == nil && moduleRequestsEqual(requested, request) {
				referrer.Module.LoadedModules[i] = mod
			}
		}
	}
	if payload.graph != nil {
		continueModuleLoading(a, payload.state, payload.graph, mod, thrown)
		return
	}
	ContinueDynamicImport(a, payload, mod, thrown)
}

// allImportAttributesSupported is AllImportAttributesSupported.
func allImportAttributesSupported(state *State, attrs [][2]string) bool {
	for _, attr := range attrs {
		if !slices.Contains(state.Hooks.SupportedImportAttributes, attr[0]) {
			return false
		}
	}
	return true
}
