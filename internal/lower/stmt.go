// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package lower

import (
	"slices"

	"github.com/tom96da/esgo/internal/ir"
	"github.com/tom96da/esgo/internal/scope"
	"github.com/tom96da/esgo/internal/syntax"
)

// stmtList lowers a statement list, whose using declarations dispose of their resources when the list ends.
func (l *lowerer) stmtList(list []syntax.Stmt) []ir.Stmt {
	var out []ir.Stmt
	for i, s := range list {
		if isUsing(s) {
			tail := l.funcCtx.inTailPosition
			l.funcCtx.inTailPosition = false // The disposal runs after any call that the list returns.
			out = append(out, l.disposing(pos(s), hasAwaitUsing(list[i:]), func(inner *[]ir.Stmt) {
				for _, s := range list[i:] {
					l.stmt(s, inner)
				}
			})...)
			l.funcCtx.inTailPosition = tail
			return out
		}
		l.stmt(s, &out)
	}
	return out
}

// complete stores x as the completion value in script and eval code, and evaluates it elsewhere.
func (l *lowerer) complete(x ir.Expr, out *[]ir.Stmt) {
	if c := l.funcCtx.completion; c != nil {
		*out = append(*out, exprStmt(set(l.use(c, x.Pos()), x, x.Pos())))
		return
	}
	*out = append(*out, exprStmt(x))
}

// resetCompletion sets the completion value to undefined, as UpdateEmpty does for a statement whose own completion
// is empty.
func (l *lowerer) resetCompletion(p ir.Pos, out *[]ir.Stmt) {
	if c := l.funcCtx.completion; c != nil {
		*out = append(*out, exprStmt(set(l.use(c, p), undefined(p), p)))
	}
}

//nolint:cyclop,funlen // one case per node type, and a switch in parts no longer shows that every type has one
func (l *lowerer) stmt(s syntax.Stmt, out *[]ir.Stmt) {
	switch s := s.(type) {
	case *syntax.VarDecl:
		l.varDecl(s, out)
	case *syntax.ExprStmt:
		l.exprStmt(s, out)
	case *syntax.BlockStmt:
		*out = append(*out, l.scopedBlock(s, s.List))
	case *syntax.EmptyStmt:
	case *syntax.DebuggerStmt:
		*out = append(*out, exprStmt(op(ir.OpDebugger, pos(s))))
	case *syntax.IfStmt:
		l.ifStmt(s, out)
	case *syntax.ForStmt:
		l.forStmt(s, out)
	case *syntax.ForInStmt:
		l.forIn(s, out)
	case *syntax.ForOfStmt:
		l.forOf(s, out)
	case *syntax.WhileStmt:
		l.while(s, out)
	case *syntax.DoWhileStmt:
		l.doWhile(s, out)
	case *syntax.ContinueStmt:
		j := l.findJump(s.Label, true)
		if j.normal != nil {
			*out = append(*out, exprStmt(set(l.use(j.normal, pos(s)), boolean(true, pos(s)), pos(s))))
		}
		*out = append(*out, &ir.Continue{Meta: ir.Meta{P: pos(s)}, ID: j.id})
	case *syntax.BreakStmt:
		*out = append(*out, breakTo(l.findJump(s.Label, false).id, pos(s)))
	case *syntax.ReturnStmt:
		r := &ir.Return{Meta: ir.Meta{P: pos(s)}}
		if s.X != nil {
			if l.funcCtx.inTailPosition {
				l.markTail(s.X)
			}
			r.X = l.expr(s.X)
		}
		*out = append(*out, r)
	case *syntax.WithStmt:
		l.with(s, out)
	case *syntax.SwitchStmt:
		l.switchStmt(s, out)
	case *syntax.LabelledStmt:
		l.labelledStmt(s, out)
	case *syntax.ThrowStmt:
		*out = append(*out, throw(l.expr(s.X), pos(s)))
	case *syntax.TryStmt:
		l.try(s, out)
	case *syntax.ImportDecl, *syntax.ExportNamed, *syntax.ExportAll:
	case *syntax.ExportDefault:
		l.exportDefault(s, out)
	case *syntax.ExportDecl:
		l.stmt(s.Decl, out)
	case *syntax.Function:
		l.functionStmt(s, out)
	case *syntax.Class:
		*out = append(*out, exprStmt(initialize(l.ident(s.Name), l.class(s, ""), pos(s))))
	}
}

