// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package exec

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// ResolvedBinding is a ResolvedBinding Record. Namespace stands for the binding name ~namespace~.
type ResolvedBinding struct {
	Module    *Module
	Key       string
	Namespace bool
}

// resolution is what resolveExport gives, where ambiguous stands for ~ambiguous~ and a nil binding for null.
type resolution struct {
	binding   *ResolvedBinding
	ambiguous bool
}

type resolveEntry struct {
	module *Module
	name   string
}

const defaultExport = "default"

// Link links m. A cyclic module whose linking throws is left unlinked.
func Link(c *es.Agent, m *Module, tier Tier) {
	if !m.isCyclic() {
		return // A synthetic module has its environment from its creation.
	}
	var stack []*Module
	if thrown := c.Catch(func() { innerLink(c, m, &stack, 0, tier) }); thrown != nil {
		for _, required := range stack {
			required.Status = StatusUnlinked
		}
		c.Throw(thrown.Value)
	}
}

// innerLink is InnerModuleLinking.
func innerLink(c *es.Agent, mod *Module, stack *[]*Module, index int, tier Tier) int {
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
		index = innerLink(c, required, stack, index, tier)
		if required.isCyclic() && required.Status == StatusLinking {
			mod.DFSAncestorIndex = min(mod.DFSAncestorIndex, required.DFSAncestorIndex)
		}
	}
	initializeEnvironment(c, mod, tier)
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

// initializeEnvironment is InitializeEnvironment of a Source Text Module Record.
func initializeEnvironment(c *es.Agent, mod *Module, tier Tier) {
	for _, entry := range mod.Code.IndirectExports {
		if r := resolveExport(mod, entry.ExportName); r.binding == nil {
			c.ThrowSyntaxError("the export " + es.QuoteName(entry.ExportName) + " cannot be resolved")
		}
	}
	for _, binding := range mod.Code.Bindings {
		if binding.Import == nil {
			continue
		}
		imported := mod.LoadedModules[binding.Import.Request]
		if binding.Import.Namespace {
			mod.Environment[binding.Key] = &es.Cell{V: GetModuleNamespace(c, imported).Value()}
			continue
		}
		r := resolveExport(imported, binding.Import.ImportName)
		switch {
		case r.binding == nil:
			c.ThrowSyntaxError("the module " + es.QuoteName(mod.Code.Requests[binding.Import.Request].Specifier) +
				" does not provide an export named " + es.QuoteName(binding.Import.ImportName))
		case r.binding.Namespace:
			mod.Environment[binding.Key] = &es.Cell{V: GetModuleNamespace(c, r.binding.Module).Value()}
		default:
			mod.Environment[binding.Key] = r.binding.Module.Environment[r.binding.Key]
		}
	}
	for _, init := range mod.Code.Funcs {
		mod.Environment[init.Target.Name].V = tier.Instantiate(c, mod, init.Fn).Value()
	}
}

// GetExportedNames is GetExportedNames.
func GetExportedNames(m *Module) []string {
	return exportedNames(m, map[*Module]bool{})
}

func exportedNames(mod *Module, starSet map[*Module]bool) []string {
	if !mod.isCyclic() {
		return mod.ExportNames
	}
	if starSet[mod] {
		return nil
	}
	starSet[mod] = true
	names := make([]string, 0, len(mod.Code.LocalExports)+len(mod.Code.IndirectExports))
	seen := map[string]bool{}
	for _, entry := range mod.Code.LocalExports {
		names = append(names, entry.ExportName)
		seen[entry.ExportName] = true
	}
	for _, entry := range mod.Code.IndirectExports {
		names = append(names, entry.ExportName)
		seen[entry.ExportName] = true
	}
	for _, request := range mod.Code.StarExports {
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
func resolveExport(m *Module, name string) resolution {
	return resolveIn(m, name, map[resolveEntry]bool{})
}

func resolveIn(mod *Module, name string, resolveSet map[resolveEntry]bool) resolution {
	if !mod.isCyclic() {
		return resolveSyntheticExport(mod, name)
	}
	if resolveSet[resolveEntry{module: mod, name: name}] {
		return resolution{}
	}
	resolveSet[resolveEntry{module: mod, name: name}] = true
	for _, entry := range mod.Code.LocalExports {
		if entry.ExportName == name {
			return resolution{binding: &ResolvedBinding{Module: mod, Key: entry.Key}}
		}
	}
	for _, entry := range mod.Code.IndirectExports {
		if entry.ExportName == name {
			imported := mod.LoadedModules[entry.Request]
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
	for _, request := range mod.Code.StarExports {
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

// GetModuleNamespace creates the namespace of mod on first use.
func GetModuleNamespace(c *es.Agent, mod *Module) *es.Object {
	if mod.Namespace != nil {
		return mod.Namespace
	}
	var exports []export
	for _, name := range GetExportedNames(mod) {
		if r := resolveExport(mod, name); r.binding != nil {
			exports = append(exports, export{name: name, binding: r.binding})
		}
	}
	mod.Namespace = newNamespace(c, exports)
	return mod.Namespace
}

// keyOf returns the property key of the export name, which the IR holds in WTF-8.
func keyOf(name string) (value.Key, value.String) {
	s, _ := value.FromWTF8(name)
	return value.KeyFromString(s), s
}
