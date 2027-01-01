// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package scope

import "github.com/tom96da/esgo/internal/syntax"

// hoister collects the VarScopedDeclarations of a body, which are its var declarations and its top-level function
// declarations, and the functions in blocks that are also declared as vars (B.3.2).
type hoister struct {
	an      *analyzer
	fn      *Function
	scope   *Scope // The var scope.
	declare bool   // Declare the names in scope, and not only list them.
	module  bool
	body    []syntax.Stmt
	varSeen map[string]bool
	funcs   []*syntax.Function // The top-level function declarations, in order.
	annex   []*syntax.Function // The functions in blocks that may be declared as vars (B.3.2).
	blocked map[*syntax.Function]bool
	// The lexically declared names of the enclosing blocks, innermost last, for the condition that a var of the name
	// would not be an early error (B.3.2).
	lexical  []map[string]bool
	topNames map[string]bool
}

// hoist declares the var declarations of body in its var scope vs, unless declare is unset, and lists the names of
// the top level.
func (an *analyzer) hoist(f *Function, body []syntax.Stmt, vs *Scope, declare bool) {
	h := &hoister{
		an: an, fn: f, scope: vs, declare: declare, module: vs.Kind == KindModule, body: body,
		varSeen: map[string]bool{}, blocked: map[*syntax.Function]bool{}, topNames: lexicalNamesOf(body),
	}
	for _, s := range body {
		h.walk(s, false)
	}
	h.declareFunctions()
	h.declareAnnexB()
}

func (h *hoister) addVarName(name string) {
	if !h.varSeen[name] {
		h.varSeen[name] = true
		if h.fn.Top {
			h.an.info.VarNames = append(h.an.info.VarNames, name)
		}
	}
}

func (h *hoister) varDecl(d *syntax.VarDecl) {
	if d == nil || d.Kind != syntax.DeclVar {
		return
	}
	for _, declarator := range d.List {
		for _, id := range syntax.BoundNames(nil, declarator.Target) {
			h.addVarName(id.Name)
			if h.declare {
				h.an.declare(h.scope, id.Name, BindVar, false, id, id.Start)
			}
		}
	}
}

func (h *hoister) walkList(list []syntax.Stmt, names map[string]bool) {
	h.lexical = append(h.lexical, names)
	for _, s := range list {
		h.walk(s, true)
	}
	h.lexical = h.lexical[:len(h.lexical)-1]
}

// walkWith walks s with the names of a scope that only s sees, such as those of a for head.
func (h *hoister) walkWith(s syntax.Stmt, names map[string]bool, inBlock bool) {
	h.lexical = append(h.lexical, names)
	h.walk(s, inBlock)
	h.lexical = h.lexical[:len(h.lexical)-1]
}

func (h *hoister) walk(s syntax.Stmt, inBlock bool) {
	switch s := s.(type) {
	case *syntax.BlockStmt:
		h.walkList(s.List, lexicalNamesOf(s.List))
	case *syntax.VarDecl:
		h.varDecl(s)
	case *syntax.IfStmt:
		h.branch(s.Then, inBlock)
		if s.Else != nil {
			h.branch(s.Else, inBlock)
		}
	case *syntax.DoWhileStmt:
		h.walk(s.Body, inBlock)
	case *syntax.WhileStmt:
		h.walk(s.Body, inBlock)
	case *syntax.ForStmt, *syntax.ForInStmt, *syntax.ForOfStmt:
		h.forStmt(s, inBlock)
	case *syntax.WithStmt:
		h.walk(s.Body, inBlock)
	case *syntax.SwitchStmt:
		h.switchStmt(s)
	case *syntax.LabelledStmt:
		h.labelledStmt(s, inBlock)
	case *syntax.TryStmt:
		h.tryStmt(s)
	case *syntax.Function:
		h.function(s, inBlock)
	case *syntax.ExportDecl:
		h.walk(s.Decl, inBlock)
	}
}

// branch walks a branch of an if, where a function declaration stands as if a block held it.
func (h *hoister) branch(s syntax.Stmt, inBlock bool) {
	if f, ok := s.(*syntax.Function); ok {
		h.walkList([]syntax.Stmt{f}, map[string]bool{f.Name.Name: true})
		return
	}
	h.walk(s, inBlock)
}

