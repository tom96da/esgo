// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package scope

import (
	"slices"
	"strconv"

	"github.com/tom96da/esgo/internal/syntax"
)

func (an *analyzer) stmts(list []syntax.Stmt) {
	for _, s := range list {
		if an.err != nil {
			return
		}
		an.stmt(s)
	}
}

func (an *analyzer) block(node syntax.Node, list []syntax.Stmt) {
	// Avoids a scope for a block that declares nothing lexically. Its environment would hold nothing.
	if !slices.ContainsFunc(list, declaresLexically) { // Avoids collecting the names only to test for them.
		an.stmts(list)
		return
	}
	s := an.push(KindBlock, node)
	an.lexicals(list, s, false)
	an.stmts(list)
	an.pop()
}

//nolint:cyclop,funlen // a switch split in parts would no longer show one case for every node type
func (an *analyzer) stmt(s syntax.Stmt) {
	switch s := s.(type) {
	case *syntax.BlockStmt:
		an.block(s, s.List)
	case *syntax.VarDecl:
		an.varDecl(s)
	case *syntax.ExprStmt:
		an.expr(s.X)
	case *syntax.IfStmt:
		an.expr(s.Test)
		an.branch(s.Then)
		if s.Else != nil {
			an.branch(s.Else)
		}
	case *syntax.DoWhileStmt:
		an.stmt(s.Body)
		an.expr(s.Test)
	case *syntax.WhileStmt:
		an.expr(s.Test)
		an.stmt(s.Body)
	case *syntax.ForStmt:
		an.forStmt(s)
	case *syntax.ForInStmt:
		an.forInOf(s, s.Left, s.Right, s.Body)
	case *syntax.ForOfStmt:
		an.forInOf(s, s.Left, s.Right, s.Body)
	case *syntax.ReturnStmt:
		an.expr(s.X)
	case *syntax.WithStmt:
		an.withStmt(s)
	case *syntax.SwitchStmt:
		an.switchStmt(s)
	case *syntax.LabelledStmt:
		an.stmt(s.Body)
	case *syntax.ThrowStmt:
		an.expr(s.X)
	case *syntax.TryStmt:
		an.tryStmt(s)
	case *syntax.Function:
		an.function(s)
	case *syntax.Class:
		an.class(s)
	case *syntax.ImportDecl:
		for _, id := range syntax.BoundNames(nil, s) {
			an.info.References[id] = &Reference{Binding: an.cur.Names[id.Name], Function: an.fn, Decl: true}
		}
	case *syntax.ExportDecl:
		an.stmt(s.Decl)
	case *syntax.ExportDefault:
		an.exportDefault(s)
	}
}

// varDecl analyzes a declaration whose bindings are declared already.
func (an *analyzer) varDecl(d *syntax.VarDecl) {
	for _, declarator := range d.List {
		if d.Kind == syntax.DeclVar {
			for _, id := range syntax.BoundNames(nil, declarator.Target) {
				an.checkVarThrough(id)
			}
			an.bindingPattern(declarator.Target, BindVar)
		} else {
			an.bindingPattern(declarator.Target, BindLet)
		}
		an.expr(declarator.Initializer)
	}
}

// branch analyzes a branch of an if, where a function declaration stands as if a block held it.
func (an *analyzer) branch(s syntax.Stmt) {
	if f, ok := s.(*syntax.Function); ok {
		an.block(f, []syntax.Stmt{f})
		return
	}
	an.stmt(s)
}

func (an *analyzer) forStmt(s *syntax.ForStmt) {
	if decl, ok := s.Init.(*syntax.VarDecl); ok && decl.Kind != syntax.DeclVar {
		head := an.push(KindFor, s)
		an.lexicalDeclaration(decl, head)
		an.varDecl(decl)
		an.forRest(s.Test, s.Update, s.Body)
		an.pop()
		return
	}
	switch init := s.Init.(type) {
	case *syntax.VarDecl:
		an.varDecl(init)
	case syntax.Expr:
		an.expr(init)
	}
	an.forRest(s.Test, s.Update, s.Body)
}

func (an *analyzer) forRest(test, update syntax.Expr, body syntax.Stmt) {
	an.expr(test)
	an.expr(update)
	an.stmt(body)
}

// forInOf analyzes a for-in or for-of statement. The names of a lexical head are in their temporal dead zone while
// the expression after in or of runs.
func (an *analyzer) forInOf(node, left syntax.Node, right syntax.Expr, body syntax.Stmt) {
	decl, isDecl := left.(*syntax.VarDecl)
	if isDecl && decl.Kind != syntax.DeclVar {
		head := an.push(KindFor, node)
		an.lexicalDeclaration(decl, head)
		for _, b := range head.Decls {
			b.InitEnd = body.GetSpan().Start
		}
		an.expr(right)
		an.varDecl(decl)
		an.stmt(body)
		an.pop()
		return
	}
	if isDecl {
		an.varDecl(decl)
	} else {
		an.assignTarget(left)
	}
	an.expr(right)
	an.stmt(body)
}

func (an *analyzer) withStmt(s *syntax.WithStmt) {
	an.expr(s.Object)
	ws := an.push(KindWith, s)
	b := &Binding{
		Name: "%with@" + strconv.Itoa(int(s.Start)), Kind: BindWithObject, Scope: ws, Function: an.fn, Pos: s.Start,
	}
	ws.Decls = append(ws.Decls, b)
	ws.Dynamic = b
	an.stmt(s.Body)
	an.pop()
}

func (an *analyzer) switchStmt(s *syntax.SwitchStmt) {
	an.expr(s.Discriminant)
	cases := an.push(KindSwitch, s)
	for _, c := range s.Cases {
		an.lexicals(c.List, cases, false)
	}
	for _, c := range s.Cases {
		an.expr(c.Test)
		an.stmts(c.List)
	}
	an.pop()
}

// tryStmt analyzes a try statement. The catch parameter has a scope of its own.
func (an *analyzer) tryStmt(s *syntax.TryStmt) {
	an.block(s.Block, s.Block.List)
	if s.Catch != nil {
		param := an.push(KindCatch, s)
		if s.Param != nil {
			an.catchParam(param, s.Param)
		}
		an.catchBlock(param, s.Catch)
		an.pop()
	}
	if s.Finally != nil {
		an.block(s.Finally, s.Finally.List)
	}
}

// catchParam declares the names of a CatchParameter, which a pattern leaves uninitialized until its element is bound.
func (an *analyzer) catchParam(param *Scope, pattern syntax.Node) {
	_, param.SimpleCatch = pattern.(*syntax.Identifier)
	for _, id := range syntax.BoundNames(nil, pattern) {
		b := an.declare(param, id.Name, BindCatch, true, id, id.Start)
		if !param.SimpleCatch {
			b.Uninit, b.InitEnd = true, pattern.GetSpan().End
		}
	}
	an.bindingPattern(pattern, BindCatch)
}

// catchBlock analyzes the Block of a Catch. The Block may not declare the names of the parameter lexically.
func (an *analyzer) catchBlock(param *Scope, block *syntax.BlockStmt) {
	// Avoids a scope for a catch block that declares nothing lexically. Its environment would hold nothing.
	if !slices.ContainsFunc(block.List, declaresLexically) { // Avoids collecting the names only to test for them.
		an.stmts(block.List)
		return
	}
	body := an.push(KindBlock, block)
	an.lexicals(block.List, body, false)
	for _, b := range body.Decls {
		if param.Names[b.Name] != nil {
			an.failRedeclaration(b.Pos, b.Name)
		}
	}
	an.stmts(block.List)
	an.pop()
}
