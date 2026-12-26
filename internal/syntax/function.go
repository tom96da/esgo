// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package syntax

import "github.com/tom96da/esgo/internal/chars"

// savedFunction is what entering a function body saves and leaving it restores.
type savedFunction struct {
	g grammar
	f funcState
}

func (p *parser) enterFunction(fn *Function) savedFunction {
	saved := savedFunction{g: p.g, f: p.f}
	p.f = funcState{}
	p.funcs = append(p.funcs, fn)
	return saved
}

func (p *parser) leaveFunction(saved savedFunction) {
	p.g = saved.g
	p.f = saved.f
	p.funcs = p.funcs[:len(p.funcs)-1]
}

// functionGrammar is the grammar of the body of a function that is not an arrow, inside code of the given
// strictness.
func (p *parser) functionGrammar(function *Function, strict bool) grammar {
	gram := grammar{
		strict:        strict,
		yield:         function.Generator,
		await:         function.Async,
		awaitReserved: p.opts.Module,
		inFunction:    true,
		newTarget:     true,
	}
	switch function.Kind {
	case FuncMethod, FuncGetter, FuncSetter, FuncClassCtor:
		gram.superProperty = true
	case FuncDerivedCtor:
		gram.superProperty = true
		gram.superCall = true
	case FuncNormal, FuncArrow, FuncFieldInit, FuncStaticBlock:
	}
	return gram
}

// parseFunctionExpression parses a function expression from function, after async when async is set.
func (p *parser) parseFunctionExpression(start Pos, async bool) Expr {
	p.expect(tokenFunction)
	function := &Function{Span: Span{Start: start}, Kind: FuncNormal, Async: async, Generator: p.eat(tokenStar)}
	if !p.at(tokenLeftParen) {
		// The name of an expression is in the function's own [Yield] and [Await].
		saved, awaitIdent := p.g, p.f.lastAwaitIdent
		p.g.yield = function.Generator
		p.g.await = async
		p.g.awaitReserved = p.opts.Module
		function.Name = p.parseBindingIdentifier()
		p.g, p.f.lastAwaitIdent = saved, awaitIdent
	}
	p.parseFunctionRest(function)
	return function
}

// parseFunctionDeclaration parses a function declaration from function, after async when async is set. The name
// may be absent in export default.
func (p *parser) parseFunctionDeclaration(start Pos, async, nameOptional bool) *Function {
	p.expect(tokenFunction)
	function := &Function{
		Span: Span{Start: start}, Kind: FuncNormal, Async: async, Generator: p.eat(tokenStar), Declaration: true,
	}
	if !p.at(tokenLeftParen) || !nameOptional {
		function.Name = p.parseBindingIdentifier()
	}
	p.parseFunctionRest(function)
	return function
}

// parseMethod parses the parameters and the body of a method, an accessor or a constructor.
func (p *parser) parseMethod(start Pos, kind FuncKind, async, generator, static bool) *Function {
	function := &Function{Span: Span{Start: start}, Kind: kind, Async: async, Generator: generator, Static: static}
	p.parseFunctionRest(function)
	switch {
	case kind == FuncGetter && (len(function.Params) != 0 || function.Rest != nil):
		p.fail(start, "a getter must have no parameters")
	case kind == FuncSetter && (len(function.Params) != 1 || function.Rest != nil):
		p.fail(start, "a setter must have exactly one parameter")
	}
	return function
}

// parseFunctionRest parses (parameters) { body } of a function that is not an arrow.
func (p *parser) parseFunctionRest(function *Function) {
	outerStrict := p.g.strict
	saved := p.enterFunction(function)
	p.g = p.functionGrammar(function, outerStrict)
	p.g.inParams = true
	names := p.parseFormalParameters(function)
	function.ParamsEnd = p.prevEnd
	p.g.inParams = false
	p.expect(tokenLeftBrace)
	function.Body = p.parseBody(tokenRightBrace, function)
	function.Strict = p.g.strict
	p.next()
	function.End = p.prevEnd
	if function.Strict && !outerStrict {
		if function.Name != nil {
			p.checkStrictBinding(function.Name)
		}
		for _, id := range names {
			p.checkStrictBinding(id)
		}
	}
	if function.Strict || !function.SimpleParams || function.Kind != FuncNormal {
		p.checkDuplicateParameters(names)
	}
	p.leaveFunction(saved)
}

