// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

// Package frontend turns source text into the Core IR in the normal form for suspension points.
package frontend

import (
	"github.com/tom96da/esgo/internal/feature"
	"github.com/tom96da/esgo/internal/ir"
	"github.com/tom96da/esgo/internal/irnorm"
	"github.com/tom96da/esgo/internal/lower"
	"github.com/tom96da/esgo/internal/scope"
	"github.com/tom96da/esgo/internal/syntax"
)

// Script parses, analyzes, lowers and normalizes the source text of a script, which is WTF-8, and returns the first
// early error it finds.
func Script(name, text string, features feature.Set) (*ir.Script, error) {
	info, err := analyze(name, text, syntax.Options{Features: features}, scope.Options{})
	if err != nil {
		return nil, err
	}
	script := lower.Script(info)
	irnorm.Unit(script)
	return script, nil
}

// Module parses, analyzes, lowers and normalizes the source text of a module, which is WTF-8, and returns the first
// early error it finds.
func Module(name, text string, features feature.Set) (*ir.Module, error) {
	info, err := analyze(name, text, syntax.Options{Module: true, Features: features}, scope.Options{Module: true})
	if err != nil {
		return nil, err
	}
	module := lower.Module(info)
	irnorm.Unit(module)
	return module, nil
}

// Eval parses, analyzes, lowers and normalizes eval code, which is WTF-8, in the context of its eval, and returns the
// first early error it finds.
func Eval(name, text string, ctx *lower.EvalContext, features feature.Set) (*ir.Eval, error) {
	syntaxOptions, scopeOptions := ctx.Options()
	syntaxOptions.Features = features
	info, err := analyze(name, text, syntaxOptions, scopeOptions)
	if err != nil {
		return nil, err
	}
	code := lower.Eval(info, ctx)
	irnorm.Unit(code)
	return code, nil
}

// The source text around the parameters and the body of a function that a constructor of functions makes, which a
// script evaluates to that function.
const (
	dynamicParams = "\n) {\n"
	dynamicEnd    = "\n})"
)

// DynamicFunction parses, analyzes, lowers and normalizes a script whose completion value is a function with the
// parameters params and the body body, which are WTF-8, and returns the first early error it finds. The parameters
// and the body must each be complete on their own, as one could otherwise close the other.
func DynamicFunction(async, generator bool, params, body string, features feature.Set) (*ir.Script, error) {
	dynamicStart := "(function ("
	switch {
	case async && generator:
		dynamicStart = "(async function* ("
	case async:
		dynamicStart = "(async function ("
	case generator:
		dynamicStart = "(function* ("
	}
	file := syntax.NewFile("Function", dynamicStart+params+dynamicParams+body+dynamicEnd)
	prog, err := syntax.Parse(file, syntax.Options{Features: features})
	if err != nil {
		return nil, err
	}
	paramsEnd := len(dynamicStart) + len(params) + len(dynamicParams) - len(" {\n")
	if fn := dynamicFunctionOf(prog); fn == nil || int(fn.ParamsEnd) != paramsEnd ||
		int(fn.End) != len(file.Text)-len(")") {
		return nil, syntax.NewError(file, 0, "the parameters and the body of a function must each be complete", nil)
	}
	info, err := scope.Analyze(prog, scope.Options{})
	if err != nil {
		return nil, err
	}
	script := lower.Script(info)
	irnorm.Unit(script)
	return script, nil
}

// dynamicFunctionOf returns the function of a script that is one parenthesized function expression, and nil for any
// other script.
func dynamicFunctionOf(prog *syntax.Program) *syntax.Function {
	if len(prog.Body) != 1 {
		return nil
	}
	stmt, ok := prog.Body[0].(*syntax.ExprStmt)
	if !ok {
		return nil
	}
	paren, ok := stmt.X.(*syntax.ParenExpr)
	if !ok {
		return nil
	}
	fn, _ := paren.X.(*syntax.Function)
	return fn
}

func analyze(name, text string, syntaxOptions syntax.Options, scopeOptions scope.Options) (*scope.Info, error) {
	prog, err := syntax.Parse(syntax.NewFile(name, text), syntaxOptions)
	if err != nil {
		return nil, err
	}
	return scope.Analyze(prog, scopeOptions)
}