func (l *lowerer) varDecl(decl *syntax.VarDecl, out *[]ir.Stmt) {
	for _, declarator := range decl.List {
		p := pos(declarator)
		if decl.Kind == syntax.DeclVar {
			if declarator.Initializer != nil {
				value := l.named(declarator.Initializer, declarator.Target)
				l.bindPattern(declarator.Target, value, sourceName(declarator.Initializer), bindVar, out)
			}
			continue
		}
		var value ir.Expr = undefined(p)
		name := ""
		if declarator.Initializer != nil {
			value, name = l.named(declarator.Initializer, declarator.Target), sourceName(declarator.Initializer)
		}
		if decl.Kind == syntax.DeclUsing || decl.Kind == syntax.DeclAwaitUsing {
			v := l.temp("%v", p)
			*out = append(*out, exprStmt(set(l.use(v, p), value, p)))
			l.addDisposableResource(l.use(v, p), decl.Kind, declarator.Target, out)
			value = l.use(v, p)
		}
		l.bindPattern(declarator.Target, value, name, bindInit, out)
	}
}

func (l *lowerer) exprStmt(s *syntax.ExprStmt, out *[]ir.Stmt) {
	if a, ok := syntax.Unparen(s.X).(*syntax.AssignExpr); ok && a.Op == syntax.AssignSet && l.funcCtx.completion == nil {
		switch a.Target.(type) {
		case *syntax.ArrayPattern, *syntax.ObjectPattern:
			v := l.temp("%v", pos(a))
			*out = append(*out, exprStmt(set(l.use(v, pos(a)), l.expr(a.Value), pos(a))))
			l.bindPattern(a.Target, l.use(v, pos(a)), sourceName(a.Value), bindAssign, out)
			return
		}
	}
	l.complete(l.expr(s.X), out)
}

// scopedBlock lowers a statement list in the scope that the scope pass made for node, if it made one.
func (l *lowerer) scopedBlock(node syntax.Node, list []syntax.Stmt) *ir.Block {
	b := block(pos(node), nil)
	if ss := l.info.Scopes[node]; ss != nil && (len(ss.Decls) > 0 || len(ss.Funcs) > 0) {
		b.Scope = &ir.Scope{}
		l.declareScope(ss, b.Scope)
		l.scopeFuncs(ss, b.Scope)
	}
	b.List = l.stmtList(list)
	return b
}

// scopeFuncs lowers the function declarations that entering the block scope ss initializes.
func (l *lowerer) scopeFuncs(ss *scope.Scope, s *ir.Scope) {
	for _, decl := range ss.Funcs {
		b := ss.Names[declName(decl)]
		l.blockBindings[decl] = b
		s.Funcs = append(s.Funcs, ir.FuncInit{Target: ir.RefTo(l.funcCtx.f, l.locals[b]), Fn: l.function(decl, "")})
	}
}

func (l *lowerer) ifStmt(s *syntax.IfStmt, out *[]ir.Stmt) {
	l.resetCompletion(pos(s), out)
	st := ifStmt(l.expr(s.Test), l.branch(s.Then), pos(s))
	if s.Else != nil {
		st.Else = l.branch(s.Else)
	}
	*out = append(*out, st)
}

// branch lowers a statement that a loop or an if runs, where a function declaration stands in a block of its own.
func (l *lowerer) branch(s syntax.Stmt) *ir.Block {
	switch s := s.(type) {
	case *syntax.BlockStmt:
		return l.scopedBlock(s, s.List)
	case *syntax.Function:
		return l.scopedBlock(s, []syntax.Stmt{s})
	}
	var list []ir.Stmt
	l.stmt(s, &list)
	return block(pos(s), nil, list...)
}

// pushLoop pushes the jump of a loop, which takes the pending labels.
func (l *lowerer) pushLoop(normal *ir.Local) *jump {
	j := &jump{labels: l.funcCtx.labels, id: l.newID(), loop: true, normal: normal}
	l.funcCtx.labels = nil
	l.funcCtx.jumps = append(l.funcCtx.jumps, j)
	return j
}

func (l *lowerer) popJump() { l.funcCtx.jumps = l.funcCtx.jumps[:len(l.funcCtx.jumps)-1] }

