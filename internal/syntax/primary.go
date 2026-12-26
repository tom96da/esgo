// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package syntax

// parsePrimary parses a PrimaryExpression, and an arrow function that starts the current AssignmentExpression.
func (p *parser) parsePrimary() Expr {
	if lit := p.parseLiteralPrimary(); lit != nil {
		return lit
	}
	start := p.tok.start
	switch {
	case p.at(tokenIdentifier):
		return p.parseIdentifierPrimary()
	case p.at(tokenLeftBracket):
		return p.parseArrayLiteral()
	case p.at(tokenLeftBrace):
		return p.parseObjectLiteral()
	case p.at(tokenFunction):
		return p.parseFunctionExpression(start, false)
	case p.at(tokenClass):
		return p.parseClass(false, false)
	case p.at(tokenLeftParen):
		return p.parseParenthesizedOrArrow()
	case p.at(tokenPrivateIdentifier):
		p.fail(start, "unexpected private name")
	case p.at(tokenEnum):
		p.fail(start, `"enum" is a reserved word`)
	}
	p.unexpected()
	return nil
}

// parseLiteralPrimary parses this, a literal or a template, and returns nil for other tokens.
func (p *parser) parseLiteralPrimary() Expr {
	start := p.tok.start
	switch {
	case p.eat(tokenThis):
		return &ThisExpr{Span: p.span(start)}
	case p.eat(tokenNull):
		return &NullLit{Span: p.span(start)}
	case p.at(tokenTrue) || p.at(tokenFalse):
		value := p.at(tokenTrue)
		p.next()
		return &BooleanLit{Span: p.span(start), Value: value}
	case p.at(tokenNumeric) || p.at(tokenBigInt) || p.at(tokenString):
		return p.parseLiteral()
	case p.at(tokenSlash) || p.at(tokenSlashAssign):
		return p.parseRegExp()
	case p.at(tokenNoSubstitutionTemplate) || p.at(tokenTemplateHead):
		return p.parseTemplate(false)
	}
	return nil
}

// parseLiteral parses a numeric, BigInt or string literal, as an expression or a property name.
func (p *parser) parseLiteral() Expr {
	t := p.tok
	span := Span{t.start, t.end}
	var lit Expr
	switch {
	case t.kind == tokenBigInt:
		lit = &BigIntLit{Span: span, Raw: t.value}
	case t.kind == tokenNumeric && t.flags&flagLegacyOctal != 0 && p.g.strict:
		p.fail(t.start, "legacy octal literals are not allowed in strict mode")
	case t.kind == tokenNumeric:
		lit = p.nodes.numeric(NumericLit{Span: span, Raw: t.value})
	default:
		p.checkOctalEscape()
		lit = p.nodes.string(StringLit{Span: span, Value: t.value})
	}
	p.next()
	return lit
}

// checkOctalEscape fails for a string token with a LegacyOctalEscapeSequence or a NonOctalDecimalEscapeSequence in
// strict mode code.
func (p *parser) checkOctalEscape() {
	if p.tok.flags&flagOctalEscape != 0 && p.g.strict {
		p.fail(p.tok.start, "octal escape sequences are not allowed in strict mode")
	}
}

// parseIdentifierPrimary parses an IdentifierReference, an arrow function with one parameter, or what starts with
// async, which is an async function expression, an async arrow function or a call of a function named async.
func (p *parser) parseIdentifierPrimary() Expr {
	t := p.tok
	start := t.start
	canArrow := start == p.f.arrowStart
	if t.isWord(wordAsync) {
		next := p.peek()
		switch {
		case next.kind == tokenFunction && !next.newline:
			p.next()
			return p.parseFunctionExpression(start, true)
		case canArrow && next.kind == tokenIdentifier && !next.newline && p.asyncArrowFollows():
			return p.parseAsyncArrowIdentifier(start)
		case canArrow && next.kind == tokenLeftParen && !next.newline:
			return p.parseAsyncCallOrArrow(start)
		}
	}
	id := p.nodes.identifier(Identifier{Span: Span{start, t.end}, Name: t.value})
	escaped := t.escaped()
	p.next()
	if canArrow && p.at(tokenArrow) {
		if p.tok.newline {
			p.fail(p.tok.start, `a line terminator cannot precede "=>"`)
		}
		p.checkBinding(id.Name, id.Start, escaped)
		return p.parseArrowBody(start, []Node{id}, nil, false, false)
	}
	p.checkReference(id.Name, id.Start, escaped)
	return id
}

