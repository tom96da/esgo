// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package syntax

// parseLeftHandSide parses a LeftHandSideExpression, which holds new, member and call chains and optional chains.
func (p *parser) parseLeftHandSide() Expr {
	start := p.tok.start
	var expr Expr
	switch {
	case p.at(tokenNew):
		expr = p.parseNew()
	case p.at(tokenSuper):
		expr = p.parseSuper(true)
	case p.at(tokenImport):
		expr = p.parseImport()
	default:
		expr = p.parsePrimary()
		if isArrow(expr) {
			return expr
		}
	}
	return p.parseCallTail(expr, start, true)
}

// parseSuper parses a SuperProperty, or a SuperCall when allowCall is set.
func (p *parser) parseSuper(allowCall bool) Expr {
	start := p.tok.start
	p.next()
	switch {
	case p.at(tokenLeftParen):
		if !allowCall || !p.g.superCall {
			p.fail(start, `"super" can only be called in the constructor of a derived class`)
		}
		args := p.parseArguments()
		return &SuperCall{Span: p.span(start), Args: args}
	case p.at(tokenDot) || p.at(tokenLeftBracket):
		if !p.g.superProperty {
			p.fail(start, `"super" properties are only valid in methods`)
		}
		if p.eat(tokenLeftBracket) {
			x := p.parseExpressionIn()
			p.expect(tokenRightBracket)
			return &SuperProperty{Span: p.span(start), Property: x, Computed: true}
		}
		p.next()
		if p.at(tokenPrivateIdentifier) {
			p.fail(p.tok.start, `private names cannot be accessed through "super"`)
		}
		name := p.parsePropertyIdentifierName()
		return &SuperProperty{Span: p.span(start), Property: name}
	}
	p.fail(start, `unexpected "super"`)
	return nil
}

// parsePropertyIdentifierName parses the IdentifierName after a dot.
func (p *parser) parsePropertyIdentifierName() *IdentifierName {
	if !p.tok.kind.isIdentifierName() {
		p.failExpected("a property name")
	}
	name := p.nodes.identifierName(IdentifierName{Span: Span{p.tok.start, p.tok.end}, Name: p.tok.value})
	p.next()
	return name
}

// parseImport parses an ImportCall or ImportMeta.
func (p *parser) parseImport() Expr {
	start := p.tok.start
	if p.tok.escaped() {
		p.fail(start, "a keyword cannot contain escaped characters")
	}
	p.next()
	if p.eat(tokenDot) {
		if !p.isWord("meta") {
			p.failExpected(`"meta"`)
		}
		if !p.opts.Module {
			p.fail(start, `"import.meta" is only valid in module code`)
		}
		p.next()
		return &ImportMeta{Span: p.span(start)}
	}
	if !p.at(tokenLeftParen) {
		p.failExpected(`"(" after "import"`)
	}
	p.next()
	if p.at(tokenRightParen) {
		p.unexpected()
	}
	call := &ImportCall{Specifier: p.parseAssignmentIn()}
	if p.eat(tokenComma) && !p.at(tokenRightParen) {
		call.Options = p.parseAssignmentIn()
		p.eat(tokenComma)
	}
	p.expect(tokenRightParen)
	call.Span = p.span(start)
	return call
}

// parseNew parses new with its callee and arguments, or new.target.
func (p *parser) parseNew() Expr {
	start := p.tok.start
	p.next()
	if p.eat(tokenDot) {
		if !p.isWord("target") {
			p.failExpected(`"target"`)
		}
		if !p.g.newTarget {
			p.fail(start, `"new.target" is only valid in functions`)
		}
		p.next()
		return &NewTarget{Span: p.span(start)}
	}
	calleeStart := p.tok.start
	var callee Expr
	switch {
	case p.at(tokenNew):
		p.nest()
		callee = p.parseNew()
		p.unnest()
	case p.at(tokenSuper):
		callee = p.parseSuper(false)
	case p.at(tokenImport):
		if p.peek().kind != tokenDot {
			p.fail(p.tok.start, "an import call cannot be constructed")
		}
		callee = p.parseImport()
	default:
		callee = p.parsePrimary()
		if isArrow(callee) {
			p.fail(calleeStart, "unexpected arrow function")
		}
	}
	callee = p.parseCallTail(callee, calleeStart, false)
	n := &NewExpr{Callee: callee}
	if p.at(tokenLeftParen) {
		n.Args = p.parseArguments()
	}
	n.Span = p.span(start)
	return n
}

