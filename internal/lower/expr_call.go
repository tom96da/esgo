// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package lower

import (
	"github.com/tom96da/esgo/internal/ir"
	"github.com/tom96da/esgo/internal/syntax"
)

// member lowers a member expression on the object that obj evaluates.
func (l *lowerer) member(node *syntax.MemberExpr, obj ir.Expr) ir.Expr {
	p := pos(node)
	name := sourceName(node.Object)
	switch key := node.Property.(type) {
	case *syntax.IdentifierName:
		return &ir.Member{Meta: ir.Meta{P: p}, Obj: obj, SourceName: name, Key: str(key.Name, pos(key))}
	case *syntax.PrivateIdentifier:
		return &ir.PrivateMember{Meta: ir.Meta{P: p}, Obj: obj, SourceName: name, Name: l.privateName(key).Ref}
	}
	return &ir.Member{Meta: ir.Meta{P: p}, Obj: obj, SourceName: name, Key: l.expr(asExpr(node.Property))}
}

func (l *lowerer) superMember(e *syntax.SuperProperty) ir.Expr {
	p := pos(e)
	home, _ := l.specialRef(ir.LocalHomeObject)
	this, _ := l.specialRef(ir.LocalThis)
	var key ir.Expr
	if name, ok := e.Property.(*syntax.IdentifierName); ok {
		key = str(name.Name, pos(name))
	} else {
		key = l.expr(asExpr(e.Property))
	}
	return &ir.SuperMember{Meta: ir.Meta{P: p}, HomeObject: home, This: this, Key: key}
}

func (l *lowerer) call(e *syntax.CallExpr) ir.Expr {
	if id, ok := syntax.DirectEvalCallee(e); ok {
		return l.directEval(e, id)
	}
	return l.callWith(e, e.Callee, l.args(e.Args))
}

// callWith calls callee with args, passing the this value of its reference. A parenthesized optional chain gives
// the reference of its last link unless it stops.
func (l *lowerer) callWith(node, callee syntax.Expr, args []ir.Expr) ir.Expr {
	p := pos(node)
	if chain, ok := syntax.Unparen(callee).(*syntax.OptionalExpr); ok {
		this := l.temp("%this", p)
		f := l.temp("%f", p)
		value := l.chain(chain.X, nil, func(ref ir.Expr) ir.Expr { return l.keepBase(ref, this, p) })
		return seq(p,
			set(l.use(this, p), undefined(p), p),
			set(l.use(f, p), value, p),
			&ir.Call{
				Meta: ir.Meta{P: p}, This: l.use(this, p), Callee: l.use(f, p), SourceName: sourceName(callee),
				Args: args, Tail: l.tailCalls[node],
			})
	}
	return &ir.Call{
		Meta: ir.Meta{P: p}, Callee: l.expr(callee), SourceName: sourceName(callee), Args: args, Tail: l.tailCalls[node],
	}
}

// keepBase reads the reference ref and stores the this value that a call through it passes in the temporary this.
func (l *lowerer) keepBase(ref ir.Expr, this *ir.Local, p ir.Pos) ir.Expr {
	switch r := ref.(type) {
	case *ir.Member:
		obj := r.Obj
		r.Obj = l.use(this, p)
		return seq(p, set(l.use(this, p), obj, p), r)
	case *ir.SuperMember:
		return seq(p, set(l.use(this, p), &ir.Ident{Meta: ir.Meta{P: p}, Ref: r.This}, p), r)
	case *ir.PrivateMember:
		obj := r.Obj
		r.Obj = l.use(this, p)
		return seq(p, set(l.use(this, p), obj, p), r)
	}
	return ref
}

// callOn lowers the call, whose callee is the member of the object that obj evaluates.
func (l *lowerer) callOn(
	call *syntax.CallExpr, member *syntax.MemberExpr, obj ir.Expr, stop func(bool, ir.Pos) *ir.Lit,
	k func(ir.Expr) ir.Expr,
) ir.Expr {
	p := pos(call)
	tail := l.tailCalls[call]
	if !call.Optional {
		return k(&ir.Call{
			Meta: ir.Meta{P: p}, Callee: l.member(member, obj), SourceName: sourceName(member), Args: l.args(call.Args),
			Tail: tail,
		})
	}
	this := l.temp("%this", p)
	f := l.temp("%f", p)
	return seq(p,
		set(l.use(this, p), obj, p),
		l.stopIfNullish(f, l.member(member, l.use(this, p)), func() ir.Expr {
			return k(&ir.Call{
				Meta: ir.Meta{P: p}, This: l.use(this, p), Callee: l.use(f, p), SourceName: sourceName(member),
				Args: l.args(call.Args), Tail: tail,
			})
		}, stop, p))
}

func (l *lowerer) superCall(e *syntax.SuperCall) ir.Expr {
	self, _ := l.specialRef(ir.LocalSelf)
	newTarget, _ := l.specialRef(ir.LocalNewTarget)
	this, _ := l.specialRef(ir.LocalThis)
	this.Check = false
	return &ir.SuperCall{Meta: ir.Meta{P: pos(e)}, Self: self, NewTarget: newTarget, This: this, Args: l.args(e.Args)}
}

// chain lowers the links of an optional chain from the inside out. The continuation k receives the reference of the
// link node and returns what the rest of the chain makes of it. An optional link that finds undefined or null stops
// the whole chain with undefined, or with true under delete.
func (l *lowerer) chain(node syntax.Expr, stop func(bool, ir.Pos) *ir.Lit, k func(ir.Expr) ir.Expr) ir.Expr {
	p := pos(node)
	switch link := node.(type) {
	case *syntax.MemberExpr:
		return l.chain(link.Object, stop, func(obj ir.Expr) ir.Expr {
			if !link.Optional {
				return k(l.member(link, obj))
			}
			t := l.temp("%t", p)
			return l.stopIfNullish(t, obj, func() ir.Expr { return k(l.member(link, l.use(t, p))) }, stop, p)
		})
	case *syntax.CallExpr:
		return l.chainCall(link, stop, k)
	}
	return k(l.expr(node))
}

