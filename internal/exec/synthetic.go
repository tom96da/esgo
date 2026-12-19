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
		EvaluationSteps: func(m *Module) { setSyntheticModuleExport(m, defaultExport, v) },
	}
}

// setSyntheticModuleExport is SetSyntheticModuleExport.
func setSyntheticModuleExport(m *Module, name string, v value.Value) { m.Environment[name].V = v }

// resolveSyntheticExport is ResolveExport of a synthetic module.
func resolveSyntheticExport(m *Module, name string) resolution {
	if !slices.Contains(m.ExportNames, name) {
		return resolution{}
	}
	return resolution{binding: &ResolvedBinding{Module: m, Key: name}}
}

// evaluateSynthetic is Evaluate of a synthetic module, whose steps do not throw.
func evaluateSynthetic(c *es.Agent, m *Module) *es.Object {
	m.EvaluationSteps(m)
	capability := es.NewPromiseCapabilityIntrinsic(c)
	es.Call(c, capability.Resolve, value.Undefined(), value.Undefined())
	return capability.Promise
}
