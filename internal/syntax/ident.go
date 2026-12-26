// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package syntax

import "github.com/tom96da/esgo/internal/chars"

// checkIdentifier applies the early errors that IdentifierReference, BindingIdentifier and LabelIdentifier share,
// which concern reserved words, words that strict mode code reserves, and yield and await where they are operators
// or reserved.
func (p *parser) checkIdentifier(name string, pos Pos, escaped bool) {
	if _, reserved := reservedWordKinds[name]; reserved && escaped {
		p.fail(pos, "a keyword cannot contain escaped characters")
	}
	switch name {
	case wordYield:
		if p.g.yield || p.g.strict {
			p.fail(pos, `"yield" is not a valid identifier here`)
		}
	case wordAwait:
		if p.g.await || p.g.awaitReserved {
			p.fail(pos, `"await" is not a valid identifier here`)
		}
		p.f.lastAwaitIdent = pos + 1
	default:
		if p.g.strict && isStrictReservedWord(name) {
			p.fail(pos, chars.Quote(name)+" is a reserved word in strict mode")
		}
	}
}

// checkBinding applies the early errors of a BindingIdentifier.
func (p *parser) checkBinding(name string, pos Pos, escaped bool) {
	p.checkIdentifier(name, pos, escaped)
	if p.g.strict && isEvalOrArguments(name) {
		p.fail(pos, chars.Quote(name)+" cannot be bound in strict mode")
	}
}

// checkStrictBinding applies again the early errors of strict mode code to a binding of a function that its body
// made strict.
func (p *parser) checkStrictBinding(id *Identifier) {
	if isStrictReservedWord(id.Name) {
		p.fail(id.Start, chars.Quote(id.Name)+" is a reserved word in strict mode")
	}
	if isEvalOrArguments(id.Name) {
		p.fail(id.Start, chars.Quote(id.Name)+" cannot be bound in strict mode")
	}
}

// checkReference applies the early errors of an IdentifierReference.
func (p *parser) checkReference(name string, pos Pos, escaped bool) {
	p.checkIdentifier(name, pos, escaped)
	if name == wordArguments && p.g.noArguments {
		p.fail(pos, `"arguments" is not allowed in a class field initializer or a static block`)
	}
}

// parseBindingIdentifier parses a BindingIdentifier.
func (p *parser) parseBindingIdentifier() *Identifier {
	if !p.at(tokenIdentifier) {
		if p.tok.kind.isReservedWord() {
			p.fail(p.tok.start, "unexpected reserved word "+p.tok.kind.describe())
		}
		p.failExpected("an identifier")
	}
	id := p.nodes.identifier(Identifier{Span: Span{p.tok.start, p.tok.end}, Name: p.tok.value})
	p.checkBinding(id.Name, id.Start, p.tok.escaped())
	p.next()
	return id
}

// parseBindingTarget parses a BindingIdentifier or a BindingPattern.
func (p *parser) parseBindingTarget() Node {
	switch {
	case p.at(tokenLeftBracket):
		p.nest()
		defer p.unnest()
		return p.parseArrayBindingPattern()
	case p.at(tokenLeftBrace):
		p.nest()
		defer p.unnest()
		return p.parseObjectBindingPattern()
	}
	return p.parseBindingIdentifier()
}

// parseBindingElement parses a binding target with an optional initializer.
func (p *parser) parseBindingElement() Node {
	start := p.tok.start
	target := p.parseBindingTarget()
	if !p.eat(tokenAssign) {
		return target
	}
	def := p.parseAssignmentIn()
	return &AssignPattern{Span: p.span(start), Target: target, Initializer: def}
}

func (p *parser) parseArrayBindingPattern() Node {
	start := p.tok.start
	p.next()
	pattern := &ArrayPattern{}
	for p.more(tokenRightBracket) {
		if p.eat(tokenComma) {
			pattern.Elements = append(pattern.Elements, nil)
			continue
		}
		if p.at(tokenEllipsis) {
			restStart := p.tok.start
			p.next()
			pattern.Rest = p.parseBindingTarget()
			if !p.at(tokenRightBracket) {
				p.fail(restStart, "a rest element must be last")
			}
			break
		}
		pattern.Elements = append(pattern.Elements, p.parseBindingElement())
		if !p.at(tokenRightBracket) {
			p.expect(tokenComma)
		}
	}
	p.expect(tokenRightBracket)
	pattern.Span = p.span(start)
	return pattern
}

func (p *parser) parseObjectBindingPattern() Node {
	start := p.tok.start
	p.next()
	pattern := &ObjectPattern{}
	for p.more(tokenRightBrace) {
		if p.at(tokenEllipsis) {
			restStart := p.tok.start
			p.next()
			pattern.Rest = p.parseBindingIdentifier()
			if !p.at(tokenRightBrace) {
				p.fail(restStart, "a rest element must be last")
			}
			break
		}
		pattern.Properties = append(pattern.Properties, p.parseBindingProperty())
		if !p.at(tokenRightBrace) {
			p.expect(tokenComma)
		}
	}
	p.expect(tokenRightBrace)
	pattern.Span = p.span(start)
	return pattern
}

// parseBindingProperty parses a BindingProperty, which is key: element or a shorthand name with an optional
// initializer.
func (p *parser) parseBindingProperty() *PatternProperty {
	start := p.tok.start
	keyToken := *p.tok
	key, computed := p.parsePropertyName(false)
	prop := &PatternProperty{Key: key, Computed: computed}
	if p.eat(tokenColon) {
		prop.Value = p.parseBindingElement()
		prop.Span = p.span(start)
		return prop
	}
	if keyToken.kind != tokenIdentifier || computed {
		if keyToken.kind.isReservedWord() {
			p.fail(keyToken.start, "unexpected reserved word "+keyToken.kind.describe())
		}
		p.failExpected(`":"`)
	}
	p.checkBinding(keyToken.value, keyToken.start, keyToken.escaped())
	id := p.nodes.identifier(Identifier{Span: Span{keyToken.start, keyToken.end}, Name: keyToken.value})
	prop.Shorthand = true
	prop.Value = id
	if p.eat(tokenAssign) {
		def := p.parseAssignmentIn()
		prop.Value = &AssignPattern{Span: p.span(start), Target: id, Initializer: def}
	}
	prop.Span = p.span(start)
	return prop
}
