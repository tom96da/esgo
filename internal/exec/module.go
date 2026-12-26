// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package exec

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/ir"
	"github.com/tom96da/esgo/internal/value"
)

// The values of [[AsyncEvaluationOrder]] that are not counts.
const (
	AsyncEvaluationUnset = 0
	AsyncEvaluationDone  = -1
)

// Status is the [[Status]] of a cyclic module record.
type Status uint8

const (
	StatusNew Status = iota
	StatusUnlinked
	StatusLinking
	StatusLinked
	StatusEvaluating
	StatusEvaluatingAsync
	StatusEvaluated
)

// Module is a Source Text Module Record or a Synthetic Module Record, with the fields of the specification's tables in
// their order and the tier's record next to the code. The fields that parsing fixes, such as [[RequestedModules]] and
// [[HasTLA]], are in the IR of the code, and the host data comes with the host.
type Module struct {
	Realm *es.Realm
	// Environment holds the bindings by the stable keys of the IR. An import binding is the exporter's own cell, so
	// that it stays live.
	Environment map[string]*es.Cell
	Namespace   *es.Object

	Status           Status
	EvaluationError  *es.Throw
	DFSAncestorIndex int
	// By the index of the request in the requested modules of the code, filled as the loads finish.
	LoadedModules []*Module
	CycleRoot     *Module
	// AsyncEvaluationOrder is AsyncEvaluationUnset, AsyncEvaluationDone or a count that orders the modules whose
	// evaluation is asynchronous.
	AsyncEvaluationOrder     int
	TopLevelCapability       *es.PromiseCapability
	AsyncParentModules       []*Module
	PendingAsyncDependencies int

	ECMAScriptCode *ir.Module // Nil for a synthetic module.
	Prepared       any        // What the tier makes of the code on its first use. It lives as long as the record.
	ImportMeta     *es.Object

	ExportNames     []string // Of a synthetic module.
	EvaluationSteps func(mod *Module)
}

// NewModule returns the record of code in the realm r, with the cells of its own bindings.
func NewModule(code *ir.Module, r *es.Realm) *Module {
	mod := &Module{
		Realm: r, Environment: map[string]*es.Cell{}, Status: StatusNew, ECMAScriptCode: code,
		LoadedModules: make([]*Module, len(code.RequestedModules)),
	}
	for _, binding := range code.Bindings {
		if binding.Import != nil {
			continue
		}
		v := value.Undefined()
		if binding.Uninit {
			v = value.Uninitialized()
		}
		mod.Environment[binding.Key] = &es.Cell{V: v}
	}
	return mod
}

func (mod *Module) HasTLA() bool { return mod.ECMAScriptCode.HasTopLevelAwait() }

// isCyclic reports whether mod is a cyclic module record, which every source text module is and no synthetic one.
func (mod *Module) isCyclic() bool { return mod.ECMAScriptCode != nil }

// Tier makes the function objects that module code needs.
type Tier interface {
	// Instantiate creates the function object of the declaration function of the module mod.
	Instantiate(a *es.Agent, mod *Module, function *ir.Function) *es.Function
	// ExecuteModule runs the body of mod, which throws when capability is nil, and settles capability otherwise.
	ExecuteModule(a *es.Agent, mod *Module, capability *es.PromiseCapability)
}
