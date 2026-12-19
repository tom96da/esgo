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
func hostOf(c *es.Agent, _ value.Value) (*testHost, bool) {
	host := hostOfRealm.Of(c.Realm())
	return host, host != nil
}

// initializeHostDefinedRealm makes a realm and gives its global object the globals of the host.
func (host *testHost) initializeHostDefinedRealm() *es.Realm {
	r := host.engine.InitializeHostDefinedRealm()
	hostOfRealm.Set(r, host)
	host.globals.Extend(r, r.Global())
	return r
}

// recordPrinted is the print function. It records the string value of its first argument, which an asynchronous test
// prints to report its end.
func (host *testHost) recordPrinted(c *es.Agent, args []value.Value) value.Value {
	host.printed = append(host.printed, es.ToString(c, es.Argument(args, 0)).ToGo())
	return value.Undefined()
}

// evalScript runs source text as a script in the realm of the function and returns its completion value. An early
// error throws.
func (host *testHost) evalScript(c *es.Agent, args []value.Value) value.Value {
	s, early := host.engine.ParseScript(c.Realm(), "evalScript", es.ToString(c, es.Argument(args, 0)).ToWTF8())
	if early != nil {
		c.Throw(early.Value())
	}
	return host.engine.ScriptEvaluation(s)
}

func (host *testHost) createRealm(c *es.Agent, _ []value.Value) value.Value {
	return host.initializeHostDefinedRealm().Global().Get(c, value.KeyFromGo("$262"), value.Undefined())
}

func (*testHost) detachArrayBuffer(c *es.Agent, args []value.Value) value.Value {
	buf, ok := es.AsArrayBuffer(c, es.Argument(args, 0))
	if !ok {
		c.ThrowTypeError(es.NotA("the argument", es.Argument(args, 0), "an ArrayBuffer"))
	}
	buf.Detach()
	return value.Null()
}
