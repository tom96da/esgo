// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

// Package engine puts esgo together for a host, which keeps only its own globals, the loading of module files and
// the running of jobs.
package engine

import (
	"github.com/tom96da/esgo/internal/builtins"
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/exec"
	"github.com/tom96da/esgo/internal/feature"
	"github.com/tom96da/esgo/internal/frontend"
	"github.com/tom96da/esgo/internal/interp"
	"github.com/tom96da/esgo/internal/value"
)

// Engine initializes realms and runs scripts and modules on one agent. It is used on the agent's goroutine only, and
// what it runs may throw as the agent's code does.
type Engine struct {
	agent    *es.Agent
	state    *exec.State
	tier     *interp.Interp
	features feature.Set
}

// New returns an engine for an agent and its state, whose hooks the host fills, and the proposals of features.
func New(a *es.Agent, state *exec.State, features feature.Set) *Engine {
	return &Engine{agent: a, state: state, tier: interp.New(a, state, features), features: features}
}

// InitializeHostDefinedRealm does the steps of InitializeHostDefinedRealm that come before the host's own global
// properties. It leaves the current realm as it is, so that a host can make a realm without entering it.
func (e *Engine) InitializeHostDefinedRealm() *es.Realm {
	r := es.NewRealm(e.agent)
	builtins.CreateIntrinsics(e.agent, r)
	builtins.SetDefaultGlobalBindings(r)
	return r
}

// ParseScript is ParseScript. It returns the script record of text in the realm r, or the error object of the
// current realm that its early error becomes.
func (e *Engine) ParseScript(r *es.Realm, name, text string) (*exec.Script, *es.Object) {
	code, err := frontend.Script(name, text, e.features)
	if err != nil {
		return nil, interp.EarlyError(e.agent, err)
	}
	return &exec.Script{Realm: r, Code: code}, nil
}

// ScriptEvaluation is ScriptEvaluation, which returns the completion value of s or throws.
func (e *Engine) ScriptEvaluation(s *exec.Script) value.Value {
	e.agent.Safepoint() // Keeps a terminated agent from running a script that reaches no other safepoint.
	return e.tier.ScriptEvaluation(s)
}

// ParseModule is ParseModule. It returns the module record of text in the realm r, or the error object of the
// current realm that its early error becomes.
func (e *Engine) ParseModule(r *es.Realm, name, text string) (*exec.Module, *es.Object) {
	code, err := frontend.Module(name, text, e.features)
	if err != nil {
		return nil, interp.EarlyError(e.agent, err)
	}
	return exec.NewModule(code, r), nil
}

// ParseJSONModule is ParseJSONModule. It returns the record of a module in the realm r whose default export is the
// value of the JSON text, or what parsing it threw.
func (e *Engine) ParseJSONModule(r *es.Realm, text string) (*exec.Module, *es.Throw) {
	a := e.agent
	saved := a.Realm()
	defer a.SetRealm(saved)
	a.SetRealm(r)
	var module *exec.Module
	thrown := a.Catch(func() {
		source, ok := value.FromGo(text)
		if !ok {
			es.ThrowInvalidStringLength(a)
		}
		module = exec.CreateDefaultExportSyntheticModule(r, builtins.ParseJSON(a, source))
	})
	return module, thrown
}

// LoadRequestedModules loads the graph of m through the host's hook and returns the promise that settles when it
// is loaded.
func (e *Engine) LoadRequestedModules(m *exec.Module) *es.Object {
	return exec.LoadRequestedModules(e.agent, e.state, m)
}

// Link links the loaded graph of m, or throws.
func (e *Engine) Link(m *exec.Module) { exec.Link(e.agent, m, e.tier) }

// Evaluate evaluates the linked graph of m and returns the promise of its evaluation.
func (e *Engine) Evaluate(m *exec.Module) *es.Object {
	e.agent.Safepoint() // Keeps a terminated agent from running a module that reaches no other safepoint.
	return exec.Evaluate(e.agent, e.state, m, e.tier)
}
