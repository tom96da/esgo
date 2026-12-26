// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package irnorm

import (
	"slices"

	"github.com/tom96da/esgo/internal/ir"
)

// expr emits the statements that evaluate an expression up to its last suspension and returns the rest of it, which
// does not suspend.
//
//nolint:cyclop,funlen // one case per node type, and a switch in parts no longer shows that every type has one
func (n *normer) expr(expr ir.Expr) ir.Expr {
	if !n.suspends(expr) {
		return expr
	}
	switch node := expr.(type) {
	case *ir.Member, *ir.SuperMember, *ir.PrivateMember:
		n.list(n.refOps(expr), false)
	case *ir.Call:
		n.call(node)
	case *ir.New:
		n.list(append([]operand{{slot: &node.Callee}}, argOps(node.Args)...), false)
	case *ir.SuperCall:
		if node.Func == nil {
			self := &ir.Ident{Meta: node.Meta, Ref: node.Self}
			node.Func = n.store(op(ir.OpGetSuperConstructor, node.P, self))
		}
		n.list(argOps(node.Args), false)
	case *ir.DirectEval:
		n.directEval(node)
	case *ir.Unary:
		if _, ok := node.X.(*ir.Ident); node.Op == ir.UnaryDelete && !ok {
			if ops := n.refOps(node.X); ops != nil {
				n.list(ops, false)
				return expr
			}
		}
		node.X = n.expr(node.X)
	case *ir.Binary:
		n.list([]operand{{slot: &node.L}, {slot: &node.R}}, false)
	case *ir.Logical:
		return n.logical(node)
	case *ir.Cond:
		return n.cond(node)
	case *ir.Seq:
		return n.seq(node)
	case *ir.StmtExpr:
		n.nested(func() {
			n.emit(&ir.Block{Meta: node.Body.Meta, Scope: node.Body.Scope, List: n.stmtList(node.Body.List)})
		})
		return n.expr(node.Result)
	case *ir.Assign:
		return n.assign(node)
	case *ir.Update:
		n.list(n.refOps(node.Target), false)
	case *ir.ObjectLit:
		n.list(objectOps(node), false)
	case *ir.ArrayLit:
		n.list(elemOps(node.Elems), false)
	case *ir.Spread:
		node.X = n.expr(node.X)
	case *ir.Class:
		return n.class(node)
	case *ir.Yield:
		node.X = n.expr(node.X)
		return n.store(node)
	case *ir.Await:
		node.X = n.expr(node.X)
		return n.store(node)
	case *ir.OpCall:
		if node.Op == ir.OpSubstitutionTemplate {
			n.template(node)
			break
		}
		n.list(n.opOps(node), false)
	}
	return expr
}

// refOps returns the operands of a reference, and nil for an Ident. A super reference whose key suspends checks
// its this binding first, as the specification reads it before the key.
func (n *normer) refOps(e ir.Expr) []operand {
	switch node := e.(type) {
	case *ir.Member:
		return []operand{{slot: &node.Obj}, {slot: &node.Key}}
	case *ir.PrivateMember:
		return []operand{{slot: &node.Obj}}
	case *ir.SuperMember:
		if node.This.Check && n.suspends(node.Key) {
			n.emitExpr(&ir.Ident{Meta: node.Meta, Ref: node.This})
		}
		return []operand{{slot: &node.Key}}
	}
	return nil
}

// call rewrites a call. When an argument suspends, the callee and its this value are evaluated before the arguments,
// as EvaluateCall does.
func (n *normer) call(call *ir.Call) {
	if call.This != nil {
		n.list(append([]operand{{slot: &call.This}, {slot: &call.Callee}}, argOps(call.Args)...), false)
		return
	}
	if !n.anySuspends(call.Args) {
		if ops := n.refOps(call.Callee); ops != nil {
			n.list(ops, false)
		} else {
			call.Callee = n.expr(call.Callee)
		}
		return
	}
	call.This, call.Callee = n.callee(call.Callee)
	n.list(argOps(call.Args), false)
}

func (n *normer) anySuspends(list []ir.Expr) bool { return slices.ContainsFunc(list, n.suspends) }

