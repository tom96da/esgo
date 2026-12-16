// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package exec

import (
	"slices"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

//nolint:gochecknoglobals // a key interned once for the process
var keyWith = value.KeyFromGo("with")

// ImportAttributes returns the import attributes of the options of an import call, sorted by key, and throws when
// they are not strings or the host does not support one.
func ImportAttributes(c *es.Agent, opts value.Value, supported []string) [][2]string {
	if opts.IsUndefined() {
		return nil
	}
	o := es.ObjectOf(opts)
	if o == nil {
		c.ThrowTypeError(es.NotA("the options of import()", opts, "an object"))
	}
	with := o.Get(c, keyWith, opts)
	if with.IsUndefined() {
		return nil
	}
	attrs := es.ObjectOf(with)
	if attrs == nil {
		c.ThrowTypeError(es.NotA("the with option of import()", with, "an object"))
	}
	keys, values := es.EnumerableOwnProperties(c, attrs, true)
	for i, k := range keys {
		if !values[i].IsString() {
			c.ThrowTypeError(es.NotA("the import attribute "+es.QuoteKey(k), values[i], "a string"))
		}
	}
	for _, k := range keys {
		if !slices.Contains(supported, k.Value().Str().ToWTF8()) {
			c.ThrowTypeError("the import attribute " + es.QuoteKey(k) + " is not supported")
		}
	}
	order := make([]int, len(keys))
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(a, b int) int { return value.Compare(keys[a].Value().Str(), keys[b].Value().Str()) })
	list := make([][2]string, len(keys))
	for i, j := range order {
		list[i] = [2]string{keys[j].Value().Str().ToWTF8(), values[j].Str().ToWTF8()}
	}
	return list
}

// ContinueDynamicImport is ContinueDynamicImport, with the completion as the module or what was thrown.
func ContinueDynamicImport(c *es.Agent, payload *Payload, module *Module, thrown *es.Throw) {
	capability := payload.capability
	if thrown != nil {
		es.Call(c, capability.Reject, value.Undefined(), thrown.Value)
		return
	}
	loadPromise := LoadRequestedModules(c, payload.state, module)
	onRejected := func(c *es.Agent, reason value.Value) { es.Call(c, capability.Reject, value.Undefined(), reason) }
	linkAndEvaluate := func(c *es.Agent, _ value.Value) {
		if thrown := c.Catch(func() { Link(c, module, payload.tier) }); thrown != nil {
			es.Call(c, capability.Reject, value.Undefined(), thrown.Value)
			return
		}
		evaluatePromise := Evaluate(c, payload.state, module, payload.tier)
		onFulfilled := func(c *es.Agent, _ value.Value) {
			es.Call(c, capability.Resolve, value.Undefined(), GetModuleNamespace(c, module).Value())
		}
		es.PerformPromiseThenNative(c, evaluatePromise, onFulfilled, onRejected)
	}
	es.PerformPromiseThenNative(c, loadPromise, linkAndEvaluate, onRejected)
}
