// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package lower

import (
	"github.com/tom96da/esgo/internal/ir"
	"github.com/tom96da/esgo/internal/syntax"
)

// disposal is the resource stack of the innermost statement list or loop with using declarations.
type disposal struct {
	stack *ir.Local
}

func isUsing(s syntax.Stmt) bool {
	d, ok := s.(*syntax.VarDecl)
	return ok && (d.Kind == syntax.DeclUsing || d.Kind == syntax.DeclAwaitUsing)
}

func hasAwaitUsing(list []syntax.Stmt) bool {
	for _, s := range list {
		if d, ok := s.(*syntax.VarDecl); ok && d.Kind == syntax.DeclAwaitUsing {
			return true
		}
	}
	return false
}

// disposing returns the statements that run body with a new resource stack and dispose of its resources when body
// completes in any way, as DisposeResources does with the completion.
func (l *lowerer) disposing(p ir.Pos, async bool, body func(*[]ir.Stmt)) []ir.Stmt {
	stack := l.temp("%stack", p)
	errValue := l.temp("%err", p)
	has := l.temp("%has", p)
	saved := l.fn.dispose
	l.fn.dispose = &disposal{stack: stack}
	var inner []ir.Stmt
	body(&inner)
	l.fn.dispose = saved
	cs := &ir.Scope{}
	caught := l.fn.f.NewLocal(cs, "%e", ir.LocalTemp, p)
	catch := block(p, cs,
		exprStmt(set(l.use(has, p), boolean(true, p), p)),
		exprStmt(set(l.use(errValue, p), l.use(caught, p), p)))
	var finally *ir.Block
	if async {
		finally = l.disposeAsync(stack, has, errValue, p)
	} else {
		finally = block(p, nil,
			exprStmt(op(ir.OpDisposeResources, p, l.use(stack, p), l.use(has, p), l.use(errValue, p))))
	}
	return []ir.Stmt{
		exprStmt(set(l.use(has, p), boolean(false, p), p)),
		exprStmt(set(l.use(stack, p), op(ir.OpNewDisposableResourceStack, p), p)),
		&ir.Try{Meta: ir.Meta{P: p}, Body: block(p, nil, inner...), CatchParam: caught, Catch: catch, Finally: finally},
	}
}

// disposeAsync runs DisposeResources step by step, so that it can await, where %needs and %awaited are the
// specification's needsAwait and hasAwaited.
func (l *lowerer) disposeAsync(stack, has, errValue *ir.Local, p ir.Pos) *ir.Block {
	r := l.temp("%r", p)
	value := l.temp("%dv", p)
	needs := l.temp("%needs", p)
	awaited := l.temp("%awaited", p)
	id := l.newID()
	and := func(a, b ir.Expr) ir.Expr { return &ir.Logical{Meta: ir.Meta{P: p}, Op: ir.LogicalAnd, L: a, R: b} }
	setTo := func(t *ir.Local, x ir.Expr) ir.Stmt { return exprStmt(set(l.use(t, p), x, p)) }
	isAsync := func() ir.Expr { return op(ir.OpDisposeIsAsync, p, l.use(r, p)) }
	pending := func() ir.Expr { return and(l.use(needs, p), not(l.use(awaited, p), p)) }
	cs := &ir.Scope{}
	e := l.fn.f.NewLocal(cs, "%e", ir.LocalTemp, p)
	call := &ir.Try{
		Meta: ir.Meta{P: p},
		Body: block(p, nil,
			setTo(value, op(ir.OpDisposeCall, p, l.use(r, p))),
			ifStmt(isAsync(), block(p, nil, setTo(awaited, boolean(true, p)), exprStmt(await(l.use(value, p), p))), p)),
		CatchParam: e,
		Catch: block(p, cs,
			setTo(errValue, op(ir.OpSuppressError, p, l.use(has, p), l.use(errValue, p), l.use(e, p))),
			setTo(has, boolean(true, p))),
	}
	loop := &ir.Loop{Meta: ir.Meta{P: p}, ID: id, Body: block(p, nil,
		setTo(r, op(ir.OpDisposeNext, p, l.use(stack, p))),
		ifStmt(isUndefined(l.use(r, p), p), breakTo(id, p), p),
		ifStmt(and(not(isAsync(), p), pending()),
			block(p, nil, exprStmt(await(undefined(p), p)), setTo(needs, boolean(false, p))), p),
		&ir.If{
			Meta: ir.Meta{P: p}, Test: op(ir.OpDisposeHasMethod, p, l.use(r, p)), Then: call,
			Else: setTo(needs, boolean(true, p)),
		},
	)}
	return block(p, nil,
		setTo(needs, boolean(false, p)),
		setTo(awaited, boolean(false, p)),
		loop,
		ifStmt(pending(), exprStmt(await(undefined(p), p)), p),
		ifStmt(l.use(has, p), throw(l.use(errValue, p), p), p))
}

// addDisposableResource adds v to the current resource stack. A message names v by target, which is a name.
func (l *lowerer) addDisposableResource(v ir.Expr, kind syntax.DeclKind, target syntax.Node, out *[]ir.Stmt) {
	id, _ := target.(*syntax.Identifier)
	p := pos(id)
	hint := "sync-dispose"
	if kind == syntax.DeclAwaitUsing {
		hint = "async-dispose"
	}
	stack := l.use(l.fn.dispose.stack, p)
	add := op(ir.OpAddDisposableResource, p, stack, v, str(hint, p))
	add.SourceName = id.Name
	*out = append(*out, exprStmt(add))
}
