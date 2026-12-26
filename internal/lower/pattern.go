// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package lower

import (
	"github.com/tom96da/esgo/internal/ir"
	"github.com/tom96da/esgo/internal/syntax"
)

// bindMode is how a pattern stores its values.
type bindMode uint8

const (
	bindInit   bindMode = iota // InitializeBinding of a lexical declaration, a parameter or a catch parameter.
	bindVar                    // PutValue on the binding that a var name resolves to.
	bindAssign                 // PutValue on any assignment target.
)

// store puts a value into a target whose reference is already evaluated.
type store func(value ir.Expr, out *[]ir.Stmt)

// bindPattern binds the binding or assignment pattern to value, which the source names name unless it is empty,
// appending the statements to out.
func (l *lowerer) bindPattern(pattern syntax.Node, value ir.Expr, name string, mode bindMode, out *[]ir.Stmt) {
	switch t := pattern.(type) {
	case *syntax.Identifier:
		if mode == bindInit {
			*out = append(*out, exprStmt(initialize(l.ident(t), value, pos(t))))
		} else {
			*out = append(*out, exprStmt(set(l.ident(t), value, pos(t))))
		}
	case *syntax.ObjectPattern:
		l.objectPattern(t, value, name, mode, out)
	case *syntax.ArrayPattern:
		l.arrayPattern(t, value, name, mode, out)
	case *syntax.AssignPattern:
		l.element(t, func() ir.Expr { return value }, name, mode, out)
	default:
		*out = append(*out, exprStmt(set(l.target(pattern), value, pos(pattern))))
	}
}

// element binds an element of a pattern, whose target reference is evaluated before value, the default applying
// when the value is undefined. The source names the value name unless it is empty.
func (l *lowerer) element(node syntax.Node, value func() ir.Expr, name string, mode bindMode, out *[]ir.Stmt) {
	target := node
	var initializer syntax.Expr
	if ap, ok := node.(*syntax.AssignPattern); ok {
		target, initializer = ap.Target, ap.Initializer
	}
	put := l.prepare(target, name, mode, out)
	v := value()
	if initializer != nil {
		p := pos(node)
		t := l.temp("%t", p)
		v = seq(p, set(l.use(t, p), v, p), cond(isUndefined(l.use(t, p), p), l.named(initializer, target), l.use(t, p), p))
	}
	put(v, out)
}

// prepare evaluates the reference of a target and returns how to store into it. The base and key of a member go to
// temporaries, and a name that a with object or the global object may hold is resolved at once. A nested pattern
// receives name as the source name of its value.
func (l *lowerer) prepare(target syntax.Node, name string, mode bindMode, out *[]ir.Stmt) store {
	p := pos(target)
	switch t := target.(type) {
	case *syntax.Identifier:
		ref := l.ident(t)
		if mode == bindInit {
			return func(v ir.Expr, out *[]ir.Stmt) { *out = append(*out, exprStmt(initialize(ref, v, p))) }
		}
		if ref.Ref.Kind != ir.RefGlobal && ref.Ref.Kind != ir.RefDynamic {
			return func(v ir.Expr, out *[]ir.Stmt) { *out = append(*out, exprStmt(set(ref, v, p))) }
		}
		return l.reference(ref, p, out)
	case *syntax.ParenExpr:
		return l.prepare(t.X, name, mode, out)
	case *syntax.MemberExpr:
		objName := sourceName(t.Object)
		obj := l.temp("%o", p)
		*out = append(*out, exprStmt(set(l.use(obj, p), l.expr(t.Object), p)))
		var key func() ir.Expr
		switch property := t.Property.(type) {
		case *syntax.IdentifierName:
			key = func() ir.Expr { return str(property.Name, pos(property)) }
		case *syntax.PrivateIdentifier:
			return func(v ir.Expr, out *[]ir.Stmt) {
				m := &ir.PrivateMember{
					Meta: ir.Meta{P: p}, Obj: l.use(obj, p), SourceName: objName, Name: l.privateName(property).Ref,
				}
				*out = append(*out, exprStmt(set(m, v, p)))
			}
		default:
			k := l.temp("%k", p)
			*out = append(*out, exprStmt(set(l.use(k, p), l.expr(asExpr(t.Property)), p)))
			key = func() ir.Expr { return l.use(k, p) }
		}
		return func(v ir.Expr, out *[]ir.Stmt) {
			m := &ir.Member{Meta: ir.Meta{P: p}, Obj: l.use(obj, p), SourceName: objName, Key: key()}
			*out = append(*out, exprStmt(set(m, v, p)))
		}
	case *syntax.SuperProperty:
		return l.reference(l.superMember(t), p, out)
	case *syntax.ObjectPattern, *syntax.ArrayPattern:
		return func(v ir.Expr, out *[]ir.Stmt) { l.bindPattern(t, v, name, mode, out) }
	}
	//nolint:forbidigo // an unreachable state, as the parser allows no other target in a pattern
	panic("lower: a pattern target of an unknown kind")
}

