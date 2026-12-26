// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package scope

import (
	"slices"
	"strconv"

	"github.com/tom96da/esgo/internal/syntax"
)

// function analyzes a function in the scope where it is defined.
func (an *analyzer) function(node *syntax.Function) {
	outerScope, outerFn := an.cur, an.fn
	function := &Function{
		Node: node, Parent: outerFn, Strict: node.Strict, Arrow: node.Kind == syntax.FuncArrow,
		ParamExprs: !node.SimpleParams, HasDirectEval: node.HasDirectEval,
	}
	an.info.Functions[node] = function
	an.fn = function
	if node.Name != nil && !node.Declaration && node.Kind == syntax.FuncNormal {
		an.declareFunctionName(function, node.Name)
	}
	// The function is no key of its parameter scope, as it keys the block of an if branch whose body it is (B.3.3).
	paramScope := an.push(KindParams, nil)
	paramScope.Node = node
	function.ParamScope = paramScope
	function.VarScope = paramScope
	params := an.declareParams(function, node)
	an.declareArguments(function, params)
	if node.HasDirectEval && !function.Strict {
		function.EvalVars = evalVars(function, paramScope, "%evalvars@")
	}
	for _, p := range node.Params {
		an.bindingPattern(p, BindParam)
	}
	if node.Rest != nil {
		an.bindingPattern(node.Rest, BindParam)
	}
	an.functionBody(function, node, params)
	if function.HasDirectEval && function.Arguments != nil {
		function.ArgumentsUsed = true
	}
	an.cur, an.fn = outerScope, outerFn
}

// declareFunctionName declares the name of a named function expression in a scope of its own.
func (an *analyzer) declareFunctionName(function *Function, id *syntax.Identifier) {
	ns := an.push(KindFunctionName, nil)
	b := an.declare(ns, id.Name, BindFunctionName, false, id, id.Start)
	function.FunctionName = b
	an.info.References[id] = &Reference{Binding: b, Function: function, Decl: true}
}

// declareParams declares the parameters and returns their names. A parameter of a list with expressions starts in
// its temporal dead zone, which ends with its element.
func (an *analyzer) declareParams(function *Function, node *syntax.Function) map[string]bool {
	paramScope := function.ParamScope
	names := map[string]bool{}
	elements := node.Params
	if node.Rest != nil {
		elements = append(slices.Clip(elements), node.Rest)
	}
	for _, element := range elements {
		for _, id := range syntax.BoundNames(nil, element) {
			b := an.declare(paramScope, id.Name, BindParam, false, id, id.Start)
			names[id.Name] = true
			if function.ParamExprs {
				b.Uninit = true
			}
		}
	}
	if function.ParamExprs {
		setParamInitEnds(paramScope, elements)
	}
	return names
}

// setParamInitEnds ends the temporal dead zone of each parameter with its element, where a repeated name counts the
// last one.
func setParamInitEnds(paramScope *Scope, elements []syntax.Node) {
	for _, element := range elements {
		for _, id := range syntax.BoundNames(nil, element) {
			if b := paramScope.Names[id.Name]; b.Decl == id {
				b.InitEnd = element.GetSpan().End
			}
		}
	}
}

// declareArguments declares the implicit arguments binding as FunctionDeclarationInstantiation decides it.
func (an *analyzer) declareArguments(function *Function, params map[string]bool) {
	node := function.Node
	if function.Arrow || node.Kind == syntax.FuncFieldInit || params["arguments"] {
		return
	}
	if !function.ParamExprs {
		for _, s := range node.Body {
			for _, id := range lexicalIdentifiersOf(s) {
				if id.Name == "arguments" {
					return
				}
			}
		}
	}
	function.Arguments = an.declare(function.ParamScope, "arguments", BindArguments, false, nil, node.Start)
	function.Mapped = !function.Strict && node.SimpleParams
}

// evalVars declares the variable object of a non-strict direct eval in s, named by prefix and the function's position.
func evalVars(function *Function, s *Scope, prefix string) *Binding {
	pos := function.Node.Start
	b := &Binding{Name: prefix + strconv.Itoa(int(pos)), Kind: BindEvalVars, Scope: s, Function: function, Pos: pos}
	// It comes first, so that the bindings visible at a direct eval list it after those of the var scope, which a
	// lookup consults first.
	s.Decls = append([]*Binding{b}, s.Decls...)
	s.Dynamic = b
	return b
}

// functionBody analyzes the body, in a var scope of its own when the parameters have expressions.
func (an *analyzer) functionBody(function *Function, node *syntax.Function, params map[string]bool) {
	if node.Body == nil {
		if node.ExprBody != nil {
			an.expr(node.ExprBody)
		}
		return
	}
	varScope := function.ParamScope
	if function.ParamExprs {
		varScope = an.push(KindBody, nil)
		varScope.Strict = function.Strict
		function.VarScope = varScope
		if node.HasDirectEval && !function.Strict {
			function.BodyEvalVars = evalVars(function, varScope, "%bodyevalvars@")
		}
	}
	an.hoist(function, node.Body, varScope, true)
	an.lexicals(node.Body, varScope, true)
	if function.ParamExprs {
		for _, b := range varScope.Decls {
			if b.Lexical && params[b.Name] {
				an.failRedeclaration(b.Pos, b.Name)
			}
		}
	}
	an.stmts(node.Body)
}

// class analyzes a class in its class scope, which holds its inner name and its private names. The heritage and the
// computed keys run in it.
func (an *analyzer) class(c *syntax.Class) {
	classScope := an.push(KindClass, c)
	classScope.Strict = true
	if c.Name != nil {
		inner := an.declare(classScope, c.Name.Name, BindClassInner, true, c.Name, c.Name.Start)
		inner.InitEnd = c.End
		target := inner
		if c.Declaration {
			target = an.lookup(classScope.Parent, c.Name.Name)
		}
		if target != nil {
			an.info.References[c.Name] = &Reference{Binding: target, Function: an.fn, Decl: true}
		}
	}
	for i := range c.PrivateNames {
		an.declarePrivate(classScope, &c.PrivateNames[i])
	}
	an.expr(c.Heritage)
	for _, element := range c.Elements {
		an.propertyKey(element.Key, element.Computed)
		if element.Value != nil {
			an.function(element.Value)
		}
	}
	an.pop()
}

// declarePrivate declares a private name, where a getter and a setter of one name are one binding.
func (an *analyzer) declarePrivate(cs *Scope, decl *syntax.PrivateDecl) {
	b := cs.Names[decl.Name]
	if b == nil {
		b = &Binding{Name: decl.Name, Kind: BindPrivateName, Scope: cs, Function: an.fn, Pos: decl.Pos, Private: decl}
		cs.add(b)
	}
	b.Getter = b.Getter || decl.Kind == syntax.ElementGetter
	b.Setter = b.Setter || decl.Kind == syntax.ElementSetter
}