// stopIfNullish stores x in t and gives what stop gives when it is undefined or null, and rest otherwise.
func (l *lowerer) stopIfNullish(
	t *ir.Local, x ir.Expr, rest func() ir.Expr, stop func(bool, ir.Pos) *ir.Lit, p ir.Pos,
) ir.Expr {
	test := op(ir.OpIsUndefinedOrNull, p, l.use(t, p))
	var stopped ir.Expr = undefined(p)
	if stop != nil {
		stopped = stop(true, p)
	}
	return seq(p, set(l.use(t, p), x, p), cond(test, stopped, rest(), p))
}

func (l *lowerer) chainCall(call *syntax.CallExpr, stop func(bool, ir.Pos) *ir.Lit, k func(ir.Expr) ir.Expr) ir.Expr {
	p := pos(call)
	tail := l.tailCalls[call]
	switch callee := call.Callee.(type) {
	case *syntax.MemberExpr:
		return l.chain(callee.Object, stop, func(obj ir.Expr) ir.Expr {
			if !callee.Optional {
				return l.callOn(call, callee, obj, stop, k)
			}
			t := l.temp("%t", p)
			return l.stopIfNullish(t, obj, func() ir.Expr { return l.callOn(call, callee, l.use(t, p), stop, k) }, stop, p)
		})
	case *syntax.CallExpr:
		return l.chain(callee, stop, func(f ir.Expr) ir.Expr { return l.optionalCall(call, f, nil, stop, k) })
	case *syntax.SuperProperty:
		ref := l.superMember(callee)
		if !call.Optional {
			return k(&ir.Call{
				Meta: ir.Meta{P: p}, Callee: ref, SourceName: sourceName(callee), Args: l.args(call.Args), Tail: tail,
			})
		}
		this, _ := l.specialRef(ir.LocalThis)
		f := l.temp("%f", p)
		return l.stopIfNullish(f, ref, func() ir.Expr {
			return k(&ir.Call{
				Meta: ir.Meta{P: p}, This: &ir.Ident{Meta: ir.Meta{P: p}, Ref: this}, Callee: l.use(f, p),
				SourceName: sourceName(callee), Args: l.args(call.Args), Tail: tail,
			})
		}, stop, p)
	}
	if !call.Optional {
		if id, ok := syntax.DirectEvalCallee(call); ok {
			return k(l.directEval(call, id))
		}
		return k(l.callWith(call, call.Callee, l.args(call.Args)))
	}
	if !isParenReference(call.Callee) {
		return l.optionalCall(call, l.expr(call.Callee), nil, stop, k)
	}
	this := l.temp("%this", p)
	var value ir.Expr
	if inner, ok := syntax.Unparen(call.Callee).(*syntax.OptionalExpr); ok {
		value = l.chain(inner.X, nil, func(ref ir.Expr) ir.Expr { return l.keepBase(ref, this, p) })
	} else {
		value = l.keepBase(l.expr(call.Callee), this, p)
	}
	return seq(p, set(l.use(this, p), undefined(p), p), l.optionalCall(call, value, this, stop, k))
}

// optionalCall calls the value callee with the arguments of node and the this value in the temporary this, or
// else the this value of the reference callee. An optional call stops the chain when callee is undefined or null.
func (l *lowerer) optionalCall(
	node *syntax.CallExpr, callee ir.Expr, this *ir.Local, stop func(bool, ir.Pos) *ir.Lit, k func(ir.Expr) ir.Expr,
) ir.Expr {
	p := pos(node)
	if ident, ok := callee.(*ir.Ident); ok && node.Optional && this == nil && ident.Ref.Kind == ir.RefDynamic {
		return l.optionalCallDynamic(node, ident, stop, k)
	}
	call := &ir.Call{Meta: ir.Meta{P: p}, Callee: callee, SourceName: sourceName(node.Callee), Tail: l.tailCalls[node]}
	if this != nil {
		call.This = l.use(this, p)
	}
	if !node.Optional {
		call.Args = l.args(node.Args)
		return k(call)
	}
	t := l.temp("%f", p)
	return l.stopIfNullish(t, callee, func() ir.Expr {
		call.Callee = l.use(t, p)
		call.Args = l.args(node.Args)
		return k(call)
	}, stop, p)
}

// optionalCallDynamic lowers an optional call of a name that a with object may hold, which passes that object as
// the this value. The reference is resolved once, as its resolution is observable.
func (l *lowerer) optionalCallDynamic(
	call *syntax.CallExpr, callee *ir.Ident, stop func(bool, ir.Pos) *ir.Lit, k func(ir.Expr) ir.Expr,
) ir.Expr {
	p := pos(call)
	ref := l.temp("%ref", p)
	this := l.temp("%this", p)
	return seq(p,
		set(l.use(ref, p), op(ir.OpMakeReference, p, callee), p),
		set(l.use(this, p), op(ir.OpCallThisValue, p, l.use(ref, p)), p),
		l.optionalCall(call, op(ir.OpGetValue, p, l.use(ref, p)), this, stop, k))
}

// isParenReference reports whether e is a parenthesized expression that gives a reference with a this value.
func isParenReference(e syntax.Expr) bool {
	if _, ok := e.(*syntax.ParenExpr); !ok {
		return false
	}
	switch syntax.Unparen(e).(type) {
	case *syntax.MemberExpr, *syntax.SuperProperty, *syntax.OptionalExpr:
		return true
	}
	return false
}