// reference resolves the reference ref now and returns how to store into it later.
func (l *lowerer) reference(ref ir.Expr, p ir.Pos, out *[]ir.Stmt) store {
	r := l.temp("%ref", p)
	*out = append(*out, exprStmt(set(l.use(r, p), op(ir.OpMakeReference, p, ref), p)))
	return func(v ir.Expr, out *[]ir.Stmt) {
		*out = append(*out, exprStmt(op(ir.OpPutValue, p, l.use(r, p), v)))
	}
}

func (l *lowerer) objectPattern(t *syntax.ObjectPattern, value ir.Expr, name string, mode bindMode, out *[]ir.Stmt) {
	p := pos(t)
	obj := l.temp("%o", p)
	coercible := op(ir.OpRequireObjectCoercible, p, value)
	coercible.SourceName = name
	*out = append(*out, exprStmt(set(l.use(obj, p), coercible, p)))
	keys := make([]func() ir.Expr, 0, len(t.Properties))
	for _, prop := range t.Properties {
		propPos := pos(prop)
		var key func() ir.Expr
		propName := ""
		if keyComputed(prop.Key, prop.Computed) {
			k := l.temp("%k", propPos)
			converted := op(ir.OpToPropertyKey, propPos, l.expr(asExpr(prop.Key)))
			*out = append(*out, exprStmt(set(l.use(k, propPos), converted, propPos)))
			key = func() ir.Expr { return l.use(k, propPos) }
		} else {
			propName = staticKey(prop.Key)
			key = func() ir.Expr { return str(propName, propPos) }
		}
		keys = append(keys, key)
		l.element(prop.Value, func() ir.Expr {
			return &ir.Member{Meta: ir.Meta{P: propPos}, Obj: l.use(obj, propPos), Key: key()}
		}, propName, mode, out)
	}
	if t.Rest == nil {
		return
	}
	l.element(t.Rest, func() ir.Expr {
		excluded := make([]ir.Expr, 0, len(keys))
		for _, key := range keys {
			excluded = append(excluded, key())
		}
		args := append([]ir.Expr{&ir.ObjectLit{Meta: ir.Meta{P: p}}, l.use(obj, p)}, excluded...)
		return op(ir.OpCopyDataProperties, p, args...)
	}, "", mode, out)
}

// stepUnlessDone gives the next value of the iterator in iter, and undefined without a step once it is done.
func (l *lowerer) stepUnlessDone(iter *ir.Local, p ir.Pos) ir.Expr {
	return cond(op(ir.OpIteratorDone, p, l.use(iter, p)), undefined(p), op(ir.OpIteratorStepValue, p, l.use(iter, p)), p)
}

// arrayPattern binds the elements of an array pattern from an iterator, which is closed when the pattern ends before
// the iterator does, and closed for a throw when an element throws.
func (l *lowerer) arrayPattern(t *syntax.ArrayPattern, value ir.Expr, name string, mode bindMode, out *[]ir.Stmt) {
	p := pos(t)
	iter := l.temp("%it", p)
	get := op(ir.OpGetIterator, p, value)
	get.SourceName = name
	*out = append(*out, exprStmt(set(l.use(iter, p), get, p)))
	var inner []ir.Stmt
	for _, el := range t.Elements {
		if el == nil {
			inner = append(inner, exprStmt(l.stepUnlessDone(iter, p)))
			continue
		}
		ep := pos(el)
		l.element(el, func() ir.Expr { return l.stepUnlessDone(iter, ep) }, "", mode, &inner)
	}
	if t.Rest != nil {
		rp := pos(t.Rest)
		l.element(t.Rest, func() ir.Expr { return op(ir.OpIteratorToArray, rp, l.use(iter, rp)) }, "", mode, &inner)
	}
	closing := func() ir.Stmt {
		notDone := not(op(ir.OpIteratorDone, p, l.use(iter, p)), p)
		return ifStmt(notDone, exprStmt(op(ir.OpIteratorClose, p, l.use(iter, p))), p)
	}
	if len(inner) == 0 {
		*out = append(*out, closing())
		return
	}
	cs := &ir.Scope{}
	e := l.funcCtx.f.NewLocal(cs, "%e", ir.LocalTemp, p)
	catch := block(p, cs,
		ifStmt(not(op(ir.OpIteratorDone, p, l.use(iter, p)), p),
			exprStmt(op(ir.OpIteratorCloseOnThrow, p, l.use(iter, p))), p),
		throw(l.use(e, p), p))
	try := &ir.Try{Meta: ir.Meta{P: p}, Body: block(p, nil, inner...), CatchParam: e, Catch: catch}
	if !l.funcCtx.f.Generator || l.funcCtx.inParams {
		*out = append(*out, try, closing())
		return
	}
	// A generator's return() at a yield inside the pattern is a return completion, which closes the iterator too.
	n := l.temp("%n", p)
	try.Body.List = append(try.Body.List, exprStmt(set(l.use(n, p), boolean(true, p), p)))
	catch.List = append([]ir.Stmt{exprStmt(set(l.use(n, p), boolean(true, p), p))}, catch.List...)
	try.Finally = block(p, nil, ifStmt(not(l.use(n, p), p), closing(), p))
	*out = append(*out, exprStmt(set(l.use(n, p), boolean(false, p), p)), try, closing())
}