// findJump returns the target of break or continue with an optional label, which the parser checked to exist.
func (l *lowerer) findJump(label string, isContinue bool) *jump {
	for _, j := range slices.Backward(l.funcCtx.jumps) {
		if label == "" && (j.loop || !isContinue && j.sw) || label != "" && slices.Contains(j.labels, label) {
			return j
		}
	}
	//nolint:forbidigo // an unreachable state, as the parser checks every target of break and continue
	panic("lower: the target of a jump is not found")
}

func (l *lowerer) with(s *syntax.WithStmt, out *[]ir.Stmt) {
	l.resetCompletion(pos(s), out)
	p := pos(s)
	object := op(ir.OpToObject, p, l.expr(s.Object))
	object.SourceName = sourceName(s.Object)
	ws := &ir.Scope{}
	l.declareScope(l.info.Scopes[s], ws)
	w := ws.Locals[0]
	b := block(p, ws, exprStmt(initialize(l.use(w, p), object, p)))
	l.stmt(s.Body, &b.List)
	*out = append(*out, b)
}

// switchStmt lowers a switch to a Label around the case block, which finds the index of the clause to start at and
// runs each clause whose index is not above it.
func (l *lowerer) switchStmt(s *syntax.SwitchStmt, out *[]ir.Stmt) {
	p := pos(s)
	l.resetCompletion(p, out)
	disc := l.temp("%d", p)
	*out = append(*out, exprStmt(set(l.use(disc, p), l.expr(s.Discriminant), p)))
	j := &jump{id: l.newID(), sw: true}
	l.funcCtx.jumps = append(l.funcCtx.jumps, j)
	cases := &ir.Scope{}
	ss := l.info.Scopes[s]
	l.declareScope(ss, cases)
	l.scopeFuncs(ss, cases)
	index := l.temp("%i", p)
	list := make([]ir.Stmt, 0, len(s.Cases)+1)
	list = append(list, l.caseIndex(s, disc, index))
	for i, c := range s.Cases {
		cp := pos(c)
		var body []ir.Stmt
		for _, st := range c.List {
			l.stmt(st, &body)
		}
		test := &ir.Binary{Meta: ir.Meta{P: cp}, Op: ir.BinaryLe, L: l.use(index, cp), R: num(float64(i), cp)}
		list = append(list, ifStmt(test, block(cp, nil, body...), cp))
	}
	l.popJump()
	*out = append(*out, &ir.Label{Meta: ir.Meta{P: p}, ID: j.id, Body: block(p, cases, list...)})
}

// caseIndex sets index to the index of the clause that the value of disc selects. The tests run in source order, which
// puts those after the default clause after those before it, and no match selects the default clause, or no clause.
func (l *lowerer) caseIndex(s *syntax.SwitchStmt, disc, index *ir.Local) ir.Stmt {
	p := pos(s)
	fallback := len(s.Cases)
	for i, c := range s.Cases {
		if c.Test == nil {
			fallback = i
		}
	}
	id := l.newID()
	var list []ir.Stmt
	for i, c := range s.Cases {
		if c.Test == nil {
			continue
		}
		cp := pos(c)
		test := strictEq(l.use(disc, cp), l.expr(c.Test), cp)
		found := block(cp, nil, exprStmt(set(l.use(index, cp), num(float64(i), cp), cp)), breakTo(id, cp))
		list = append(list, ifStmt(test, found, cp)) // Avoids an expression as deep as the switch has clauses.
	}
	list = append(list, exprStmt(set(l.use(index, p), num(float64(fallback), p), p)))
	return &ir.Label{Meta: ir.Meta{P: p}, ID: id, Body: block(p, nil, list...)}
}

// labelledStmt lowers a labeled statement, whose labels a loop takes as its own and any other statement gets a Label.
func (l *lowerer) labelledStmt(s *syntax.LabelledStmt, out *[]ir.Stmt) {
	var labels []string
	var body syntax.Stmt = s
	for {
		ls, ok := body.(*syntax.LabelledStmt)
		if !ok {
			break
		}
		labels = append(labels, ls.Label)
		body = ls.Body
	}
	switch body.(type) {
	case *syntax.ForStmt, *syntax.ForInStmt, *syntax.ForOfStmt, *syntax.WhileStmt, *syntax.DoWhileStmt:
		l.funcCtx.labels = append(l.funcCtx.labels, labels...)
		l.stmt(body, out)
		return
	}
	id := l.newID()
	l.funcCtx.jumps = append(l.funcCtx.jumps, &jump{labels: labels, id: id})
	var inner []ir.Stmt
	l.stmt(body, &inner)
	l.popJump()
	*out = append(*out, &ir.Label{Meta: ir.Meta{P: pos(s)}, ID: id, Body: block(pos(s), nil, inner...)})
}

