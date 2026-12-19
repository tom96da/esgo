// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// Proxy Objects (28.2).

var (
	keyProxy  = value.KeyFromGo("proxy")
	keyRevoke = value.KeyFromGo("revoke")
)

// proxyConstructor is the Proxy constructor. Its methods are the functions of Proxy.
type proxyConstructor struct{}

var proxyBuiltin = es.BuiltinClass{
	Name: "Proxy",
	Constructor: &es.BuiltinConstructor[proxyConstructor]{
		Intrinsic: es.ProxyConstructor,
		Length:    2,
		Construct: proxyConstructor.construct,
		Properties: []es.Property[proxyConstructor]{
			{Name: "revocable", Length: 2, Method: proxyConstructor.revocable},
		},
	},
}

func (proxyConstructor) construct(c *es.Agent, args []value.Value, newTarget *es.Object) value.Value {
	if newTarget == nil {
		c.ThrowTypeError(es.QuoteName("Proxy") + " cannot be called without new")
	}
	return es.ProxyCreate(c, es.Argument(args, 0), es.Argument(args, 1)).Value()
}

func (proxyConstructor) revocable(c *es.Agent, args []value.Value) value.Value {
	proxy := es.ProxyCreate(c, es.Argument(args, 0), es.Argument(args, 1))
	revocable := proxy
	revoker := newAnonymousFunction(c, 0, func(*es.Agent, value.Value, []value.Value) value.Value {
		if revocable != nil {
			es.RevokeProxy(revocable)
			revocable = nil // Keeps the revoker from holding the proxy.
		}
		return value.Undefined()
	})
	result := es.NewObject(c, c.Realm().Intrinsic(es.ObjectPrototype))
	es.CreateDataPropertyOrThrow(c, result, keyProxy, proxy.Value())
	es.CreateDataPropertyOrThrow(c, result, keyRevoke, revoker)
	return result.Value()
}
