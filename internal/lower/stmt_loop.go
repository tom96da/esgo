// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package lower

import (
	"github.com/tom96da/esgo/internal/ir"
	"github.com/tom96da/esgo/internal/syntax"
)

func (l *lowerer) doWhile(s *syntax.DoWhileStmt, out *[]ir.Stmt) {
	l.resetCompletion(pos(s), out)
	j := l.pushLoop(nil)
	body := l.branch(s.Body)
	test := l.expr(s.Test)
	l.popJump()
	*out = append(*out, &ir.Loop{Meta: ir.Meta{P: pos(s)}, ID: j.id, Test: test, DoWhile: true, Body: body})
}

func (l *lowerer) while(s *syntax.WhileStmt, out *[]ir.Stmt) {
	l.resetCompletion(pos(s), out)
	j := l.pushLoop(nil)
	test := l.expr(s.Test)
	body := l.branch(s.Body)
	l.popJump()
	*out = append(*out, &ir.Loop{Meta: ir.Meta{P: pos(s)}, ID: j.id, Test: test, Body: body})
}

func (l *lowerer) forStmt(s *syntax.ForStmt, out *[]ir.Stmt) {
	l.resetCompletion(pos(s), out)
	if d, ok := s.Init.(*syntax.VarDecl); ok && (d.Kind == syntax.DeclUsing || d.Kind == syntax.DeclAwaitUsing) {
		tail := l.funcCtx.inTailPosition
		l.funcCtx.inTailPosition = false // The disposal runs after any call that the loop returns.
		*out = append(*out, l.disposing(pos(s), d.Kind == syntax.DeclAwaitUsing, func(inner *[]ir.Stmt) {
			l.forLoop(s, inner)
		})...)
		l.funcCtx.inTailPosition = tail
		return
	}
	l.forLoop(s, out)
}

// forLoop lowers a for statement, whose lexical head bindings are in a scope around the loop and are copied for each
// iteration when they are let bindings.
func (l *lowerer) forLoop(s *syntax.ForStmt, out *[]ir.Stmt) {
	p := pos(s)
	var head *ir.Scope
	var pre []ir.Stmt
	var perIter []*ir.Local
	switch init := s.Init.(type) {
	case *syntax.VarDecl:
		if init.Kind != syntax.DeclVar {
			head = &ir.Scope{}
			l.declareScope(l.info.Scopes[s], head)
			if init.Kind == syntax.DeclLet {
				perIter = head.Locals
			}
		}
		l.varDecl(init, &pre)
	case syntax.Expr:
		pre = append(pre, exprStmt(l.expr(init)))
	}
	j := l.pushLoop(nil)
	loop := &ir.Loop{Meta: ir.Meta{P: p}, ID: j.id, PerIter: perIter}
	if s.Test != nil {
		loop.Test = l.expr(s.Test)
	}
	if s.Update != nil {
		loop.Update = l.expr(s.Update)
	}
	loop.Body = l.branch(s.Body)
	l.popJump()
	if head == nil {
		*out = append(*out, pre...)
		*out = append(*out, loop)
		return
	}
	*out = append(*out, block(p, head, append(pre, loop)...))
}

// forInOfHeadEvaluation lowers the expression after in or of into the temporary iter, and returns the scope of the
// bindings of a lexical head for one iteration. While the expression runs, the head's names are in a temporal dead zone
// of their own.
func (l *lowerer) forInOfHeadEvaluation(node, left syntax.Node, right syntax.Expr, start func(ir.Expr) ir.Expr,
	iter *ir.Local, out *[]ir.Stmt,
) *ir.Scope {
	p := pos(node)
	d, isDecl := left.(*syntax.VarDecl)
	if !isDecl || d.Kind == syntax.DeclVar {
		if isDecl && d.List[0].Initializer != nil {
			l.varDecl(d, out) // The initializer of for (var x = init in o) runs first (B.3.5).
		}
		*out = append(*out, exprStmt(set(l.use(iter, p), start(l.expr(right)), p)))
		return nil
	}
	ss := l.info.Scopes[node]
	tdz := &ir.Scope{}
	l.declareScope(ss, tdz)
	*out = append(*out, block(p, tdz, exprStmt(set(l.use(iter, p), start(l.expr(right)), p))))
	iteration := &ir.Scope{}
	l.declareScope(ss, iteration)
	return iteration
}

// bindHead binds the head of a for-in or for-of statement to the value of one iteration.
func (l *lowerer) bindHead(left syntax.Node, value ir.Expr, out *[]ir.Stmt) {
	decl, ok := left.(*syntax.VarDecl)
	if !ok {
		if call, isCall := syntax.Unparen(asExpr(left)).(*syntax.CallExpr); isCall {
			*out = append(*out, exprStmt(l.callTarget(call)))
			return
		}
		l.bindPattern(left, value, "", bindAssign, out)
		return
	}
	mode := bindInit
	if decl.Kind == syntax.DeclVar {
		mode = bindVar
	}
	if decl.Kind == syntax.DeclUsing || decl.Kind == syntax.DeclAwaitUsing {
		l.addDisposableResource(value, decl.Kind, decl.List[0].Target, out)
	}
	l.bindPattern(decl.List[0].Target, value, "", mode, out)
}

