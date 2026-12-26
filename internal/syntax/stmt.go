// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package syntax

// parseStatementListItem parses a Statement or a Declaration, and at the top of a module an import or an export.
func (p *parser) parseStatementListItem() Stmt {
	top := p.g.topLevel
	p.g.topLevel = false
	p.nest()
	stmt := p.parseStatementListItemAt(top)
	p.unnest()
	p.g.topLevel = top
	return stmt
}

func (p *parser) parseStatementListItemAt(top bool) Stmt {
	start := p.tok.start
	switch {
	case p.at(tokenFunction):
		return p.parseFunctionDeclaration(start, false, false)
	case p.at(tokenClass):
		return p.parseClass(true, false)
	case p.at(tokenConst):
		return p.parseLexicalDeclaration(DeclConst)
	case p.at(tokenImport) && !p.importIsExpression():
		if !p.opts.Module || !top {
			p.fail(start, "an import declaration may only appear at the top level of a module")
		}
		return p.parseImportDeclaration()
	case p.at(tokenExport):
		if !p.opts.Module || !top {
			p.fail(start, "an export declaration may only appear at the top level of a module")
		}
		return p.parseExportDeclaration()
	case p.at(tokenIdentifier) && !p.tok.escaped():
		if decl := p.parseContextualDeclaration(start, top); decl != nil {
			return decl
		}
	}
	return p.parseStatement()
}

// importIsExpression reports whether import starts an ImportCall or ImportMeta rather than a declaration.
func (p *parser) importIsExpression() bool {
	next := p.peek().kind
	return next == tokenLeftParen || next == tokenDot
}

// parseContextualDeclaration parses a declaration that starts with a contextual keyword, which is let, async function,
// using or await using. It returns nil when the identifier does not start one.
func (p *parser) parseContextualDeclaration(start Pos, top bool) Stmt {
	switch p.tok.value {
	case wordLet:
		if p.letStartsDeclaration() {
			return p.parseLexicalDeclaration(DeclLet)
		}
	case wordAsync:
		if next := p.peek(); next.kind == tokenFunction && !next.newline {
			p.next()
			return p.parseFunctionDeclaration(start, true, false)
		}
	case "using":
		if p.usingStartsDeclaration(false) {
			p.checkUsingPlacement(top)
			return p.parseLexicalDeclaration(DeclUsing)
		}
	case wordAwait:
		if p.g.await && p.awaitUsingStartsDeclaration() {
			p.checkUsingPlacement(top)
			p.noteTopLevelAwait()
			return p.parseLexicalDeclaration(DeclAwaitUsing)
		}
	}
	return nil
}

func (p *parser) checkUsingPlacement(top bool) {
	if top && !p.opts.Module {
		p.fail(p.tok.start, "a using declaration is not allowed at the top level of a script")
	}
	if p.g.inSwitch && p.f.inCaseClause {
		p.fail(p.tok.start, "a using declaration is not allowed directly in a case clause")
	}
}

// letStartsDeclaration reports whether let starts a LexicalDeclaration, which an identifier, [ or { after it tells.
func (p *parser) letStartsDeclaration() bool {
	next := p.peek().kind
	return next == tokenLeftBracket || next == tokenLeftBrace || next == tokenIdentifier
}

// usingStartsDeclaration reports whether using starts a UsingDeclaration, which it does with no line terminator before
// a BindingIdentifier. In the head of a for statement, using of is a declaration only before = or ;.
func (p *parser) usingStartsDeclaration(inFor bool) bool {
	next, second := p.peek2()
	if next.kind != tokenIdentifier || next.newline {
		return false
	}
	if inFor && next.isWord("of") {
		return second.kind == tokenAssign || second.kind == tokenSemicolon
	}
	return true
}

// awaitUsingStartsDeclaration reports whether await starts an AwaitUsingDeclaration, which it does as await using with
// no line terminator before using or the BindingIdentifier after it.
func (p *parser) awaitUsingStartsDeclaration() bool {
	// Keeps a regular expression after await from being read as a division, which a look two tokens ahead would do.
	if next := p.peek(); !next.isWord("using") || next.newline {
		return false
	}
	_, second := p.peek2()
	return second.kind == tokenIdentifier && !second.newline
}

