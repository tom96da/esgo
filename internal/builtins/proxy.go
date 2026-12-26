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

func (proxyConstructor) construct(a *es.Agent, args []value.Value, newTarget *es.Object) value.Value {
	if newTarget == nil {
		es.ThrowConstructorCall(a, "Proxy")
	}
	return es.ProxyCreate(a, es.Argument(args, 0), es.Argument(args, 1), "Proxy").Value()
}

func (proxyConstructor) revocable(a *es.Agent, args []value.Value) value.Value {
	proxy := es.ProxyCreate(a, es.Argument(args, 0), es.Argument(args, 1), "Proxy.revocable")
	revocableProxy := proxy
	revoker := newAnonymousFunction(a, 0, func(*es.Agent, value.Value, []value.Value) value.Value {
		if revocableProxy != nil {
			es.RevokeProxy(revocableProxy)
			revocableProxy = nil // Keeps the revoker from holding the proxy.
		}
		return value.Undefined()
	})
	result := es.OrdinaryObjectCreate(a, a.Realm().Intrinsic(es.ObjectPrototype))
	es.CreateDataPropertyOrThrow(a, result, keyProxy, proxy.Value())
	es.CreateDataPropertyOrThrow(a, result, keyRevoke, revoker)
	return result.Value()
}
