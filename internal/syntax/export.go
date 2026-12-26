// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package syntax

import "github.com/tom96da/esgo/internal/chars"

func (p *parser) parseExportDeclaration() Stmt {
	start := p.tok.start
	p.next()
	switch {
	case p.eat(tokenStar):
		return p.parseExportAll(start)
	case p.eat(tokenLeftBrace):
		return p.parseExportNamed(start)
	case p.eat(tokenDefault):
		return p.parseExportDefault(start)
	}
	decl := p.parseExportedDeclaration()
	p.addExportedBindings(decl)
	return &ExportDecl{Span: p.span(start), Decl: decl}
}

func (p *parser) addExport(entry ExportEntry) {
	p.prog.ExportEntries = append(p.prog.ExportEntries, entry)
}

// parseExportAll parses the rest of export * from or export * as name from.
func (p *parser) parseExportAll(start Pos) Stmt {
	decl := &ExportAll{}
	if p.isWord("as") {
		p.next()
		decl.Exported = p.parseModuleExportName()
	}
	decl.ModuleSpecifier, decl.Attributes = p.parseFromClause()
	p.semicolon()
	decl.Span = p.span(start)
	request := p.addRequest(decl.ModuleSpecifier, decl.Attributes)
	if decl.Exported != nil {
		p.addExport(ExportEntry{
			ExportName: decl.Exported.Name, ModuleRequest: request, Namespace: true, Pos: decl.Exported.Start,
		})
	} else {
		p.addExport(ExportEntry{ModuleRequest: request, Star: true, Pos: start})
	}
	return decl
}

// parseExportNamed parses the rest of export { ... }, with or without a from clause.
func (p *parser) parseExportNamed(start Pos) Stmt {
	decl := &ExportNamed{}
	var locals []token
	for p.more(tokenRightBrace) {
		specStart := p.tok.start
		locals = append(locals, *p.tok)
		spec := &ExportSpecifier{Local: p.parseModuleExportName()}
		spec.Exported = spec.Local
		if p.isWord("as") {
			p.next()
			spec.Exported = p.parseModuleExportName()
		}
		spec.Span = p.span(specStart)
		decl.Specifiers = append(decl.Specifiers, spec)
		if !p.at(tokenRightBrace) {
			p.expect(tokenComma)
		}
	}
	p.next()
	request := -1
	if p.isWord("from") {
		decl.ModuleSpecifier, decl.Attributes = p.parseFromClause()
		request = p.addRequest(decl.ModuleSpecifier, decl.Attributes)
	} else {
		p.checkReferencedBindings(locals)
	}
	p.semicolon()
	decl.Span = p.span(start)
	for _, s := range decl.Specifiers {
		entry := ExportEntry{ExportName: s.Exported.Name, ModuleRequest: request, Pos: s.Exported.Start}
		if request < 0 {
			entry.LocalName = s.Local.Name
		} else {
			entry.ImportName = s.Local.Name
		}
		p.addExport(entry)
	}
	return decl
}

// checkReferencedBindings applies the early errors of the ReferencedBindings of export { ... } without a from
// clause, which are IdentifierReferences.
func (p *parser) checkReferencedBindings(locals []token) {
	for i := range locals {
		t := &locals[i]
		if t.kind == tokenString {
			p.fail(t.start, `a string export name needs a "from" clause`)
		}
		_, reserved := reservedWordKinds[t.value]
		if t.kind != tokenIdentifier || reserved || t.value == wordAwait || isStrictReservedWord(t.value) {
			p.fail(t.start, chars.Quote(t.value)+" is a reserved word")
		}
	}
}

// parseExportedDeclaration parses the declaration or VariableStatement after export.
func (p *parser) parseExportedDeclaration() Stmt {
	start := p.tok.start
	switch {
	case p.eat(tokenVar):
		decl := p.parseDeclarators(start, DeclVar, false)
		p.semicolon()
		decl.End = p.prevEnd
		return decl
	case p.at(tokenConst):
		return p.parseLexicalDeclaration(DeclConst)
	case p.isWord(wordLet):
		return p.parseLexicalDeclaration(DeclLet)
	case p.at(tokenFunction):
		return p.parseFunctionDeclaration(start, false, false)
	case p.isWord(wordAsync) && p.asyncFunctionFollows():
		p.next()
		return p.parseFunctionDeclaration(start, true, false)
	case p.at(tokenClass):
		return p.parseClass(true, false)
	}
	p.unexpected()
	return nil
}

// addExportedBindings adds the export entries of an exported declaration.
func (p *parser) addExportedBindings(decl Stmt) {
	switch declaration := decl.(type) {
	case *VarDecl:
		for _, declarator := range declaration.List {
			for _, id := range BoundNames(nil, declarator.Target) {
				p.addLocalExport(id)
			}
		}
	case *Function:
		p.addLocalExport(declaration.Name)
	case *Class:
		p.addLocalExport(declaration.Name)
	}
}

// addLocalExport adds the export entry of a declaration that exports its own binding id.
func (p *parser) addLocalExport(id *Identifier) {
	p.addExport(ExportEntry{ExportName: id.Name, ModuleRequest: -1, LocalName: id.Name, Pos: id.Start})
}

// DefaultBinding is the name of the binding that export default makes for an expression or an anonymous function or
// class, which no identifier can take.
const DefaultBinding = "*default*"

// parseExportDefault parses the rest of export default.
func (p *parser) parseExportDefault(start Pos) Stmt {
	decl := &ExportDefault{}
	valueStart := p.tok.start
	local := DefaultBinding
	switch {
	case p.at(tokenFunction) || p.isWord(wordAsync) && p.asyncFunctionFollows():
		async := p.isWord(wordAsync)
		if async {
			p.next()
		}
		fn := p.parseFunctionDeclaration(valueStart, async, true)
		decl.Value = fn
		if fn.Name != nil {
			local = fn.Name.Name
		}
	case p.at(tokenClass):
		class := p.parseClass(true, true)
		decl.Value = class
		if class.Name != nil {
			local = class.Name.Name
		}
	default:
		decl.Value = p.parseAssignmentIn()
		p.semicolon()
	}
	decl.Span = p.span(start)
	p.addExport(ExportEntry{ExportName: wordDefault, ModuleRequest: -1, LocalName: local, Pos: start})
	return decl
}

// asyncFunctionFollows reports whether function follows the current async with no line terminator between.
func (p *parser) asyncFunctionFollows() bool {
	next := p.peek()
	return next.kind == tokenFunction && !next.newline
}