func (h *hoister) forStmt(s syntax.Stmt, inBlock bool) {
	var head syntax.Node
	var body syntax.Stmt
	switch s := s.(type) {
	case *syntax.ForStmt:
		head, body = s.Init, s.Body
	case *syntax.ForInStmt:
		head, body = s.Left, s.Body
	case *syntax.ForOfStmt:
		head, body = s.Left, s.Body
	}
	decl, _ := head.(*syntax.VarDecl)
	h.walkWith(body, h.forHead(decl), inBlock)
}

// forHead hoists the var declaration of a for head, and returns the names that a lexical one declares.
func (h *hoister) forHead(decl *syntax.VarDecl) map[string]bool {
	var names map[string]bool // Avoids a map for a head that declares nothing lexically.
	if decl == nil {
		return names
	}
	if decl.Kind == syntax.DeclVar {
		h.varDecl(decl)
		return names
	}
	for _, declarator := range decl.List {
		for _, id := range syntax.BoundNames(nil, declarator.Target) {
			if names == nil {
				names = map[string]bool{}
			}
			names[id.Name] = true
		}
	}
	return names
}

func (h *hoister) switchStmt(s *syntax.SwitchStmt) {
	var all []syntax.Stmt
	for _, c := range s.Cases {
		all = append(all, c.List...)
	}
	h.walkList(all, lexicalNamesOf(all))
}

func (h *hoister) labelledStmt(s *syntax.LabelledStmt, inBlock bool) {
	if f, ok := s.Body.(*syntax.Function); ok {
		if !inBlock && !h.module {
			h.funcs = append(h.funcs, f)
		}
		return
	}
	h.walk(s.Body, inBlock)
}

func (h *hoister) tryStmt(s *syntax.TryStmt) {
	h.walkList(s.Block.List, lexicalNamesOf(s.Block.List))
	if s.Catch != nil {
		// A catch parameter that is one name does not keep a function from being declared as a var, and a pattern does
		// (B.3.2, B.3.4).
		var params map[string]bool // Avoids a map for a catch clause without a pattern.
		if _, simple := s.Param.(*syntax.Identifier); !simple && s.Param != nil {
			for _, id := range syntax.BoundNames(nil, s.Param) {
				if params == nil {
					params = map[string]bool{}
				}
				params[id.Name] = true
			}
		}
		h.lexical = append(h.lexical, params)
		h.walkList(s.Catch.List, lexicalNamesOf(s.Catch.List))
		h.lexical = h.lexical[:len(h.lexical)-1]
	}
	if s.Finally != nil {
		h.walkList(s.Finally.List, lexicalNamesOf(s.Finally.List))
	}
}

// function hoists a top-level function declaration, and lists one in a block as one that may be declared as a var
// (B.3.2).
func (h *hoister) function(decl *syntax.Function, inBlock bool) {
	if !inBlock {
		if !h.module {
			h.funcs = append(h.funcs, decl)
		}
		return
	}
	if h.fn.Strict || decl.Async || decl.Generator || decl.Name == nil {
		return
	}
	name := decl.Name.Name
	// The enclosing blocks, but not the declaring one, must not declare the name lexically.
	for _, names := range h.lexical[:len(h.lexical)-1] {
		if names[name] {
			h.blocked[decl] = true
		}
	}
	if h.module || h.topNames[name] && !isTopFunctionName(h.body, name) {
		h.blocked[decl] = true
	}
	h.annex = append(h.annex, decl)
}

// declareFunctions declares the top-level functions, the last declaration of each name in source order, and drops
// their names from the var names.
func (h *hoister) declareFunctions() {
	last := map[string]*syntax.Function{}
	for _, decl := range h.funcs {
		last[decl.Name.Name] = decl
	}
	info := h.an.info
	for _, decl := range h.funcs {
		if last[decl.Name.Name] != decl {
			continue
		}
		if h.fn.Top {
			info.TopFuncs = append(info.TopFuncs, decl)
		}
		if h.declare {
			h.an.declare(h.scope, decl.Name.Name, BindFunction, false, decl.Name, decl.Name.Start)
			h.scope.Funcs = append(h.scope.Funcs, decl)
		}
		h.varSeen[decl.Name.Name] = true
	}
	if h.fn.Top {
		names := info.VarNames[:0]
		for _, n := range info.VarNames {
			if last[n] == nil {
				names = append(names, n)
			}
		}
		info.VarNames = names
	}
}

