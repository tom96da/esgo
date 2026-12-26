// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package lower

import (
	"strings"

	"github.com/tom96da/esgo/internal/ir"
	"github.com/tom96da/esgo/internal/syntax"
	"github.com/tom96da/esgo/internal/value"
)

// named lowers the initializer of target, which an anonymous function or class takes the name of.
func (l *lowerer) named(x syntax.Expr, target syntax.Node) ir.Expr {
	if id, ok := target.(*syntax.Identifier); ok {
		return l.namedValue(x, id.Name)
	}
	return l.expr(x)
}

// namedValue is NamedEvaluation of node with name when node is an anonymous function definition, and Evaluation
// otherwise.
func (l *lowerer) namedValue(node syntax.Expr, name string) ir.Expr {
	if !syntax.IsAnonymousFunctionDefinition(node) {
		return l.expr(node)
	}
	switch f := syntax.Unparen(node).(type) {
	case *syntax.Function:
		return &ir.Closure{Meta: ir.Meta{P: pos(f)}, Fn: l.function(f, name)}
	case *syntax.Class:
		return l.class(f, name)
	}
	return l.expr(node)
}

//nolint:cyclop,funlen // one case per node type, and a switch in parts no longer shows that every type has one
func (l *lowerer) expr(node syntax.Expr) ir.Expr {
	p := pos(node)
	switch node := node.(type) {
	case *syntax.ThisExpr:
		return l.special(ir.LocalThis, p)
	case *syntax.Identifier:
		return l.ident(node)
	case *syntax.NullLit:
		return &ir.Lit{Meta: ir.Meta{P: p}, Kind: ir.LitNull}
	case *syntax.BooleanLit:
		return boolean(node.Value, p)
	case *syntax.NumericLit:
		return num(value.NumericValue(node.Raw), p)
	case *syntax.BigIntLit:
		return &ir.Lit{Meta: ir.Meta{P: p}, Kind: ir.LitBigInt, Str: bigIntText(node.Raw)}
	case *syntax.StringLit:
		return str(node.Value, p)
	case *syntax.ArrayLit:
		return &ir.ArrayLit{Meta: ir.Meta{P: p}, Elems: l.args(node.Elements)}
	case *syntax.ObjectLit:
		return l.objectLit(node)
	case *syntax.Function:
		return &ir.Closure{Meta: ir.Meta{P: p}, Fn: l.function(node, "")}
	case *syntax.Class:
		return l.class(node, "")
	case *syntax.RegExpLit:
		return op(ir.OpRegExpCreate, p, str(node.Pattern, p), str(node.Flags, p))
	case *syntax.TemplateLit:
		return l.template(node)
	case *syntax.ParenExpr:
		return l.expr(node.X)
	case *syntax.MemberExpr:
		return l.member(node, l.expr(node.Object))
	case *syntax.NewExpr:
		return &ir.New{
			Meta: ir.Meta{P: p}, Callee: l.expr(node.Callee), SourceName: sourceName(node.Callee), Args: l.args(node.Args),
		}
	case *syntax.CallExpr:
		return l.call(node)
	case *syntax.SuperProperty:
		return l.superMember(node)
	case *syntax.SuperCall:
		return l.superCall(node)
	case *syntax.OptionalExpr:
		return l.chain(node.X, nil, func(x ir.Expr) ir.Expr { return x })
	case *syntax.ImportCall:
		args := []ir.Expr{l.expr(node.Specifier)}
		if node.Options != nil {
			args = append(args, l.expr(node.Options))
		}
		return op(ir.OpImportCall, p, args...)
	case *syntax.TaggedTemplate:
		args := append([]ir.Expr{op(ir.OpGetTemplateObject, p, num(float64(l.templateSite(node.Template)), p))},
			l.args(node.Template.Substitutions)...)
		return l.callWith(node, node.Tag, args)
	case *syntax.NewTarget:
		return l.special(ir.LocalNewTarget, p)
	case *syntax.ImportMeta:
		return op(ir.OpImportMeta, p)
	case *syntax.UpdateExpr:
		if call, ok := syntax.Unparen(node.X).(*syntax.CallExpr); ok {
			return l.callTarget(call)
		}
		return &ir.Update{Meta: ir.Meta{P: p}, Inc: node.Inc, Prefix: node.Prefix, Target: l.target(node.X)}
	case *syntax.UnaryExpr:
		return l.unary(node)
	case *syntax.BinaryExpr:
		return &ir.Binary{
			Meta: ir.Meta{P: p}, Op: binaryOp(node.Op), L: l.expr(node.X), R: l.expr(node.Y), SourceName: sourceName(node.Y),
		}
	case *syntax.PrivateInExpr:
		in := op(ir.OpPrivateIn, p, l.privateName(node.Name), l.expr(node.X))
		in.SourceName = sourceName(node.X)
		return in
	case *syntax.LogicalExpr:
		return &ir.Logical{Meta: ir.Meta{P: p}, Op: logicalOp(node.Op), L: l.expr(node.X), R: l.expr(node.Y)}
	case *syntax.ConditionalExpr:
		return cond(l.expr(node.Test), l.expr(node.Then), l.expr(node.Else), p)
	case *syntax.AssignExpr:
		return l.assign(node)
	case *syntax.SequenceExpr:
		list := make([]ir.Expr, 0, len(node.List))
		for _, x := range node.List {
			list = append(list, l.expr(x))
		}
		return seq(p, list...)
	case *syntax.YieldExpr:
		y := &ir.Yield{Meta: ir.Meta{P: p}, Delegate: node.Delegate}
		if node.X != nil {
			y.X = l.expr(node.X)
			if node.Delegate {
				y.SourceName = sourceName(node.X)
			}
		}
		return y
	case *syntax.AwaitExpr:
		return await(l.expr(node.X), p)
	}
	//nolint:forbidigo // an unreachable state, as the parser makes no other expression
	panic("lower: an expression of an unknown kind")
}

