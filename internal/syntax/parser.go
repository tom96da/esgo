// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package syntax

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/tom96da/esgo/internal/chars"
	"github.com/tom96da/esgo/internal/feature"
)

// Options select the goal symbol and the context of a parse.
type Options struct {
	Module   bool // Parse a Module, which is strict, instead of a Script.
	Strict   bool // Parse a Script as strict mode code, as the eval code of a strict caller is.
	Features feature.Set
	Eval     *EvalContext // Set for the code of a direct eval.
}

// EvalContext is what PerformEval learns from the caller of a direct eval.
type EvalContext struct {
	InFunction              bool // The code may use new.target.
	InMethod                bool // The code may use super properties.
	InDerivedConstructor    bool // The code may call super.
	InClassFieldInitializer bool // The code may not use arguments.
	PrivateNames            []string
}

// Parse parses a Script or a Module and returns the first early error that needs only the grammar.
func Parse(file *File, opts Options) (*Program, error) {
	if len(file.Text) > math.MaxUint32 {
		return nil, fmt.Errorf("%s: %w", file.Name, ErrTooLarge)
	}
	p := &parser{opts: opts, s: scanner{file: file, text: file.Text, module: opts.Module}}
	p.tok = &p.s.tok
	var prog *Program
	if err := catchError(func() { prog = p.parseProgram(file) }); err != nil {
		return nil, err
	}
	return prog, nil
}

// raise ends the parse with its first early error or with the error of a nesting too deep.
func raise(err error) {
	panic(err) //nolint:forbidigo // an early error or a nesting too deep unwinds the descent to where it is recovered
}

// catchError runs parse and returns the error that it raises. Other panics pass through.
func catchError(parse func()) (err error) {
	defer func() {
		r := recover()
		if r == nil {
			return
		}
		e, _ := r.(error)
		if _, early := r.(*Error); !early && !errors.Is(e, ErrNesting) {
			panic(r) //nolint:forbidigo // every other panic passes on as it came
		}
		err = e
	}()
	parse()
	return nil
}

// parser is a recursive-descent parser over the scanner's tokens.
type parser struct {
	s       scanner
	tok     *token // The current token, which is the scanner's.
	prevEnd Pos    // The end of the previous token.
	opts    Options
	prog    *Program
	g       grammar
	f       funcState
	funcs   []*Function // The enclosing functions, innermost last.
	classes []*privateScope
	nodes   nodeAllocator
	depth   int // The nesting of the node being parsed, which maxNesting bounds.
}

// maxNesting bounds the depth of the syntax tree. Every pass over the tree recurses on it, and the Go stack that the
// passes and the running code take grows with it, so deeper code would end the process. A chain of operators, member
// accesses or calls counts a level per link, as its tree nests that deep.
const maxNesting = 10_000

func (p *parser) nest() {
	p.depth++
	if p.depth > maxNesting {
		raise(fmt.Errorf("%s:%s: %w", p.s.file.Name, p.s.file.Position(p.tok.start), ErrNesting))
	}
}

// unnest leaves a level of nesting.
func (p *parser) unnest() { p.depth-- }

// grammar holds the grammatical parameters and the restrictions of the code being parsed.
type grammar struct {
	strict        bool
	yield         bool // [+Yield], where yield is an operator.
	await         bool // [+Await], where await is an operator.
	awaitReserved bool // The word await is not an identifier, as in a module or a class static block.
	inFunction    bool // [+Return].
	inParams      bool // Inside the FormalParameters of the current function.
	superProperty bool
	superCall     bool
	newTarget     bool
	noArguments   bool // The word arguments is not allowed, as in a class field initializer or a static block.
	inIteration   bool
	inSwitch      bool
	topLevel      bool // Directly in the statement list of the Script or the Module.
}

// funcState is the state of the parse that a function body starts afresh.
type funcState struct {
	labels        []label
	pendingLabels int  // The labels attached to the statement being parsed.
	inCaseClause  bool // Directly in the statement list of a case clause.
	noIn          bool // [~In], as in the head of a for statement.
	arrowStart    Pos  // The start of the current AssignmentExpression, where an arrow function may start.
	cover         coverError
	// The positions after the latest yield and await expressions and await identifier, which an arrow function
	// whose parameters hold them rejects.
	lastYield, lastAwait, lastAwaitIdent Pos
	// A direct eval candidate of the current function's own code sets directEval, which arrow parameters move to the
	// arrow.
	directEval bool
}

type label struct {
	name      string
	iteration bool
}

// coverError is an error that a cover grammar raises only if the cover does not become a pattern, such as
// a = 1 inside an object literal.
type coverError struct {
	pos Pos // One more than the position, and 0 for none.
	msg string
}

func (p *parser) parseProgram(file *File) *Program {
	if strings.HasPrefix(file.Text, "#!") {
		p.s.skipSingleLineComment(len("#!"))
	}
	prog := &Program{File: file, Module: p.opts.Module}
	p.prog = prog
	p.g = grammar{strict: p.opts.Strict || p.opts.Module, topLevel: true}
	if p.opts.Module {
		p.g.await = true
		p.g.awaitReserved = true
	}
	if ev := p.opts.Eval; ev != nil {
		p.g.newTarget = ev.InFunction
		p.g.superProperty = ev.InMethod
		p.g.superCall = ev.InDerivedConstructor
		p.g.noArguments = ev.InClassFieldInitializer
		p.enterEvalPrivateNames(ev.PrivateNames)
	}
	p.next()
	prog.Body = p.parseBody(tokenEOF, nil)
	prog.Strict = p.g.strict
	prog.Span = Span{0, Pos(len(file.Text))} //nolint:gosec // Parse limits the text to a Pos
	if p.opts.Eval != nil && len(p.opts.Eval.PrivateNames) > 0 {
		p.resolvePrivateNames(p.classes[0], true)
	}
	return prog
}

