// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package interp

import (
	"errors"

	"github.com/tom96da/esgo/internal/irnorm"
	"github.com/tom96da/esgo/internal/scope"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/exec"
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

// NewEval returns %eval% of the realm r and records it as the realm's intrinsic. The host defines the global
// property.
func (in *Interp) NewEval(r *es.Realm) *es.Function {
	name, _ := value.FromGo("eval")
	f := es.NewNative(in.agent, r, name.Value(), 1, func(_ *es.Agent, _ value.Value, args []value.Value) value.Value {
		if len(args) == 0 {
			return value.Undefined()
		}
		return in.performEval(args[0], &evalCall{ctx: lower.IndirectEvalContext()})
	})
	r.SetIntrinsic(es.Eval, &f.Object)
	return f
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
		cells: make([]func(frm *frame) *es.Cell, len(node.Visible)), inModule: cp.unit.module != nil,
	}
	if node.CalleeValue != nil {
		site.calleeValue = cp.expr(node.CalleeValue)
		site.thisFromTemp = node.Callee.Kind == ir.RefLocal && node.Callee.Local.Kind == ir.LocalTemp
	}
	for i, b := range node.Visible {
		site.cells[i] = cp.cell(b.Ref)
	}
	if node.VarEnv != nil {
		site.varEnv = cp.binding(*node.VarEnv)
	}
	return site.run
}

// calleeAndThis gives the callee and the this value of an ordinary call.
func (site *directEvalSite) calleeAndThis(frm *frame) (value.Value, value.Value) {
	if site.calleeValue == nil {
		p := site.callee.resolve(frm)
		return site.callee.getAt(frm, p), thisAt(p)
	}
	f, this := site.calleeValue(frm), value.Undefined()
	if site.thisFromTemp {
		this = referenceOf(site.callee.read(frm)).thisValue()
	}
	return f, this
}

func (site *directEvalSite) run(frm *frame) value.Value {
	c := frm.c
	callee, this := site.calleeAndThis(frm)
	mark := c.Stack.Mark()
	list := site.args.eval(frm)
	if eval := c.Realm().Intrinsic(es.Eval); eval == nil || !value.SameValue(callee, eval.Value()) {
		o := es.ObjectOf(callee)
		if o == nil || !o.IsCallable() {
			es.ThrowNotCallable(c, "eval", callee)
		}
		result := es.Call(c, callee, this, list...)
		c.Stack.Release(mark)
		return result
	}
	if len(list) == 0 {
		c.Stack.Release(mark)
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
	c.Stack.Release(mark)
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
	c := in.agent
	r := c.Realm()
	code, err := in.parseEval(x.Str().ToWTF8(), call.ctx)
	if errors.Is(err, syntax.ErrNesting) {
		c.ThrowRangeError(syntaxMessage(err))
	}
	if err != nil {
		c.ThrowSyntaxError(syntaxMessage(err))
	}
	rec := in.prepare(code.File, code.Templates, code.Body, false)
	rec.referrer = call.referrer
	body := rec.compiled(code.Body)
	caps := make([]*es.Cell, len(code.Body.Captures))
	for i, j := range code.Outer {
		caps[i] = call.cells[j]
	}
	this := r.Global().Value()
	if call.ctx.Direct && call.inModule {
		this = value.Undefined()
	}
	return in.runTop(r, body, this, caps, func(frm *frame) {
		frm.defs = evalDeclarationInstantiation(frm, code, call)
	})
}

// parseEval parses, analyzes, lowers and normalizes eval code, which is WTF-8, in the context of its eval, and returns
// the first early error it finds.
func (in *Interp) parseEval(text string, ctx *lower.EvalContext) (*ir.Eval, error) {
	syntaxOptions, scopeOptions := ctx.Options()
	syntaxOptions.Features = in.features
	prog, err := syntax.Parse(syntax.NewFile("eval", text), syntaxOptions)
	if err != nil {
		return nil, err
	}
	info, err := scope.Analyze(prog, scopeOptions)
	if err != nil {
		return nil, err
	}
	code := lower.Eval(info, ctx)
	irnorm.Unit(code)
	return code, nil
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
	checkEvalDeclarations(frm.c, code, call, global)
	defs := map[string]bool{}
	if !code.Strict {
		for _, n := range code.AnnexBNames {
			defs[n] = annexBDefinable(frm.c, call, global, n)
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
			if !ir.DeclaresFunc(code.Funcs, n) {
				declareEvalVar(frm, call, global, n)
			}
		}
	}
	return defs
}

// checkEvalDeclarations throws when a var of eval code conflicts with a lexical declaration or cannot be created.
func checkEvalDeclarations(c *es.Agent, code *ir.Eval, call *evalCall, global bool) {
	r := c.Realm()
	if !code.Strict {
		for _, n := range code.VarNames {
			if global && r.HasLexicalDeclaration(value.Intern(n)) || lexicallyVisible(call, n) {
				c.ThrowSyntaxError("the variable " + es.QuoteName(n) + " of eval code conflicts with a lexical declaration")
			}
		}
	}
	if global {
		exec.CheckGlobalDefinable(c, r, code.Funcs, code.VarNames)
	}
}

// annexBDefinable reports whether a function in a block of non-strict eval code gets a var of its name.
func annexBDefinable(c *es.Agent, call *evalCall, global bool, n string) bool {
	if lexicallyVisible(call, n) {
		return false
	}
	if !global {
		return true
	}
	name := value.Intern(n)
	return !c.Realm().HasLexicalDeclaration(name) && c.Realm().CanDeclareGlobalVar(c, name)
}

// declareEvalFunction creates a function declaration of eval code in its variable environment.
func declareEvalFunction(frm *frame, code *ir.Eval, call *evalCall, global bool, init ir.FuncInit) {
	c := frm.c
	fobj := frm.closure(init.Fn, nil)
	exec.FinishFunction(c, fobj, init.Fn, nameValue(init.Fn.Name), "")
	k := value.KeyFromGo(init.Target.Name)
	switch {
	case global:
		c.Realm().CreateGlobalFunctionBinding(c, k.Atom(), fobj.Value(), true)
	case init.Target.Kind == ir.RefDynamic && call.varEnv != nil:
		if es.HasOwnProperty(c, call.varEnv, k) {
			es.Set(c, call.varEnv, k, fobj.Value(), false)
		} else {
			es.CreateDataPropertyOrThrow(c, call.varEnv, k, fobj.Value())
		}
	default:
		comp := &compiler{in: frm.fn.in, fn: frm.fn, src: code.Body, unit: frm.fn.unit}
		comp.binding(init.Target).initialize(frm, fobj.Value())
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
	c := frm.c
	name := value.Intern(n)
	if global {
		c.Realm().CreateGlobalVarBinding(c, name, true)
		return
	}
	if call.varEnv == nil || es.HasOwnProperty(c, call.varEnv, value.AtomKey(name)) {
		return
	}
	for _, b := range call.ctx.Visible {
		if b.InVarEnv && b.Name == n {
			return
		}
	}
	es.CreateDataPropertyOrThrow(c, call.varEnv, value.AtomKey(name), value.Undefined())
}