// bigIntText returns the text of a BigInt literal without numeric separators and suffix, which is converted when
// the literal is first evaluated, where a long conversion can stop for interrupts.
func bigIntText(raw string) string {
	return strings.ReplaceAll(strings.TrimSuffix(raw, "n"), "_", "")
}

// args lowers an argument list or the elements of an array literal, which may hold spreads and holes.
func (l *lowerer) args(list []syntax.Expr) []ir.Expr {
	out := make([]ir.Expr, 0, len(list))
	for _, e := range list {
		switch e := e.(type) {
		case nil:
			out = append(out, nil)
		case *syntax.SpreadElement:
			out = append(out, &ir.Spread{Meta: ir.Meta{P: pos(e)}, X: l.expr(e.X), SourceName: sourceName(e.X)})
		default:
			out = append(out, l.expr(e))
		}
	}
	return out
}

func (l *lowerer) objectLit(o *syntax.ObjectLit) ir.Expr {
	lit := &ir.ObjectLit{Meta: ir.Meta{P: pos(o)}}
	for _, prop := range o.Properties {
		propPos := pos(prop)
		switch prop.Kind {
		case syntax.PropertyInit:
			key, name := l.propKey(prop.Key, prop.Computed)
			p := ir.Prop{Kind: ir.PropInit, Key: key, P: propPos}
			if keyComputed(prop.Key, prop.Computed) && syntax.IsAnonymousFunctionDefinition(prop.Value) {
				p.Value, p.SetName = l.expr(prop.Value), true
			} else {
				p.Value = l.namedValue(prop.Value, name)
			}
			lit.Props = append(lit.Props, p)
		case syntax.PropertyShorthand:
			id, _ := prop.Value.(*syntax.Identifier)
			lit.Props = append(lit.Props, ir.Prop{
				Kind: ir.PropInit, Key: str(id.Name, propPos), Value: l.ident(id), P: propPos,
			})
		case syntax.PropertyMethod, syntax.PropertyGetter, syntax.PropertySetter:
			lit.Props = append(lit.Props, l.method(prop))
		case syntax.PropertySpread:
			lit.Props = append(lit.Props, ir.Prop{Kind: ir.PropSpread, Value: l.expr(prop.Value), P: propPos})
		case syntax.PropertyProto:
			lit.Props = append(lit.Props, ir.Prop{Kind: ir.PropProto, Value: l.expr(prop.Value), P: propPos})
		}
	}
	return lit
}

