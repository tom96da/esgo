// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package syntax

import (
	"slices"

	"github.com/tom96da/esgo/internal/chars"
)

// markIterationLabels marks the count labels that directly precede an iteration statement as targets of continue.
func (p *parser) markIterationLabels(count int) {
	for i := len(p.f.labels) - count; i < len(p.f.labels); i++ {
		p.f.labels[i].iteration = true
	}
}

func (p *parser) parseLabelled(labels int) Stmt {
	start := p.tok.start
	name := p.tok.value
	p.checkIdentifier(name, start, p.tok.escaped())
	for _, l := range p.f.labels {
		if l.name == name {
			p.fail(start, "the label "+chars.Quote(name)+" is already declared")
		}
	}
	p.next()
	p.next()
	p.f.labels = append(p.f.labels, label{name: name})
	var body Stmt
	if p.at(tokenFunction) {
		// A labeled function declaration is allowed in non-strict code, where the early error of LabelledItem makes an
		// exception for hosts that support it (B.3.1).
		if p.g.strict {
			p.fail(p.tok.start, "a labeled function declaration is not allowed in strict mode")
		}
		fn := p.parseFunctionDeclaration(p.tok.start, false, false)
		if fn.Generator {
			p.fail(fn.Start, "a generator declaration cannot be labeled")
		}
		body = fn
	} else {
		p.f.pendingLabels = labels + 1
		body = p.parseStatement()
	}
	p.f.labels = p.f.labels[:len(p.f.labels)-1]
	return &LabelledStmt{Span: p.span(start), Label: name, Body: body}
}

// isLabelledFunction is IsLabelledFunction.
func isLabelledFunction(s Stmt) bool {
	for {
		l, ok := s.(*LabelledStmt)
		if !ok {
			return false
		}
		if _, ok := l.Body.(*Function); ok {
			return true
		}
		s = l.Body
	}
}

// parseSubstatement parses the body of an if, a with or an iteration statement, which cannot be a labeled
// function.
func (p *parser) parseSubstatement() Stmt {
	s := p.parseStatement()
	if isLabelledFunction(s) {
		p.fail(s.GetSpan().Start, "a labeled function declaration is not allowed here")
	}
	return s
}

func (p *parser) parseIterationBody() Stmt {
	saved, savedCase := p.g.inIteration, p.f.inCaseClause
	p.g.inIteration = true
	p.f.inCaseClause = false
	s := p.parseSubstatement()
	p.g.inIteration = saved
	p.f.inCaseClause = savedCase
	return s
}

func (p *parser) parseIf() Stmt {
	start := p.tok.start
	p.next()
	p.expect(tokenLeftParen)
	test := p.parseExpressionIn()
	p.expect(tokenRightParen)
	stmt := &IfStmt{Test: test, Then: p.parseIfBody()}
	if p.eat(tokenElse) {
		stmt.Else = p.parseIfBody()
	}
	stmt.Span = p.span(start)
	return stmt
}

// parseIfBody parses a branch of an if, which may be a plain function declaration in non-strict code (B.3.3).
func (p *parser) parseIfBody() Stmt {
	if !p.at(tokenFunction) || p.g.strict {
		return p.parseSubstatement()
	}
	fn := p.parseFunctionDeclaration(p.tok.start, false, false)
	if fn.Generator {
		p.fail(fn.Start, "a generator declaration is not allowed in this position")
	}
	return fn
}

func (p *parser) parseBreakOrContinue() Stmt {
	start := p.tok.start
	isBreak := p.at(tokenBreak)
	p.next()
	name := ""
	if p.at(tokenIdentifier) && !p.tok.newline {
		name = p.tok.value
		p.checkIdentifier(name, p.tok.start, p.tok.escaped())
		p.checkLabel(name, isBreak)
		p.next()
	} else if isBreak && !p.g.inIteration && !p.g.inSwitch {
		p.fail(start, `"break" is only valid in an iteration or a switch`)
	} else if !isBreak && !p.g.inIteration {
		p.fail(start, `"continue" is only valid in an iteration`)
	}
	p.semicolon()
	if isBreak {
		return &BreakStmt{Span: p.span(start), Label: name}
	}
	return &ContinueStmt{Span: p.span(start), Label: name}
}

// checkLabel applies the early errors of a label that break or continue names, which must enclose them and, for
// continue, name an iteration.
func (p *parser) checkLabel(name string, isBreak bool) {
	for _, l := range slices.Backward(p.f.labels) {
		if l.name != name {
			continue
		}
		if !isBreak && !l.iteration {
			p.fail(p.tok.start, "the label "+chars.Quote(name)+" of \"continue\" is not an iteration")
		}
		return
	}
	p.fail(p.tok.start, "the label "+chars.Quote(name)+" is not declared")
}

// parseIteration parses a for, while or do statement.
func (p *parser) parseIteration() Stmt {
	start := p.tok.start
	switch {
	case p.at(tokenFor):
		return p.parseFor()
	case p.eat(tokenWhile):
		p.expect(tokenLeftParen)
		test := p.parseExpressionIn()
		p.expect(tokenRightParen)
		body := p.parseIterationBody()
		return &WhileStmt{Span: p.span(start), Test: test, Body: body}
	}
	p.expect(tokenDo)
	body := p.parseIterationBody()
	p.expect(tokenWhile)
	p.expect(tokenLeftParen)
	test := p.parseExpressionIn()
	p.expect(tokenRightParen)
	p.eat(tokenSemicolon) // A semicolon is inserted after do-while even without a line terminator.
	return &DoWhileStmt{Span: p.span(start), Body: body, Test: test}
}

func (p *parser) parseSwitch() Stmt {
	start := p.tok.start
	p.next()
	p.expect(tokenLeftParen)
	stmt := &SwitchStmt{Discriminant: p.parseExpressionIn()}
	p.expect(tokenRightParen)
	p.expect(tokenLeftBrace)
	savedSwitch, savedCase := p.g.inSwitch, p.f.inCaseClause
	p.g.inSwitch = true
	hasDefault := false
	for p.more(tokenRightBrace) {
		clauseStart := p.tok.start
		clause := &SwitchCase{}
		if p.eat(tokenDefault) {
			if hasDefault {
				p.fail(clauseStart, "a switch can have only one default clause")
			}
			hasDefault = true
		} else {
			p.expect(tokenCase)
			clause.Test = p.parseExpressionIn()
		}
		p.expect(tokenColon)
		for !p.at(tokenCase) && !p.at(tokenDefault) && p.more(tokenRightBrace) {
			p.f.inCaseClause = true
			clause.List = append(clause.List, p.parseStatementListItem())
		}
		clause.Span = p.span(clauseStart)
		stmt.Cases = append(stmt.Cases, clause)
	}
	p.g.inSwitch = savedSwitch
	p.f.inCaseClause = savedCase
	p.next()
	stmt.Span = p.span(start)
	return stmt
}
