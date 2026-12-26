// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package syntax

import "github.com/tom96da/esgo/internal/chars"

// parseBindingTarget parses a BindingIdentifier or a BindingPattern.
func (p *parser) parseBindingTarget() Node {
	switch {
	case p.at(tokenLeftBrace):
		p.nest()
		defer p.unnest()
		return p.parseObjectBindingPattern()
	case p.at(tokenLeftBracket):
		p.nest()
		defer p.unnest()
		return p.parseArrayBindingPattern()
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

// toBindingPattern reinterprets an expression that a cover parsed as a binding element of arrow parameters. A part
// that an earlier conversion made an assignment pattern is checked again as a binding.
func (p *parser) toBindingPattern(n Node) Node {
	switch node := n.(type) {
	case *Identifier:
		p.checkBinding(node.Name, node.Start, false)
		return node
	case *ArrayLit:
		return p.arrayLitToPattern(node, p.toBindingPattern)
	case *ObjectLit:
		return p.objectLitToPattern(node, true)
	case *AssignExpr:
		if node.Op != AssignSet {
			p.fail(node.Start, "invalid destructuring target")
		}
		return &AssignPattern{Span: node.Span, Target: p.toBindingPattern(node.Target), Initializer: node.Value}
	case *ObjectPattern:
		return p.objectPatternToBinding(node)
	case *ArrayPattern:
		return p.arrayPatternToBinding(node)
	case *AssignPattern:
		node.Target = p.toBindingPattern(node.Target)
		return node
	}
	p.fail(n.GetSpan().Start, "invalid binding pattern")
	return nil
}

func (p *parser) arrayPatternToBinding(pattern *ArrayPattern) *ArrayPattern {
	for i, e := range pattern.Elements {
		if e != nil {
			pattern.Elements[i] = p.toBindingPattern(e)
		}
	}
	if pattern.Rest != nil {
		pattern.Rest = p.toBindingPattern(pattern.Rest)
	}
	return pattern
}

func (p *parser) objectPatternToBinding(pattern *ObjectPattern) *ObjectPattern {
	for _, prop := range pattern.Properties {
		prop.Value = p.toBindingPattern(prop.Value)
	}
	if pattern.Rest != nil {
		if _, ok := pattern.Rest.(*Identifier); !ok {
			p.fail(pattern.Rest.GetSpan().Start, "a rest property must bind a name")
		}
		pattern.Rest = p.toBindingPattern(pattern.Rest)
	}
	return pattern
}

// toAssignmentPattern reinterprets an expression as an AssignmentPattern or a DestructuringAssignmentTarget, whose
// AssignmentTargetType must be simple.
func (p *parser) toAssignmentPattern(n Node) Node {
	switch node := n.(type) {
	case *Identifier:
		if p.g.strict && isEvalOrArguments(node.Name) {
			p.fail(node.Start, chars.Quote(node.Name)+" cannot be assigned in strict mode")
		}
		return node
	case *ArrayLit:
		return p.arrayLitToPattern(node, p.toAssignmentPattern)
	case *ObjectLit:
		return p.objectLitToPattern(node, false)
	case *ParenExpr:
		switch inner := Unparen(node).(type) {
		case *Identifier, *MemberExpr, *SuperProperty:
			p.toAssignmentPattern(inner)
			return node // The parentheses stay, as a parenthesized name gives an anonymous function no name.
		}
	case *MemberExpr, *SuperProperty, *AssignPattern, *ArrayPattern, *ObjectPattern:
		return node
	case *AssignExpr:
		if node.Op != AssignSet {
			p.fail(node.Start, "invalid destructuring target")
		}
		return &AssignPattern{Span: node.Span, Target: p.toAssignmentPattern(node.Target), Initializer: node.Value}
	}
	p.fail(n.GetSpan().Start, "invalid destructuring target")
	return nil
}

func (p *parser) arrayLitToPattern(array *ArrayLit, convert func(Node) Node) *ArrayPattern {
	pattern := &ArrayPattern{Span: array.Span}
	for i, e := range array.Elements {
		spread, ok := e.(*SpreadElement)
		switch {
		case e == nil:
			pattern.Elements = append(pattern.Elements, nil)
		case !ok:
			pattern.Elements = append(pattern.Elements, convert(e))
		case i != len(array.Elements)-1 || array.trailingComma:
			p.fail(spread.Start, "a rest element must be last")
		default:
			if _, init := spread.X.(*AssignExpr); init {
				p.fail(spread.Start, "a rest element cannot have an initializer")
			}
			pattern.Rest = convert(spread.X)
		}
	}
	return pattern
}

func (p *parser) objectLitToPattern(object *ObjectLit, binding bool) *ObjectPattern {
	convert := p.toAssignmentPattern
	if binding {
		convert = p.toBindingPattern
	}
	pattern := &ObjectPattern{Span: object.Span}
	for i, prop := range object.Properties {
		switch prop.Kind {
		case PropertyShorthand:
			pattern.Properties = append(pattern.Properties, &PatternProperty{
				Span: prop.Span, Key: prop.Key, Value: p.shorthandToPattern(prop.Value, binding), Shorthand: true,
			})
		case PropertyInit, PropertyProto:
			pattern.Properties = append(pattern.Properties, &PatternProperty{
				Span: prop.Span, Key: prop.Key, Computed: prop.Computed, Value: convert(prop.Value),
			})
		case PropertyMethod, PropertyGetter, PropertySetter:
			p.fail(prop.Start, "invalid destructuring target")
		case PropertySpread:
			if i != len(object.Properties)-1 || object.trailingComma {
				p.fail(prop.Start, "a rest property must be last")
			}
			p.checkRestProperty(prop, binding)
			pattern.Rest = convert(prop.Value)
		}
	}
	return pattern
}

// checkRestProperty applies the early errors of a rest property, which binds a name or assigns a simple target.
func (p *parser) checkRestProperty(prop *PropertyDefinition, binding bool) {
	switch Unparen(prop.Value).(type) {
	case *Identifier:
		return
	case *MemberExpr, *SuperProperty:
		if !binding {
			return
		}
	}
	p.fail(prop.Start, "invalid rest property")
}

// shorthandToPattern turns the value of a shorthand property, a name or a CoverInitializedName, into a pattern.
func (p *parser) shorthandToPattern(value Expr, binding bool) Node {
	id, ok := value.(*Identifier)
	assign, initialized := value.(*AssignExpr)
	if initialized {
		id, ok = assign.Target.(*Identifier)
	}
	if !ok {
		p.fail(value.GetSpan().Start, "invalid destructuring target")
	}
	if binding {
		p.checkBinding(id.Name, id.Start, false)
	} else if p.g.strict && isEvalOrArguments(id.Name) {
		p.fail(id.Start, chars.Quote(id.Name)+" cannot be assigned in strict mode")
	}
	if initialized {
		return &AssignPattern{Span: assign.Span, Target: id, Initializer: assign.Value}
	}
	return id
}
