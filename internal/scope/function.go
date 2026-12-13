// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package scope

import (
	"slices"
	"strconv"

	"github.com/tom96da/esgo/internal/syntax"
)

// function analyzes a function in the scope where it is defined.
func (a *analyzer) function(node *syntax.Function) {
	outerScope, outerFn := a.cur, a.fn
	function := &Function{
		Node: node, Parent: outerFn, Strict: node.Strict, Arrow: node.Kind == syntax.FuncArrow,
		ParamExprs: !node.SimpleParams, DirectEval: node.HasDirectEval,
	}
	a.info.Functions[node] = function
	a.fn = function
	if node.Name != nil && !node.Declaration && node.Kind == syntax.FuncNormal {
		a.ownName(function, node.Name)
	}
	paramScope := a.push(KindParams, nil) // Info.Scopes keeps a function as a key for the block of an if branch.
	paramScope.Node = node
	function.ParamScope = paramScope
	function.VarScope = paramScope
	params := a.declareParams(function, node)
	a.declareArguments(function, params)
	if node.HasDirectEval && !function.Strict {
		function.EvalVars = evalVars(function, paramScope, "%evalvars@")
	}
	for _, p := range node.Params {
		a.bindingPattern(p, BindParam)
	}
	if node.Rest != nil {
		a.bindingPattern(node.Rest, BindParam)
	}
	a.functionBody(function, node, params)
	if function.DirectEval && function.Arguments != nil {
		function.ArgsUsed = true
	}
	a.cur, a.fn = outerScope, outerFn
}

// evalVars declares the variable object of a non-strict direct eval in s, named by prefix and the function's position.
func evalVars(function *Function, s *Scope, prefix string) *Binding {
	pos := function.Node.Start
	b := &Binding{Name: prefix + strconv.Itoa(int(pos)), Kind: BindEvalVars, Scope: s, Function: function, Pos: pos}
	// It comes first, so that Visible lists it after the bindings of the var scope, which a lookup consults first.
	s.Decls = append([]*Binding{b}, s.Decls...)
	s.Dynamic = b
	return b
}

// ownName declares the name of a named function expression in a scope of its own.
func (a *analyzer) ownName(function *Function, id *syntax.Identifier) {
	ns := a.push(KindFunctionName, nil)
	function.NameScope = ns
	b := a.declare(ns, id.Name, BindFunctionName, false, id, id.Start)
	function.SelfName = b
	a.info.References[id] = &Reference{Binding: b, Function: function, Decl: true}
}

// declareParams declares the parameters and returns their names. A parameter of a list with expressions starts in
// its temporal dead zone, which ends with its element.
func (a *analyzer) declareParams(function *Function, node *syntax.Function) map[string]bool {
	paramScope := function.ParamScope
	names := map[string]bool{}
	elements := node.Params
	if node.Rest != nil {
		elements = append(slices.Clip(elements), node.Rest)
	}
	for _, element := range elements {
		for _, id := range syntax.BoundNames(nil, element) {
			b := a.declare(paramScope, id.Name, BindParam, false, id, id.Start)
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
func (a *analyzer) declareArguments(function *Function, params map[string]bool) {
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
	function.Arguments = a.declare(function.ParamScope, "arguments", BindArguments, false, nil, node.Start)
	function.Mapped = !function.Strict && node.SimpleParams
}

// functionBody analyzes the body, in a var scope of its own when the parameters have expressions.
func (a *analyzer) functionBody(function *Function, node *syntax.Function, params map[string]bool) {
	if node.Body == nil {
		if node.ExprBody != nil {
			a.expr(node.ExprBody)
		}
		return
	}
	varScope := function.ParamScope
	if function.ParamExprs {
		varScope = a.push(KindBody, nil)
		varScope.Strict = function.Strict
		function.VarScope = varScope
		if node.HasDirectEval && !function.Strict {
			function.BodyEvalVars = evalVars(function, varScope, "%bodyevalvars@")
		}
	}
	a.hoist(function, node.Body, varScope, true)
	a.lexicals(node.Body, varScope, true)
	if function.ParamExprs {
		for _, b := range varScope.Decls {
			if b.Lexical && params[b.Name] {
				a.failRedeclaration(b.Pos, b.Name)
			}
		}
	}
	a.stmts(node.Body)
}

// class analyzes a class in its class scope, which holds its inner name and its private names. The heritage and the
// computed keys run in it.
func (a *analyzer) class(c *syntax.Class) {
	classScope := a.push(KindClass, c)
	classScope.Strict = true
	if c.Name != nil {
		inner := a.declare(classScope, c.Name.Name, BindClassInner, true, c.Name, c.Name.Start)
		inner.InitEnd = c.End
		target := inner
		if c.Declaration {
			target = a.lookup(classScope.Parent, c.Name.Name)
		}
		if target != nil {
			a.info.References[c.Name] = &Reference{Binding: target, Function: a.fn, Decl: true}
		}
	}
	for i := range c.PrivateNames {
		a.declarePrivate(classScope, &c.PrivateNames[i])
	}
	a.expr(c.Heritage)
	for _, element := range c.Elements {
		a.propertyKey(element.Key, element.Computed)
		if element.Value != nil {
			a.function(element.Value)
		}
	}
	a.pop()
}

// declarePrivate declares a private name, where a getter and a setter of one name are one binding.
func (a *analyzer) declarePrivate(cs *Scope, decl *syntax.PrivateDecl) {
	b := cs.Names[decl.Name]
	if b == nil {
		b = &Binding{Name: decl.Name, Kind: BindPrivate, Scope: cs, Function: a.fn, Pos: decl.Pos, Private: decl}
		cs.add(b)
	}
	b.Getter = b.Getter || decl.Kind == syntax.ElementGetter
	b.Setter = b.Setter || decl.Kind == syntax.ElementSetter
}