// callee evaluates the callee of a call whose arguments suspend, and returns the this value, nil for undefined, and
// the function.
func (n *normer) callee(callee ir.Expr) (ir.Expr, ir.Expr) {
	switch node := callee.(type) {
	case *ir.Member:
		n.list(n.refOps(node), true)
		node.Obj = n.hold(node.Obj)
		return copyExpr(node.Obj), n.store(node)
	case *ir.PrivateMember:
		n.list(n.refOps(node), true)
		node.Obj = n.hold(node.Obj)
		return copyExpr(node.Obj), n.store(node)
	case *ir.SuperMember:
		n.list(n.refOps(node), false)
		return &ir.Ident{Meta: node.Meta, Ref: node.This}, n.store(node)
	case *ir.Ident:
		if node.Ref.Kind != ir.RefDynamic {
			return nil, n.store(node)
		}
		ref := n.store(op(ir.OpMakeReference, node.P, node))
		f := n.store(op(ir.OpGetValue, node.P, ref))
		return n.store(op(ir.OpCallThisValue, node.P, copyExpr(ref))), f
	}
	return nil, n.spill(n.expr(callee))
}

// directEval reads the callee before arguments that suspend. The this value of an ordinary call through a dynamic
// name comes from its reference, which the Callee temporary then holds.
func (n *normer) directEval(eval *ir.DirectEval) {
	if eval.CalleeValue == nil && n.anySuspends(eval.Args) {
		id := &ir.Ident{Meta: eval.Meta, Ref: eval.Callee}
		if eval.Callee.Kind != ir.RefDynamic {
			eval.CalleeValue = n.store(id)
		} else {
			ref := n.store(op(ir.OpMakeReference, eval.P, id))
			eval.CalleeValue = n.store(op(ir.OpGetValue, eval.P, copyExpr(ref)))
			eval.Callee = ref.Ref
		}
	}
	n.list(argOps(eval.Args), false)
}

func (n *normer) logical(node *ir.Logical) ir.Expr {
	if !n.suspends(node.R) {
		node.L = n.expr(node.L)
		return node
	}
	t := n.temp(node.P)
	n.emitExpr(set(use(t, node.P), n.expr(node.L), node.P))
	then := n.sub(node.P, func() { n.emitExpr(set(use(t, node.P), n.expr(node.R), node.P)) })
	n.emit(&ir.If{Meta: node.Meta, Test: continues(node.Op, use(t, node.P)), Then: then})
	return use(t, node.P)
}

// continues returns the test under which a logical operator evaluates its right operand.
func continues(o ir.LogicalOp, left ir.Expr) ir.Expr {
	switch o {
	case ir.LogicalAnd:
		return left
	case ir.LogicalOr:
		return not(left)
	case ir.LogicalCoalesce:
	}
	return op(ir.OpIsUndefinedOrNull, left.Pos(), left)
}

func (n *normer) cond(node *ir.Cond) ir.Expr {
	if !n.suspends(node.Then) && !n.suspends(node.Else) {
		node.Test = n.expr(node.Test)
		return node
	}
	test := n.expr(node.Test)
	t := n.temp(node.P)
	then := n.sub(node.P, func() { n.emitExpr(set(use(t, node.P), n.expr(node.Then), node.P)) })
	els := n.sub(node.P, func() { n.emitExpr(set(use(t, node.P), n.expr(node.Else), node.P)) })
	n.emit(&ir.If{Meta: node.Meta, Test: test, Then: then, Else: els})
	return use(t, node.P)
}

func (n *normer) seq(node *ir.Seq) ir.Expr {
	last := 0
	for i, e := range node.List {
		if n.suspends(e) {
			last = i
		}
	}
	for _, e := range node.List[:last] {
		n.exprStmt(e)
	}
	if last == len(node.List)-1 {
		return n.expr(node.List[last])
	}
	n.exprStmt(node.List[last])
	rest := node.List[last+1:]
	if len(rest) == 1 {
		return rest[0]
	}
	node.List = rest
	return node
}

// nested runs fn on statements inside an expression, which keep the temporaries that the expression holds.
func (n *normer) nested(fn func()) {
	saved := n.floor
	n.floor = n.top
	fn()
	n.floor = saved
}

// assign rewrites an assignment. A value that suspends follows the reference, which is kept in a temporary unless
// resolving it is free of observable steps.
func (n *normer) assign(assign *ir.Assign) ir.Expr {
	if !n.suspends(assign.Value) {
		n.list(n.refOps(assign.Target), false)
		return assign
	}
	id, isIdent := assign.Target.(*ir.Ident)
	if isIdent && (id.Ref.IsBinding() || assign.Op == ir.AssignInit) {
		return n.assignBinding(assign)
	}
	n.list(n.refOps(assign.Target), false)
	p := assign.P
	ref := n.store(op(ir.OpMakeReference, p, assign.Target))
	switch assign.Op {
	case ir.AssignInit, ir.AssignSet:
		v := n.store(n.expr(assign.Value))
		n.emitExpr(op(ir.OpPutValue, p, copyExpr(ref), copyExpr(v)))
		return copyExpr(v)
	case ir.AssignCompound:
		old := n.store(op(ir.OpGetValue, p, copyExpr(ref)))
		v := n.store(&ir.Binary{Meta: assign.Meta, Op: assign.Bin, L: old, R: n.expr(assign.Value)})
		n.emitExpr(op(ir.OpPutValue, p, copyExpr(ref), copyExpr(v)))
		return copyExpr(v)
	case ir.AssignAnd, ir.AssignOr, ir.AssignCoalesce:
	}
	t := n.temp(p)
	n.emitExpr(set(use(t, p), op(ir.OpGetValue, p, copyExpr(ref)), p))
	then := n.sub(p, func() {
		n.emitExpr(set(use(t, p), n.expr(assign.Value), p))
		n.emitExpr(op(ir.OpPutValue, p, copyExpr(ref), use(t, p)))
	})
	n.emit(&ir.If{Meta: assign.Meta, Test: continues(logicalOf(assign.Op), use(t, p)), Then: then})
	return use(t, p)
}

