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

// checkReference applies the early errors of an IdentifierReference.
func (p *parser) checkReference(name string, pos Pos, escaped bool) {
	p.checkIdentifier(name, pos, escaped)
	if name == wordArguments && p.g.noArguments {
		p.fail(pos, `"arguments" is not allowed in a class field initializer or a static block`)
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