func (l *lowerer) method(prop *syntax.PropertyDefinition) ir.Prop {
	node, _ := prop.Value.(*syntax.Function)
	key, name := l.propKey(prop.Key, prop.Computed)
	kind := ir.PropInit
	switch prop.Kind {
	case syntax.PropertyGetter:
		kind = ir.PropGetter
	case syntax.PropertySetter:
		kind = ir.PropSetter
	case syntax.PropertyInit, syntax.PropertyProto, syntax.PropertyShorthand, syntax.PropertyMethod,
		syntax.PropertySpread:
	}
	function := l.function(node, methodPrefix(node.Kind)+name)
	return ir.Prop{Kind: kind, Key: key, Value: &ir.Closure{Meta: ir.Meta{P: pos(node)}, Fn: function}, P: pos(prop)}
}

// propKey lowers the key of a property or a class element, and returns its name when it is static.
func (l *lowerer) propKey(key syntax.Node, computed bool) (ir.Expr, string) {
	if keyComputed(key, computed) {
		return l.expr(asExpr(key)), ""
	}
	name := staticKey(key)
	return str(name, pos(key)), name
}

// staticKey returns the property key of a key that is not computed as a string, which is its PropName with numeric
// literals converted by ToString. A BigInt literal with a base prefix has no static key.
func staticKey(key syntax.Node) string {
	switch k := key.(type) {
	case *syntax.PrivateIdentifier:
		return k.Name
	case *syntax.NumericLit:
		return string(value.AppendNumber(nil, value.NumericValue(k.Raw)))
	case *syntax.BigIntLit:
		return bigIntText(k.Raw) // Decimal digits are already the name, as a decimal BigInt literal has no leading 0.
	}
	name, _ := syntax.PropName(key)
	return name
}

// propertyName returns the name of a property key that the source writes statically, and empty for a computed key
// that is not a literal.
func propertyName(key syntax.Node, computed bool) string {
	if computed {
		switch key.(type) {
		case *syntax.StringLit, *syntax.NumericLit:
		default:
			return ""
		}
	}
	return staticKey(key)
}

// keyComputed reports whether a key lowers as a computed one. A BigInt literal with a base prefix does, so that the
// running agent converts it to its decimal name, which a long one takes long for and only the agent can stop. The
// name and the order of evaluation stay those of a static key, as the conversion has no effect.
func keyComputed(key syntax.Node, computed bool) bool {
	if b, ok := key.(*syntax.BigIntLit); ok {
		return computed || bigIntRadixPrefixed(b.Raw)
	}
	return computed
}

// bigIntRadixPrefixed reports whether a BigInt literal has a base prefix, 0x, 0o or 0b, as only a decimal literal
// starts with 0 and ends there.
func bigIntRadixPrefixed(raw string) bool { return len(raw) > len("0n") && raw[0] == '0' }

func methodPrefix(k syntax.FuncKind) string {
	switch k {
	case syntax.FuncGetter:
		return "get "
	case syntax.FuncSetter:
		return "set "
	case syntax.FuncNormal, syntax.FuncArrow, syntax.FuncMethod, syntax.FuncClassCtor, syntax.FuncDerivedCtor,
		syntax.FuncFieldInit, syntax.FuncStaticBlock:
	}
	return ""
}

