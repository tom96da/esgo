// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package syntax

import "github.com/tom96da/esgo/internal/chars"

// parseExpression parses an Expression, which is a comma sequence.
func (p *parser) parseExpression() Expr {
	start := p.tok.start
	e := p.parseAssignment(false)
	if !p.at(tokenComma) {
		return e
	}
	list := []Expr{e}
	for p.eat(tokenComma) {
		list = append(list, p.parseAssignment(false))
	}
	return &SequenceExpr{Span: p.span(start), List: list}
}

// parseExpressionIn parses an Expression with [+In], whatever the enclosing context.
func (p *parser) parseExpressionIn() Expr {
	saved := p.f.noIn
	p.f.noIn = false
	e := p.parseExpression()
	p.f.noIn = saved
	return e
}

// parseAssignmentIn parses an AssignmentExpression with [+In], whatever the enclosing context.
func (p *parser) parseAssignmentIn() Expr {
	saved := p.f.noIn
	p.f.noIn = false
	e := p.parseAssignment(false)
	p.f.noIn = saved
	return e
}

func isArrow(e Expr) bool {
	f, ok := e.(*Function)
	return ok && f.Kind == FuncArrow
}

func isObjectOrArrayLit(e Expr) bool {
	switch e.(type) {
	case *ObjectLit, *ArrayLit:
		return true
	}
	return false
}

// parseAssignment parses an AssignmentExpression. When maybePattern is set, the result may still become a pattern,
// as an element of an array literal, a property value or a parenthesized arrow parameter is, so an object or array
// literal passes its cover error on to the caller.
func (p *parser) parseAssignment(maybePattern bool) Expr {
	p.nest()
	defer p.unnest()
	if p.at(tokenIdentifier) && p.tok.value == wordYield && p.g.yield {
		return p.parseYield()
	}
	start := p.tok.start
	savedArrow := p.f.arrowStart
	p.f.arrowStart = start
	outer := p.f.cover
	p.f.cover = coverError{}
	left := p.parseConditional()
	p.f.arrowStart = savedArrow
	switch {
	case isArrow(left):
		if p.tok.kind.isAssign() {
			p.fail(p.tok.start, "invalid assignment target")
		}
	case p.tok.kind.isAssign():
		return p.parseAssignmentRest(start, left, outer)
	case p.f.cover.pos != 0 && maybePattern && isObjectOrArrayLit(left):
		if outer.pos != 0 {
			p.f.cover = outer
		}
		return left
	case p.f.cover.pos != 0:
		p.failCover()
	}
	p.f.cover = outer
	return left
}

// parseAssignmentRest parses the operator and the right side of an assignment whose left side is left.
func (p *parser) parseAssignmentRest(start Pos, left Expr, outer coverError) Expr {
	operator := assignOperators[p.tok.kind]
	var target Node
	switch {
	case operator.op == AssignSet && isObjectOrArrayLit(left):
		target = p.toAssignmentPattern(left)
	case operator.op == AssignSet || operator.op == AssignCompound:
		target = p.checkTarget(left, true)
	default:
		target = p.checkTarget(left, false)
	}
	p.f.cover = coverError{}
	p.next()
	value := p.parseAssignment(false)
	p.f.cover = outer
	return &AssignExpr{Span: p.span(start), Op: operator.op, Binary: operator.binary, Target: target, Value: value}
}

// checkTarget applies the early error that an AssignmentTargetType is not simple. With webCompat, a call is a
// target in non-strict code, which throws a ReferenceError when evaluated.
func (p *parser) checkTarget(expr Expr, webCompat bool) Expr {
	switch target := Unparen(expr).(type) {
	case *Identifier:
		if p.g.strict && isEvalOrArguments(target.Name) {
			p.fail(target.Start, chars.Quote(target.Name)+" cannot be assigned in strict mode")
		}
		return expr
	case *MemberExpr, *SuperProperty:
		return expr
	case *CallExpr:
		if webCompat && !p.g.strict {
			return expr
		}
	case *OptionalExpr:
		p.fail(target.Start, "an optional chain is not a valid assignment target")
	}
	p.fail(expr.GetSpan().Start, "invalid assignment target")
	return nil
}

