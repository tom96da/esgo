// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package scope

import "github.com/tom96da/esgo/internal/syntax"

// lexicals declares the lexical declarations of a statement list in s. At the top of a function or a script, the
// function declarations are var-scoped and were hoisted, and in a module they are lexical.
func (an *analyzer) lexicals(list []syntax.Stmt, s *Scope, top bool) {
	functionsLexical := !top || s.Kind == KindModule
	for _, item := range list {
		an.lexicalItem(item, s, functionsLexical)
	}
}

func (an *analyzer) lexicalItem(stmt syntax.Stmt, s *Scope, functionsLexical bool) {
	switch item := stmt.(type) {
	case *syntax.VarDecl:
		an.lexicalDeclaration(item, s)
	case *syntax.LabelledStmt:
		an.lexicalItem(item.Body, s, functionsLexical)
	case *syntax.Function:
		if functionsLexical && item.Name != nil {
			an.lexicalFunction(item, s, item.Name.Name, item.Name, item.Name.Start)
		}
	case *syntax.Class:
		if item.Name != nil {
			an.lexicalClass(item, s, item.Name.Name, item.Name, item.Name.Start)
		}
	case *syntax.ExportDecl:
		an.lexicalItem(item.Decl, s, functionsLexical)
	case *syntax.ExportDefault:
		an.lexicalDefault(item, s)
	}
}

func declarationKind(k syntax.DeclKind) BindingKind {
	switch k {
	case syntax.DeclLet:
		return BindLet
	case syntax.DeclConst:
		return BindConst
	case syntax.DeclUsing, syntax.DeclAwaitUsing:
		return BindUsing
	case syntax.DeclVar:
	}
	return BindVar
}

func (an *analyzer) lexicalDeclaration(d *syntax.VarDecl, s *Scope) {
	if d.Kind == syntax.DeclVar {
		return
	}
	kind := declarationKind(d.Kind)
	for _, declarator := range d.List {
		for _, id := range syntax.BoundNames(nil, declarator.Target) {
			b := an.declare(s, id.Name, kind, true, id, id.Start)
			b.InitEnd = initEnd(s, declarator.End)
		}
	}
}

// initEnd returns where the temporal dead zone of a binding of s ends, which is never in a switch, whose case
// labels jump over declarations.
func initEnd(s *Scope, end syntax.Pos) syntax.Pos {
	if s.Kind == KindSwitch {
		return 0
	}
	return end
}

func (an *analyzer) lexicalFunction(decl *syntax.Function, s *Scope, name string, id *syntax.Identifier,
	pos syntax.Pos,
) {
	if old := s.Names[name]; old != nil && old.Kind == BindFunction && old.Lexical && (decl.Async || decl.Generator) {
		an.failRedeclaration(pos, name)
	}
	b := an.declare(s, name, BindFunction, true, id, pos)
	b.AsyncOrGenerator = b.AsyncOrGenerator || decl.Async || decl.Generator
	s.Funcs = append(s.Funcs, decl)
}

func (an *analyzer) lexicalClass(c *syntax.Class, s *Scope, name string, id *syntax.Identifier, pos syntax.Pos) {
	b := an.declare(s, name, BindClass, true, id, pos)
	b.InitEnd = initEnd(s, c.End)
}

// lexicalDefault declares the binding of export default, which is the declaration's name or *default*.
func (an *analyzer) lexicalDefault(export *syntax.ExportDefault, s *Scope) {
	switch value := export.Value.(type) {
	case *syntax.Function:
		if value.Name != nil {
			an.lexicalFunction(value, s, value.Name.Name, value.Name, value.Name.Start)
		} else {
			an.lexicalFunction(value, s, syntax.DefaultBinding, nil, value.Start)
		}
	case *syntax.Class:
		if value.Name != nil {
			an.lexicalClass(value, s, value.Name.Name, value.Name, value.Name.Start)
		} else {
			an.lexicalClass(value, s, syntax.DefaultBinding, nil, value.Start)
		}
	default:
		b := an.declare(s, syntax.DefaultBinding, BindLet, true, nil, export.Start)
		b.InitEnd = export.End
	}
}

// checkVarThrough applies the early error of a var declaration that is hoisted through a scope that declares its
// name lexically. A catch parameter that is one name allows it (B.3.4).
func (an *analyzer) checkVarThrough(id *syntax.Identifier) {
	vs := an.fn.VarScope
	for s := an.cur; s != nil; s = s.Parent {
		if s == vs && s.Kind != KindEval {
			return
		}
		if b := s.Names[id.Name]; b != nil && b.Lexical && (s.Kind != KindCatch || !s.SimpleCatch) {
			an.failRedeclaration(id.Start, id.Name)
		}
		if s.Kind == KindEval || s == vs {
			return
		}
	}
}
