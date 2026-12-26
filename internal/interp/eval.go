// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package interp

import (
	"errors"
	"slices"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/exec"
	"github.com/tom96da/esgo/internal/frontend"
	"github.com/tom96da/esgo/internal/ir"
	"github.com/tom96da/esgo/internal/lower"
	"github.com/tom96da/esgo/internal/syntax"
	"github.com/tom96da/esgo/internal/value"
)

// evalCall is what a direct eval hands to its eval code.
type evalCall struct {
	ctx      *lower.EvalContext
	cells    []*es.Cell // The cells of ctx.Visible.
	varEnv   *es.Object // The variable object of non-strict eval code in a function, nil for the global one.
	inModule bool
	referrer exec.Referrer // The script or module of the caller of a direct eval, and none for an indirect eval.
}

// directEvalSite is a compiled DirectEval.
type directEvalSite struct {
	ctx         *lower.EvalContext
	callee      *binding
	calleeValue expr
	// The callee is a temporary holding the reference that %MakeReference made of a dynamic name, which gives the
	// this value of an ordinary call.
	thisFromTemp bool
	args         *argList
	cells        []func(frm *frame) *es.Cell
	varEnv       *binding
	inModule     bool
}

func (cp *compiler) directEval(node *ir.DirectEval) expr {
	site := &directEvalSite{
		ctx: lower.DirectEvalContext(node), callee: cp.binding(node.Callee), args: cp.args(node.Args),
		cells: cp.evalCells(node.Visible), inModule: cp.unit.module != nil,
	}
	if node.CalleeValue != nil {
		site.calleeValue = cp.expr(node.CalleeValue)
		site.thisFromTemp = node.Callee.Kind == ir.RefLocal && node.Callee.Local.Kind == ir.LocalTemp
	}
	if node.VarEnv != nil {
		site.varEnv = cp.binding(*node.VarEnv)
	}
	return site.run
}

func (cp *compiler) evalCells(visible []ir.EvalBinding) []func(frm *frame) *es.Cell {
	if len(visible) == 0 {
		return nil
	}
	if cells, ok := cp.unit.evalCells[&visible[0]]; ok {
		return cells
	}
	cells := make([]func(frm *frame) *es.Cell, len(visible))
	for i, b := range visible {
		cells[i] = cp.cell(b.Ref)
	}
	if cp.unit.evalCells == nil {
		cp.unit.evalCells = map[*ir.EvalBinding][]func(frm *frame) *es.Cell{}
	}
	cp.unit.evalCells[&visible[0]] = cells
	return cells
}

// calleeAndThis gives the callee and the this value of an ordinary call.
func (site *directEvalSite) calleeAndThis(frm *frame) (value.Value, value.Value) {
	if site.calleeValue == nil {
		p := site.callee.resolveBinding(frm)
		return site.callee.getAt(frm, p), withBaseObject(p)
	}
	f, this := site.calleeValue(frm), value.Undefined()
	if site.thisFromTemp {
		this = referenceOf(site.callee.read(frm)).thisValue()
	}
	return f, this
}

func (site *directEvalSite) run(frm *frame) value.Value {
	a := frm.agent
	callee, this := site.calleeAndThis(frm)
	mark := a.Stack.Mark()
	list := site.args.eval(frm)
	if eval := a.Realm().Intrinsic(es.Eval); eval == nil || !value.SameValue(callee, eval.Value()) {
		o := es.ObjectOf(callee)
		if o == nil || !o.IsCallable() {
			es.ThrowNotCallable(a, "eval", "", callee)
		}
		result := es.Call(a, callee, this, list...)
		a.Stack.Release(mark)
		return result
	}
	if len(list) == 0 {
		a.Stack.Release(mark)
		return value.Undefined()
	}
	call := &evalCall{
		ctx: site.ctx, cells: make([]*es.Cell, len(site.cells)), inModule: site.inModule, referrer: frm.fn.unit.referrer,
	}
	for i, cell := range site.cells {
		call.cells[i] = cell(frm)
	}
	if site.varEnv != nil {
		call.varEnv = es.ObjectOf(site.varEnv.read(frm))
	}
	x := list[0]
	a.Stack.Release(mark)
	return frm.fn.in.performEval(x, call)
}

// cell compiles the cell of a boxed binding.
func (cp *compiler) cell(r ir.Ref) func(frm *frame) *es.Cell {
	switch r.Kind {
	case ir.RefLocal:
		slot := r.Local.Index
		return func(frm *frame) *es.Cell { return es.CellOf(frm.slots[slot]) }
	case ir.RefCapture:
		i := r.Index
		return func(frm *frame) *es.Cell { return frm.caps[i] }
	case ir.RefCell:
		cell := cp.unit.module.Environment[r.Name]
		return func(*frame) *es.Cell { return cell }
	case ir.RefNone, ir.RefGlobal, ir.RefDynamic:
	}
	return func(*frame) *es.Cell { return &es.Cell{V: value.Undefined()} }
}