// parseLexicalDeclaration parses a declaration of kind as a statement, from its first keyword.
func (p *parser) parseLexicalDeclaration(kind DeclKind) *VarDecl {
	start := p.tok.start
	if kind == DeclAwaitUsing {
		p.next()
	}
	p.next()
	decl := p.parseDeclarators(start, kind, false)
	p.semicolon()
	decl.End = p.prevEnd
	return decl
}

// parseDeclarators parses the declarators after the keywords of a declaration. In the head of a for statement the
// caller checks the initializers, as for-in and for-of differ.
func (p *parser) parseDeclarators(start Pos, kind DeclKind, inFor bool) *VarDecl {
	decl := &VarDecl{Kind: kind}
	for {
		declStart := p.tok.start
		target := p.parseDeclaratorTarget(kind)
		declarator := &Declarator{Target: target}
		if p.eat(tokenAssign) {
			declarator.Initializer = p.parseAssignment(false)
		}
		declarator.Span = p.span(declStart)
		if !inFor {
			p.checkMissingInitializer(kind, declarator)
		}
		decl.List = append(decl.List, declarator)
		if !p.eat(tokenComma) {
			break
		}
	}
	decl.Span = p.span(start)
	return decl
}

// parseDeclaratorTarget parses the binding of a declarator, which is a name in a using declaration.
func (p *parser) parseDeclaratorTarget(kind DeclKind) Node {
	var target Node
	if kind == DeclUsing || kind == DeclAwaitUsing {
		if p.at(tokenLeftBracket) || p.at(tokenLeftBrace) {
			p.fail(p.tok.start, "a using declaration cannot have a binding pattern")
		}
		target = p.parseBindingIdentifier()
	} else {
		target = p.parseBindingTarget()
	}
	if kind != DeclVar {
		p.checkLetName(target)
	}
	return target
}

// checkLetName applies the early error that a lexical declaration binds let.
func (p *parser) checkLetName(target Node) {
	for _, id := range BoundNames(nil, target) {
		if id.Name == wordLet {
			p.fail(id.Start, `"let" cannot be a lexically bound name`)
		}
	}
}

// checkMissingInitializer applies the early errors of a declarator without an initializer.
func (p *parser) checkMissingInitializer(kind DeclKind, d *Declarator) {
	if d.Initializer != nil {
		return
	}
	if kind == DeclConst || kind == DeclUsing || kind == DeclAwaitUsing {
		p.fail(d.Start, "missing initializer in a "+kind.String()+" declaration")
	}
	if _, ok := d.Target.(*Identifier); !ok {
		p.fail(d.Start, "missing initializer in a destructuring declaration")
	}
}

// parseStatement parses a Statement, where a declaration is an error except a function declaration that non-strict
// code allows (B.3.1, B.3.3).
func (p *parser) parseStatement() Stmt {
	p.nest()
	defer p.unnest()
	labels := p.f.pendingLabels
	p.f.pendingLabels = 0
	if stmt := p.parseKeywordStatement(labels); stmt != nil {
		return stmt
	}
	start := p.tok.start
	p.checkNotDeclaration(start)
	if p.at(tokenIdentifier) && p.peek().kind == tokenColon && !p.identifierIsOperator() {
		return p.parseLabelled(labels)
	}
	x := p.parseExpressionIn()
	p.semicolon()
	return p.nodes.exprStmt(ExprStmt{Span: p.span(start), X: x})
}

// parseKeywordStatement parses a statement that starts with a punctuator or a reserved word, and returns nil for
// other statements. The count labels directly precede it.
func (p *parser) parseKeywordStatement(labels int) Stmt {
	start := p.tok.start
	switch {
	case p.at(tokenLeftBrace):
		return p.parseBlock()
	case p.eat(tokenVar):
		decl := p.parseDeclarators(start, DeclVar, false)
		p.semicolon()
		decl.End = p.prevEnd
		return decl
	case p.eat(tokenSemicolon):
		return &EmptyStmt{Span: p.span(start)}
	case p.at(tokenIf):
		return p.parseIf()
	case p.at(tokenFor) || p.at(tokenWhile) || p.at(tokenDo):
		p.markIterationLabels(labels)
		return p.parseIteration()
	case p.at(tokenContinue) || p.at(tokenBreak):
		return p.parseBreakOrContinue()
	}
	return p.parseOtherKeywordStatement()
}