// assignBinding rewrites an assignment to a binding whose resolution has no observable step.
func (n *normer) assignBinding(assign *ir.Assign) ir.Expr {
	p := assign.P
	switch assign.Op {
	case ir.AssignInit, ir.AssignSet:
		assign.Value = n.expr(assign.Value)
		return assign
	case ir.AssignCompound:
		old := n.store(copyExpr(assign.Target))
		return set(assign.Target, &ir.Binary{Meta: assign.Meta, Op: assign.Bin, L: old, R: n.expr(assign.Value)}, p)
	case ir.AssignAnd, ir.AssignOr, ir.AssignCoalesce:
	}
	t := n.temp(p)
	n.emitExpr(set(use(t, p), copyExpr(assign.Target), p))
	then := n.sub(p, func() { n.emitExpr(set(use(t, p), set(assign.Target, n.expr(assign.Value), p), p)) })
	n.emit(&ir.If{Meta: assign.Meta, Test: continues(logicalOf(assign.Op), use(t, p)), Then: then})
	return use(t, p)
}

func logicalOf(o ir.AssignOp) ir.LogicalOp {
	switch o {
	case ir.AssignAnd:
		return ir.LogicalAnd
	case ir.AssignOr:
		return ir.LogicalOr
	case ir.AssignInit, ir.AssignSet, ir.AssignCompound, ir.AssignCoalesce:
	}
	return ir.LogicalCoalesce
}

func objectOps(lit *ir.ObjectLit) []operand {
	var ops []operand
	for i := range lit.Props {
		prop := &lit.Props[i]
		switch prop.Kind {
		case ir.PropInit, ir.PropGetter, ir.PropSetter:
			if _, ok := prop.Key.(*ir.Lit); !ok && prop.Key != nil {
				ops = append(ops, operand{slot: &prop.Key, wrap: wrapKey})
			}
			if _, ok := prop.Value.(*ir.Class); ok && prop.SetName {
				ops = append(ops, operand{slot: &prop.Value, wrap: wrapNamedClass, prop: prop})
			} else {
				ops = append(ops, operand{slot: &prop.Value})
			}
		case ir.PropSpread:
			ops = append(ops, operand{slot: &prop.Value, wrap: wrapCopy})
		case ir.PropProto:
			ops = append(ops, operand{slot: &prop.Value})
		}
	}
	return ops
}

// namedClass evaluates a class that takes its name from a property key, which is already stored, through an object
// literal of that one property. Reading the property back has no observable step.
func (n *normer) namedClass(prop *ir.Prop, class ir.Expr) ir.Expr {
	p := class.Pos()
	holder := n.store(&ir.ObjectLit{Meta: ir.Meta{P: p}, Props: []ir.Prop{{
		Kind: ir.PropInit, Key: copyExpr(prop.Key), Value: class, SetName: true, P: prop.P,
	}}})
	prop.SetName = false
	return n.store(&ir.Member{Meta: ir.Meta{P: p}, Obj: holder, Key: copyExpr(prop.Key)})
}

func elemOps(elems []ir.Expr) []operand {
	var ops []operand
	for i := range elems {
		switch node := elems[i].(type) {
		case nil:
		case *ir.Spread:
			ops = append(ops, operand{slot: &node.X, wrap: wrapSpread, spread: node, name: node.SourceName})
		default:
			ops = append(ops, operand{slot: &elems[i]})
		}
	}
	return ops
}

func argOps(args []ir.Expr) []operand {
	ops := make([]operand, 0, len(args))
	for i := range args {
		if sp, ok := args[i].(*ir.Spread); ok {
			ops = append(ops, operand{slot: &sp.X, wrap: wrapSpread, spread: sp, name: sp.SourceName})
			continue
		}
		ops = append(ops, operand{slot: &args[i]})
	}
	return ops
}

