// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package lower

import (
	"slices"
	"strings"

	"github.com/tom96da/esgo/internal/ir"
	"github.com/tom96da/esgo/internal/scope"
	"github.com/tom96da/esgo/internal/syntax"
)

// EvalContext is what eval code learns from the call that runs it. An indirect eval has no visible bindings, no
// variable object and the kind of a script.
type EvalContext struct {
	Direct  bool
	Strict  bool // The caller is strict.
	Visible []ir.EvalBinding
	// VarEnv is the index in Visible of the variable object that takes the var declarations of non-strict eval code,
	// and -1 for the global object.
	VarEnv                  int
	FuncKind                ir.FuncKind
	InClassFieldInitializer bool
	InParams                bool
}

// DirectEvalContext returns the context that the direct eval site passes to its eval code.
func DirectEvalContext(site *ir.DirectEval) *EvalContext {
	ctx := &EvalContext{
		Direct: true, Strict: site.Strict, Visible: site.Visible, VarEnv: -1, FuncKind: site.FuncKind,
		InClassFieldInitializer: site.InClassFieldInitializer, InParams: site.InParams,
	}
	if site.VarEnv != nil {
		for i, b := range site.Visible {
			if b.Ref.Kind == site.VarEnv.Kind && b.Ref.Local == site.VarEnv.Local && b.Ref.Index == site.VarEnv.Index {
				ctx.VarEnv = i
				break
			}
		}
	}
	return ctx
}

// IndirectEvalContext returns the context of an indirect eval.
func IndirectEvalContext() *EvalContext { return &EvalContext{VarEnv: -1, FuncKind: ir.FuncScript} }

// Options returns the options that parse and analyze eval code in ctx. The caller adds the features.
func (ctx *EvalContext) Options() (syntax.Options, scope.Options) {
	parse := syntax.Options{Strict: ctx.Strict}
	analyze := scope.Options{Eval: true, Strict: ctx.Strict}
	if !ctx.Direct {
		return parse, analyze
	}
	eval := &syntax.EvalContext{
		InFunction:              !ctx.FuncKind.IsTop(),
		InDerivedConstructor:    ctx.FuncKind == ir.FuncDerivedCtor,
		InClassFieldInitializer: ctx.InClassFieldInitializer,
	}
	outer := make([]scope.OuterEntry, 0, len(ctx.Visible))
	for _, b := range ctx.Visible {
		entry := scope.OuterEntry{Name: b.Name, Lexical: b.Lexical}
		switch b.Kind {
		case ir.LocalWithObject:
			entry.Kind = scope.OuterWith
		case ir.LocalEvalVars:
			entry.Kind = scope.OuterEvalVars
		case ir.LocalPrivateName:
			entry.Kind = scope.OuterPrivate
			eval.PrivateNames = append(eval.PrivateNames, b.Name)
		case ir.LocalThis, ir.LocalNewTarget, ir.LocalHomeObject, ir.LocalSelf:
			entry.Kind = scope.OuterSpecial
			eval.InMethod = eval.InMethod || b.Kind == ir.LocalHomeObject
		case ir.LocalVar, ir.LocalLet, ir.LocalConst, ir.LocalClass, ir.LocalClassInner, ir.LocalFunctionName,
			ir.LocalParam, ir.LocalCatch, ir.LocalUsing, ir.LocalTemp, ir.LocalArguments:
			entry.Kind = scope.OuterBinding
			entry.Uninit = outerUninit(b.Kind)
		}
		outer = append(outer, entry)
	}
	parse.Eval = eval
	analyze.Outer = outer
	return parse, analyze
}

// outerUninit reports whether a binding of kind that eval code sees may be in its temporal dead zone.
func outerUninit(kind ir.LocalKind) bool {
	switch kind {
	case ir.LocalLet, ir.LocalConst, ir.LocalClass, ir.LocalClassInner, ir.LocalUsing, ir.LocalParam, ir.LocalCatch,
		ir.LocalThis:
		return true
	case ir.LocalVar, ir.LocalFunctionName, ir.LocalTemp, ir.LocalNewTarget, ir.LocalHomeObject,
		ir.LocalArguments, ir.LocalSelf, ir.LocalPrivateName, ir.LocalWithObject, ir.LocalEvalVars:
	}
	return false
}

