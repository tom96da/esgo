// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package scope

import (
	"strconv"

	"github.com/tom96da/esgo/internal/syntax"
)

func (a *analyzer) stmts(list []syntax.Stmt) {
	for _, s := range list {
		if a.err != nil {
			return
		}
		a.stmt(s)
	}
}

func (a *analyzer) block(node syntax.Node, list []syntax.Stmt) {
	s := a.push(KindBlock, node)
	a.lexicals(list, s, false)
	a.stmts(list)
	a.pop()
}

func (a *analyzer) stmt(s syntax.Stmt) {
	switch s := s.(type) {
	case *syntax.VarDecl:
		a.varDecl(s)
	case *syntax.Function:
		a.function(s)
	case *syntax.Class:
		a.class(s)
	case *syntax.ExprStmt:
		a.expr(s.X)
	case *syntax.BlockStmt:
		a.block(s, s.List)
	case *syntax.IfStmt:
		a.expr(s.Test)
		a.branch(s.Then)
		if s.Else != nil {
			a.branch(s.Else)
		}
	case *syntax.ForStmt:
		a.forStmt(s)
	case *syntax.ForInStmt:
		a.forInOf(s, s.Left, s.Right, s.Body)
	case *syntax.ForOfStmt:
		a.forInOf(s, s.Left, s.Right, s.Body)
	case *syntax.WhileStmt:
		a.expr(s.Test)
		a.stmt(s.Body)
	case *syntax.DoWhileStmt:
		a.stmt(s.Body)
		a.expr(s.Test)
	default:
		a.otherStmt(s)
	}
}

func (a *analyzer) otherStmt(s syntax.Stmt) {
	switch s := s.(type) {
	case *syntax.ReturnStmt:
		a.expr(s.X)
	case *syntax.ThrowStmt:
		a.expr(s.X)
	case *syntax.LabelledStmt:
		a.stmt(s.Body)
	case *syntax.WithStmt:
		a.withStmt(s)
	case *syntax.SwitchStmt:
		a.switchStmt(s)
	case *syntax.TryStmt:
		a.tryStmt(s)
	case *syntax.ImportDecl:
		for _, id := range syntax.BoundNames(nil, s) {
			a.info.References[id] = &Reference{Binding: a.cur.Names[id.Name], Function: a.fn, Decl: true}
		}
	case *syntax.ExportDefault:
		a.exportDefault(s)
	case *syntax.ExportDecl:
		a.stmt(s.Decl)
	}
}

// branch analyzes a branch of an if, where a function declaration stands as if a block held it.
func (a *analyzer) branch(s syntax.Stmt) {
	if f, ok := s.(*syntax.Function); ok {
		a.block(f, []syntax.Stmt{f})
		return
	}
	a.stmt(s)
}

func (a *analyzer) forStmt(s *syntax.ForStmt) {
	if decl, ok := s.Init.(*syntax.VarDecl); ok && decl.Kind != syntax.DeclVar {
		head := a.push(KindFor, s)
		a.lexicalDeclaration(decl, head)
		a.varDecl(decl)
		a.forRest(s.Test, s.Update, s.Body)
		a.pop()
		return
	}
	switch init := s.Init.(type) {
	case *syntax.VarDecl:
		a.varDecl(init)
	case syntax.Expr:
		a.expr(init)
	}
	a.forRest(s.Test, s.Update, s.Body)
}

func (a *analyzer) forRest(test, update syntax.Expr, body syntax.Stmt) {
	a.expr(test)
	a.expr(update)
	a.stmt(body)
}

// forInOf analyzes a for-in or for-of statement. The names of a lexical head are in their temporal dead zone while
// the expression after in or of runs.
func (a *analyzer) forInOf(node, left syntax.Node, right syntax.Expr, body syntax.Stmt) {
	decl, isDecl := left.(*syntax.VarDecl)
	if isDecl && decl.Kind != syntax.DeclVar {
		head := a.push(KindFor, node)
		a.lexicalDeclaration(decl, head)
		for _, b := range head.Decls {
			b.InitEnd = body.GetSpan().Start
		}
		a.expr(right)
		a.varDecl(decl)
		a.stmt(body)
		a.pop()
		return
	}
	if isDecl {
		a.varDecl(decl)
	} else {
		a.assignTarget(left)
	}
	a.expr(right)
	a.stmt(body)
}

// varDecl analyzes a declaration whose bindings are declared already.
func (a *analyzer) varDecl(d *syntax.VarDecl) {
	for _, declarator := range d.List {
		if d.Kind == syntax.DeclVar {
			for _, id := range syntax.BoundNames(nil, declarator.Target) {
				a.checkVarThrough(id)
			}
			a.bindingPattern(declarator.Target, BindVar)
		} else {
			a.bindingPattern(declarator.Target, BindLet)
		}
		a.expr(declarator.Init)
	}
}

func (a *analyzer) withStmt(s *syntax.WithStmt) {
	a.expr(s.Object)
	ws := a.push(KindWith, s)
	b := &Binding{
		Name: "%with@" + strconv.Itoa(int(s.Start)), Kind: BindWith, Scope: ws, Function: a.fn, Pos: s.Start,
	}
	ws.Decls = append(ws.Decls, b)
	ws.Dynamic = b
	a.stmt(s.Body)
	a.pop()
}

func (a *analyzer) switchStmt(s *syntax.SwitchStmt) {
	a.expr(s.Discriminant)
	cases := a.push(KindSwitch, s)
	for _, c := range s.Cases {
		a.lexicals(c.List, cases, false)
	}
	for _, c := range s.Cases {
		a.expr(c.Test)
		a.stmts(c.List)
	}
	a.pop()
}

// tryStmt analyzes a try statement. The catch parameter has a scope of its own, and the catch block may not declare
// its names lexically.
func (a *analyzer) tryStmt(s *syntax.TryStmt) {
	a.block(s.Block, s.Block.List)
	if s.Catch != nil {
		param := a.push(KindCatch, s)
		if s.Param != nil {
			_, param.SimpleCatch = s.Param.(*syntax.Identifier)
			for _, id := range syntax.BoundNames(nil, s.Param) {
				a.declare(param, id.Name, BindCatch, true, id, id.Start)
			}
			a.bindingPattern(s.Param, BindCatch)
		}
		body := a.push(KindBlock, s.Catch)
		a.lexicals(s.Catch.List, body, false)
		for _, b := range body.Decls {
			if param.Names[b.Name] != nil {
				a.failRedeclaration(b.Pos, b.Name)
			}
		}
		a.stmts(s.Catch.List)
		a.pop()
		a.pop()
	}
	if s.Finally != nil {
		a.block(s.Finally, s.Finally.List)
	}
}

func (a *analyzer) exportDefault(s *syntax.ExportDefault) {
	switch x := s.Value.(type) {
	case *syntax.Function:
		a.function(x)
	case *syntax.Class:
		a.class(x)
	case syntax.Expr:
		a.expr(x)
	}
}