// parseCallTail parses the member accesses, calls when allowCall is set, optional links and tagged templates that
// follow expr.
func (p *parser) parseCallTail(expr Expr, start Pos, allowCall bool) Expr {
	chain := false
	depth := p.depth
	for {
		switch {
		case p.eat(tokenDot):
			expr = p.parseDotMember(expr, start, false)
		case p.at(tokenOptionalChain):
			if !allowCall {
				p.fail(p.tok.start, "an optional chain cannot be constructed")
			}
			chain = true
			p.next()
			expr = p.parseOptionalLink(expr, start)
		case p.eat(tokenLeftBracket):
			x := p.parseExpressionIn()
			p.expect(tokenRightBracket)
			expr = p.nodes.member(MemberExpr{Span: p.span(start), Object: expr, Property: x, Computed: true})
		case p.at(tokenLeftParen) && allowCall:
			expr = p.parseCall(expr, start)
		case p.at(tokenNoSubstitutionTemplate) || p.at(tokenTemplateHead):
			if chain {
				p.fail(p.tok.start, "a tagged template cannot be in an optional chain")
			}
			template := p.parseTemplate(true)
			expr = &TaggedTemplate{Span: p.span(start), Tag: expr, Template: template}
		default:
			if chain {
				expr = &OptionalExpr{Span: p.span(start), X: expr}
			}
			p.depth = depth
			return expr
		}
		p.nest()
	}
}

func (p *parser) parseCall(callee Expr, start Pos) Expr {
	args := p.parseArguments()
	call := p.nodes.call(CallExpr{Span: p.span(start), Callee: callee, Args: args})
	if _, ok := DirectEvalCallee(call); ok {
		p.noteDirectEval()
	}
	return call
}

// parseOptionalLink parses what follows the question mark and the dot of an optional link.
func (p *parser) parseOptionalLink(expr Expr, start Pos) Expr {
	switch {
	case p.at(tokenLeftParen):
		args := p.parseArguments()
		return p.nodes.call(CallExpr{Span: p.span(start), Callee: expr, Args: args, Optional: true})
	case p.eat(tokenLeftBracket):
		x := p.parseExpressionIn()
		p.expect(tokenRightBracket)
		return p.nodes.member(MemberExpr{
			Span: p.span(start), Object: expr, Property: x, Computed: true, Optional: true,
		})
	case p.at(tokenNoSubstitutionTemplate) || p.at(tokenTemplateHead):
		p.fail(p.tok.start, "a tagged template cannot be in an optional chain")
	}
	return p.parseDotMember(expr, start, true)
}

// parseDotMember parses the name or private name after a dot.
func (p *parser) parseDotMember(object Expr, start Pos, optional bool) Expr {
	if p.at(tokenPrivateIdentifier) {
		name := &PrivateIdentifier{Span: Span{p.tok.start, p.tok.end}, Name: "#" + p.tok.value}
		p.usePrivateName(name.Name, name.Start)
		p.next()
		return p.nodes.member(MemberExpr{Span: p.span(start), Object: object, Property: name, Optional: optional})
	}
	name := p.parsePropertyIdentifierName()
	return p.nodes.member(MemberExpr{Span: p.span(start), Object: object, Property: name, Optional: optional})
}

// parseArguments parses an argument list in parentheses.
func (p *parser) parseArguments() []Expr {
	p.expect(tokenLeftParen)
	saved := p.f.noIn
	p.f.noIn = false
	var args []Expr
	for p.more(tokenRightParen) {
		if p.at(tokenEllipsis) {
			start := p.tok.start
			p.next()
			x := p.parseAssignment(false)
			args = append(args, &SpreadElement{Span: p.span(start), X: x})
		} else {
			args = append(args, p.parseAssignment(false))
		}
		if !p.at(tokenRightParen) {
			p.expect(tokenComma)
		}
	}
	p.f.noIn = saved
	p.next()
	return args
}