//nolint:gochecknoglobals // a fixed table of the tokens that can start an expression, read after yield
var startsExpression = func() [tokenKindCount]bool {
	var starts [tokenKindCount]bool
	for _, k := range []tokenKind{
		tokenIdentifier, tokenPrivateIdentifier, tokenNumeric, tokenBigInt, tokenString, tokenNoSubstitutionTemplate,
		tokenTemplateHead, tokenLeftParen, tokenLeftBracket, tokenLeftBrace, tokenPlus, tokenMinus, tokenBang,
		tokenTilde, tokenPlusPlus, tokenMinusMinus, tokenSlash, tokenSlashAssign, tokenThis, tokenFunction,
		tokenClass, tokenNew, tokenTypeof, tokenVoid, tokenDelete, tokenNull, tokenTrue, tokenFalse, tokenSuper,
		tokenImport,
	} {
		starts[k] = true
	}
	return starts
}()

func (p *parser) parseYield() Expr {
	start := p.tok.start
	if p.tok.escaped() {
		p.fail(start, "a keyword cannot contain escaped characters")
	}
	if p.g.inParams || p.g.inFieldInit {
		p.fail(start, "a yield expression is not allowed here")
	}
	p.f.lastYield = start + 1
	p.next()
	yield := &YieldExpr{}
	switch {
	case p.tok.newline:
	case p.eat(tokenStar):
		yield.Delegate = true
		yield.X = p.parseAssignment(false)
	case startsExpression[p.tok.kind]:
		yield.X = p.parseAssignment(false)
	}
	yield.Span = p.span(start)
	return yield
}

func (p *parser) parseConditional() Expr {
	start := p.tok.start
	test := p.parseShortCircuit()
	if !p.at(tokenQuestion) || isArrow(test) {
		return test
	}
	p.next()
	then := p.parseAssignmentIn()
	p.expect(tokenColon)
	els := p.parseAssignment(false)
	return &ConditionalExpr{Span: p.span(start), Test: test, Then: then, Else: els}
}

// parseShortCircuit parses a ShortCircuitExpression, and a PrivateIdentifier in ShiftExpression where a
// RelationalExpression may start.
func (p *parser) parseShortCircuit() Expr {
	return p.parseBinary(precedenceCoalesce)
}

// parseBinary is precedence climbing over the binary operators of at least the precedence least.
func (p *parser) parseBinary(least precedence) Expr {
	start := p.tok.start
	depth := p.depth
	var left Expr
	if p.at(tokenPrivateIdentifier) {
		left = p.parsePrivateIn(least)
	} else {
		left = p.parseUnary()
		if isArrow(left) {
			return left
		}
	}
	for {
		k := p.tok.kind
		operator := binaryOperators[k]
		if operator.precedence == precedenceNone || operator.precedence < least || k == tokenIn && p.f.noIn {
			p.depth = depth
			return left
		}
		if k == tokenStarStar && isUnaryOrAwait(left) {
			p.fail(p.tok.start, `a unary operator before "**" needs parentheses`)
		}
		p.next()
		next := operator.precedence + 1
		if k == tokenStarStar {
			next = operator.precedence // ** is right-associative.
		}
		p.nest()
		right := p.parseBinary(next)
		left = p.combine(start, operator, left, right)
	}
}

func isUnaryOrAwait(e Expr) bool {
	switch e.(type) {
	case *UnaryExpr, *AwaitExpr:
		return true
	}
	return false
}

// combine builds the node of left op right, where the nullish operator may not mix with && or || without
// parentheses.
func (p *parser) combine(start Pos, op binaryOperator, left, right Expr) Expr {
	if !op.logical {
		return p.nodes.binary(BinaryExpr{Span: p.span(start), Op: op.binary, X: left, Y: right})
	}
	if op.logicalOp == LogicalNullish && (isAndOr(left) || isAndOr(right)) ||
		op.logicalOp != LogicalNullish && (isNullish(left) || isNullish(right)) {
		p.fail(start, `"??" cannot be mixed with "&&" or "||" without parentheses`)
	}
	return &LogicalExpr{Span: p.span(start), Op: op.logicalOp, X: left, Y: right}
}

