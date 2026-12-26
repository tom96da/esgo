// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package exec

import (
	"slices"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/ir"
	"github.com/tom96da/esgo/internal/value"
)

//nolint:gochecknoglobals // a key interned once for the process
var keyWith = value.KeyFromGo("with")

// EvaluateImportCall is the part of EvaluateImportCall after the evaluation of the specifier and the options, which
// hands the module request of referrer to the host and returns the promise of the import.
func EvaluateImportCall(
	a *es.Agent, state *State, tier Tier, referrer Referrer, specifier, options value.Value,
) value.Value {
	if referrer.Module == nil && referrer.Script == nil {
		referrer.Realm = a.Realm()
	}
	capability := es.NewPromiseCapabilityIntrinsic(a)
	var request ir.ModuleRequest
	thrown := a.Catch(func() {
		request.Specifier = es.ToString(a, specifier).ToWTF8()
		request.Attributes = ImportAttributes(a, options, state.Hooks.SupportedImportAttributes)
	})
	if thrown != nil {
		es.Call(a, capability.Reject, value.Undefined(), thrown.Value)
		return capability.Promise.Value()
	}
	HostLoadImportedModule(a, state, referrer, request, ImportPayload(capability, state, tier))
	return capability.Promise.Value()
}

// ImportAttributes returns the import attributes of the options of an import call, sorted by key, and throws when
// they are not strings or the host does not support one.
func ImportAttributes(a *es.Agent, opts value.Value, supported []string) [][2]string {
	if opts.IsUndefined() {
		return nil
	}
	o := es.ObjectOf(opts)
	if o == nil {
		a.ThrowTypeError(es.NotA("the options of import()", opts, "an object"))
	}
	with := o.Get(a, keyWith, opts)
	if with.IsUndefined() {
		return nil
	}
	attrs := es.ObjectOf(with)
	if attrs == nil {
		a.ThrowTypeError(es.NotA("the with option of import()", with, "an object"))
	}
	keys, values := es.EnumerableOwnProperties(a, attrs, true)
	for i, k := range keys {
		if !values[i].IsString() {
			a.ThrowTypeError(es.NotA("the import attribute "+es.QuoteKey(k), values[i], "a string"))
		}
	}
	for _, k := range keys {
		if !slices.Contains(supported, k.Value().Str().ToWTF8()) {
			a.ThrowTypeError("the import attribute " + es.QuoteKey(k) + " is not supported")
		}
	}
	order := make([]int, len(keys))
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(x, y int) int { return value.Compare(keys[x].Value().Str(), keys[y].Value().Str()) })
	list := make([][2]string, len(keys))
	for i, j := range order {
		list[i] = [2]string{keys[j].Value().Str().ToWTF8(), values[j].Str().ToWTF8()}
	}
	return list
}

// ContinueDynamicImport is ContinueDynamicImport, with the completion as the module or what was thrown.
func ContinueDynamicImport(a *es.Agent, payload *Payload, mod *Module, thrown *es.Throw) {
	capability := payload.capability
	if thrown != nil {
		es.Call(a, capability.Reject, value.Undefined(), thrown.Value)
		return
	}
	loadPromise := LoadRequestedModules(a, payload.state, mod)
	onRejected := func(a *es.Agent, reason value.Value) { es.Call(a, capability.Reject, value.Undefined(), reason) }
	linkAndEvaluate := func(a *es.Agent, _ value.Value) {
		if thrown := a.Catch(func() { Link(a, mod, payload.tier) }); thrown != nil {
			es.Call(a, capability.Reject, value.Undefined(), thrown.Value)
			return
		}
		evaluatePromise := Evaluate(a, payload.state, mod, payload.tier)
		onFulfilled := func(a *es.Agent, _ value.Value) {
			es.Call(a, capability.Resolve, value.Undefined(), GetModuleNamespace(a, mod).Value())
		}
		es.PerformPromiseThenNative(a, evaluatePromise, onFulfilled, onRejected)
	}
	es.PerformPromiseThenNative(a, loadPromise, linkAndEvaluate, onRejected)
}

// ImportMeta returns the import.meta object of mod, which the host fills when it is first made.
func ImportMeta(a *es.Agent, state *State, mod *Module) *es.Object {
	if mod.ImportMeta == nil {
		mod.ImportMeta = es.OrdinaryObjectCreate(a, nil)
		if hook := state.Hooks.FillImportMeta; hook != nil {
			hook(a, mod.ImportMeta, mod)
		}
	}
	return mod.ImportMeta
}