// asyncArrowFollows reports whether async name => follows, with no line terminator before the name.
func (p *parser) asyncArrowFollows() bool {
	_, second := p.peek2()
	return second.kind == tokenArrow
}

// parseAsyncArrowIdentifier parses async name => body.
func (p *parser) parseAsyncArrowIdentifier(start Pos) Expr {
	p.next()
	id := p.nodes.identifier(Identifier{Span: Span{p.tok.start, p.tok.end}, Name: p.tok.value})
	escaped := p.tok.escaped()
	p.next()
	if p.tok.newline {
		p.fail(p.tok.start, `a line terminator cannot precede "=>"`)
	}
	if id.Name == wordAwait {
		p.fail(id.Start, `"await" cannot be a parameter of an async arrow function`)
	}
	saved := p.g
	p.g.await = true // The parameter is in [+Await].
	p.checkBinding(id.Name, id.Start, escaped)
	p.g = saved
	return p.parseArrowBody(start, []Node{id}, nil, true, false)
}

func (p *parser) parseArrayLiteral() *ArrayLit {
	start := p.tok.start
	p.next()
	saved := p.f.noIn
	p.f.noIn = false
	array := &ArrayLit{}
	for p.more(tokenRightBracket) {
		if p.eat(tokenComma) {
			array.Elements = append(array.Elements, nil)
			continue
		}
		var element Expr
		if p.at(tokenEllipsis) {
			spreadStart := p.tok.start
			p.next()
			x := p.parseAssignment(true)
			element = &SpreadElement{Span: p.span(spreadStart), X: x}
		} else {
			element = p.parseAssignment(true)
		}
		array.Elements = append(array.Elements, element)
		if !p.at(tokenRightBracket) {
			p.expect(tokenComma)
			array.trailingComma = p.at(tokenRightBracket)
		}
	}
	p.f.noIn = saved
	p.next()
	array.Span = p.span(start)
	return array
}

func (p *parser) parseRegExp() *RegExpLit {
	start := p.tok.start
	p.s.rescanRegExp(start)
	pattern, flags := p.tok.value, p.tok.regExpFlags
	p.validateRegExp(start, pattern, flags)
	p.next()
	return &RegExpLit{Span: p.span(start), Pattern: pattern, Flags: flags}
}

// parseTemplate parses a template literal from its first token. An invalid escape is an error unless the template
// is tagged.
func (p *parser) parseTemplate(tagged bool) *TemplateLit {
	start := p.tok.start
	template := &TemplateLit{}
	for {
		t := p.tok
		last := t.kind == tokenNoSubstitutionTemplate || t.kind == tokenTemplateTail
		rawEnd := t.end - Pos(len("${"))
		if last {
			rawEnd = t.end - Pos(len("`"))
		}
		element := &TemplateElement{Span: Span{t.start, t.end}, Raw: templateRaw(p.s.text[t.start+1 : rawEnd])}
		if t.flags&flagNotEscape != 0 {
			if !tagged {
				p.fail(t.notEscapeAt, "invalid escape sequence in a template literal")
			}
		} else {
			element.Cooked = t.value
			element.CookedValid = true
		}
		template.Elements = append(template.Elements, element)
		p.next()
		if last {
			break
		}
		template.Substitutions = append(template.Substitutions, p.parseExpressionIn())
		if !p.at(tokenRightBrace) {
			p.failExpected(`"}" in a template literal`)
		}
		p.s.rescanTemplate(p.tok.start)
	}
	template.Span = p.span(start)
	return template
}
