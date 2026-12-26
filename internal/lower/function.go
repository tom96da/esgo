// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package lower

import (
	"strconv"

	"github.com/tom96da/esgo/internal/ir"
	"github.com/tom96da/esgo/internal/scope"
	"github.com/tom96da/esgo/internal/syntax"
)

func funcKind(fn *syntax.Function) ir.FuncKind {
	switch fn.Kind {
	case syntax.FuncArrow:
		return ir.FuncArrow
	case syntax.FuncMethod:
		return ir.FuncMethod
	case syntax.FuncGetter:
		return ir.FuncGetter
	case syntax.FuncSetter:
		return ir.FuncSetter
	case syntax.FuncClassCtor:
		return ir.FuncClassCtor
	case syntax.FuncDerivedCtor:
		return ir.FuncDerivedCtor
	case syntax.FuncFieldInit, syntax.FuncStaticBlock:
		return ir.FuncClassInit
	case syntax.FuncNormal:
	}
	return ir.FuncNormal
}

// function lowers a function declaration or expression, an arrow or a method, which takes name unless it has its own.
func (l *lowerer) function(fn *syntax.Function, name string) *ir.Function {
	if fn.Name != nil {
		name = fn.Name.Name
	}
	f := l.newFunc(funcKind(fn), name, fn.Span)
	l.functionBody(f, fn)
	return f
}

// functionBody lowers the parameters and the body of node into function.
func (l *lowerer) functionBody(function *ir.Function, node *syntax.Function) {
	fnInfo := l.info.Functions[node]
	function.Generator, function.Async, function.Strict = node.Generator, node.Async, node.Strict
	funcCtx := l.enter(function)
	defer l.leave()
	funcCtx.inTailPosition = function.Strict && !function.Generator && !function.Async
	if fnInfo.FunctionName != nil {
		function.Self = l.declare(function.ParamScope, fnInfo.FunctionName)
	}
	l.declareParams(function, fnInfo)
	l.params(function, node, fnInfo)
	funcCtx.temps = function.Body.Scope
	pre := l.declareBody(function, fnInfo)
	if node.ExprBody != nil {
		pre = append(pre, l.conciseBody(node.ExprBody))
	} else {
		pre = append(pre, l.stmtList(node.Body)...)
	}
	function.Body.List = pre
}

// declareParams declares the parameters, the arguments object and the eval variable object in the parameter scope.
func (l *lowerer) declareParams(function *ir.Function, fnInfo *scope.Function) {
	for _, b := range fnInfo.ParamScope.Decls {
		switch {
		case b.Kind == scope.BindParam:
			l.declare(function.ParamScope, b)
		case b.Kind == scope.BindArguments && (fnInfo.ArgumentsUsed || l.bodyVarNamed(fnInfo, "arguments")):
			function.Arguments = l.declare(function.ParamScope, b)
			function.MappedArguments = fnInfo.Mapped
		case b.Kind == scope.BindEvalVars:
			function.EvalVars = l.declare(function.ParamScope, b)
			function.EvalVars.Boxed = true
		}
	}
}

// bodyVarNamed reports whether a body that has its own var scope declares a var of name, which then starts with the
// value of the binding of the same name in the parameter scope.
func (*lowerer) bodyVarNamed(fnInfo *scope.Function, name string) bool {
	if !fnInfo.ParamExprs || fnInfo.VarScope == fnInfo.ParamScope {
		return false
	}
	b := fnInfo.VarScope.Names[name]
	return b != nil && b.Kind == scope.BindVar
}

// params sets the parameters of function and the statements that bind them when the list has patterns or defaults.
func (l *lowerer) params(function *ir.Function, node *syntax.Function, fnInfo *scope.Function) {
	length, counting := 0, true
	for i, p := range node.Params {
		if _, ok := p.(*syntax.AssignPattern); ok {
			counting = false
		}
		if counting {
			length++
		}
		function.Params = append(function.Params, l.paramLocal(function, fnInfo, p, "%p"+strconv.Itoa(i)))
	}
	function.Length = length
	if node.Rest != nil {
		function.Rest = l.paramLocal(function, fnInfo, node.Rest, "%rest")
	}
	if function.MappedArguments {
		for _, p := range function.Params {
			p.Boxed = true
		}
	}
	if !fnInfo.ParamExprs {
		return
	}
	l.funcCtx.inParams = true
	var out []ir.Stmt
	for i, p := range node.Params {
		l.bindPattern(p, l.use(function.Params[i], pos(p)), "", bindInit, &out)
	}
	if node.Rest != nil {
		l.bindPattern(node.Rest, l.use(function.Rest, pos(node.Rest)), "", bindInit, &out)
	}
	function.ParamInit = out
	l.funcCtx.inParams = false
}

