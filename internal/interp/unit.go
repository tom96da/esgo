// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package interp

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/exec"
	"github.com/tom96da/esgo/internal/frontend"
	"github.com/tom96da/esgo/internal/ir"
	"github.com/tom96da/esgo/internal/value"
)

// prepare returns the unit record of a unit in the normal form for suspension points. The record of a script or
// module is kept, so that running it again shares its code slots and template objects.
func (in *Interp) prepare(file string, templates []*ir.Template, body *ir.Function, keep bool) *unit {
	if rec := in.units[body]; rec != nil {
		return rec
	}
	rec := &unit{
		in: in, file: file, templates: templates, funcs: map[*ir.Function]*function{},
		templateObjects: map[templateKey]*es.Object{},
	}
	rec.codes.Stub = rec.stub
	if keep {
		in.units[body] = rec
	}
	return rec
}

// runTop runs top-level code in the realm r with this value and captures, and returns the completion of its body.
// Before the body runs, declare instantiates its declarations in the frame.
func (in *Interp) runTop(r *es.Realm, code *function, this value.Value, caps []*es.Cell,
	declare func(frm *frame),
) value.Value {
	a := in.agent
	saved := a.Enter(r, code.weight)
	frm, mark := code.push(a, nil, caps)
	code.prologue(frm, this, nil, value.Undefined())
	if declare != nil {
		declare(frm)
	}
	code.body(frm)
	result := value.Undefined()
	if code.src.Completion != nil {
		result = frm.get(code.src.Completion.Index)
	}
	frm.release()
	a.Stack.Release(mark)
	a.Leave(saved, code.weight)
	return result
}

// ScriptEvaluation runs the script record s, whose code is in the normal form, and gives its completion value or
// throws.
func (in *Interp) ScriptEvaluation(s *exec.Script) value.Value {
	r, script := s.Realm, s.Code
	rec := in.prepare(script.File, script.Templates, script.Body, true)
	rec.referrer = exec.Referrer{Script: s}
	fn := rec.compiled(script.Body)
	a := in.agent
	saved := a.Enter(r, 1)
	defs := exec.GlobalDeclarationInstantiation(a, r, script)
	a.Leave(saved, 1)
	return in.runTop(r, fn, r.Global().Value(), nil, func(frm *frame) {
		frm.defs = defs
		for _, init := range script.Funcs {
			name := value.Intern(init.Target.Name)
			f := frm.closure(init.Fn, nil)
			exec.FinishFunction(a, f, init.Fn, nameValue(init.Fn.Name), "")
			r.CreateGlobalFunctionBinding(a, name, f.Value(), false)
		}
		for _, name := range script.VarNames {
			if !ir.DeclaresFunc(script.Funcs, name) {
				r.CreateGlobalVarBinding(a, value.Intern(name), false)
			}
		}
	})
}

// createDynamicFunction is the part of CreateDynamicFunction that parses the source text of a function and creates it,
// in the global environment of the current realm and with the prototype that newTarget gives.
// An import() in its body takes the realm as its referrer, not the script or module that called the constructor.
func (in *Interp) createDynamicFunction(a *es.Agent, params, body value.String, newTarget *es.Object) *es.Object {
	code, err := frontend.DynamicFunction(params.ToWTF8(), body.ToWTF8(), in.features)
	if err != nil {
		a.Throw(EarlyError(a, err).Value())
	}
	proto := es.GetPrototypeFromConstructor(a, newTarget, es.FunctionPrototype)
	r := a.Realm()
	rec := in.prepare(code.File, code.Templates, code.Body, false)
	rec.referrer = exec.Referrer{Realm: r}
	f := es.ObjectOf(in.runTop(r, rec.compiled(code.Body), r.Global().Value(), nil, nil))
	f.SetPrototypeOf(a, proto)
	f.DefineOwnProperty(a, value.KeyFromGo("name"), es.DataDescriptor(nameValue("anonymous"), es.AttrConfigurable))
	return f
}

// prepareModule prepares the unit of a module record.
func (in *Interp) prepareModule(m *exec.Module) *unit {
	rec := in.prepare(m.Code.File, m.Code.Templates, m.Code.Body, true)
	rec.module = m
	rec.referrer = exec.Referrer{Module: m}
	return rec
}

// Instantiate creates the function object of a hoisted function declaration of a module.
func (in *Interp) Instantiate(a *es.Agent, m *exec.Module, src *ir.Function) *es.Function {
	rec := in.prepareModule(m)
	saved := a.Enter(m.Realm, 1)
	f := es.NewFunction(a, m.Realm.Intrinsic(exec.FunctionPrototype(src)), rec.codes.Of(src), m.Realm)
	es.SetFunctionLength(a, &f.Object, float64(src.Length))
	exec.FinishFunction(a, f, src, nameValue(src.Name), "")
	a.Leave(saved, 1)
	return f
}

// ExecuteModule runs the body of m. It throws when capability is nil and settles capability otherwise.
func (in *Interp) ExecuteModule(a *es.Agent, m *exec.Module, capability *es.PromiseCapability) {
	code := in.prepareModule(m).compiled(m.Code.Body)
	if capability == nil {
		in.runTop(m.Realm, code, value.Undefined(), nil, nil)
		return
	}
	saved := a.Enter(m.Realm, code.weight)
	act := code.newActivation(a, nil, m.Realm)
	act.capability = capability
	if thrown := a.Catch(func() { code.prologue(act.frm, value.Undefined(), nil, value.Undefined()) }); thrown != nil {
		es.Call(a, capability.Reject, value.Undefined(), thrown.Value)
	} else {
		act.step(a, es.CompletionNormal, value.Undefined())
	}
	a.Leave(saved, code.weight)
}