func (l *lowerer) try(s *syntax.TryStmt, out *[]ir.Stmt) {
	p := pos(s)
	l.resetCompletion(p, out)
	tail := l.funcCtx.inTailPosition
	l.funcCtx.inTailPosition = false
	t := &ir.Try{Meta: ir.Meta{P: p}, Body: l.scopedBlock(s.Block, s.Block.List)}
	if s.Catch != nil {
		l.funcCtx.inTailPosition = tail && s.Finally == nil
		l.catch(s, t)
	}
	if s.Finally != nil {
		l.funcCtx.inTailPosition = tail
		t.Finally = l.finally(s.Finally)
	}
	l.funcCtx.inTailPosition = tail
	*out = append(*out, t)
}

// catch lowers the catch clause into t, with the parameter in a scope of its own around the block.
func (l *lowerer) catch(s *syntax.TryStmt, t *ir.Try) {
	catchScope := &ir.Scope{}
	l.declareScope(l.info.Scopes[s], catchScope)
	t.Catch = block(pos(s.Catch), catchScope)
	// The value of a catch clause replaces that of the block, and is undefined when the clause has none.
	l.resetCompletion(pos(s.Catch), &t.Catch.List)
	switch param := s.Param.(type) {
	case nil:
	case *syntax.Identifier:
		t.CatchParam = l.locals[l.info.Scopes[s].Names[param.Name]]
	default:
		caught := l.funcCtx.f.NewLocal(catchScope, "%e", ir.LocalTemp, pos(param))
		t.CatchParam = caught
		l.bindPattern(param, l.use(caught, pos(param)), "", bindInit, &t.Catch.List)
	}
	t.Catch.List = append(t.Catch.List, l.scopedBlock(s.Catch, s.Catch.List))
}

// finally lowers a finally block. In script and eval code the block's completion value replaces the pending one
// only when the block completes abruptly, so a normal end restores the value from before it.
func (l *lowerer) finally(b *syntax.BlockStmt) *ir.Block {
	c := l.funcCtx.completion
	if c == nil {
		return l.scopedBlock(b, b.List)
	}
	p := pos(b)
	saved := l.temp("%saved", p)
	inner := l.scopedBlock(b, b.List)
	return block(p, nil,
		exprStmt(set(l.use(saved, p), l.use(c, p), p)),
		exprStmt(set(l.use(c, p), undefined(p), p)),
		inner,
		exprStmt(set(l.use(c, p), l.use(saved, p), p)))
}

// functionStmt lowers a function declaration where it stands, which only copies a function in a block to its var
// binding (B.3.2).
func (l *lowerer) functionStmt(decl *syntax.Function, out *[]ir.Stmt) {
	varBinding, ok := l.info.AnnexB[decl]
	blockBinding := l.blockBindings[decl]
	if !ok || blockBinding == nil {
		return
	}
	p := pos(decl)
	name := decl.Name.Name
	var target ir.Ref
	var definable bool // Whether the variable environment of the script or eval code decides the copy at run time.
	switch {
	case varBinding != nil:
		target = l.bindingRef(varBinding, varBinding.Name, false)
		definable = varBinding.Scope.Kind == scope.KindScript && slices.Contains(l.info.AnnexBNames, name)
	case l.eval != nil && !l.lexicalBetween(name):
		target = l.varEnvRef(name)
		definable = slices.Contains(l.info.AnnexBNames, name)
	default:
		return
	}
	source := &ir.Ident{Meta: ir.Meta{P: p}, Ref: l.bindingRef(blockBinding, blockBinding.Name, false)}
	var copyOut ir.Stmt = exprStmt(set(&ir.Ident{Meta: ir.Meta{P: p}, Ref: target}, source, p))
	if definable {
		copyOut = ifStmt(op(ir.OpAnnexBDefinable, p, str(name, p)), copyOut, p)
	}
	*out = append(*out, copyOut)
}

func declName(decl *syntax.Function) string {
	if decl.Name == nil {
		return syntax.DefaultBinding
	}
	return decl.Name.Name
}