// class evaluates the heritage and the computed keys before the last that suspends. When such a part refers to the
// class scope, which the class enters before it, a block enters the scope instead and evaluates the whole class into a
// temporary.
func (n *normer) class(c *ir.Class) ir.Expr {
	var ops []operand
	if c.Heritage != nil {
		ops = append(ops, operand{slot: &c.Heritage, wrap: wrapHeritage, name: c.HeritageName})
	}
	for i := range c.Elems {
		element := &c.Elems[i]
		if element.Key == nil {
			continue
		}
		static := element.Static && element.Kind != ir.ClassFieldKey
		// A literal key is stored as it is, but the key "prototype" of a static method is checked in its place.
		if lit, ok := element.Key.(*ir.Lit); ok && (!static || lit.Str != keyPrototype) {
			continue
		}
		ops = append(ops, operand{slot: &element.Key, wrap: wrapKey, static: static})
	}
	last := -1
	for i, o := range ops {
		if n.suspends(*o.slot) {
			last = i
		}
	}
	if !slices.ContainsFunc(ops[:last+1], func(o operand) bool { return refersTo(*o.slot, c.Scope) }) {
		n.list(ops, false)
		return c
	}
	var result *ir.Ident
	block := n.sub(c.P, func() {
		n.list(ops, false)
		c.ScopeEntered = true
		result = n.store(c)
	})
	block.Scope = c.Scope
	n.emit(block)
	return result
}

const keyPrototype = "prototype"

// refersTo reports whether e refers to a local of the scope s, directly or through the captures of a function.
func refersTo(e ir.Expr, s *ir.Scope) bool {
	if s == nil {
		return false
	}
	inScope := func(r ir.Ref) bool { return r.Kind == ir.RefLocal && r.Local.Scope == s }
	found := false
	eachExpr(e, func(node ir.Expr) bool {
		switch node := node.(type) {
		case *ir.Ident:
			found = found || inScope(node.Ref)
		case *ir.PrivateMember:
			found = found || inScope(node.Name)
		case *ir.Closure:
			found = found || capturesFrom(node.Fn, inScope)
		case *ir.Class:
			found = found || capturesFrom(node.Ctor, inScope) || classCaptures(node, inScope)
		}
		return !found
	})
	return found
}

func capturesFrom(f *ir.Function, in func(ir.Ref) bool) bool {
	for _, c := range f.Captures {
		if in(c.From) {
			return true
		}
	}
	return false
}

func classCaptures(c *ir.Class, in func(ir.Ref) bool) bool {
	for _, el := range c.Elems {
		if el.Fn != nil && capturesFrom(el.Fn, in) || el.Private != nil && in(*el.Private) {
			return true
		}
	}
	for _, init := range []*ir.Function{c.InstanceInit, c.StaticInit} {
		if init != nil && capturesFrom(init, in) {
			return true
		}
	}
	return false
}

// When a substitution after the second suspends, template joins the TemplateMiddleList before it into one string at
// each of its steps, which the operation then takes as the substitution of an empty middle.
func (n *normer) template(call *ir.OpCall) {
	const second = 3 // The index of the second substitution, after the head, the first substitution and a middle.
	parts := call.Args
	last := len(parts) - 1
	for !n.suspends(parts[last]) {
		last--
	}
	if last <= second {
		n.list(n.opOps(call), false)
		return
	}
	p := call.P
	parts[1] = n.spill(n.expr(parts[1]))
	rest := n.temp(p)
	var joined ir.Expr = str("", p)
	for i := second; i < last; i += 2 {
		// Keeps a string past the longest one from throwing after the parts that follow it, as each step of the
		// Evaluation of TemplateMiddleList joins its substitution before the next is evaluated.
		n.emitExpr(set(use(rest, p), op(ir.OpSubstitutionTemplate, p, joined, parts[i-1], n.expr(parts[i])), p))
		joined = use(rest, p)
	}
	parts[last] = n.expr(parts[last])
	call.Args = append([]ir.Expr{parts[0], parts[1], str("", p), joined}, parts[last-1:]...)
}

func (n *normer) opOps(call *ir.OpCall) []operand {
	info := call.Op.Info()
	var ops []operand
	for i := range call.Args {
		kind := ir.ArgAny
		if i < len(info.Args) {
			kind = info.Args[i]
		}
		switch kind {
		case ir.ArgAny:
			ops = append(ops, operand{slot: &call.Args[i]})
		case ir.ArgRef:
			ops = append(ops, n.refOps(call.Args[i])...)
		case ir.ArgLitStr, ir.ArgLitNum, ir.ArgPrivate, ir.ArgInternal:
		}
	}
	return ops
}