// paramLocal returns the local that receives the argument of the parameter p. That is its binding for a simple
// parameter, and a temporary for a pattern, a default or an earlier parameter of a repeated name.
func (l *lowerer) paramLocal(f *ir.Function, fnInfo *scope.Function, p syntax.Node, temp string) *ir.Local {
	if id, ok := p.(*syntax.Identifier); ok && !fnInfo.ParamExprs {
		if b := fnInfo.ParamScope.Names[id.Name]; b.Decl == id {
			return l.locals[b]
		}
	}
	return f.NewLocal(f.ParamScope, temp, ir.LocalTemp, pos(p))
}

// paramBinding returns the local of the parameter scope named name, a parameter or the arguments object.
func (l *lowerer) paramBinding(f *ir.Function, fnInfo *scope.Function, name string) *ir.Local {
	b := fnInfo.ParamScope.Names[name]
	if b == nil || b.Kind != scope.BindParam && b.Kind != scope.BindArguments {
		return nil
	}
	if b.Kind == scope.BindArguments {
		return f.Arguments
	}
	return l.locals[b]
}

// declareBody declares the var and top-level lexical declarations in the body scope and its functions, and returns
// the statements that start each var of a separate var scope with the value of its parameter.
func (l *lowerer) declareBody(function *ir.Function, fnInfo *scope.Function) []ir.Stmt {
	varScope := fnInfo.VarScope
	var pre []ir.Stmt
	for _, b := range varScope.Decls {
		if b == fnInfo.BodyEvalVars {
			function.BodyEvalVars = l.declare(function.Body.Scope, b)
			function.BodyEvalVars.Boxed = true
			continue
		}
		if b.Kind == scope.BindParam || b.Kind == scope.BindArguments || b.Kind == scope.BindEvalVars {
			continue
		}
		local := l.declare(function.Body.Scope, b)
		if varScope == fnInfo.ParamScope || b.Kind != scope.BindVar {
			continue
		}
		if from := l.paramBinding(function, fnInfo, b.Name); from != nil {
			pre = append(pre, exprStmt(set(l.use(local, local.P), l.use(from, local.P), local.P)))
		}
	}
	for _, decl := range varScope.Funcs {
		local := l.locals[varScope.Names[decl.Name.Name]]
		fi := ir.FuncInit{Target: ir.RefTo(function, local), Fn: l.function(decl, "")}
		if local.Scope == function.ParamScope {
			function.ParamScope.Funcs = append(function.ParamScope.Funcs, fi)
		} else {
			function.Body.Scope.Funcs = append(function.Body.Scope.Funcs, fi)
		}
	}
	return pre
}

func (l *lowerer) conciseBody(x syntax.Expr) ir.Stmt {
	if l.funcCtx.inTailPosition {
		l.markTail(x)
	}
	return &ir.Return{Meta: ir.Meta{P: pos(x)}, X: l.expr(x)}
}

// markTail records the calls in tail position of an expression that a function returns.
func (l *lowerer) markTail(e syntax.Expr) {
	switch node := e.(type) {
	case *syntax.ParenExpr:
		l.markTail(node.X)
	case *syntax.CallExpr, *syntax.TaggedTemplate:
		l.tailCalls[node] = true
	case *syntax.OptionalExpr:
		if c, ok := node.X.(*syntax.CallExpr); ok {
			l.tailCalls[c] = true
		}
	case *syntax.LogicalExpr:
		l.markTail(node.Y)
	case *syntax.ConditionalExpr:
		l.markTail(node.Then)
		l.markTail(node.Else)
	case *syntax.SequenceExpr:
		l.markTail(node.List[len(node.List)-1])
	}
}
