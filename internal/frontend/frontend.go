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

func analyze(name, text string, syntaxOptions syntax.Options, scopeOptions scope.Options) (*scope.Info, error) {
	prog, err := syntax.Parse(syntax.NewFile(name, text), syntaxOptions)
	if err != nil {
		return nil, err
	}
	return scope.Analyze(prog, scopeOptions)
}
