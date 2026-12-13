// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package scope

import "github.com/tom96da/esgo/internal/syntax"

func (a *analyzer) exprs(list []syntax.Expr) {
	for _, e := range list {
		a.expr(e)
	}
}

func (a *analyzer) expr(expr syntax.Expr) {
	switch expr := expr.(type) {
	case nil:
	case *syntax.Identifier:
		a.resolve(expr)
	case *syntax.TemplateLit:
		a.exprs(expr.Substitutions)
	case *syntax.ArrayLit:
		a.exprs(expr.Elements)
	case *syntax.ObjectLit:
		for _, p := range expr.Properties {
			a.propertyKey(p.Key, p.Computed)
			a.expr(p.Value)
		}
	case *syntax.UnaryExpr:
		a.expr(expr.X)
	case *syntax.UpdateExpr:
		a.assignTarget(expr.X)
	case *syntax.BinaryExpr:
		a.expr(expr.X)
		a.expr(expr.Y)
	case *syntax.LogicalExpr:
		a.expr(expr.X)
		a.expr(expr.Y)
	case *syntax.PrivateInExpr:
		a.resolvePrivate(expr.Name)
		a.expr(expr.X)
	case *syntax.AssignExpr:
		a.assignTarget(expr.Target)
		a.expr(expr.Value)
	case *syntax.ConditionalExpr:
		a.expr(expr.Test)
		a.expr(expr.Then)
		a.expr(expr.Else)
	default:
		a.otherExpr(expr)
	}
}

func (a *analyzer) otherExpr(expr syntax.Expr) {
	switch expr := expr.(type) {
	case *syntax.SequenceExpr:
		a.exprs(expr.List)
	case *syntax.SpreadElement:
		a.expr(expr.X)
	case *syntax.YieldExpr:
		a.expr(expr.X)
	case *syntax.AwaitExpr:
		a.expr(expr.X)
	case *syntax.ParenExpr:
		a.expr(expr.X)
	case *syntax.Function:
		a.function(expr)
	case *syntax.Class:
		a.class(expr)
	default:
		a.accessExpr(expr)
	}
}

// accessExpr analyzes calls, member accesses and the like.
func (a *analyzer) accessExpr(expr syntax.Expr) {
	switch expr := expr.(type) {
	case *syntax.CallExpr:
		if _, ok := syntax.DirectEvalCallee(expr); ok {
			a.directEval(expr)
		}
		a.expr(expr.Callee)
		a.exprs(expr.Args)
	case *syntax.SuperCall:
		a.exprs(expr.Args)
	case *syntax.NewExpr:
		a.expr(expr.Callee)
		a.exprs(expr.Args)
	case *syntax.MemberExpr:
		a.member(expr)
	case *syntax.SuperProperty:
		a.propertyKey(expr.Property, expr.Computed)
	case *syntax.OptionalExpr:
		a.expr(expr.X)
	case *syntax.ImportCall:
		a.expr(expr.Specifier)
		a.expr(expr.Options)
	case *syntax.TaggedTemplate:
		a.expr(expr.Tag)
		a.exprs(expr.Template.Substitutions)
	}
}

func (a *analyzer) member(e *syntax.MemberExpr) {
	a.expr(e.Object)
	if private, ok := e.Property.(*syntax.PrivateIdentifier); ok {
		a.resolvePrivate(private)
		return
	}
	a.propertyKey(e.Property, e.Computed)
}

// propertyKey analyzes a computed key, which is an expression.
func (a *analyzer) propertyKey(key syntax.Node, computed bool) {
	if x, ok := key.(syntax.Expr); ok && computed {
		a.expr(x)
	}
}

// bindingPattern analyzes a binding pattern. A var name resolves as a reference does, and another binding name to
// the binding that it declares. Defaults and computed keys are expressions.
func (a *analyzer) bindingPattern(pattern syntax.Node, kind BindingKind) {
	switch p := pattern.(type) {
	case *syntax.Identifier:
		if kind == BindVar {
			a.resolve(p)
			return
		}
		a.info.References[p] = &Reference{Binding: a.lookup(a.cur, p.Name), Function: a.fn, Decl: true}
	case *syntax.AssignPattern:
		a.bindingPattern(p.Target, kind)
		a.expr(p.Default)
	case *syntax.ObjectPattern:
		for _, prop := range p.Properties {
			a.propertyKey(prop.Key, prop.Computed)
			a.bindingPattern(prop.Value, kind)
		}
		if p.Rest != nil {
			a.bindingPattern(p.Rest, kind)
		}
	case *syntax.ArrayPattern:
		for _, e := range p.Elements {
			if e != nil {
				a.bindingPattern(e, kind)
			}
		}
		if p.Rest != nil {
			a.bindingPattern(p.Rest, kind)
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
func (a *analyzer) assignTarget(target syntax.Node) {
	switch t := target.(type) {
	case *syntax.Identifier:
		a.resolve(t)
	case *syntax.ParenExpr:
		a.assignTarget(t.X)
	case *syntax.AssignPattern:
		a.assignTarget(t.Target)
		a.expr(t.Default)
	case *syntax.ObjectPattern:
		for _, prop := range t.Properties {
			a.propertyKey(prop.Key, prop.Computed)
			a.assignTarget(prop.Value)
		}
		if t.Rest != nil {
			a.assignTarget(t.Rest)
		}
	case *syntax.ArrayPattern:
		for _, e := range t.Elements {
			if e != nil {
				a.assignTarget(e)
			}
		}
		if t.Rest != nil {
			a.assignTarget(t.Rest)
		}
	case syntax.Expr:
		a.expr(t)
	}
}

// directEval records a direct eval candidate. Everything visible at the call may be reached by the eval code, and
// so may the arguments object of the closest function that is not an arrow.
func (a *analyzer) directEval(c *syntax.CallExpr) {
	a.info.DirectEvals[c] = a.cur
	a.fn.DirectEval = true
	for f := a.fn; f != nil; f = f.Parent {
		if !f.Arrow {
			if f.Arguments != nil {
				f.ArgsUsed = true
			}
			return
		}
	}
}
