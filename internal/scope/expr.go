// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package scope

import "github.com/tom96da/esgo/internal/syntax"

func (an *analyzer) exprs(list []syntax.Expr) {
	for _, e := range list {
		an.expr(e)
	}
}

func (an *analyzer) expr(expr syntax.Expr) {
	switch expr := expr.(type) {
	case nil:
	case *syntax.Identifier:
		an.resolve(expr)
	case *syntax.TemplateLit:
		an.exprs(expr.Substitutions)
	case *syntax.ArrayLit:
		an.exprs(expr.Elements)
	case *syntax.ObjectLit:
		for _, p := range expr.Properties {
			an.propertyKey(p.Key, p.Computed)
			an.expr(p.Value)
		}
	case *syntax.UnaryExpr:
		an.expr(expr.X)
	case *syntax.UpdateExpr:
		an.assignTarget(expr.X)
	case *syntax.BinaryExpr:
		an.expr(expr.X)
		an.expr(expr.Y)
	case *syntax.LogicalExpr:
		an.expr(expr.X)
		an.expr(expr.Y)
	case *syntax.PrivateInExpr:
		an.resolvePrivate(expr.Name)
		an.expr(expr.X)
	case *syntax.AssignExpr:
		an.assignTarget(expr.Target)
		an.expr(expr.Value)
	case *syntax.ConditionalExpr:
		an.expr(expr.Test)
		an.expr(expr.Then)
		an.expr(expr.Else)
	default:
		an.otherExpr(expr)
	}
}

func (an *analyzer) otherExpr(expr syntax.Expr) {
	switch expr := expr.(type) {
	case *syntax.SequenceExpr:
		an.exprs(expr.List)
	case *syntax.SpreadElement:
		an.expr(expr.X)
	case *syntax.YieldExpr:
		an.expr(expr.X)
	case *syntax.AwaitExpr:
		an.expr(expr.X)
	case *syntax.ParenExpr:
		an.expr(expr.X)
	case *syntax.Function:
		an.function(expr)
	case *syntax.Class:
		an.class(expr)
	default:
		an.accessExpr(expr)
	}
}

// accessExpr analyzes calls, member accesses and the like.
func (an *analyzer) accessExpr(expr syntax.Expr) {
	switch expr := expr.(type) {
	case *syntax.CallExpr:
		if _, ok := syntax.DirectEvalCallee(expr); ok {
			an.directEval(expr)
		}
		an.expr(expr.Callee)
		an.exprs(expr.Args)
	case *syntax.SuperCall:
		an.exprs(expr.Args)
	case *syntax.NewExpr:
		an.expr(expr.Callee)
		an.exprs(expr.Args)
	case *syntax.MemberExpr:
		an.member(expr)
	case *syntax.SuperProperty:
		an.propertyKey(expr.Property, expr.Computed)
	case *syntax.OptionalExpr:
		an.expr(expr.X)
	case *syntax.ImportCall:
		an.expr(expr.Specifier)
		an.expr(expr.Options)
	case *syntax.TaggedTemplate:
		an.expr(expr.Tag)
		an.exprs(expr.Template.Substitutions)
	}
}

func (an *analyzer) member(e *syntax.MemberExpr) {
	an.expr(e.Object)
	if private, ok := e.Property.(*syntax.PrivateIdentifier); ok {
		an.resolvePrivate(private)
		return
	}
	an.propertyKey(e.Property, e.Computed)
}

// propertyKey analyzes a computed key, which is an expression.
func (an *analyzer) propertyKey(key syntax.Node, computed bool) {
	if x, ok := key.(syntax.Expr); ok && computed {
		an.expr(x)
	}
}

// bindingPattern analyzes a binding pattern. A var name resolves as a reference does, and another binding name to
// the binding that it declares. Defaults and computed keys are expressions.
func (an *analyzer) bindingPattern(pattern syntax.Node, kind BindingKind) {
	switch p := pattern.(type) {
	case *syntax.Identifier:
		if kind == BindVar {
			an.resolve(p)
			return
		}
		an.info.References[p] = &Reference{Binding: an.lookup(an.cur, p.Name), Function: an.fn, Decl: true}
	case *syntax.AssignPattern:
		an.bindingPattern(p.Target, kind)
		an.expr(p.Initializer)
	case *syntax.ObjectPattern:
		for _, prop := range p.Properties {
			an.propertyKey(prop.Key, prop.Computed)
			an.bindingPattern(prop.Value, kind)
		}
		if p.Rest != nil {
			an.bindingPattern(p.Rest, kind)
		}
	case *syntax.ArrayPattern:
		for _, e := range p.Elements {
			if e != nil {
				an.bindingPattern(e, kind)
			}
		}
		if p.Rest != nil {
			an.bindingPattern(p.Rest, kind)
		}
	}
}

// lookup returns the binding of name in the innermost scope from s that declares it.
func (*analyzer) lookup(s *Scope, name string) *Binding {
	for ; s != nil; s = s.Parent {
		if b := s.Names[name]; b != nil {
			return b
		}
	}
	return nil
}

// assignTarget analyzes an assignment pattern or a simple assignment target.
func (an *analyzer) assignTarget(target syntax.Node) {
	switch t := target.(type) {
	case *syntax.Identifier:
		an.resolve(t)
	case *syntax.ParenExpr:
		an.assignTarget(t.X)
	case *syntax.AssignPattern:
		an.assignTarget(t.Target)
		an.expr(t.Initializer)
	case *syntax.ObjectPattern:
		for _, prop := range t.Properties {
			an.propertyKey(prop.Key, prop.Computed)
			an.assignTarget(prop.Value)
		}
		if t.Rest != nil {
			an.assignTarget(t.Rest)
		}
	case *syntax.ArrayPattern:
		for _, e := range t.Elements {
			if e != nil {
				an.assignTarget(e)
			}
		}
		if t.Rest != nil {
			an.assignTarget(t.Rest)
		}
	case syntax.Expr:
		an.expr(t)
	}
}

// directEval records a direct eval candidate. Everything visible at the call may be reached by the eval code, and
// so may the arguments object of the closest function that is not an arrow.
func (an *analyzer) directEval(c *syntax.CallExpr) {
	an.info.DirectEvals[c] = an.cur
	an.fn.HasDirectEval = true
	for f := an.fn; f != nil; f = f.Parent {
		if !f.Arrow {
			if f.Arguments != nil {
				f.ArgumentsUsed = true
			}
			return
		}
	}
}
