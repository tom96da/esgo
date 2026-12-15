// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package syntax

import (
	"slices"
	"strings"

	"github.com/tom96da/esgo/internal/chars"
)

// parseModuleExportName parses a ModuleExportName, whose string must be well-formed Unicode.
func (p *parser) parseModuleExportName() *ModuleExportName {
	t := p.tok
	if t.kind == tokenString {
		if chars.HasSurrogate(t.value) {
			p.fail(t.start, "a module export name must be well-formed Unicode")
		}
	} else if !t.kind.isIdentifierName() {
		p.failExpected("an identifier or a string")
	}
	name := &ModuleExportName{Span: Span{t.start, t.end}, Name: t.value, IsString: t.kind == tokenString}
	p.next()
	return name
}

func (p *parser) parseModuleSpecifier() *StringLit {
	if !p.at(tokenString) {
		p.failExpected("a module specifier")
	}
	s := p.nodes.string(StringLit{Span: Span{p.tok.start, p.tok.end}, Value: p.tok.value})
	p.next()
	return s
}

// parseFromClause parses from "specifier" and an optional WithClause.
func (p *parser) parseFromClause() (*StringLit, []ImportAttribute) {
	if !p.isWord("from") {
		p.failExpected(`"from"`)
	}
	p.next()
	specifier := p.parseModuleSpecifier()
	return specifier, p.parseWithClause()
}

// parseWithClause parses an optional with { key: "value", ... } and returns the attributes sorted by key. The order
// of code points that the sort uses differs from the specification's order of code units only for keys that no
// program can observe the order of.
func (p *parser) parseWithClause() []ImportAttribute {
	if !p.eat(tokenWith) {
		return nil
	}
	p.expect(tokenLeftBrace)
	var attrs []ImportAttribute
	for p.more(tokenRightBrace) {
		keyStart := p.tok.start
		if !p.at(tokenString) && !p.tok.kind.isIdentifierName() {
			p.failExpected("an attribute key")
		}
		key := p.tok.value
		p.next()
		p.expect(tokenColon)
		if !p.at(tokenString) {
			p.failExpected("an attribute value string")
		}
		value := p.tok.value
		p.next()
		for _, a := range attrs {
			if a.Key == key {
				p.fail(keyStart, "the import attribute "+chars.Quote(key)+" is repeated")
			}
		}
		attrs = append(attrs, ImportAttribute{Key: key, Value: value, Pos: keyStart})
		if !p.at(tokenRightBrace) {
			p.expect(tokenComma)
		}
	}
	p.next()
	slices.SortFunc(attrs, func(a, b ImportAttribute) int { return strings.Compare(a.Key, b.Key) })
	return attrs
}

// addRequest adds a ModuleRequest unless an equal one is there, and returns its index.
func (p *parser) addRequest(specifier *StringLit, attrs []ImportAttribute) int {
	for i := range p.prog.ModuleRequests {
		if requestsEqual(&p.prog.ModuleRequests[i], specifier.Value, attrs) {
			return i
		}
	}
	p.prog.ModuleRequests = append(p.prog.ModuleRequests, ModuleRequest{
		Specifier: specifier.Value, Attributes: attrs, Pos: specifier.Start,
	})
	return len(p.prog.ModuleRequests) - 1
}

// requestsEqual is ModuleRequestsEqual, where both lists of attributes are sorted by key.
func requestsEqual(r *ModuleRequest, specifier string, attrs []ImportAttribute) bool {
	if r.Specifier != specifier || len(r.Attributes) != len(attrs) {
		return false
	}
	for i := range attrs {
		if r.Attributes[i].Key != attrs[i].Key || r.Attributes[i].Value != attrs[i].Value {
			return false
		}
	}
	return true
}

func (p *parser) parseImportDeclaration() *ImportDecl {
	start := p.tok.start
	p.next()
	decl := &ImportDecl{}
	if p.at(tokenString) {
		decl.Specifier = p.parseModuleSpecifier()
		decl.Attributes = p.parseWithClause()
		p.semicolon()
		decl.Span = p.span(start)
		p.addRequest(decl.Specifier, decl.Attributes)
		return decl
	}
	p.parseImportClause(decl)
	decl.Specifier, decl.Attributes = p.parseFromClause()
	p.semicolon()
	decl.Span = p.span(start)
	p.addImportEntries(decl)
	return decl
}

// parseImportClause parses the default binding, the namespace import and the named imports of an ImportClause.
func (p *parser) parseImportClause(decl *ImportDecl) {
	if p.at(tokenIdentifier) {
		decl.Default = p.parseBindingIdentifier()
		if !p.eat(tokenComma) {
			return
		}
		if !p.at(tokenStar) && !p.at(tokenLeftBrace) {
			p.failExpected(`"*" or "{"`)
		}
	}
	switch {
	case p.eat(tokenStar):
		if !p.isWord("as") {
			p.failExpected(`"as"`)
		}
		p.next()
		decl.Namespace = p.parseBindingIdentifier()
	case p.eat(tokenLeftBrace):
		for p.more(tokenRightBrace) {
			decl.Specifiers = append(decl.Specifiers, p.parseImportSpecifier())
			if !p.at(tokenRightBrace) {
				p.expect(tokenComma)
			}
		}
		p.next()
	default:
		p.unexpected()
	}
}

func (p *parser) parseImportSpecifier() *ImportSpecifier {
	start := p.tok.start
	t := *p.tok
	spec := &ImportSpecifier{Imported: p.parseModuleExportName()}
	if p.isWord("as") {
		p.next()
		spec.Local = p.parseBindingIdentifier()
	} else {
		if spec.Imported.IsString {
			p.failExpected(`"as"`)
		}
		if t.kind != tokenIdentifier {
			p.fail(t.start, "unexpected reserved word "+t.kind.describe())
		}
		p.checkBinding(t.value, t.start, t.escaped())
		spec.Local = p.nodes.identifier(Identifier{Span: Span{t.start, t.end}, Name: t.value})
	}
	spec.Span = p.span(start)
	return spec
}

func (p *parser) addImportEntries(decl *ImportDecl) {
	request := p.addRequest(decl.Specifier, decl.Attributes)
	add := func(entry ImportEntry) { p.prog.ImportEntries = append(p.prog.ImportEntries, entry) }
	if decl.Default != nil {
		add(ImportEntry{Request: request, ImportName: wordDefault, LocalName: decl.Default.Name, Pos: decl.Default.Start})
	}
	if decl.Namespace != nil {
		add(ImportEntry{
			Request: request, Namespace: true, LocalName: decl.Namespace.Name, Pos: decl.Namespace.Start,
		})
	}
	for _, s := range decl.Specifiers {
		add(ImportEntry{Request: request, ImportName: s.Imported.Name, LocalName: s.Local.Name, Pos: s.Local.Start})
	}
}
