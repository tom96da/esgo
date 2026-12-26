// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

// Package lower turns a syntax tree and its scope information into the Core IR.
package lower

import (
	"github.com/tom96da/esgo/internal/ir"
	"github.com/tom96da/esgo/internal/scope"
	"github.com/tom96da/esgo/internal/syntax"
)

// lowerer lowers one unit. Its input is a program without early errors whose scopes Analyze built, so lowering
// cannot fail.
type lowerer struct {
	info          *scope.Info
	module        *ir.Module   // Nil outside module code.
	eval          *EvalContext // Nil outside eval code.
	templates     []*ir.Template
	nextFunc      int
	locals        map[*scope.Binding]*ir.Local
	outer         map[int]*ir.Local                   // The eval code locals of EvalContext.Visible.
	tailCalls     map[syntax.Node]bool                // The calls in tail position.
	funcCtx       *functionContext                    // The function being lowered.
	blockBindings map[*syntax.Function]*scope.Binding // The block binding of each function declaration in a block.
	visible       map[visibleKey][]ir.EvalBinding     // Avoids a list of the visible bindings for each direct eval.
}

// visibleKey is where a direct eval stands, which decides what it sees.
type visibleKey struct {
	scope    *scope.Scope
	inParams bool
}

// functionContext is the state of one function being lowered.
type functionContext struct {
	f                       *ir.Function
	parent                  *functionContext
	temps                   *ir.Scope // Where temporaries are declared.
	jumps                   []*jump
	nextID                  int
	labels                  []string  // The labels of a labeled statement, whose loop takes them as its own.
	completion              *ir.Local // The temporary that holds the completion value of script and eval code.
	inTailPosition          bool      // A call that a return here returns is in tail position.
	inParams                bool
	inClassFieldInitializer bool
	// Of the innermost statement list or loop with using declarations.
	disposableResourceStack *ir.Local
}

// jump is a target of break and continue.
type jump struct {
	labels []string
	id     int
	loop   bool
	sw     bool      // A switch, which an unlabeled break leaves.
	normal *ir.Local // The flag of a for-of loop, which a continue sets so that the iterator stays open.
}

func newLowerer(info *scope.Info) *lowerer {
	return &lowerer{
		info: info, locals: map[*scope.Binding]*ir.Local{}, outer: map[int]*ir.Local{},
		tailCalls: map[syntax.Node]bool{}, blockBindings: map[*syntax.Function]*scope.Binding{},
	}
}

func asExpr(n syntax.Node) syntax.Expr {
	e, _ := n.(syntax.Expr)
	return e
}

func pos(n syntax.Node) ir.Pos { return ir.MakePos(uint32(n.GetSpan().Start)) }

func at(p syntax.Pos) ir.Pos { return ir.MakePos(uint32(p)) }

// newFunc creates a function of the given kind whose source text is span, as a child of the current function.
func (l *lowerer) newFunc(kind ir.FuncKind, name string, span syntax.Span) *ir.Function {
	function := &ir.Function{
		Meta: ir.Meta{P: at(span.Start)}, End: at(span.End), ID: l.nextFunc, Name: name, Kind: kind,
		ParamScope: &ir.Scope{},
	}
	function.Body = &ir.Block{Meta: ir.Meta{P: function.P}, Scope: &ir.Scope{}}
	l.nextFunc++
	if l.funcCtx != nil {
		function.Parent = l.funcCtx.f
		function.Strict = l.funcCtx.f.Strict
	}
	return function
}

// enter makes f the current function, whose temporaries go into its parameter scope until the body starts.
func (l *lowerer) enter(f *ir.Function) *functionContext {
	funcCtx := &functionContext{f: f, parent: l.funcCtx, temps: f.ParamScope}
	l.funcCtx = funcCtx
	return funcCtx
}

func (l *lowerer) leave() { l.funcCtx = l.funcCtx.parent }

