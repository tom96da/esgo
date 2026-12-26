// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package lower

import (
	"github.com/tom96da/esgo/internal/ir"
	"github.com/tom96da/esgo/internal/scope"
	"github.com/tom96da/esgo/internal/syntax"
)

func localKind(k scope.BindingKind) ir.LocalKind {
	switch k {
	case scope.BindLet:
		return ir.LocalLet
	case scope.BindConst:
		return ir.LocalConst
	case scope.BindClass:
		return ir.LocalClass
	case scope.BindClassInner:
		return ir.LocalClassInner
	case scope.BindParam:
		return ir.LocalParam
	case scope.BindCatch:
		return ir.LocalCatch
	case scope.BindFunctionName:
		return ir.LocalFunctionName
	case scope.BindUsing:
		return ir.LocalUsing
	case scope.BindArguments:
		return ir.LocalArguments
	case scope.BindWithObject:
		return ir.LocalWithObject
	case scope.BindEvalVars:
		return ir.LocalEvalVars
	case scope.BindPrivateName:
		return ir.LocalPrivateName
	case scope.BindVar, scope.BindFunction, scope.BindImport, scope.BindOuter:
	}
	return ir.LocalVar
}

// declare creates the local of b in s.
func (l *lowerer) declare(s *ir.Scope, b *scope.Binding) *ir.Local {
	local := l.funcCtx.f.NewLocal(s, b.Name, localKind(b.Kind), at(b.Pos))
	if b.Uninit {
		local.Uninit = true
	}
	if b.Kind == scope.BindPrivateName {
		local.Private = privateInfo(b)
	}
	l.locals[b] = local
	return local
}

func privateInfo(b *scope.Binding) *ir.PrivateInfo {
	info := &ir.PrivateInfo{Kind: ir.PrivateField}
	switch {
	case b.Getter && b.Setter:
		info.Kind = ir.PrivateAccessor
	case b.Getter:
		info.Kind = ir.PrivateGetter
	case b.Setter:
		info.Kind = ir.PrivateSetter
	case b.Private != nil && b.Private.Kind == syntax.ElementMethod:
		info.Kind = ir.PrivateMethod
	}
	if b.Private != nil {
		info.Static = b.Private.Static
	}
	return info
}

// declareScope creates the locals of every binding of ss in s.
func (l *lowerer) declareScope(ss *scope.Scope, s *ir.Scope) {
	for _, b := range ss.Decls {
		l.declare(s, b)
	}
}

// bindingRef returns the reference to b from the current function, where b is nil for a global name.
func (l *lowerer) bindingRef(b *scope.Binding, name string, check bool) ir.Ref {
	switch {
	case b == nil || b.Scope.Kind == scope.KindScript:
		r := ir.GlobalRef(name)
		r.Check = check || b == nil
		return r
	case b.Scope.Kind == scope.KindModule:
		return ir.CellRef(b.Name, check)
	case b.Kind == scope.BindOuter || b.Scope.Kind == scope.KindEvalOuter:
		r := l.outerRef(b.Outer)
		r.Check = check && r.Check
		return r
	}
	local := l.locals[b]
	if local == nil {
		//nolint:forbidigo // an unreachable state, as every binding gets its local when its scope is entered
		panic("lower: the binding " + b.Name + " has no local")
	}
	r := ir.RefTo(l.funcCtx.f, local)
	r.Check = check && local.Uninit
	return r
}

// identRef returns the reference of an identifier as the scope pass resolved it.
func (l *lowerer) identRef(id *syntax.Identifier) ir.Ref {
	resolved := l.info.References[id]
	if resolved == nil {
		//nolint:forbidigo // an unreachable state, as the scope pass resolves every identifier
		panic("lower: the identifier " + id.Name + " is not resolved")
	}
	base := l.bindingRef(resolved.Binding, id.Name, resolved.Check && !resolved.Decl)
	if resolved.Decl {
		base.Check = false
	}
	if len(resolved.Dynamic) == 0 {
		return base
	}
	return ir.Ref{Kind: ir.RefDynamic, Name: id.Name, Dynamic: l.dynamicScopes(resolved.Dynamic), Fallback: &base}
}