// Eval lowers eval code that Analyze analyzed with the options of ctx.
func Eval(info *scope.Info, ctx *EvalContext) *ir.Eval {
	l := newLowerer(info)
	l.eval = ctx
	return l.evalUnit()
}

func (l *lowerer) evalUnit() *ir.Eval {
	info, ctx := l.info, l.eval
	prog := info.Program
	body := l.newFunc(ir.FuncEval, "", prog.Span)
	body.Strict = info.TopFunction.Strict
	unit := &ir.Eval{File: prog.File.Name, Strict: body.Strict, Direct: ctx.Direct, Body: body}
	funcCtx := l.enter(body)
	funcCtx.completion = body.NewLocal(body.ParamScope, "%completion", ir.LocalTemp, body.P)
	body.Completion = funcCtx.completion
	// The functions that EvalDeclarationInstantiation creates close over the top-level lexical declarations.
	l.declareScope(info.Top, body.ParamScope)
	funcCtx.temps = body.Body.Scope
	if body.Strict {
		for _, decl := range info.TopFuncs {
			local := l.locals[info.Top.Names[decl.Name.Name]]
			unit.Funcs = append(unit.Funcs, ir.FuncInit{Target: ir.RefTo(body, local), Fn: l.function(decl, "")})
		}
	} else {
		unit.VarNames = append(unit.VarNames, info.VarNames...)
		for _, decl := range info.TopFuncs {
			unit.Funcs = append(unit.Funcs, ir.FuncInit{Target: l.varEnvRef(decl.Name.Name), Fn: l.function(decl, "")})
		}
		for _, name := range info.AnnexBNames {
			if !l.lexicalBetween(name) {
				unit.AnnexBNames = append(unit.AnnexBNames, name)
			}
		}
	}
	body.Body.List = l.stmtList(prog.Body)
	l.leave()
	unit.Templates = l.templates
	unit.Outer = l.outerIndexes(body)
	return unit
}

// outerIndexes returns, for each capture of the eval body, the index of the visible binding it captures.
func (l *lowerer) outerIndexes(body *ir.Function) []int {
	index := make(map[*ir.Local]int, len(l.outer))
	for i, local := range l.outer {
		index[local] = i
	}
	out := make([]int, len(body.Captures))
	for j, c := range body.Captures {
		out[j] = index[c.Local]
	}
	return out
}

// visibleIndex returns the index of the visible binding with the name and kind, and -1 when there is none.
func (l *lowerer) visibleIndex(name string, kind ir.LocalKind) int {
	if l.eval == nil {
		return -1
	}
	for i, b := range l.eval.Visible {
		if b.Name == name && b.Kind == kind {
			return i
		}
	}
	return -1
}

// lexicalBetween reports whether the caller of non-strict eval code declares name in an environment between the call
// and its variable environment, where EvalDeclarationInstantiation does not copy a function in a block out (B.3.2).
func (l *lowerer) lexicalBetween(name string) bool {
	end := len(l.eval.Visible)
	if l.eval.VarEnv >= 0 {
		end = l.eval.VarEnv
	}
	for _, b := range l.eval.Visible[:end] {
		if b.Name == name && b.Lexical {
			return true
		}
	}
	return false
}

// varEnvRef returns the reference to name in the variable environment of non-strict eval code, which is a var or a
// parameter of the calling function, a property of its variable object, or a global.
func (l *lowerer) varEnvRef(name string) ir.Ref {
	ctx := l.eval
	if ctx.VarEnv < 0 {
		r := ir.GlobalRef(name)
		r.Check = false
		return r
	}
	for i, b := range ctx.Visible[:ctx.VarEnv] {
		if b.Name != name || b.Lexical {
			continue
		}
		if b.Kind == ir.LocalVar || b.Kind == ir.LocalParam || b.Kind == ir.LocalArguments {
			r := l.outerRef(i)
			r.Check = false
			return r
		}
	}
	fallback := ir.GlobalRef(name)
	fallback.Check = false
	return ir.Ref{Kind: ir.RefDynamic, Name: name, Dynamic: []ir.Ref{l.outerRef(ctx.VarEnv)}, Fallback: &fallback}
}

