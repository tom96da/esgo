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
	capability          *es.PromiseCapability
	isLoading           bool
	pendingModulesCount int
	visited             []*Module
}

// LoadRequestedModules returns the promise that settles when the graph of module is loaded. The graph of a synthetic
// module is that module alone.
func LoadRequestedModules(c *es.Agent, state *State, module *Module) *es.Object {
	capability := es.NewPromiseCapabilityIntrinsic(c)
	graph := &graphLoadingState{capability: capability, isLoading: true, pendingModulesCount: 1}
	innerModuleLoading(c, state, graph, module)
	return capability.Promise
}

// innerModuleLoading is InnerModuleLoading.
//
//nolint:gocognit // the specification's steps in order, to be checked against it
func innerModuleLoading(c *es.Agent, state *State, graph *graphLoadingState, module *Module) {
	if module.isCyclic() && module.Status == StatusNew && !slices.Contains(graph.visited, module) {
		graph.visited = append(graph.visited, module)
		graph.pendingModulesCount += len(module.Code.Requests)
		for i, request := range module.Code.Requests {
			switch {
			case !allImportAttributesSupported(state, request.Attributes):
				err := es.NewError(c, es.SyntaxError, "an import attribute of "+es.QuoteName(request.Specifier)+
					" is not supported")
				continueModuleLoading(c, state, graph, nil, &es.Throw{Value: err.Value()})
			case module.LoadedModules[i] != nil:
				innerModuleLoading(c, state, graph, module.LoadedModules[i])
			default:
				HostLoadImportedModule(c, state, Referrer{Module: module}, request, &Payload{graph: graph, state: state})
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
		es.Call(c, graph.capability.Resolve, value.Undefined(), value.Undefined())
	}
}

// continueModuleLoading is ContinueModuleLoading, with the completion as the module or what was thrown.
func continueModuleLoading(c *es.Agent, state *State, graph *graphLoadingState, module *Module, thrown *es.Throw) {
	if !graph.isLoading {
		return
	}
	if thrown == nil {
		innerModuleLoading(c, state, graph, module)
		return
	}
	graph.isLoading = false
	es.Call(c, graph.capability.Reject, value.Undefined(), thrown.Value)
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
func HostLoadImportedModule(c *es.Agent, state *State, referrer Referrer, request ir.ModuleRequest, payload *Payload) {
	if state.Hooks.LoadImportedModule == nil {
		err := es.NewError(c, es.TypeError, "the host does not load modules")
		FinishLoadingImportedModule(c, referrer, request, payload, nil, &es.Throw{Value: err.Value()})
		return
	}
	state.Hooks.LoadImportedModule(c, referrer, request, payload)
}

// FinishLoadingImportedModule is FinishLoadingImportedModule, with the result as the module or what was thrown. Only
// the requests of a module's own code are kept, as only the assertion of this step reads the others.
func FinishLoadingImportedModule(c *es.Agent, referrer Referrer, request ir.ModuleRequest, payload *Payload,
	module *Module, thrown *es.Throw,
) {
	if thrown == nil && referrer.Module != nil {
		for i, requested := range referrer.Module.Code.Requests {
			if referrer.Module.LoadedModules[i] == nil && moduleRequestsEqual(requested, request) {
				referrer.Module.LoadedModules[i] = module
			}
		}
	}
	if payload.graph != nil {
		continueModuleLoading(c, payload.state, payload.graph, module, thrown)
		return
	}
	ContinueDynamicImport(c, payload, module, thrown)
}

// allImportAttributesSupported is AllImportAttributesSupported.
func allImportAttributesSupported(state *State, attrs [][2]string) bool {
	for _, attr := range attrs {
		if !slices.Contains(state.Hooks.ImportAttributes, attr[0]) {
			return false
		}
	}
	return true
}