func (l *lowerer) dynamicScopes(bindings []*scope.Binding) []ir.Ref {
	refs := make([]ir.Ref, 0, len(bindings))
	for _, d := range bindings {
		r := l.bindingRef(d, d.Name, false)
		r.Check = false
		refs = append(refs, r)
	}
	return refs
}

func (l *lowerer) ident(id *syntax.Identifier) *ir.Ident {
	return &ir.Ident{Meta: ir.Meta{P: pos(id)}, Ref: l.identRef(id)}
}

// closest returns the context of the closest function that is not an arrow.
func (l *lowerer) closest() *functionContext {
	funcCtx := l.funcCtx
	for funcCtx.f.Kind == ir.FuncArrow {
		funcCtx = funcCtx.parent
	}
	return funcCtx
}

// specialName is the name under which direct eval sees a special binding.
func specialName(kind ir.LocalKind) string {
	switch kind {
	case ir.LocalThis:
		return "this"
	case ir.LocalNewTarget:
		return "new.target"
	case ir.LocalHomeObject:
		return "%home"
	case ir.LocalSelf:
		return "%self"
	case ir.LocalVar, ir.LocalLet, ir.LocalConst, ir.LocalClass, ir.LocalClassInner, ir.LocalFunctionName, ir.LocalParam,
		ir.LocalCatch, ir.LocalUsing, ir.LocalTemp, ir.LocalArguments, ir.LocalPrivateName, ir.LocalWithObject,
		ir.LocalEvalVars:
	}
	return ""
}

// specialLocal returns the special binding of kind of function, creating it in its parameter scope when f has none.
func specialLocal(function *ir.Function, kind ir.LocalKind) *ir.Local {
	slot := &function.Self
	switch kind {
	case ir.LocalThis:
		slot = &function.This
	case ir.LocalNewTarget:
		slot = &function.NewTarget
	case ir.LocalHomeObject:
		slot = &function.HomeObject
	case ir.LocalSelf, ir.LocalVar, ir.LocalLet, ir.LocalConst, ir.LocalClass, ir.LocalClassInner, ir.LocalFunctionName,
		ir.LocalParam, ir.LocalCatch, ir.LocalUsing, ir.LocalTemp, ir.LocalArguments, ir.LocalPrivateName, ir.LocalWithObject,
		ir.LocalEvalVars:
	}
	if *slot == nil {
		*slot = function.NewLocal(function.ParamScope, specialName(kind), kind, function.P)
		if kind == ir.LocalThis && function.Kind == ir.FuncDerivedCtor {
			(*slot).Uninit = true
		}
	}
	return *slot
}

// specialRef returns the reference to the special binding of kind that the current code sees, and false where there
// is none, as for this in a module.
func (l *lowerer) specialRef(kind ir.LocalKind) (ir.Ref, bool) {
	funcCtx := l.closest()
	switch funcCtx.f.Kind {
	case ir.FuncModule:
		return ir.Ref{}, false
	case ir.FuncEval:
		if i := l.visibleIndex(specialName(kind), kind); i >= 0 {
			return l.outerRef(i), true
		}
		if kind != ir.LocalThis {
			return ir.Ref{}, false
		}
	case ir.FuncScript:
		if kind != ir.LocalThis {
			return ir.Ref{}, false
		}
	case ir.FuncNormal, ir.FuncArrow, ir.FuncMethod, ir.FuncGetter, ir.FuncSetter, ir.FuncClassCtor,
		ir.FuncDerivedCtor, ir.FuncClassInit:
	}
	local := specialLocal(funcCtx.f, kind)
	return ir.RefTo(l.funcCtx.f, local), true
}

func (l *lowerer) special(kind ir.LocalKind, p ir.Pos) ir.Expr {
	r, ok := l.specialRef(kind)
	if !ok {
		return undefined(p)
	}
	return &ir.Ident{Meta: ir.Meta{P: p}, Ref: r}
}