func (p *parser) next() {
	p.prevEnd = p.tok.end
	p.s.next()
}

// peek returns the token after the current one.
func (p *parser) peek() token {
	saved := p.s
	p.s.next()
	t := p.s.tok
	p.s = saved
	return t
}

// peek2 returns the two tokens after the current one.
func (p *parser) peek2() (token, token) {
	saved := p.s
	p.s.next()
	first := p.s.tok
	p.s.next()
	second := p.s.tok
	p.s = saved
	return first, second
}

func (p *parser) at(k tokenKind) bool { return p.tok.kind == k }

func (p *parser) eat(k tokenKind) bool {
	if p.tok.kind == k {
		p.next()
		return true
	}
	return false
}

func (p *parser) expect(k tokenKind) {
	if p.tok.kind != k {
		p.failExpected(k.describe())
	}
	p.next()
}

// isWord reports whether the current token is the contextual keyword w.
func (p *parser) isWord(w string) bool { return p.tok.isWord(w) }

func (p *parser) fail(pos Pos, msg string) {
	raise(NewError(p.s.file, pos, msg, nil))
}

func (p *parser) failExpected(what string) {
	if p.tok.kind == tokenEOF {
		p.fail(p.tok.start, "unexpected end of input, expected "+what)
	}
	p.fail(p.tok.start, "unexpected "+p.describeToken()+", expected "+what)
}

func (p *parser) unexpected() {
	if p.tok.kind == tokenEOF {
		p.fail(p.tok.start, "unexpected end of input")
	}
	p.fail(p.tok.start, "unexpected "+p.describeToken())
}

func (p *parser) describeToken() string {
	switch p.tok.kind { //nolint:exhaustive // the other kinds are quoted from the source
	case tokenString:
		return "string"
	case tokenNoSubstitutionTemplate, tokenTemplateHead, tokenTemplateMiddle, tokenTemplateTail:
		return "template" // Keeps a line break of the source out of the message.
	}
	if p.tok.end == p.tok.start {
		return p.tok.kind.describe()
	}
	return chars.Quote(p.s.text[p.tok.start:p.tok.end])
}

// semicolon ends a statement, inserting a semicolon where the rules of automatic semicolon insertion allow.
func (p *parser) semicolon() {
	if p.eat(tokenSemicolon) {
		return
	}
	if !p.at(tokenRightBrace) && !p.at(tokenEOF) && !p.tok.newline {
		p.failExpected(`";"`)
	}
}

// more reports whether a list goes on before the token end, and fails at the end of input.
func (p *parser) more(end tokenKind) bool {
	if p.at(end) {
		return false
	}
	if p.at(tokenEOF) {
		p.failExpected(end.describe())
	}
	return true
}

func (p *parser) setCover(pos Pos, msg string) {
	if p.f.cover.pos == 0 {
		p.f.cover = coverError{pos: pos + 1, msg: msg}
	}
}

func (p *parser) failCover() {
	p.fail(p.f.cover.pos-1, p.f.cover.msg)
}

func (p *parser) span(start Pos) Span { return Span{start, p.prevEnd} }

// currentFunction returns the innermost function being parsed, and nil at the top level.
func (p *parser) currentFunction() *Function {
	if n := len(p.funcs); n > 0 {
		return p.funcs[n-1]
	}
	return nil
}

// noteDirectEval records a direct eval candidate in the current function's own code.
func (p *parser) noteDirectEval() {
	if f := p.currentFunction(); f != nil {
		f.HasDirectEval = true
	}
	p.f.directEval = true
}

// noteTopLevelAwait records an await outside any function, which makes a module asynchronous.
func (p *parser) noteTopLevelAwait() {
	if p.currentFunction() == nil {
		p.prog.HasTopLevelAwait = true
	}
}

// parseBody parses a directive prologue and the statement list after it, up to the token end, as the body of function,
// which is nil for the program. A Use Strict Directive makes the rest strict at once.
func (p *parser) parseBody(end tokenKind, function *Function) []Stmt {
	var body []Stmt
	prologue := true
	var octalEscape Pos // One more than the position of a legacy octal escape in an earlier directive.
	for p.more(end) {
		start := p.tok.start
		t := *p.tok
		stmt := p.parseStatementListItem()
		body = append(body, stmt)
		if !prologue {
			continue
		}
		if es, ok := stmt.(*ExprStmt); !ok || !isStringLit(es.X) {
			prologue = false
			continue
		}
		if t.flags&flagOctalEscape != 0 && octalEscape == 0 {
			octalEscape = start + 1
		}
		if p.s.text[t.start+1:t.end-1] == "use strict" {
			p.useStrict(function, start, octalEscape)
		}
	}
	return body
}

func isStringLit(e Expr) bool {
	_, ok := e.(*StringLit)
	return ok
}

func (p *parser) useStrict(function *Function, start, octalEscape Pos) {
	if function != nil && !function.SimpleParams {
		p.fail(start, `"use strict" is not allowed in a function with non-simple parameters`)
	}
	if octalEscape != 0 {
		p.fail(octalEscape-1, "octal escape sequences are not allowed in strict mode")
	}
	p.g.strict = true
}