// template lowers a template literal to the concatenation of its strings and the ToString of its substitutions.
func (l *lowerer) template(t *syntax.TemplateLit) ir.Expr {
	head, tail := t.Elements[0], t.Elements[len(t.Elements)-1]
	if len(t.Substitutions) == 0 {
		return str(head.Cooked, pos(head))
	}
	parts := make([]ir.Expr, 0, len(t.Elements)+len(t.Substitutions))
	for i, sub := range t.Substitutions {
		element := t.Elements[i]
		parts = append(parts, str(element.Cooked, pos(element)), op(ir.OpToString, pos(sub), l.expr(sub)))
	}
	if len(parts) == 2 && head.Cooked == "" && tail.Cooked == "" {
		return parts[1]
	}
	parts = append(parts, str(tail.Cooked, pos(tail)))
	return op(ir.OpSubstitutionTemplate, pos(t), parts...) // Avoids an expression as deep as the template has parts.
}

// templateSite adds the site of a tagged template to the unit and returns its index.
func (l *lowerer) templateSite(t *syntax.TemplateLit) int {
	site := &ir.Template{}
	for _, el := range t.Elements {
		site.Raw = append(site.Raw, el.Raw)
		if el.CookedValid {
			cooked := el.Cooked
			site.Cooked = append(site.Cooked, &cooked)
		} else {
			site.Cooked = append(site.Cooked, nil)
		}
	}
	l.templates = append(l.templates, site)
	return len(l.templates) - 1
}

// target lowers a simple assignment target as a reference.
func (l *lowerer) target(n syntax.Node) ir.Expr {
	switch t := n.(type) {
	case *syntax.Identifier:
		return l.ident(t)
	case *syntax.ParenExpr:
		return l.target(t.X)
	case *syntax.MemberExpr:
		return l.member(t, l.expr(t.Object))
	case *syntax.SuperProperty:
		return l.superMember(t)
	}
	//nolint:forbidigo // an unreachable state, as the parser allows no other simple assignment target
	panic("lower: an assignment target of an unknown kind")
}

// callTarget lowers an assignment to a call, which non-strict code may write and which throws a ReferenceError after
// the call (B.3.9).
func (l *lowerer) callTarget(call *syntax.CallExpr) ir.Expr {
	p := pos(call)
	return seq(p, l.call(call), throwError("ReferenceError", "a call is not a valid assignment target", p))
}

func (l *lowerer) unary(e *syntax.UnaryExpr) ir.Expr {
	p := pos(e)
	x := syntax.Unparen(e.X)
	if chain, ok := x.(*syntax.OptionalExpr); ok && e.Op == syntax.UnaryDelete {
		return l.chain(chain.X, boolean, func(ref ir.Expr) ir.Expr {
			return &ir.Unary{Meta: ir.Meta{P: p}, Op: ir.UnaryDelete, X: ref}
		})
	}
	return &ir.Unary{Meta: ir.Meta{P: p}, Op: unaryOp(e.Op), X: l.expr(x)}
}

// unaryOp names each operator of the syntax tree by its operator of the IR.
func unaryOp(op syntax.UnaryOp) ir.UnaryOp {
	switch op {
	case syntax.UnaryDelete:
		return ir.UnaryDelete
	case syntax.UnaryVoid:
		return ir.UnaryVoid
	case syntax.UnaryTypeof:
		return ir.UnaryTypeof
	case syntax.UnaryPlus:
		return ir.UnaryPlus
	case syntax.UnaryMinus:
		return ir.UnaryMinus
	case syntax.UnaryBitNot:
		return ir.UnaryBitNot
	case syntax.UnaryNot:
	}
	return ir.UnaryNot
}

