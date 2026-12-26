// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package main

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// hostGlobals are the print and $262 that Test262 expects its host to add to the global object. The functions are
// methods of the host of the test that runs.
//
//nolint:gochecknoglobals // a definition, which every realm makes its object of
var hostGlobals = es.BuiltinObject[*testHost]{
	This: hostOf,
	Properties: []es.Property[*testHost]{
		{Name: "print", Length: 1, Method: (*testHost).recordPrinted},
		{Name: "$262", Value: &es.BuiltinObject[*testHost]{
			This: hostOf,
			Properties: []es.Property[*testHost]{
				{Name: "global", Value: es.GlobalThis},
				{Name: "evalScript", Length: 1, Method: (*testHost).evalScript},
				{Name: "createRealm", Method: (*testHost).createRealm},
				{Name: "detachArrayBuffer", Length: 1, Method: (*testHost).detachArrayBuffer},
			},
		}},
	},
}

// hostOfRealm keeps the host that made a realm.
//
//nolint:gochecknoglobals // it has no state
var hostOfRealm es.HostDefined[testHost]

// hostOf returns the host of the current realm, whatever the this value is.
func hostOf(a *es.Agent, _ value.Value) (*testHost, bool) {
	host := hostOfRealm.Of(a.Realm())
	return host, host != nil
}

// initializeHostDefinedRealm makes a realm and gives its global object the globals of the host.
func (host *testHost) initializeHostDefinedRealm() *es.Realm {
	r := host.engine.InitializeHostDefinedRealm()
	hostOfRealm.Set(r, host)
	host.globals.Extend(r, r.GlobalObject())
	return r
}

// recordPrinted is the print function. It records the string value of its first argument, which an asynchronous test
// prints to report its end.
func (host *testHost) recordPrinted(a *es.Agent, args []value.Value) value.Value {
	host.printed = append(host.printed, es.ToString(a, es.Argument(args, 0)).ToGo())
	return value.Undefined()
}

// evalScript runs source text as a script in the realm of the function and returns its completion value. An early
// error throws.
func (host *testHost) evalScript(a *es.Agent, args []value.Value) value.Value {
	s, err := host.engine.ParseScript(es.ToString(a, es.Argument(args, 0)).ToWTF8(), a.Realm(), "evalScript")
	if err != nil {
		a.Throw(host.engine.EarlyError(err).Value())
	}
	return host.engine.ScriptEvaluation(s)
}

func (host *testHost) createRealm(a *es.Agent, _ []value.Value) value.Value {
	return host.initializeHostDefinedRealm().GlobalObject().Get(a, value.KeyFromGo("$262"), value.Undefined())
}

func (*testHost) detachArrayBuffer(a *es.Agent, args []value.Value) value.Value {
	buf, ok := es.AsArrayBuffer(a, es.Argument(args, 0))
	if !ok {
		a.ThrowTypeError(es.NotA("the array buffer of $262.detachArrayBuffer", es.Argument(args, 0),
			"an ArrayBuffer"))
	}
	buf.DetachArrayBuffer()
	return value.Null()
}
