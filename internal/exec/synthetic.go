// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package exec

import (
	"slices"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// Synthetic Module Records (16.2.1.8).

// CreateDefaultExportSyntheticModule returns a module of the realm r whose default export is v. It has the cell of its
// export from the start, as a module of a cycle can be linked to it before it is linked itself.
func CreateDefaultExportSyntheticModule(r *es.Realm, v value.Value) *Module {
	return &Module{
		Realm: r, Environment: map[string]*es.Cell{defaultExport: {V: value.Undefined()}},
		ExportNames:     []string{defaultExport},
		EvaluationSteps: func(mod *Module) { setSyntheticModuleExport(mod, defaultExport, v) },
	}
}

// setSyntheticModuleExport is SetSyntheticModuleExport.
func setSyntheticModuleExport(mod *Module, name string, v value.Value) { mod.Environment[name].V = v }

// resolveSyntheticExport is ResolveExport of a synthetic module.
func resolveSyntheticExport(mod *Module, name string) resolution {
	if !slices.Contains(mod.ExportNames, name) {
		return resolution{}
	}
	return resolution{binding: &ResolvedBinding{Module: mod, BindingName: name}}
}

// evaluateSynthetic is Evaluate of a synthetic module, whose steps do not throw.
func evaluateSynthetic(a *es.Agent, mod *Module) *es.Object {
	mod.EvaluationSteps(mod)
	capability := es.NewPromiseCapabilityIntrinsic(a)
	es.Call(a, capability.Resolve, value.Undefined(), value.Undefined())
	return capability.Promise
}
