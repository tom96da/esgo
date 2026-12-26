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

// unit is what the code of one unit shares. The function objects of the unit reach it through their code slots,
// so the code of an eval is freed with the last of its functions.
type unit struct {
	in        *Interp
	file      string
	templates []*ir.Template
	module    *exec.Module  // The record of module code, nil for scripts and eval code.
	referrer  exec.Referrer // The script or module of the code, which eval code takes from its caller.
	codes     exec.Codes
	funcs     map[*ir.Function]*function
	// The part of each realm's [[TemplateMap]] that holds the sites of this unit.
	templateObjects map[templateKey]*es.Object
	// The compiled cells of each list of visible bindings, which the direct evals of one scope share. Avoids compiling
	// the list again for each of them.
	evalCells map[*ir.EvalBinding][]func(frm *frame) *es.Cell
}

type templateKey struct {
	realm *es.Realm
	site  *ir.Template
}

//nolint:gochecknoglobals // a key interned once for the process
var keyName = value.KeyFromGo("name")

// prepare returns the record of a new unit, whose code is in the normal form for suspension points.
func (in *Interp) prepare(file string, templates []*ir.Template) *unit {
	rec := &unit{
		in: in, file: file, templates: templates, funcs: map[*ir.Function]*function{},
		templateObjects: map[templateKey]*es.Object{},
	}
	rec.codes.Stub = rec.stub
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
	if slot := code.layout.Special.Completion; slot >= 0 {
		result = frm.get(slot)
	}
	frm.release()
	a.Stack.Release(mark)
	a.Leave(saved, code.weight) // Avoids a defer per call, as the catch of a throw restores the depth and the realm.
	return result
}

// ScriptEvaluation runs the script record s, whose code is in the normal form, and gives its completion value or
// throws.
func (in *Interp) ScriptEvaluation(s *exec.Script) value.Value {
	r, script := s.Realm, s.ECMAScriptCode
	rec, _ := s.Prepared.(*unit) // The record keeps its unit, so that running it again shares the slots and the templates.
	if rec == nil {
		rec = in.prepare(script.File, script.Templates)
		rec.referrer = exec.Referrer{Script: s}
		s.Prepared = rec
	}
	fn := rec.compiled(script.Body)
	a := in.agent
	saved := a.Enter(r, 1)
	defs := exec.GlobalDeclarationInstantiation(a, script, r)
	a.Leave(saved, 1) // Avoids a defer per call, as the catch of a throw restores the depth and the realm.
	return in.runTop(r, fn, r.GlobalObject().Value(), nil, func(frm *frame) {
		frm.defs = defs
		for _, init := range script.Funcs {
			name := value.Intern(init.Target.Name)
			f := frm.closure(init.Fn, nil)
			exec.FinishFunction(a, f, init.Fn, nameValue(init.Fn.Name), "")
			r.CreateGlobalFunctionBinding(a, name, f.Value(), false)
		}
		for _, name := range script.VarNames {
			r.CreateGlobalVarBinding(a, value.Intern(name), false)
		}
	})
}

// createDynamicFunction is the part of CreateDynamicFunction that parses the source text of a function and creates it,
// in the global environment of the current realm and with the prototype that newTarget gives.
// An import() in its body takes the realm as its referrer, not the script or module that called the constructor.
func (in *Interp) createDynamicFunction(
	a *es.Agent, newTarget *es.Object, kind es.DynamicFunctionKind, params, body value.String,
) *es.Object {
	async := kind == es.AsyncFunction || kind == es.AsyncGeneratorFunction
	generator := kind == es.GeneratorFunction || kind == es.AsyncGeneratorFunction
	code, err := frontend.DynamicFunction(async, generator, params.ToWTF8(), body.ToWTF8(), in.features)
	if err != nil {
		a.Throw(EarlyError(a, err).Value())
	}
	fallback := es.FunctionPrototype
	switch kind {
	case es.GeneratorFunction:
		fallback = es.GeneratorFunctionPrototype
	case es.AsyncFunction:
		fallback = es.AsyncFunctionPrototype
	case es.AsyncGeneratorFunction:
		fallback = es.AsyncGeneratorFunctionPrototype
	case es.NormalFunction:
	}
	proto := es.GetPrototypeFromConstructor(a, newTarget, fallback)
	r := a.Realm()
	rec := in.prepare(code.File, code.Templates)
	rec.referrer = exec.Referrer{Realm: r}
	f := es.ObjectOf(in.runTop(r, rec.compiled(code.Body), r.GlobalObject().Value(), nil, nil))
	f.SetPrototypeOf(a, proto)
	f.DefineOwnProperty(a, keyName, es.DataDescriptor(nameValue("anonymous"), es.AttrConfigurable))
	return f
}

func (in *Interp) prepareModule(m *exec.Module) *unit {
	if rec, _ := m.Prepared.(*unit); rec != nil {
		return rec
	}
	rec := in.prepare(m.ECMAScriptCode.File, m.ECMAScriptCode.Templates)
	rec.module = m
	rec.referrer = exec.Referrer{Module: m}
	m.Prepared = rec
	return rec
}

func (in *Interp) Instantiate(a *es.Agent, m *exec.Module, src *ir.Function) *es.Function {
	rec := in.prepareModule(m)
	saved := a.Enter(m.Realm, 1)
	f := es.NewFunction(a, m.Realm.Intrinsic(exec.FunctionPrototype(src)), rec.codes.Of(src), m.Realm)
	es.SetFunctionLength(a, &f.Object, float64(src.Length))
	exec.FinishFunction(a, f, src, nameValue(src.Name), "")
	a.Leave(saved, 1) // Avoids a defer per call, as the catch of a throw restores the depth and the realm.
	return f
}

// ExecuteModule runs the body of m. It throws when capability is nil and settles capability otherwise.
func (in *Interp) ExecuteModule(a *es.Agent, m *exec.Module, capability *es.PromiseCapability) {
	code := in.prepareModule(m).compiled(m.ECMAScriptCode.Body)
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
	a.Leave(saved, code.weight) // Avoids a defer per call, as the catch of a throw restores the depth and the realm.
}
