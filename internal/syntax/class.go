// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package syntax

import "github.com/tom96da/esgo/internal/chars"

// parseClass parses a class declaration or expression from class. The name of a declaration may be absent in export
// default.
func (p *parser) parseClass(declaration, nameOptional bool) *Class {
	start := p.tok.start
	p.next()
	class := &Class{Declaration: declaration}
	outerStrict := p.g.strict
	p.g.strict = true // All parts of a class are strict mode code.
	if p.at(tokenIdentifier) && !p.isWord("extends") {
		class.Name = p.parseBindingIdentifier()
		if class.Name.Name == wordLet {
			p.fail(class.Name.Start, `"let" cannot be the name of a class`)
		}
	} else if declaration && !nameOptional {
		p.failExpected("a class name")
	}
	if p.eat(tokenExtends) {
		p.nest()
		class.Heritage = p.parseLeftHandSide()
		p.unnest()
	}
	p.expect(tokenLeftBrace)
	scope := &privateScope{declared: map[string]privateDeclared{}}
	p.classes = append(p.classes, scope)
	for p.more(tokenRightBrace) {
		if p.eat(tokenSemicolon) {
			continue
		}
		class.Elements = append(class.Elements, p.parseClassElement(class, scope))
	}
	p.next()
	class.Span = p.span(start)
	p.classes = p.classes[:len(p.classes)-1]
	p.resolvePrivateNames(scope, len(p.classes) == 0)
	for _, element := range class.Elements {
		if name, ok := element.Key.(*PrivateIdentifier); ok {
			class.PrivateNames = append(class.PrivateNames, PrivateDecl{
				Name: name.Name, Kind: element.Kind, Static: element.Static, Pos: name.Start,
			})
		}
	}
	p.g.strict = outerStrict
	return class
}

// parseClassElement parses a ClassElement other than an empty one.
func (p *parser) parseClassElement(class *Class, scope *privateScope) *ClassElement {
	start := p.tok.start
	static := false
	if p.isWord("static") {
		next := p.peek()
		if startsPropertyName(next.kind, true) || next.kind == tokenStar || next.kind == tokenLeftBrace {
			static = true
			p.next()
			if p.at(tokenLeftBrace) {
				return p.parseStaticBlock(start)
			}
		}
	}
	methodStart := p.tok.start // A method's source text leaves out static.
	prefix := p.parseMethodPrefix(true)
	keyStart := p.tok.start
	key, computed := p.parsePropertyName(true)
	element := &ClassElement{Span: Span{Start: start}, Static: static, Key: key, Computed: computed}
	name, named := "", false
	if !computed {
		name, named = StaticPropertyName(key)
	}
	if p.at(tokenLeftParen) {
		p.parseClassMethod(class, scope, element, prefix, methodStart, keyStart, name, named)
	} else {
		p.parseField(scope, element, prefix, keyStart, name, named)
	}
	element.Span = p.span(start)
	return element
}

func elementKindOf(prefix methodPrefix) ClassElementKind {
	switch {
	case prefix.getter:
		return ElementGetter
	case prefix.setter:
		return ElementSetter
	}
	return ElementMethod
}

func funcKindOf(kind ClassElementKind) FuncKind {
	switch kind {
	case ElementGetter:
		return FuncGetter
	case ElementSetter:
		return FuncSetter
	case ElementMethod, ElementField, ElementStaticBlock, ElementConstructor:
	}
	return FuncMethod
}

// parseClassMethod parses a method, an accessor or the constructor into element.
func (p *parser) parseClassMethod(class *Class, scope *privateScope, element *ClassElement, prefix methodPrefix,
	start, keyStart Pos, name string, named bool,
) {
	element.Kind = elementKindOf(prefix)
	funcKind := funcKindOf(element.Kind)
	if named && !element.Static && name == "constructor" {
		if prefix.isMethod() {
			p.fail(keyStart, "a class constructor cannot be an accessor, a generator or async")
		}
		if class.Constructor != nil {
			p.fail(keyStart, "a class can have only one constructor")
		}
		funcKind = FuncClassCtor
		if class.Heritage != nil {
			funcKind = FuncDerivedCtor
		}
		element.Kind = ElementConstructor
	}
	if named && element.Static && name == "prototype" {
		p.fail(keyStart, `a static member cannot be named "prototype"`)
	}
	if private, ok := element.Key.(*PrivateIdentifier); ok {
		p.declarePrivateName(scope, private, element.Kind, element.Static)
	}
	element.Value = p.parseMethod(start, funcKind, prefix.async, prefix.generator, element.Static)
	if element.Kind == ElementConstructor {
		class.Constructor = element
	}
}

// parseField parses a FieldDefinition into element.
func (p *parser) parseField(scope *privateScope, element *ClassElement, prefix methodPrefix, keyStart Pos,
	name string, named bool,
) {
	if prefix.isMethod() {
		p.failExpected(`"("`)
	}
	element.Kind = ElementField
	if named && (name == "constructor" || element.Static && name == "prototype") {
		p.fail(keyStart, "a class field cannot be named "+chars.Quote(name))
	}
	if private, ok := element.Key.(*PrivateIdentifier); ok {
		p.declarePrivateName(scope, private, ElementField, element.Static)
	}
	if p.eat(tokenAssign) {
		initializer := &Function{
			Span: Span{Start: p.tok.start}, Kind: FuncFieldInit, Static: element.Static, SimpleParams: true,
			Strict: true,
		}
		saved := p.enterFunction(initializer)
		p.g = grammar{
			strict:        true,
			awaitReserved: p.opts.Module || p.g.await || p.g.awaitReserved,
			inFieldInit:   true,
			superProperty: true,
			newTarget:     true,
			noArguments:   true,
		}
		initializer.ExprBody = p.parseAssignment(false)
		initializer.End = p.prevEnd
		awaitIdent := p.f.lastAwaitIdent
		p.leaveFunction(saved)
		if awaitIdent != 0 { // An initializer has [?Await], so arrow parameters that turn out to be async reject it.
			p.f.lastAwaitIdent = awaitIdent
		}
		element.Value = initializer
	}
	p.semicolon()
}

// parseStaticBlock parses a ClassStaticBlock from its {.
func (p *parser) parseStaticBlock(start Pos) *ClassElement {
	block := &Function{
		Span: Span{Start: p.tok.start}, Kind: FuncStaticBlock, Static: true, SimpleParams: true, Strict: true,
	}
	p.next()
	saved := p.enterFunction(block)
	p.g = grammar{
		strict:        true,
		awaitReserved: true,
		superProperty: true,
		newTarget:     true,
		noArguments:   true,
	}
	for p.more(tokenRightBrace) {
		block.Body = append(block.Body, p.parseStatementListItem())
	}
	p.next()
	block.End = p.prevEnd
	p.leaveFunction(saved)
	return &ClassElement{Span: p.span(start), Kind: ElementStaticBlock, Static: true, Value: block}
}
