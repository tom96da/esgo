// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package syntax

// arrowCover is the state saved where a cover grammar may turn into the parameters of an arrow function, which
// must not hold yield or await expressions and whose direct eval belongs to the arrow.
type arrowCover struct {
	start                                Pos
	outer                                coverError
	lastYield, lastAwait, lastAwaitIdent Pos
	directEval                           bool
	hadDirectEval                        bool // The current function's flag before the cover.
}

func (p *parser) beginArrowCover(start Pos) arrowCover {
	c := arrowCover{
		start: start, outer: p.f.cover, lastYield: p.f.lastYield, lastAwait: p.f.lastAwait,
		lastAwaitIdent: p.f.lastAwaitIdent, directEval: p.f.directEval,
	}
	if f := p.currentFunction(); f != nil {
		c.hadDirectEval = f.HasDirectEval
	}
	p.f.cover = coverError{}
	p.f.directEval = false
	return c
}

// endArrowParameters applies the early errors of arrow parameters to what the cover held, and returns whether it
// held a direct eval candidate, which then belongs to the arrow.
func (p *parser) endArrowParameters(c *arrowCover, async bool) bool {
	if p.f.lastYield > c.start && p.f.lastYield != c.lastYield {
		p.fail(p.f.lastYield-1, "a yield expression is not allowed in arrow parameters")
	}
	if p.f.lastAwait > c.start && p.f.lastAwait != c.lastAwait {
		p.fail(p.f.lastAwait-1, "an await expression is not allowed in arrow parameters")
	}
	if async && p.f.lastAwaitIdent > c.start && p.f.lastAwaitIdent != c.lastAwaitIdent {
		p.fail(p.f.lastAwaitIdent-1, `"await" is not allowed in async arrow parameters`)
	}
	directEval := p.f.directEval
	p.f.directEval = c.directEval
	if f := p.currentFunction(); f != nil {
		f.HasDirectEval = c.hadDirectEval
	}
	p.f.cover = c.outer
	return directEval
}

// endExpressionCover ends a cover that stayed an expression.
func (p *parser) endExpressionCover(c *arrowCover) {
	if p.f.cover.pos != 0 {
		p.failCover()
	}
	p.f.cover = c.outer
	p.f.directEval = c.directEval || p.f.directEval
}

// coverList is a parenthesized list that may become arrow parameters.
type coverList struct {
	exprs            []Expr
	rest             Node // A binding target after ..., which only arrow parameters allow.
	restPos          Pos
	trailingComma    bool
	trailingCommaPos Pos
}

// parseParenthesizedOrArrow parses CoverParenthesizedExpressionAndArrowParameterList as a parenthesized expression
// or as the parameters of an arrow function.
func (p *parser) parseParenthesizedOrArrow() Expr {
	start := p.tok.start
	canArrow := start == p.f.arrowStart
	p.next()
	cover := p.beginArrowCover(start)
	saved := p.f.noIn
	p.f.noIn = false
	list := p.parseCoverList()
	p.f.noIn = saved
	p.expect(tokenRightParen)
	if canArrow && p.at(tokenArrow) {
		if p.tok.newline {
			p.fail(p.tok.start, `a line terminator cannot precede "=>"`)
		}
		directEval := p.endArrowParameters(&cover, false)
		params := p.toParameters(list.exprs)
		return p.parseArrowBody(start, params, list.rest, false, directEval)
	}
	switch {
	case list.rest != nil:
		p.fail(list.restPos, `unexpected "..."`)
	case len(list.exprs) == 0:
		p.fail(start, "empty parentheses")
	case list.trailingComma:
		p.fail(list.trailingCommaPos, "unexpected trailing comma")
	}
	p.endExpressionCover(&cover)
	x := list.exprs[0]
	if len(list.exprs) > 1 {
		last := list.exprs[len(list.exprs)-1]
		x = &SequenceExpr{Span: Span{x.GetSpan().Start, last.GetSpan().End}, List: list.exprs}
	}
	return &ParenExpr{Span: p.span(start), X: x}
}

func (p *parser) parseCoverList() coverList {
	var list coverList
	for p.more(tokenRightParen) {
		if p.at(tokenEllipsis) {
			list.restPos = p.tok.start
			p.next()
			list.rest = p.parseBindingTarget()
			if p.at(tokenAssign) {
				p.fail(p.tok.start, "a rest parameter cannot have an initializer")
			}
			if !p.at(tokenRightParen) {
				p.fail(list.restPos, "a rest parameter must be last")
			}
			break
		}
		list.exprs = append(list.exprs, p.parseAssignment(true))
		if !p.at(tokenRightParen) {
			comma := p.tok.start
			p.expect(tokenComma)
			list.trailingComma, list.trailingCommaPos = p.at(tokenRightParen), comma
		}
	}
	return list
}

// parseAsyncCallOrArrow parses CoverCallExpressionAndAsyncArrowHead, which is a call of a function named async or the
// head of an async arrow function.
func (p *parser) parseAsyncCallOrArrow(start Pos) Expr {
	callee := p.nodes.identifier(Identifier{Span: Span{start, p.tok.end}, Name: wordAsync})
	p.next()
	cover := p.beginArrowCover(start)
	saved := p.f.noIn
	p.f.noIn = false
	args, trailingComma := p.parseCoverArguments()
	p.f.noIn = saved
	if p.at(tokenArrow) {
		if p.tok.newline {
			p.fail(p.tok.start, `a line terminator cannot precede "=>"`)
		}
		directEval := p.endArrowParameters(&cover, true)
		params, rest := p.argumentsToParameters(args, trailingComma)
		return p.parseArrowBody(start, params, rest, true, directEval)
	}
	p.endExpressionCover(&cover)
	p.checkReference(wordAsync, start, false)
	return p.nodes.call(CallExpr{Span: p.span(start), Callee: callee, Args: args})
}

// parseCoverArguments parses arguments that may become parameters, and reports a comma after the last one.
func (p *parser) parseCoverArguments() ([]Expr, bool) {
	p.expect(tokenLeftParen)
	var args []Expr
	trailingComma := false
	for p.more(tokenRightParen) {
		if p.at(tokenEllipsis) {
			start := p.tok.start
			p.next()
			x := p.parseAssignment(true)
			args = append(args, &SpreadElement{Span: p.span(start), X: x})
		} else {
			args = append(args, p.parseAssignment(true))
		}
		if !p.at(tokenRightParen) {
			p.expect(tokenComma)
			trailingComma = p.at(tokenRightParen)
		}
	}
	p.next()
	return args, trailingComma
}

// toParameters turns the expressions of a cover into binding elements.
func (p *parser) toParameters(exprs []Expr) []Node {
	params := make([]Node, len(exprs))
	for i, e := range exprs {
		params[i] = p.toBindingPattern(e)
	}
	return params
}

// argumentsToParameters turns cover arguments into parameters, where a spread becomes the rest parameter.
func (p *parser) argumentsToParameters(args []Expr, trailingComma bool) ([]Node, Node) {
	var params []Node
	var rest Node
	for i, a := range args {
		spread, ok := a.(*SpreadElement)
		if !ok {
			params = append(params, p.toBindingPattern(a))
			continue
		}
		if i != len(args)-1 || trailingComma {
			p.fail(spread.Start, "a rest parameter must be last")
		}
		if _, ok := spread.X.(*AssignExpr); ok {
			p.fail(spread.Start, "a rest parameter cannot have an initializer")
		}
		rest = p.toBindingPattern(spread.X)
	}
	return params, rest
}