// outerRef returns the reference from the current function to the visible binding i of eval code, which the eval
// body captures by name and functions nested in it capture from their parents.
func (l *lowerer) outerRef(i int) ir.Ref {
	local := l.outer[i]
	if local == nil {
		b := l.eval.Visible[i]
		local = &ir.Local{Name: b.Name, Kind: b.Kind, Boxed: true, Uninit: outerUninit(b.Kind), P: ir.MakePos(0)}
		if b.Kind == ir.LocalPrivateName {
			local.Private = &ir.PrivateInfo{}
		}
		l.outer[i] = local
	}
	return l.captureOuter(l.funcCtx.f, local)
}

func (l *lowerer) captureOuter(function *ir.Function, local *ir.Local) ir.Ref {
	for j, c := range function.Captures {
		if c.Local == local {
			return ir.CaptureRef(function, j)
		}
	}
	c := ir.Capture{Name: local.Name, Local: local}
	if function.Kind != ir.FuncEval {
		c.From = l.captureOuter(function.Parent, local)
		c.From.Check = false
	}
	return ir.CaptureRef(function, function.AddCapture(c))
}

// directEval lowers a call of the name eval, which is a direct eval when the name holds %eval%.
func (l *lowerer) directEval(e *syntax.CallExpr, callee *syntax.Identifier) *ir.DirectEval {
	f := l.funcCtx.f
	f.HasDirectEval = true
	site := &ir.DirectEval{
		Meta: ir.Meta{P: pos(e)}, Callee: l.identRef(callee), Args: l.args(e.Args),
		Strict: f.Strict,
	}
	l.setVisible(site, e)
	l.evalVarEnv(site)
	return site
}

// setVisible gives site the bindings that its code may reach by name, with the specials. The direct evals of one scope
// share the list.
func (l *lowerer) setVisible(site *ir.DirectEval, e *syntax.CallExpr) {
	key := visibleKey{scope: l.info.DirectEvals[e], inParams: l.funcCtx.inParams}
	if visible, ok := l.visible[key]; ok {
		site.Visible = visible
		l.evalSpecials(site)
		return
	}
	site.Visible = l.visibleBindings(e)
	l.evalSpecials(site)
	if l.visible == nil {
		l.visible = map[visibleKey][]ir.EvalBinding{}
	}
	l.visible[key] = slices.Clip(site.Visible) // Keeps an append from writing into a list that other direct evals share.
}

// visibleBindings lists every binding that the code of a direct eval at e may reach by name, innermost first.
func (l *lowerer) visibleBindings(e *syntax.CallExpr) []ir.EvalBinding {
	site := l.info.DirectEvals[e]
	var out []ir.EvalBinding
	seen := map[string]bool{}
	for _, b := range scope.Visible(site) {
		entry, ok := l.visibleBinding(b, site.Function)
		if !ok {
			continue
		}
		entry.Shadowed = seen[entry.Name]
		out = append(out, entry)
		seen[entry.Name] = true
	}
	if l.module == nil {
		return out
	}
	for _, b := range l.info.Top.Decls {
		if seen[b.Name] || strings.HasPrefix(b.Name, "*") {
			continue
		}
		cell := l.module.Binding(b.Name)
		out = append(out, ir.EvalBinding{Name: b.Name, Ref: ir.CellRef(b.Name, false), Kind: cell.Kind})
	}
	return out
}

