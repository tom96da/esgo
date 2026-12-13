// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package syntax

// parsePropertyName parses a LiteralPropertyName or a ComputedPropertyName, and a PrivateIdentifier when
// allowPrivate is set. It reports whether the name is computed.
func (p *parser) parsePropertyName(allowPrivate bool) (Node, bool) {
	t := p.tok
	switch {
	case t.kind.isIdentifierName():
		return p.parsePropertyIdentifierName(), false
	case t.kind == tokenString || t.kind == tokenNumeric || t.kind == tokenBigInt:
		return p.parseLiteral(), false
	case t.kind == tokenLeftBracket:
		p.next()
		x := p.parseAssignmentIn()
		p.expect(tokenRightBracket)
		return x, true
	case t.kind == tokenPrivateIdentifier && allowPrivate:
		name := &PrivateIdentifier{Span: Span{t.start, t.end}, Name: "#" + t.value}
		p.next()
		return name, false
	}
	p.failExpected("a property name")
	return nil, false
}

// startsPropertyName reports whether a token of kind k can start a property name, or a class element name when
// allowPrivate is set.
func startsPropertyName(k tokenKind, allowPrivate bool) bool {
	return k.isIdentifierName() || k == tokenString || k == tokenNumeric || k == tokenBigInt ||
		k == tokenLeftBracket || allowPrivate && k == tokenPrivateIdentifier
}

// StaticPropertyName returns the PropName of a key that is not computed, which is the name of an IdentifierName or the
// value of a string literal. It reports false for other keys, whose names need a numeric conversion or evaluation.
func StaticPropertyName(key Node) (string, bool) {
	switch k := key.(type) {
	case *IdentifierName:
		return k.Name, true
	case *StringLit:
		return k.Value, true
	}
	return "", false
}

func (p *parser) parseObjectLiteral() *ObjectLit {
	start := p.tok.start
	p.next()
	saved := p.f.noIn
	p.f.noIn = false
	object := &ObjectLit{}
	var proto Pos // One more than the position of the first __proto__: value.
	for p.more(tokenRightBrace) {
		object.Properties = append(object.Properties, p.parsePropertyDefinition(&proto))
		if !p.at(tokenRightBrace) {
			p.expect(tokenComma)
			object.trailingComma = p.at(tokenRightBrace)
		}
	}
	p.f.noIn = saved
	p.next()
	object.Span = p.span(start)
	return object
}

// methodPrefix is what may stand before the name of a method, which is async, get, set or *.
type methodPrefix struct {
	async, generator bool
	getter, setter   bool
}

// parseMethodPrefix parses async, get or set where a property name follows, and then *.
func (p *parser) parseMethodPrefix(allowPrivate bool) methodPrefix {
	var prefix methodPrefix
	if p.at(tokenIdentifier) && !p.tok.escaped() {
		word := p.tok.value
		if word == wordAsync || word == "get" || word == "set" {
			next := p.peek()
			startsName := startsPropertyName(next.kind, allowPrivate)
			if word == wordAsync && !next.newline && (startsName || next.kind == tokenStar) || word != wordAsync && startsName {
				prefix.async, prefix.getter, prefix.setter = word == wordAsync, word == "get", word == "set"
				p.next()
			}
		}
	}
	if p.at(tokenStar) {
		if prefix.getter || prefix.setter {
			p.unexpected()
		}
		prefix.generator = true
		p.next()
	}
	return prefix
}

func (m methodPrefix) isMethod() bool { return m.async || m.generator || m.getter || m.setter }

// parsePropertyDefinition parses a PropertyDefinition, and a CoverInitializedName as a cover.
func (p *parser) parsePropertyDefinition(proto *Pos) *PropertyDefinition {
	start := p.tok.start
	if p.eat(tokenEllipsis) {
		x := p.parseAssignment(true)
		return &PropertyDefinition{Span: p.span(start), Kind: PropertySpread, Value: x}
	}
	prefix := p.parseMethodPrefix(false)
	keyToken := *p.tok
	key, computed := p.parsePropertyName(false)
	if prefix.isMethod() || p.at(tokenLeftParen) {
		return p.parseObjectMethod(start, prefix, key, computed)
	}
	if p.eat(tokenColon) {
		value := p.parseAssignment(true)
		kind := PropertyInit
		if name, ok := StaticPropertyName(key); ok && !computed && name == "__proto__" {
			kind = PropertyProto
			if *proto != 0 {
				p.setCover(start, `the property "__proto__" is repeated in an object literal`)
			}
			*proto = start + 1
		}
		return &PropertyDefinition{Span: p.span(start), Kind: kind, Key: key, Computed: computed, Value: value}
	}
	return p.parseShorthandProperty(start, &keyToken, key)
}

func (p *parser) parseObjectMethod(start Pos, prefix methodPrefix, key Node, computed bool) *PropertyDefinition {
	funcKind, kind := FuncMethod, PropertyMethod
	switch {
	case prefix.getter:
		funcKind, kind = FuncGetter, PropertyGetter
	case prefix.setter:
		funcKind, kind = FuncSetter, PropertySetter
	}
	fn := p.parseMethod(start, funcKind, prefix.async, prefix.generator, false)
	return &PropertyDefinition{Span: p.span(start), Kind: kind, Key: key, Computed: computed, Value: fn}
}

// parseShorthandProperty parses an IdentifierReference as a property, or a CoverInitializedName, which only a
// pattern allows.
func (p *parser) parseShorthandProperty(start Pos, keyToken *token, key Node) *PropertyDefinition {
	if keyToken.kind != tokenIdentifier {
		if keyToken.kind.isReservedWord() {
			p.fail(keyToken.start, "unexpected reserved word "+keyToken.kind.describe())
		}
		p.fail(keyToken.start, "unexpected token in an object literal")
	}
	p.checkReference(keyToken.value, keyToken.start, keyToken.escaped())
	id := p.nodes.identifier(Identifier{Span: Span{keyToken.start, keyToken.end}, Name: keyToken.value})
	var value Expr = id
	if p.at(tokenAssign) {
		p.setCover(p.tok.start, "a shorthand property with an initializer is only valid in a destructuring pattern")
		p.next()
		def := p.parseAssignment(false)
		value = &AssignExpr{Span: p.span(start), Op: AssignSet, Target: id, Value: def}
	}
	return &PropertyDefinition{Span: p.span(start), Kind: PropertyShorthand, Key: key, Value: value}
}