// performEval is PerformEval.
func (in *Interp) performEval(x value.Value, call *evalCall) value.Value {
	if !x.IsString() {
		return x
	}
	a := in.agent
	r := a.Realm()
	code, err := frontend.Eval("eval", x.Str().ToWTF8(), call.ctx, in.features)
	if err != nil {
		a.Throw(EarlyError(a, err).Value())
	}
	rec := in.prepare(code.File, code.Templates)
	rec.referrer = call.referrer
	body := rec.compiled(code.Body)
	caps := make([]*es.Cell, len(code.Body.Captures))
	for i, j := range code.Outer {
		caps[i] = call.cells[j]
	}
	this := r.GlobalObject().Value()
	if call.ctx.Direct && call.inModule {
		this = value.Undefined()
	}
	return in.runTop(r, body, this, caps, func(frm *frame) {
		frm.defs = evalDeclarationInstantiation(frm, code, call)
	})
}

// EarlyError returns the error object of the current realm that an error of the frontend becomes.
func EarlyError(a *es.Agent, err error) *es.Object {
	for _, limit := range [...]error{syntax.ErrNesting, syntax.ErrTooLarge} {
		if errors.Is(err, limit) { // A limit of the implementation is no early error.
			return es.NewError(a, es.RangeError, limit.Error())
		}
	}
	return es.NewError(a, es.SyntaxError, syntaxMessage(err))
}

// syntaxMessage returns the message of an early error without its position.
func syntaxMessage(err error) string {
	if e, ok := errors.AsType[*syntax.Error](err); ok {
		return e.Msg
	}
	return err.Error()
}

// evalDeclarationInstantiation is EvalDeclarationInstantiation. It returns the names that functions in blocks declared
// as vars (B.3.2).
func evalDeclarationInstantiation(frm *frame, code *ir.Eval, call *evalCall) map[string]bool {
	global := !code.Strict && call.varEnv == nil
	checkEvalDeclarations(frm.agent, code, call, global)
	defs := map[string]bool{}
	if !code.Strict {
		for _, n := range code.AnnexBNames {
			defs[n] = annexBDefinable(frm.agent, call, global, n)
			if defs[n] {
				declareEvalVar(frm, call, global, n)
			}
		}
	}
	for _, init := range code.Funcs {
		declareEvalFunction(frm, code, call, global, init)
	}
	if !code.Strict {
		for _, n := range code.VarNames {
			declareEvalVar(frm, call, global, n)
		}
	}
	return defs
}

// checkEvalDeclarations throws when a var of eval code conflicts with a lexical declaration or cannot be created.
func checkEvalDeclarations(a *es.Agent, code *ir.Eval, call *evalCall, global bool) {
	r := a.Realm()
	if !code.Strict {
		for _, n := range append(slices.Clone(code.VarNames), exec.FuncNames(code.Funcs)...) {
			if global && r.HasLexicalDeclaration(value.Intern(n)) || lexicallyVisible(call, n) {
				a.ThrowSyntaxError("the variable " + es.QuoteName(n) + " of eval code conflicts with a lexical declaration")
			}
		}
	}
	if global {
		exec.CheckGlobalDefinable(a, r, code.Funcs, code.VarNames)
	}
}

// annexBDefinable reports whether a function in a block of non-strict eval code gets a var of its name.
func annexBDefinable(a *es.Agent, call *evalCall, global bool, n string) bool {
	if lexicallyVisible(call, n) {
		return false
	}
	if !global {
		return true
	}
	name := value.Intern(n)
	return !a.Realm().HasLexicalDeclaration(name) && a.Realm().CanDeclareGlobalVar(a, name)
}

// declareEvalFunction creates a function declaration of eval code in its variable environment.
func declareEvalFunction(frm *frame, code *ir.Eval, call *evalCall, global bool, init ir.FuncInit) {
	a := frm.agent
	fobj := frm.closure(init.Fn, nil)
	exec.FinishFunction(a, fobj, init.Fn, nameValue(init.Fn.Name), "")
	name := value.Intern(init.Target.Name)
	k := value.AtomKey(name)
	switch {
	case global:
		a.Realm().CreateGlobalFunctionBinding(a, name, fobj.Value(), true)
	case init.Target.Kind == ir.RefDynamic && call.varEnv != nil:
		if es.HasOwnProperty(a, call.varEnv, k) {
			es.Set(a, call.varEnv, k, fobj.Value(), false)
		} else {
			es.CreateDataPropertyOrThrow(a, call.varEnv, k, fobj.Value())
		}
	default:
		comp := &compiler{in: frm.fn.in, fn: frm.fn, src: code.Body, unit: frm.fn.unit}
		comp.binding(init.Target).initializeBinding(frm, fobj.Value())
	}
}

// lexicallyVisible reports whether a lexical declaration between the eval and its variable scope has the name n.
func lexicallyVisible(call *evalCall, n string) bool {
	for _, b := range call.ctx.Visible {
		if b.Lexical && b.Name == n {
			return true
		}
	}
	return false
}

// declareEvalVar creates a var of non-strict eval code in its variable environment unless it has the binding.
func declareEvalVar(frm *frame, call *evalCall, global bool, n string) {
	a := frm.agent
	name := value.Intern(n)
	if global {
		a.Realm().CreateGlobalVarBinding(a, name, true)
		return
	}
	if call.varEnv == nil || es.HasOwnProperty(a, call.varEnv, value.AtomKey(name)) {
		return
	}
	for _, b := range call.ctx.Visible {
		if b.InVarEnv && b.Name == n {
			return
		}
	}
	es.CreateDataPropertyOrThrow(a, call.varEnv, value.AtomKey(name), value.Undefined())
}
