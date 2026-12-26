// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

// Package irnorm rewrites generators, async functions and modules with top-level await into the normal form for
// suspension points, in which every Yield and Await stands at statement level.
package irnorm

import (
	"strconv"

	"github.com/tom96da/esgo/internal/ir"
)

// Unit rewrites every function of u that suspends.
func Unit(u ir.Unit) {
	var bodies []*ir.Function
	switch unit := u.(type) {
	case *ir.Script:
		bodies = append(bodies, unit.Body)
		bodies = appendInits(bodies, unit.Funcs)
	case *ir.Module:
		bodies = append(bodies, unit.Body)
		bodies = appendInits(bodies, unit.Funcs)
	case *ir.Eval:
		bodies = append(bodies, unit.Body)
		bodies = appendInits(bodies, unit.Funcs)
	}
	seen := map[*ir.Function]bool{}
	for _, body := range bodies {
		eachFunction(body, func(f *ir.Function) {
			if seen[f] {
				return
			}
			seen[f] = true
			Function(f)
		})
	}
}

func appendInits(list []*ir.Function, inits []ir.FuncInit) []*ir.Function {
	for _, init := range inits {
		list = append(list, init.Fn)
	}
	return list
}

// Function rewrites a generator or async function into the normal form for suspension points, but not the functions
// nested in it, and must run once per function. Every observable step keeps its order.
func Function(function *ir.Function) {
	if !function.Generator && !function.Async || function.Body == nil {
		return
	}
	if function.Body.Scope == nil {
		function.Body.Scope = &ir.Scope{}
	}
	n := &normer{f: function, mine: map[*ir.Local]bool{}, memo: map[ir.Expr]bool{}, nextID: maxID(function) + 1}
	n.asyncGen = function.Async && function.Generator
	function.Body.List = n.stmtList(function.Body.List)
}

// normer rewrites one function.
type normer struct {
	f        *ir.Function
	asyncGen bool
	// The pool holds the temporaries for values, which a statement takes from top and which the next statement of the
	// same list reuses. A StmtExpr raises floor, so that its statements keep the temporaries of the expression around
	// it.
	pool   []*ir.Local
	top    int
	floor  int
	mine   map[*ir.Local]bool // The temporaries of the rewrite, whose reads are free of effects.
	memo   map[ir.Expr]bool
	nextID int
	out    []ir.Stmt
}

// temp returns a temporary for a value that the current statement needs.
func (n *normer) temp(p ir.Pos) *ir.Local {
	if n.top < len(n.pool) {
		l := n.pool[n.top]
		n.top++
		return l
	}
	l := n.f.NewLocal(n.f.Body.Scope, "%n"+strconv.Itoa(len(n.pool)), ir.LocalTemp, p)
	n.pool = append(n.pool, l)
	n.mine[l] = true
	n.top++
	return l
}

// flag returns a temporary of its own, which no other statement reuses.
func (n *normer) flag(p ir.Pos) *ir.Local {
	l := n.f.NewLocal(n.f.Body.Scope, "%nf"+strconv.Itoa(len(n.f.Locals)), ir.LocalTemp, p)
	n.mine[l] = true
	return l
}

func (n *normer) suspends(e ir.Expr) bool {
	if e == nil {
		return false
	}
	if v, ok := n.memo[e]; ok {
		return v
	}
	v := hasSuspension(e)
	n.memo[e] = v
	return v
}

func use(l *ir.Local, p ir.Pos) *ir.Ident { return &ir.Ident{Meta: ir.Meta{P: p}, Ref: ir.LocalRef(l)} }

func (n *normer) emit(s ir.Stmt) { n.out = append(n.out, s) }

func (n *normer) emitExpr(x ir.Expr) { n.emit(&ir.ExprStmt{Meta: ir.Meta{P: x.Pos()}, X: x}) }

func set(target, value ir.Expr, p ir.Pos) *ir.Assign {
	return &ir.Assign{Meta: ir.Meta{P: p}, Op: ir.AssignSet, Target: target, Value: value}
}

func op(o ir.Op, p ir.Pos, args ...ir.Expr) *ir.OpCall {
	return &ir.OpCall{Meta: ir.Meta{P: p}, Op: o, Args: args}
}

func not(x ir.Expr, p ir.Pos) *ir.Unary { return &ir.Unary{Meta: ir.Meta{P: p}, Op: ir.UnaryNot, X: x} }

func str(s string, p ir.Pos) *ir.Lit { return &ir.Lit{Meta: ir.Meta{P: p}, Kind: ir.LitString, Str: s} }

func boolean(b bool, p ir.Pos) *ir.Lit {
	return &ir.Lit{Meta: ir.Meta{P: p}, Kind: ir.LitBoolean, Bool: b}
}

// store emits t = e and returns a read of the temporary t.
func (n *normer) store(e ir.Expr) *ir.Ident {
	p := e.Pos()
	t := n.temp(p)
	n.emitExpr(set(use(t, p), e, p))
	return use(t, p)
}

// stable reports whether evaluating e later gives the same value without an observable step.
func (n *normer) stable(e ir.Expr) bool {
	switch x := e.(type) {
	case *ir.Lit, *ir.Closure:
		return true
	case *ir.Ident:
		return x.Ref.Kind == ir.RefLocal && n.mine[x.Ref.Local]
	}
	return false
}

// spill evaluates e now unless doing it later is the same.
func (n *normer) spill(e ir.Expr) ir.Expr {
	if n.stable(e) {
		return e
	}
	return n.store(e)
}

// hold keeps a value that two places read in a temporary, unless it is a literal or a temporary already.
func (n *normer) hold(e ir.Expr) ir.Expr {
	if _, ok := e.(*ir.Lit); ok || n.stable(e) && !isClosure(e) {
		return e
	}
	return n.store(e)
}

func isClosure(e ir.Expr) bool {
	_, ok := e.(*ir.Closure)
	return ok
}

// sub collects the statements that fn emits into a block.
func (n *normer) sub(p ir.Pos, fn func()) *ir.Block {
	saved := n.out
	n.out = nil
	fn()
	b := &ir.Block{Meta: ir.Meta{P: p}, List: n.out}
	n.out = saved
	return b
}

// copyExpr copies a literal or a read of a binding, which may then appear twice in the tree.
func copyExpr(expr ir.Expr) ir.Expr {
	switch x := expr.(type) {
	case *ir.Lit:
		c := *x
		return &c
	case *ir.Ident:
		c := *x
		return &c
	}
	return expr
}