// declareAnnexB declares the var bindings of the functions in blocks that are copied out (B.3.2), as
// FunctionDeclarationInstantiation, GlobalDeclarationInstantiation and EvalDeclarationInstantiation do.
func (h *hoister) declareAnnexB() {
	info := h.an.info
	for _, decl := range h.annex {
		name := decl.Name.Name
		if h.blocked[decl] || h.isParameter(name) || h.argumentsMadeOnCopy(name) {
			continue
		}
		if h.declare {
			b := h.scope.Names[name]
			if b == nil {
				b = h.an.declare(h.scope, name, BindVar, false, nil, decl.Name.Start)
			} else if b.Lexical {
				continue
			}
			info.AnnexB[decl] = b
		} else {
			info.AnnexB[decl] = nil
		}
		if h.fn.Top && !h.varSeen[name] {
			h.varSeen[name] = true
			info.AnnexBNames = append(info.AnnexBNames, name)
		}
	}
}

// isParameter reports whether name is a parameter's, which a function in a block is not copied to (B.3.2).
func (h *hoister) isParameter(name string) bool {
	if h.fn.ParamScope == nil {
		return false
	}
	b := h.fn.ParamScope.Names[name]
	return b != nil && b.Kind == BindParam
}

// argumentsMadeOnCopy reports a function in a block named arguments, in a function whose parameters have
// expressions and that has an arguments object. Its copy creates a binding in the separate variable environment only
// when it runs, which the bindings that a scope declares up front cannot express, so the function is not copied.
func (h *hoister) argumentsMadeOnCopy(name string) bool {
	return name == "arguments" && h.fn.Arguments != nil && h.fn.ParamExprs
}

// isTopFunctionName reports whether a function declaration at the top of body, labeled or not, has the name. Such a
// declaration is var-scoped there.
func isTopFunctionName(body []syntax.Stmt, name string) bool {
	for _, s := range body {
		for labeled, ok := s.(*syntax.LabelledStmt); ok; labeled, ok = s.(*syntax.LabelledStmt) {
			s = labeled.Body
		}
		if f, ok := s.(*syntax.Function); ok && f.Name != nil && f.Name.Name == name {
			return true
		}
	}
	return false
}

// lexicalNamesOf returns the names that the items of a statement list declare lexically, functions included.
func lexicalNamesOf(list []syntax.Stmt) map[string]bool {
	var names map[string]bool // Avoids a map for a list that declares nothing lexically.
	for _, s := range list {
		for _, id := range lexicalIdentifiersOf(s) {
			if names == nil {
				names = map[string]bool{}
			}
			names[id.Name] = true
		}
	}
	return names
}

// lexicalIdentifiersOf returns the identifiers that one item of a statement list declares lexically.
func lexicalIdentifiersOf(s syntax.Stmt) []*syntax.Identifier {
	switch s := s.(type) {
	case *syntax.VarDecl:
		if s.Kind != syntax.DeclVar {
			var ids []*syntax.Identifier
			for _, d := range s.List {
				ids = syntax.BoundNames(ids, d.Target)
			}
			return ids
		}
	case *syntax.LabelledStmt:
		return lexicalIdentifiersOf(s.Body)
	case *syntax.Function:
		if s.Name != nil {
			return []*syntax.Identifier{s.Name}
		}
	case *syntax.Class:
		if s.Name != nil {
			return []*syntax.Identifier{s.Name}
		}
	case *syntax.ExportDecl:
		return lexicalIdentifiersOf(s.Decl)
	}
	return nil
}

// declaresLexically reports whether one item of a statement list declares lexically, functions included.
func declaresLexically(s syntax.Stmt) bool {
	switch s := s.(type) {
	case *syntax.VarDecl:
		return s.Kind != syntax.DeclVar
	case *syntax.LabelledStmt:
		return declaresLexically(s.Body)
	case *syntax.Function:
		return s.Name != nil
	case *syntax.Class:
		return s.Name != nil
	case *syntax.ExportDecl:
		return declaresLexically(s.Decl)
	}
	return false
}