// parseOtherKeywordStatement parses return, with, switch, throw, try and debugger statements, and returns nil for
// other statements.
func (p *parser) parseOtherKeywordStatement() Stmt {
	start := p.tok.start
	switch {
	case p.at(tokenReturn):
		return p.parseReturn()
	case p.at(tokenWith):
		return p.parseWith()
	case p.at(tokenSwitch):
		return p.parseSwitch()
	case p.at(tokenThrow):
		return p.parseThrow()
	case p.at(tokenTry):
		return p.parseTry()
	case p.eat(tokenDebugger):
		p.semicolon()
		return &DebuggerStmt{Span: p.span(start)}
	}
	return nil
}

// identifierIsOperator reports whether the current identifier is yield or await where it is an operator, which a
// label cannot be.
func (p *parser) identifierIsOperator() bool {
	return p.tok.value == wordYield && p.g.yield || p.tok.value == wordAwait && p.g.await
}

// checkNotDeclaration fails where a declaration stands in the place of a Statement, and where an
// ExpressionStatement would start with let [.
func (p *parser) checkNotDeclaration(start Pos) {
	switch {
	case p.at(tokenFunction):
		p.fail(start, "a function declaration is not allowed in this position")
	case p.at(tokenClass):
		p.fail(start, "a class declaration is not allowed in this position")
	case p.at(tokenConst):
		p.fail(start, "a lexical declaration is not allowed in this position")
	case p.at(tokenImport) && !p.importIsExpression():
		p.fail(start, "an import declaration may only appear at the top level of a module")
	case p.at(tokenExport):
		p.fail(start, "an export declaration may only appear at the top level of a module")
	case p.isWord(wordLet):
		next := p.peek()
		if next.kind == tokenLeftBracket {
			p.fail(start, `an expression statement cannot start with "let ["`)
		}
		if (next.kind == tokenIdentifier || next.kind == tokenLeftBrace) && !next.newline {
			p.fail(start, "a lexical declaration is not allowed in this position")
		}
	case p.isWord(wordAsync):
		if next := p.peek(); next.kind == tokenFunction && !next.newline {
			p.fail(start, "an async function declaration is not allowed in this position")
		}
	}
}

func (p *parser) parseBlock() *BlockStmt {
	start := p.tok.start
	p.expect(tokenLeftBrace)
	savedCase := p.f.inCaseClause
	p.f.inCaseClause = false
	var list []Stmt
	for p.more(tokenRightBrace) {
		list = append(list, p.parseStatementListItem())
	}
	p.f.inCaseClause = savedCase
	p.next()
	return &BlockStmt{Span: p.span(start), List: list}
}

func (p *parser) parseReturn() *ReturnStmt {
	start := p.tok.start
	if !p.g.inFunction {
		p.fail(start, `"return" is only valid in a function`)
	}
	p.next()
	var x Expr
	if !p.tok.newline && !p.at(tokenSemicolon) && !p.at(tokenRightBrace) && !p.at(tokenEOF) {
		x = p.parseExpressionIn()
	}
	p.semicolon()
	return &ReturnStmt{Span: p.span(start), X: x}
}

func (p *parser) parseWith() *WithStmt {
	start := p.tok.start
	if p.g.strict {
		p.fail(start, "a with statement is not allowed in strict mode")
	}
	p.next()
	p.expect(tokenLeftParen)
	object := p.parseExpressionIn()
	p.expect(tokenRightParen)
	body := p.parseSubstatement()
	return &WithStmt{Span: p.span(start), Object: object, Body: body}
}

func (p *parser) parseThrow() *ThrowStmt {
	start := p.tok.start
	p.next()
	if p.tok.newline {
		p.fail(p.tok.start, `a line terminator cannot follow "throw"`)
	}
	x := p.parseExpressionIn()
	p.semicolon()
	return &ThrowStmt{Span: p.span(start), X: x}
}

func (p *parser) parseTry() *TryStmt {
	start := p.tok.start
	p.next()
	stmt := &TryStmt{Block: p.parseBlock()}
	if p.eat(tokenCatch) {
		if p.eat(tokenLeftParen) {
			stmt.Param = p.parseBindingTarget()
			p.expect(tokenRightParen)
		}
		stmt.Catch = p.parseBlock()
	}
	if p.eat(tokenFinally) {
		stmt.Finally = p.parseBlock()
	}
	if stmt.Catch == nil && stmt.Finally == nil {
		p.failExpected("catch or finally")
	}
	stmt.Span = p.span(start)
	return stmt
}