func isAndOr(e Expr) bool {
	l, ok := e.(*LogicalExpr)
	return ok && l.Op != LogicalNullish
}

func isNullish(e Expr) bool {
	l, ok := e.(*LogicalExpr)
	return ok && l.Op == LogicalNullish
}

// parsePrivateIn parses PrivateIdentifier in ShiftExpression.
func (p *parser) parsePrivateIn(least precedence) Expr {
	start := p.tok.start
	if least > precedenceRelational || p.f.noIn {
		p.unexpected()
	}
	name := &PrivateIdentifier{Span: Span{p.tok.start, p.tok.end}, Name: "#" + p.tok.value}
	p.next()
	if !p.at(tokenIn) {
		p.fail(name.Start, "unexpected private name")
	}
	p.usePrivateName(name.Name, name.Start)
	p.next()
	x := p.parseBinary(precedenceShift)
	return &PrivateInExpr{Span: p.span(start), Name: name, X: x}
}

//nolint:gochecknoglobals // a fixed table of the unary operators by their token
var unaryOperators = [tokenKindCount]struct {
	ok bool
	op UnaryOp
}{
	tokenDelete: {true, UnaryDelete}, tokenVoid: {true, UnaryVoid}, tokenTypeof: {true, UnaryTypeof},
	tokenPlus: {true, UnaryPlus}, tokenMinus: {true, UnaryMinus}, tokenTilde: {true, UnaryBitNot},
	tokenBang: {true, UnaryNot},
}

func (p *parser) parseUnary() Expr {
	start := p.tok.start
	switch k := p.tok.kind; {
	case unaryOperators[k].ok:
		op := unaryOperators[k].op
		p.next()
		p.nest()
		x := p.parseUnary()
		p.unnest()
		if op == UnaryDelete {
			p.checkDelete(start, x)
		}
		return &UnaryExpr{Span: p.span(start), Op: op, X: x}
	case k == tokenPlusPlus || k == tokenMinusMinus:
		p.next()
		p.nest()
		x := p.parseUnary()
		p.unnest()
		p.checkTarget(x, true)
		return &UpdateExpr{Span: p.span(start), Inc: k == tokenPlusPlus, Prefix: true, X: x}
	case k == tokenIdentifier && p.tok.value == wordAwait && p.g.await:
		return p.parseAwait()
	}
	operand := p.parseLeftHandSide()
	if isArrow(operand) {
		return operand
	}
	if k := p.tok.kind; (k == tokenPlusPlus || k == tokenMinusMinus) && !p.tok.newline {
		p.checkTarget(operand, true)
		p.next()
		return &UpdateExpr{Span: p.span(start), Inc: k == tokenPlusPlus, X: operand}
	}
	return operand
}

// checkDelete applies the early errors of delete of an identifier in strict mode code and of a private name.
func (p *parser) checkDelete(start Pos, x Expr) {
	switch operand := Unparen(x).(type) {
	case *Identifier:
		if p.g.strict {
			p.fail(start, "an unqualified identifier cannot be deleted in strict mode")
		}
	case *MemberExpr:
		if _, private := operand.Property.(*PrivateIdentifier); private {
			p.fail(start, "private fields cannot be deleted")
		}
	case *OptionalExpr:
		if m, ok := operand.X.(*MemberExpr); ok {
			if _, private := m.Property.(*PrivateIdentifier); private {
				p.fail(start, "private fields cannot be deleted")
			}
		}
	}
}

func (p *parser) parseAwait() Expr {
	start := p.tok.start
	if p.tok.escaped() {
		p.fail(start, "a keyword cannot contain escaped characters")
	}
	if p.g.inParams || p.g.inFieldInit {
		p.fail(start, "an await expression is not allowed here")
	}
	p.f.lastAwait = start + 1
	p.noteTopLevelAwait()
	p.next()
	p.nest()
	x := p.parseUnary()
	p.unnest()
	return &AwaitExpr{Span: p.span(start), X: x}
}