// binaryOp names each operator of the syntax tree by its operator of the IR.
//
//nolint:cyclop,funlen // one case per operator, which exhaustive checks against the syntax tree's list
func binaryOp(op syntax.BinaryOp) ir.BinaryOp {
	switch op {
	case syntax.BinaryExp:
		return ir.BinaryExp
	case syntax.BinaryMul:
		return ir.BinaryMul
	case syntax.BinaryDiv:
		return ir.BinaryDiv
	case syntax.BinaryRemainder:
		return ir.BinaryRemainder
	case syntax.BinaryAdd:
		return ir.BinaryAdd
	case syntax.BinarySub:
		return ir.BinarySub
	case syntax.BinaryShl:
		return ir.BinaryShl
	case syntax.BinaryShr:
		return ir.BinaryShr
	case syntax.BinaryUShr:
		return ir.BinaryUShr
	case syntax.BinaryLt:
		return ir.BinaryLt
	case syntax.BinaryGt:
		return ir.BinaryGt
	case syntax.BinaryLe:
		return ir.BinaryLe
	case syntax.BinaryGe:
		return ir.BinaryGe
	case syntax.BinaryInstanceof:
		return ir.BinaryInstanceof
	case syntax.BinaryIn:
		return ir.BinaryIn
	case syntax.BinaryEq:
		return ir.BinaryEq
	case syntax.BinaryNe:
		return ir.BinaryNe
	case syntax.BinaryStrictEq:
		return ir.BinaryStrictEq
	case syntax.BinaryStrictNe:
		return ir.BinaryStrictNe
	case syntax.BinaryBitAnd:
		return ir.BinaryBitAnd
	case syntax.BinaryBitXor:
		return ir.BinaryBitXor
	case syntax.BinaryBitOr:
	}
	return ir.BinaryBitOr
}

func (l *lowerer) privateName(name *syntax.PrivateIdentifier) *ir.Ident {
	b := l.info.Private[name]
	return &ir.Ident{Meta: ir.Meta{P: pos(name)}, Ref: l.bindingRef(b, b.Name, false)}
}

// logicalOp names each operator of the syntax tree by its operator of the IR.
func logicalOp(op syntax.LogicalOp) ir.LogicalOp {
	switch op {
	case syntax.LogicalAnd:
		return ir.LogicalAnd
	case syntax.LogicalOr:
		return ir.LogicalOr
	case syntax.LogicalCoalesce:
	}
	return ir.LogicalCoalesce
}

func (l *lowerer) assign(node *syntax.AssignExpr) ir.Expr {
	p := pos(node)
	switch t := node.Target.(type) {
	case *syntax.ObjectPattern, *syntax.ArrayPattern:
		return l.assignPattern(t, l.expr(node.Value), sourceName(node.Value), p)
	}
	if call, ok := syntax.Unparen(asExpr(node.Target)).(*syntax.CallExpr); ok {
		return l.callTarget(call)
	}
	target := l.target(node.Target)
	assignment := &ir.Assign{Meta: ir.Meta{P: p}, Target: target}
	switch node.Op {
	case syntax.AssignCompound:
		assignment.Op, assignment.Bin, assignment.Value = ir.AssignCompound, binaryOp(node.Binary), l.expr(node.Value)
		return assignment
	case syntax.AssignAnd:
		assignment.Op = ir.AssignAnd
	case syntax.AssignOr:
		assignment.Op = ir.AssignOr
	case syntax.AssignCoalesce:
		assignment.Op = ir.AssignCoalesce
	case syntax.AssignSet:
		assignment.Op = ir.AssignSet
	}
	assignment.Value = l.named(node.Value, node.Target)
	return assignment
}

// assignPattern lowers a destructuring assignment used as a value, which the value of the right side is.
func (l *lowerer) assignPattern(pattern syntax.Node, right ir.Expr, name string, p ir.Pos) ir.Expr {
	v := l.temp("%v", p)
	list := []ir.Stmt{exprStmt(set(l.use(v, p), right, p))}
	l.bindPattern(pattern, l.use(v, p), name, bindAssign, &list)
	return &ir.StmtExpr{Meta: ir.Meta{P: p}, Body: block(p, nil, list...), Result: l.use(v, p)}
}

// sourceName returns the name that messages give the value of e. That is the name of an identifier, or the static
// key of a property access, through parentheses and optional chains, and empty for any other expression.
func sourceName(e syntax.Node) string {
	switch x := e.(type) {
	case *syntax.Identifier:
		return x.Name
	case *syntax.ParenExpr:
		return sourceName(x.X)
	case *syntax.MemberExpr:
		return propertyName(x.Property, x.Computed)
	case *syntax.SuperProperty:
		return propertyName(x.Property, x.Computed)
	case *syntax.OptionalExpr:
		return sourceName(x.X)
	}
	return ""
}
