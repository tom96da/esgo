// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package exec

import (
	"github.com/tom96da/esgo/internal/es"
)

// ResolvedBinding is a ResolvedBinding Record. Namespace stands for the binding name ~namespace~.
type ResolvedBinding struct {
	Module      *Module
	BindingName string
	Namespace   bool
}

// resolution is what resolveExport gives, where ambiguous stands for ~ambiguous~ and a nil binding for null.
type resolution struct {
	binding   *ResolvedBinding
	ambiguous bool
}

type resolveEntry struct {
	mod        *Module
	exportName string
}

const defaultExport = "default"

// Link links mod. A cyclic module whose linking throws is left unlinked.
func Link(a *es.Agent, mod *Module, tier Tier) {
	if !mod.isCyclic() {
		return // A synthetic module has its environment from its creation.
	}
	var stack []*Module
	if thrown := a.Catch(func() { innerModuleLinking(a, mod, &stack, 0, tier) }); thrown != nil {
		for _, required := range stack {
			required.Status = StatusUnlinked
		}
		a.Throw(thrown.Value)
	}
}

// innerModuleLinking is InnerModuleLinking.
func innerModuleLinking(a *es.Agent, mod *Module, stack *[]*Module, index int, tier Tier) int {
	if !mod.isCyclic() {
		return index
	}
	if mod.Status != StatusUnlinked {
		return index
	}
	mod.Status = StatusLinking
	moduleIndex := index
	mod.DFSAncestorIndex = index
	index++
	*stack = append(*stack, mod)
	for _, required := range mod.LoadedModules {
		index = innerModuleLinking(a, required, stack, index, tier)
		if required.isCyclic() && required.Status == StatusLinking {
			mod.DFSAncestorIndex = min(mod.DFSAncestorIndex, required.DFSAncestorIndex)
		}
	}
	initializeEnvironment(a, mod, tier)
	if mod.DFSAncestorIndex == moduleIndex {
		for {
			last := (*stack)[len(*stack)-1]
			*stack = (*stack)[:len(*stack)-1]
			last.Status = StatusLinked
			if last == mod {
				break
			}
		}
	}
	return index
}

// GetExportedNames is GetExportedNames.
func GetExportedNames(mod *Module) []string {
	return exportedNames(mod, map[*Module]bool{})
}

func exportedNames(mod *Module, starSet map[*Module]bool) []string {
	if !mod.isCyclic() {
		return mod.ExportNames
	}
	if starSet[mod] {
		return nil
	}
	starSet[mod] = true
	names := make([]string, 0, len(mod.ECMAScriptCode.LocalExports)+len(mod.ECMAScriptCode.IndirectExports))
	seen := map[string]bool{}
	for _, entry := range mod.ECMAScriptCode.LocalExports {
		names = append(names, entry.ExportName)
		seen[entry.ExportName] = true
	}
	for _, entry := range mod.ECMAScriptCode.IndirectExports {
		names = append(names, entry.ExportName)
		seen[entry.ExportName] = true
	}
	for _, request := range mod.ECMAScriptCode.StarExports {
		for _, name := range exportedNames(mod.LoadedModules[request], starSet) {
			if name != defaultExport && !seen[name] {
				names = append(names, name)
				seen[name] = true
			}
		}
	}
	return names
}

// resolveExport is ResolveExport.
func resolveExport(mod *Module, name string) resolution {
	return resolveIn(mod, name, map[resolveEntry]bool{})
}

func resolveIn(mod *Module, name string, resolveSet map[resolveEntry]bool) resolution {
	if !mod.isCyclic() {
		return resolveSyntheticExport(mod, name)
	}
	if resolveSet[resolveEntry{mod: mod, exportName: name}] {
		return resolution{}
	}
	resolveSet[resolveEntry{mod: mod, exportName: name}] = true
	for _, entry := range mod.ECMAScriptCode.LocalExports {
		if entry.ExportName == name {
			return resolution{binding: &ResolvedBinding{Module: mod, BindingName: entry.LocalName}}
		}
	}
	for _, entry := range mod.ECMAScriptCode.IndirectExports {
		if entry.ExportName == name {
			imported := mod.LoadedModules[entry.ModuleRequest]
			if entry.Namespace {
				return resolution{binding: &ResolvedBinding{Module: imported, Namespace: true}}
			}
			return resolveIn(imported, entry.ImportName, resolveSet)
		}
	}
	if name == defaultExport {
		return resolution{}
	}
	return resolveStar(mod, name, resolveSet)
}

// resolveStar resolves name through the export * declarations of mod, which must agree on one binding.
func resolveStar(mod *Module, name string, resolveSet map[resolveEntry]bool) resolution {
	var star *ResolvedBinding
	for _, request := range mod.ECMAScriptCode.StarExports {
		r := resolveIn(mod.LoadedModules[request], name, resolveSet)
		switch {
		case r.ambiguous:
			return r
		case r.binding == nil:
		case star == nil:
			star = r.binding
		case *r.binding != *star:
			return resolution{ambiguous: true}
		}
	}
	return resolution{binding: star}
}

// initializeEnvironment is InitializeEnvironment of a Source Text Module Record.
func initializeEnvironment(a *es.Agent, mod *Module, tier Tier) {
	for _, entry := range mod.ECMAScriptCode.IndirectExports {
		if r := resolveExport(mod, entry.ExportName); r.binding == nil {
			a.ThrowSyntaxError("the export " + es.QuoteName(entry.ExportName) + " cannot be resolved")
		}
	}
	for _, binding := range mod.ECMAScriptCode.Bindings {
		if binding.Import == nil {
			continue
		}
		imported := mod.LoadedModules[binding.Import.ModuleRequest]
		if binding.Import.Namespace {
			mod.Environment[binding.Key] = &es.Cell{V: GetModuleNamespace(a, imported).Value()}
			continue
		}
		r := resolveExport(imported, binding.Import.ImportName)
		switch {
		case r.binding == nil:
			request := mod.ECMAScriptCode.RequestedModules[binding.Import.ModuleRequest]
			a.ThrowSyntaxError("the module " + es.QuoteName(request.Specifier) +
				" does not provide an export named " + es.QuoteName(binding.Import.ImportName))
		case r.binding.Namespace:
			mod.Environment[binding.Key] = &es.Cell{V: GetModuleNamespace(a, r.binding.Module).Value()}
		default:
			mod.Environment[binding.Key] = r.binding.Module.Environment[r.binding.BindingName]
		}
	}
	for _, init := range mod.ECMAScriptCode.Funcs {
		mod.Environment[init.Target.Name].V = tier.Instantiate(a, mod, init.Fn).Value()
	}
}

// GetModuleNamespace creates the namespace of mod on first use.
func GetModuleNamespace(a *es.Agent, mod *Module) *es.Object {
	if mod.Namespace != nil {
		return mod.Namespace
	}
	var exports []export
	for _, name := range GetExportedNames(mod) {
		if r := resolveExport(mod, name); r.binding != nil {
			exports = append(exports, export{name: name, binding: r.binding})
		}
	}
	mod.Namespace = moduleNamespaceCreate(a, exports)
	return mod.Namespace
}
