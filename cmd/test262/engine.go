// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package main

import (
	"time"

	"github.com/tom96da/esgo/internal/engine"
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/exec"
	"github.com/tom96da/esgo/internal/test262"
	"github.com/tom96da/esgo/internal/value"
)

// esgo runs a test in esgo with the host that Test262 expects.
type esgo struct{}

func (esgo) HostFeatures() []string { return nil }

func (esgo) HasIntl() bool { return false }

// Run runs a test on an agent of its own, so that the tests of the goroutine pool share nothing.
func (esgo) Run(t *test262.Test) test262.Result {
	start := time.Now()
	a := es.NewAgent()
	a.SetCanBlock(t.CanBlock)
	state := &exec.State{}
	host := &testHost{
		agent: a, engine: engine.New(a, state, t.Features), test: t, modules: map[moduleKey]*exec.Module{},
		paths: map[*exec.Module]string{}, globals: &hostGlobals,
	}
	state.Hooks.LoadImportedModule = host.hostLoadImportedModule
	state.Hooks.SupportedImportAttributes = []string{typeAttribute}
	a.SetRealm(host.initializeHostDefinedRealm())
	for _, inc := range t.Harness {
		if err := host.script(inc.Name, inc.Source); err != nil {
			fault := "harness " + inc.Name + ": " + err.Type + ": " + err.Message
			return test262.Result{Fault: fault, Setup: time.Since(start)}
		}
	}
	setup := time.Since(start)
	result := host.body()
	if result.Error == nil {
		if thrown := a.RunMicrotasks(); thrown != nil {
			result.Error = host.thrown(test262.Runtime, thrown.Value)
		}
	}
	result.Printed, result.Setup = host.printed, setup
	return result
}

// testHost is the host of one test, with its agent and what the test did.
type testHost struct {
	agent   *es.Agent
	engine  *engine.Engine
	test    *test262.Test
	modules map[moduleKey]*exec.Module
	paths   map[*exec.Module]string
	printed []string
	globals *es.BuiltinObject[*testHost] // A method of it that named the definition would make an initialization cycle.
}

// body runs the test's own code as a script or, in module mode, as the module of its file.
func (host *testHost) body() test262.Result {
	if host.test.Mode == test262.Module {
		return host.module()
	}
	return test262.Result{Error: host.script(host.test.Path, host.test.Source)}
}

func (host *testHost) module() test262.Result {
	a := host.agent
	fail := func(phase test262.Phase, v value.Value) test262.Result {
		return test262.Result{Error: host.thrown(phase, v)}
	}
	module, err := host.engine.ParseModule(host.test.Source, a.Realm(), host.test.Path)
	if err != nil {
		return fail(test262.Parse, host.engine.EarlyError(err).Value())
	}
	host.add(moduleKey{realm: a.Realm(), path: host.test.File}, module)
	// The modules load as the host's hook is called, so the promise has settled.
	if state, reason := es.PromiseStateOf(host.engine.LoadRequestedModules(module)); state == es.PromiseRejected {
		return fail(test262.Resolution, reason)
	}
	if thrown := a.Catch(func() { host.engine.Link(module) }); thrown != nil {
		return fail(test262.Resolution, thrown.Value)
	}
	promise := host.engine.Evaluate(module)
	if thrown := a.RunMicrotasks(); thrown != nil {
		return fail(test262.Runtime, thrown.Value)
	}
	switch state, reason := es.PromiseStateOf(promise); state {
	case es.PromiseRejected:
		return fail(test262.Runtime, reason)
	case es.PromisePending:
		return test262.Result{Fault: "the evaluation of the module did not end"}
	case es.PromiseFulfilled:
	}
	return test262.Result{}
}

// script parses and runs a script in the current realm, and returns its early error or the exception that ends it.
func (host *testHost) script(name, text string) *test262.Error {
	a := host.agent
	s, err := host.engine.ParseScript(text, a.Realm(), name)
	if err != nil {
		return host.thrown(test262.Parse, host.engine.EarlyError(err).Value())
	}
	if thrown := a.Catch(func() { host.engine.ScriptEvaluation(s) }); thrown != nil {
		return host.thrown(test262.Runtime, thrown.Value)
	}
	return nil
}

// thrown describes a thrown value by the name of its constructor and by its own message.
func (host *testHost) thrown(phase test262.Phase, v value.Value) *test262.Error {
	name := es.DescribeValue(v)
	if ctor, ok := es.ConstructorName(host.agent, v); ok {
		name = ctor
	}
	return &test262.Error{Phase: phase, Type: name, Message: es.OwnMessage(host.agent, v)}
}