// checkDuplicateParameters applies the early error that the bound names of the parameters contain a duplicate.
func (p *parser) checkDuplicateParameters(names []*Identifier) {
	seen := make(map[string]struct{}, len(names))
	for _, id := range names {
		if _, dup := seen[id.Name]; dup {
			p.fail(id.Start, "the parameter "+chars.Quote(id.Name)+" is already declared")
		}
		seen[id.Name] = struct{}{}
	}
}

// parseFormalParameters parses (FormalParameters) into function and returns their bound names.
func (p *parser) parseFormalParameters(function *Function) []*Identifier {
	p.expect(tokenLeftParen)
	simple := true
	for p.more(tokenRightParen) {
		if p.at(tokenEllipsis) {
			restStart := p.tok.start
			p.next()
			function.Rest = p.parseBindingTarget()
			simple = false
			if p.at(tokenAssign) {
				p.fail(p.tok.start, "a rest parameter cannot have an initializer")
			}
			if !p.at(tokenRightParen) {
				p.fail(restStart, "a rest parameter must be last")
			}
			break
		}
		param := p.parseBindingElement()
		if _, ok := param.(*Identifier); !ok {
			simple = false
		}
		function.Params = append(function.Params, param)
		if !p.at(tokenRightParen) {
			p.expect(tokenComma)
		}
	}
	p.next()
	function.SimpleParams = simple
	return parameterNames(function.Params, function.Rest)
}

func parameterNames(params []Node, rest Node) []*Identifier {
	var names []*Identifier
	for _, param := range params {
		names = BoundNames(names, param)
	}
	if rest != nil {
		names = BoundNames(names, rest)
	}
	return names
}

func isSimpleParameterList(params []Node, rest Node) bool {
	if rest != nil {
		return false
	}
	for _, param := range params {
		if _, ok := param.(*Identifier); !ok {
			return false
		}
	}
	return true
}

// parseArrowBody parses the arrow and the body of an arrow function with the given parameters, which hold a direct
// eval candidate when directEval is set.
func (p *parser) parseArrowBody(start Pos, params []Node, rest Node, async, directEval bool) Expr {
	if !p.at(tokenArrow) {
		p.failExpected(`"=>"`)
	}
	if p.tok.newline {
		p.fail(p.tok.start, `a line terminator cannot precede "=>"`)
	}
	function := &Function{
		Span: Span{Start: start}, Kind: FuncArrow, Async: async, Params: params, Rest: rest,
		SimpleParams: isSimpleParameterList(params, rest), HasDirectEval: directEval,
	}
	p.next()
	outer := p.g
	noIn := p.f.noIn
	saved := p.enterFunction(function)
	p.g = grammar{
		strict:        outer.strict,
		await:         async,
		awaitReserved: p.opts.Module,
		inFunction:    true,
		superProperty: outer.superProperty,
		superCall:     outer.superCall,
		newTarget:     outer.newTarget,
		noArguments:   outer.noArguments,
	}
	if p.eat(tokenLeftBrace) {
		function.Body = p.parseBody(tokenRightBrace, function)
		p.next()
	} else {
		p.f.noIn = noIn
		function.ExprBody = p.parseAssignment(false)
	}
	function.Strict = p.g.strict
	function.End = p.prevEnd
	names := parameterNames(params, rest)
	if function.Strict && !outer.strict {
		for _, id := range names {
			p.checkStrictBinding(id)
		}
	}
	p.checkDuplicateParameters(names)
	p.leaveFunction(saved)
	return function
}