func (l *lowerer) visibleBinding(b *scope.Binding, site *scope.Function) (ir.EvalBinding, bool) {
	entry := ir.EvalBinding{Name: b.Name}
	switch {
	case b.Kind == scope.BindOuter || b.Scope.Kind == scope.KindEvalOuter:
		outer := l.eval.Visible[b.Outer]
		entry.Kind, entry.Lexical = outer.Kind, outer.Lexical
		// Non-strict eval code at its top level shares the variable environment of its caller.
		entry.InVarEnv = outer.InVarEnv && site == l.info.TopFunction
	default:
		local := l.locals[b]
		if local == nil {
			return entry, false
		}
		local.Boxed = true
		entry.Kind = local.Kind
		entry.Lexical = b.Function == site && (b.Lexical && b.Kind != scope.BindCatch && b.Kind != scope.BindPrivateName ||
			l.funcCtx.inParams && (b.Kind == scope.BindParam || b.Kind == scope.BindArguments))
		entry.InVarEnv = b.Function == site && !b.Lexical && b.Scope == l.varEnvScope(site)
	}
	entry.Ref = l.bindingRef(b, b.Name, false)
	entry.Ref.Check = false
	return entry, true
}

// varEnvScope returns the scope of the variable environment that a direct eval in site sees, which is the parameter
// scope while the parameters are evaluated.
func (l *lowerer) varEnvScope(site *scope.Function) *scope.Scope {
	if l.funcCtx.inParams {
		return site.ParamScope
	}
	return site.VarScope
}

// evalSpecials adds the special bindings that the eval code may use, and what it may use of them.
func (l *lowerer) evalSpecials(site *ir.DirectEval) {
	funcCtx := l.closest()
	kind := funcCtx.f.Kind
	site.FuncKind = kind
	site.InClassFieldInitializer = funcCtx.inClassFieldInitializer
	site.InParams = l.funcCtx.inParams && l.funcCtx.f.Kind != ir.FuncArrow
	if kind == ir.FuncEval {
		site.FuncKind = l.eval.FuncKind
		site.InClassFieldInitializer = l.eval.InClassFieldInitializer
	}
	if l.funcCtx.f.Kind == ir.FuncEval {
		site.InParams = l.eval.InParams // Nested eval code shares the variable environment of its caller.
	}
	add := func(k ir.LocalKind) {
		r, ok := l.specialRef(k)
		if !ok || slices.ContainsFunc(site.Visible, func(b ir.EvalBinding) bool { return b.Kind == k }) {
			return // Eval code in eval code already lists the specials of its caller.
		}
		r.Check = false
		if r.Kind == ir.RefLocal {
			r.Local.Boxed = true
		}
		site.Visible = append(site.Visible, ir.EvalBinding{Name: specialName(k), Ref: r, Kind: k})
	}
	add(ir.LocalThis)
	if !site.FuncKind.IsTop() {
		add(ir.LocalNewTarget)
	}
	if hasHomeObject(site.FuncKind) {
		add(ir.LocalHomeObject)
	}
	if site.FuncKind == ir.FuncDerivedCtor {
		add(ir.LocalSelf)
	}
}

func hasHomeObject(k ir.FuncKind) bool {
	switch k {
	case ir.FuncMethod, ir.FuncGetter, ir.FuncSetter, ir.FuncClassCtor, ir.FuncDerivedCtor, ir.FuncClassInit:
		return true
	case ir.FuncNormal, ir.FuncArrow, ir.FuncScript, ir.FuncModule, ir.FuncEval:
	}
	return false
}

// evalVarEnv sets the variable object that takes the var declarations of non-strict eval code.
func (l *lowerer) evalVarEnv(site *ir.DirectEval) {
	f := l.funcCtx.f
	switch {
	case f.Strict:
	case f.BodyEvalVars != nil && !l.funcCtx.inParams:
		r := ir.RefTo(f, f.BodyEvalVars)
		site.VarEnv = &r
	case f.EvalVars != nil:
		r := ir.RefTo(f, f.EvalVars)
		site.VarEnv = &r
	case l.closest().f.Kind == ir.FuncEval && l.eval.VarEnv >= 0:
		r := l.outerRef(l.eval.VarEnv)
		site.VarEnv = &r
	}
}