// temp declares a temporary of the current function.
func (l *lowerer) temp(name string, p ir.Pos) *ir.Local {
	return l.funcCtx.f.NewLocal(l.funcCtx.temps, name, ir.LocalTemp, p)
}

// use returns a read of a local from the current function.
func (l *lowerer) use(local *ir.Local, p ir.Pos) *ir.Ident {
	return &ir.Ident{Meta: ir.Meta{P: p}, Ref: ir.RefTo(l.funcCtx.f, local)}
}

func (l *lowerer) newID() int {
	l.funcCtx.nextID++
	return l.funcCtx.nextID
}

func undefined(p ir.Pos) *ir.Lit { return &ir.Lit{Meta: ir.Meta{P: p}, Kind: ir.LitUndefined} }

func str(s string, p ir.Pos) *ir.Lit { return &ir.Lit{Meta: ir.Meta{P: p}, Kind: ir.LitString, Str: s} }

func num(f float64, p ir.Pos) *ir.Lit {
	return &ir.Lit{Meta: ir.Meta{P: p}, Kind: ir.LitNumber, Num: f}
}

func boolean(b bool, p ir.Pos) *ir.Lit {
	return &ir.Lit{Meta: ir.Meta{P: p}, Kind: ir.LitBoolean, Bool: b}
}

func op(o ir.Op, p ir.Pos, args ...ir.Expr) *ir.OpCall {
	return &ir.OpCall{Meta: ir.Meta{P: p}, Op: o, Args: args}
}

func set(target, value ir.Expr, p ir.Pos) *ir.Assign {
	return &ir.Assign{Meta: ir.Meta{P: p}, Op: ir.AssignSet, Target: target, Value: value}
}

func initialize(target, value ir.Expr, p ir.Pos) *ir.Assign {
	return &ir.Assign{Meta: ir.Meta{P: p}, Op: ir.AssignInit, Target: target, Value: value}
}

func seq(p ir.Pos, list ...ir.Expr) ir.Expr {
	if len(list) == 1 {
		return list[0]
	}
	return &ir.Seq{Meta: ir.Meta{P: p}, List: list}
}

func cond(test, then, els ir.Expr, p ir.Pos) *ir.Cond {
	return &ir.Cond{Meta: ir.Meta{P: p}, Test: test, Then: then, Else: els}
}

func not(x ir.Expr, p ir.Pos) *ir.Unary { return &ir.Unary{Meta: ir.Meta{P: p}, Op: ir.UnaryNot, X: x} }

func strictEq(a, b ir.Expr, p ir.Pos) *ir.Binary {
	return &ir.Binary{Meta: ir.Meta{P: p}, Op: ir.BinaryStrictEq, L: a, R: b}
}

func isUndefined(x ir.Expr, p ir.Pos) *ir.Binary { return strictEq(x, undefined(p), p) }

func exprStmt(x ir.Expr) *ir.ExprStmt { return &ir.ExprStmt{Meta: ir.Meta{P: x.Pos()}, X: x} }

func block(p ir.Pos, s *ir.Scope, list ...ir.Stmt) *ir.Block {
	return &ir.Block{Meta: ir.Meta{P: p}, Scope: s, List: list}
}

func ifStmt(test ir.Expr, then ir.Stmt, p ir.Pos) *ir.If {
	return &ir.If{Meta: ir.Meta{P: p}, Test: test, Then: then}
}

func breakTo(id int, p ir.Pos) *ir.Break { return &ir.Break{Meta: ir.Meta{P: p}, ID: id} }

func throw(x ir.Expr, p ir.Pos) *ir.Throw { return &ir.Throw{Meta: ir.Meta{P: p}, X: x} }

func await(x ir.Expr, p ir.Pos) *ir.Await { return &ir.Await{Meta: ir.Meta{P: p}, X: x} }

// throwError throws a new error of the named kind, such as ReferenceError, with the message.
func throwError(kind, msg string, p ir.Pos) *ir.OpCall {
	return op(ir.OpThrowError, p, str(kind, p), str(msg, p))
}