func (l *lowerer) forIn(s *syntax.ForInStmt, out *[]ir.Stmt) {
	p := pos(s)
	l.resetCompletion(p, out)
	it := l.temp("%it", p)
	key := l.temp("%k", p)
	start := func(x ir.Expr) ir.Expr { return op(ir.OpForInStart, p, x) }
	iteration := l.forInOfHeadEvaluation(s, s.Left, s.Right, start, it, out)
	j := l.pushLoop(nil)
	body := block(p, iteration,
		exprStmt(set(l.use(key, p), op(ir.OpForInNext, p, l.use(it, p)), p)),
		ifStmt(isUndefined(l.use(key, p), p), breakTo(j.id, p), p))
	l.bindHead(s.Left, l.use(key, p), &body.List)
	body.List = append(body.List, l.branch(s.Body))
	l.popJump()
	*out = append(*out, &ir.Loop{Meta: ir.Meta{P: p}, ID: j.id, Body: body})
}

// forOf lowers a for-of statement. The flag %n tells the finally block that the iteration ended normally or by a
// throw, which leaves the iterator to the catch block, and any other way out closes the iterator.
func (l *lowerer) forOf(s *syntax.ForOfStmt, out *[]ir.Stmt) {
	p := pos(s)
	l.resetCompletion(p, out)
	iter := l.temp("%it", p)
	normal := l.temp("%n", p)
	getIterator := ir.OpGetIterator
	if s.Await {
		getIterator = ir.OpGetAsyncIterator
	}
	start := func(x ir.Expr) ir.Expr {
		get := op(getIterator, p, x)
		get.SourceName = sourceName(s.Right)
		return get
	}
	iteration := l.forInOfHeadEvaluation(s, s.Left, s.Right, start, iter, out)
	j := l.pushLoop(normal)
	head, value := l.step(s.Await, iter, j.id, p)
	head = append(head, exprStmt(set(l.use(normal, p), boolean(false, p), p)))
	tail := l.funcCtx.inTailPosition
	l.funcCtx.inTailPosition = false
	var tryBody []ir.Stmt
	if d, ok := s.Left.(*syntax.VarDecl); ok && (d.Kind == syntax.DeclUsing || d.Kind == syntax.DeclAwaitUsing) {
		tryBody = l.disposing(pos(d), d.Kind == syntax.DeclAwaitUsing, func(inner *[]ir.Stmt) {
			l.bindHead(d, value, inner)
			*inner = append(*inner, l.branch(s.Body))
		})
	} else {
		l.bindHead(s.Left, value, &tryBody)
		tryBody = append(tryBody, l.branch(s.Body))
	}
	l.funcCtx.inTailPosition = tail
	l.popJump()
	tryBody = append(tryBody, exprStmt(set(l.use(normal, p), boolean(true, p), p)))
	cs := &ir.Scope{}
	caught := l.funcCtx.f.NewLocal(cs, "%e", ir.LocalTemp, p)
	catch := block(p, cs, exprStmt(set(l.use(normal, p), boolean(true, p), p)))
	if s.Await {
		closing := &ir.Try{Meta: ir.Meta{P: p}, Body: l.asyncIteratorClose(iter, p), Catch: block(p, nil)}
		catch.List = append(catch.List, closing)
	} else {
		catch.List = append(catch.List, exprStmt(op(ir.OpIteratorCloseOnThrow, p, l.use(iter, p))))
	}
	catch.List = append(catch.List, throw(l.use(caught, p), p))
	var closing ir.Stmt = exprStmt(op(ir.OpIteratorClose, p, l.use(iter, p)))
	if s.Await {
		closing = l.asyncIteratorClose(iter, p)
	}
	try := &ir.Try{
		Meta: ir.Meta{P: p}, Body: block(p, nil, tryBody...), CatchParam: caught, Catch: catch,
		Finally: block(p, nil, ifStmt(not(l.use(normal, p), p), closing, p)),
	}
	*out = append(*out, &ir.Loop{Meta: ir.Meta{P: p}, ID: j.id, Body: block(p, iteration, append(head, try)...)})
}

// step returns the statements that take the next value of the iterator iter or leave the loop id, and the value.
func (l *lowerer) step(async bool, iter *ir.Local, id int, p ir.Pos) ([]ir.Stmt, ir.Expr) {
	if async {
		r := l.temp("%r", p)
		v := l.temp("%v", p)
		return []ir.Stmt{
			exprStmt(set(l.use(r, p), await(op(ir.OpIteratorCallNext, p, l.use(iter, p)), p), p)),
			ifStmt(op(ir.OpIteratorComplete, p, l.use(r, p)), breakTo(id, p), p),
			exprStmt(set(l.use(v, p), op(ir.OpIteratorValue, p, l.use(r, p)), p)),
		}, l.use(v, p)
	}
	v := l.temp("%v", p)
	return []ir.Stmt{
		exprStmt(set(l.use(v, p), op(ir.OpIteratorStepValue, p, l.use(iter, p)), p)),
		ifStmt(op(ir.OpIteratorDone, p, l.use(iter, p)), breakTo(id, p), p),
	}, l.use(v, p)
}

// asyncIteratorClose is AsyncIteratorClose for a completion other than a throw, which awaits the result of return().
func (l *lowerer) asyncIteratorClose(it *ir.Local, p ir.Pos) *ir.Block {
	m := l.temp("%m", p)
	call := &ir.Call{Meta: ir.Meta{P: p}, This: op(ir.OpIteratorObject, p, l.use(it, p)), Callee: l.use(m, p)}
	return block(p, nil,
		exprStmt(set(l.use(m, p), op(ir.OpIteratorReturnMethod, p, l.use(it, p)), p)),
		ifStmt(not(op(ir.OpIsUndefinedOrNull, p, l.use(m, p)), p), exprStmt(op(ir.OpCheckObject, p, await(call, p))), p))
}
