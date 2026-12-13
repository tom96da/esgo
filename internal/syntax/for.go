// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package syntax

// parseFor parses a for, for-in, for-of or for await statement.
func (p *parser) parseFor() Stmt {
	start := p.tok.start
	p.next()
	isAwait := false
	if p.isWord(wordAwait) {
		if !p.g.await || p.g.inParams {
			p.fail(p.tok.start, `"for await" is only valid in async functions and modules`)
		}
		isAwait = true
		p.noteTopLevelAwait()
		p.next()
	}
	p.expect(tokenLeftParen)
	headStart := p.tok.start
	saved := p.f.noIn
	p.f.noIn = true
	decl := p.parseForDeclaration(headStart)
	if decl == nil && !p.at(tokenSemicolon) {
		return p.parseForExpressionHead(start, headStart, isAwait, saved)
	}
	p.f.noIn = saved
	var init Node
	if decl != nil {
		if p.isWord("of") || p.at(tokenIn) {
			return p.finishForInOfDeclaration(start, isAwait, decl)
		}
		for _, d := range decl.List {
			p.checkInitializer(decl.Kind, d)
		}
		init = decl
	}
	if isAwait {
		p.failExpected(`"of"`)
	}
	return p.finishFor(start, init)
}

// parseForDeclaration parses the declaration that starts the head of a for statement, and returns nil when the head
// does not start with one.
func (p *parser) parseForDeclaration(start Pos) *VarDecl {
	switch {
	case p.eat(tokenVar):
		return p.parseDeclarators(start, DeclVar, true)
	case p.eat(tokenConst):
		return p.parseDeclarators(start, DeclConst, true)
	case p.isWord(wordLet) && p.letStartsDeclaration():
		p.next()
		return p.parseDeclarators(start, DeclLet, true)
	case p.isWord("using") && p.usingStartsDeclaration(true):
		p.next()
		return p.parseDeclarators(start, DeclUsing, true)
	case p.isWord(wordAwait) && p.g.await && p.awaitUsingStartsDeclaration():
		p.next()
		p.next()
		p.noteTopLevelAwait()
		return p.parseDeclarators(start, DeclAwaitUsing, true)
	}
	return nil
}

// parseForExpressionHead parses a head that starts with an expression, which a for-in or for-of head reinterprets
// as an assignment target.
func (p *parser) parseForExpressionHead(start, headStart Pos, isAwait, savedNoIn bool) Stmt {
	startsLet := p.isWord(wordLet)
	outer := p.f.cover
	p.f.cover = coverError{}
	init := p.parseAssignment(true)
	if isOf := p.isWord("of"); isOf || p.at(tokenIn) {
		if startsLet && isOf {
			p.fail(headStart, `the left side of for-of cannot start with "let"`)
		}
		if id, ok := init.(*Identifier); ok && isOf && !isAwait && id.Name == wordAsync && id.Start == headStart &&
			id.End-id.Start == Pos(len(wordAsync)) {
			p.fail(headStart, `the left side of for-of cannot be "async"`)
		}
		target := p.forInOfTarget(init)
		p.f.cover = outer
		p.f.noIn = savedNoIn
		return p.finishForInOf(start, isAwait, target, isOf)
	}
	if p.f.cover.pos != 0 {
		p.failCover()
	}
	p.f.cover = outer
	if p.at(tokenComma) {
		list := []Expr{init}
		for p.eat(tokenComma) {
			list = append(list, p.parseAssignment(false))
		}
		init = &SequenceExpr{Span: p.span(headStart), List: list}
	}
	p.f.noIn = savedNoIn
	if isAwait {
		p.failExpected(`"of"`)
	}
	return p.finishFor(start, init)
}

// forInOfTarget turns the expression before in or of into an assignment pattern or a target.
func (p *parser) forInOfTarget(e Expr) Node {
	if isObjectOrArrayLit(e) {
		return p.toAssignmentPattern(e)
	}
	return p.checkTarget(e, true)
}

// finishForInOfDeclaration checks the declaration of a for-in or for-of head and parses the rest.
func (p *parser) finishForInOfDeclaration(start Pos, isAwait bool, decl *VarDecl) Stmt {
	isOf := p.isWord("of")
	if len(decl.List) != 1 {
		p.fail(decl.Start, "a for-in or for-of head declares only one binding")
	}
	d := decl.List[0]
	if d.Init != nil {
		// Non-strict code allows an initializer in for (var name = init in object) (B.3.5).
		_, simple := d.Target.(*Identifier)
		if isOf || decl.Kind != DeclVar || p.g.strict || !simple {
			p.fail(d.Start, "a for-in or for-of declaration cannot have an initializer")
		}
	}
	if !isOf && (decl.Kind == DeclUsing || decl.Kind == DeclAwaitUsing) {
		p.fail(decl.Start, "a using declaration is not allowed in a for-in head")
	}
	return p.finishForInOf(start, isAwait, decl, isOf)
}

// finishFor parses the rest of a for statement after its initialization.
func (p *parser) finishFor(start Pos, init Node) Stmt {
	p.expect(tokenSemicolon)
	stmt := &ForStmt{Init: init}
	if !p.at(tokenSemicolon) {
		stmt.Test = p.parseExpressionIn()
	}
	p.expect(tokenSemicolon)
	if !p.at(tokenRightParen) {
		stmt.Update = p.parseExpressionIn()
	}
	p.expect(tokenRightParen)
	stmt.Body = p.parseIterationBody()
	stmt.Span = p.span(start)
	return stmt
}

// finishForInOf parses in or of and the rest of a for-in or for-of statement.
func (p *parser) finishForInOf(start Pos, isAwait bool, left Node, isOf bool) Stmt {
	if isAwait && !isOf {
		p.failExpected(`"of"`)
	}
	p.next()
	var right Expr
	if isOf {
		right = p.parseAssignmentIn()
	} else {
		right = p.parseExpressionIn()
	}
	p.expect(tokenRightParen)
	body := p.parseIterationBody()
	if isOf {
		return &ForOfStmt{Span: p.span(start), Await: isAwait, Left: left, Right: right, Body: body}
	}
	return &ForInStmt{Span: p.span(start), Left: left, Right: right, Body: body}
}
