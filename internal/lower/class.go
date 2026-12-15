// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package lower

import (
	"github.com/tom96da/esgo/internal/ir"
	"github.com/tom96da/esgo/internal/scope"
	"github.com/tom96da/esgo/internal/syntax"
)

// field is a field definition or a static block, which a class initializer runs.
type field struct {
	el      *syntax.ClassElement
	key     ir.Expr   // A static key, nil when computed or private.
	keyTemp *ir.Local // The temporary of a computed key.
	private *scope.Binding
	name    string // The name that an anonymous function initializer takes from a static key.
}

// class lowers ClassDefinitionEvaluation, where name is the class's own name or the one NamedEvaluation gives.
func (l *lowerer) class(c *syntax.Class, name string) *ir.Class {
	if c.Name != nil {
		name = c.Name.Name
	}
	classScope := l.info.Scopes[c]
	class := &ir.Class{Meta: ir.Meta{P: pos(c)}, Name: name, Scope: &ir.Scope{}}
	for _, b := range classScope.Decls {
		local := l.declare(class.Scope, b)
		if b.Kind == scope.BindClassInner {
			class.Inner = local
		}
	}
	if c.Heritage != nil {
		class.Heritage, class.HeritageName = l.expr(c.Heritage), sourceName(c.Heritage)
	}
	class.Ctor = l.constructor(c, name)
	var instance, static []*field
	for _, elem := range c.Elements {
		switch elem.Kind {
		case syntax.ElementMethod, syntax.ElementGetter, syntax.ElementSetter:
			class.Elems = append(class.Elems, l.classMethod(elem, classScope))
		case syntax.ElementField:
			f := l.classField(elem, classScope, class)
			if elem.Static {
				static = append(static, f)
			} else {
				instance = append(instance, f)
			}
		case syntax.ElementStaticBlock:
			static = append(static, &field{el: elem})
		case syntax.ElementConstructor:
		}
	}
	if len(instance) > 0 {
		class.InstanceInit = l.classInit(c, instance)
	}
	if len(static) > 0 {
		class.StaticInit = l.classInit(c, static)
	}
	return class
}

// constructor lowers the constructor of the class, or makes the default one, whose source text is the class's.
func (l *lowerer) constructor(c *syntax.Class, name string) *ir.Function {
	kind := ir.FuncClassCtor
	if c.Heritage != nil {
		kind = ir.FuncDerivedCtor
	}
	ctor := l.newFunc(kind, name, c.Span)
	if c.Constructor != nil {
		l.functionBody(ctor, c.Constructor.Value)
	} else {
		ctor.DefaultCtor = true
	}
	ctor.Strict = true
	if kind == ir.FuncDerivedCtor {
		specialLocal(ctor, ir.LocalThis)
		specialLocal(ctor, ir.LocalSelf)
		specialLocal(ctor, ir.LocalNewTarget)
	}
	return ctor
}

func (l *lowerer) classMethod(element *syntax.ClassElement, classScope *scope.Scope) ir.ClassElem {
	kind := ir.ClassMethod
	switch element.Kind {
	case syntax.ElementGetter:
		kind = ir.ClassGetter
	case syntax.ElementSetter:
		kind = ir.ClassSetter
	case syntax.ElementMethod, syntax.ElementField, syntax.ElementStaticBlock, syntax.ElementConstructor:
	}
	elem := ir.ClassElem{Kind: kind, Static: element.Static, P: pos(element)}
	var name string
	if private, ok := element.Key.(*syntax.PrivateIdentifier); ok {
		r := l.bindingRef(classScope.Names[private.Name], private.Name, false)
		elem.Private, name = &r, private.Name
	} else {
		elem.Key, name = l.propKey(element.Key, element.Computed)
	}
	elem.Fn = l.function(element.Value, methodPrefix(element.Value.Kind)+name)
	return elem
}

// classField records a field for its initializer, and adds the element that evaluates a computed key.
func (l *lowerer) classField(elem *syntax.ClassElement, classScope *scope.Scope, class *ir.Class) *field {
	info := &field{el: elem}
	ep := pos(elem)
	switch {
	case keyComputed(elem.Key, elem.Computed):
		info.keyTemp = l.fn.f.NewLocal(class.Scope, "%key", ir.LocalTemp, ep)
		r := ir.RefTo(l.fn.f, info.keyTemp)
		class.Elems = append(class.Elems, ir.ClassElem{
			Kind: ir.ClassFieldKey, Static: elem.Static, Key: l.expr(asExpr(elem.Key)), KeyTemp: &r, P: ep,
		})
	default:
		if private, ok := elem.Key.(*syntax.PrivateIdentifier); ok {
			info.private, info.name = classScope.Names[private.Name], private.Name
		} else {
			info.key, info.name = l.propKey(elem.Key, false)
		}
	}
	return info
}

// classInit makes the initializer that defines the fields and runs the static blocks of fields in order, with the
// object as this.
func (l *lowerer) classInit(c *syntax.Class, fields []*field) *ir.Function {
	function := l.newFunc(ir.FuncClassInit, "", c.Span)
	function.Strict = true
	ctx := l.enter(function)
	defer l.leave()
	ctx.temps = function.Body.Scope
	this := specialLocal(function, ir.LocalThis)
	for _, fieldDef := range fields {
		elemPos := pos(fieldDef.el)
		if fieldDef.el.Kind == syntax.ElementStaticBlock {
			function.Body.List = append(function.Body.List, l.staticBlock(fieldDef.el.Value))
			continue
		}
		ctx.inFieldInit = true
		value := l.fieldValue(fieldDef)
		ctx.inFieldInit = false
		var define *ir.OpCall
		switch {
		case fieldDef.private != nil:
			name := &ir.Ident{Meta: ir.Meta{P: elemPos}, Ref: l.bindingRef(fieldDef.private, fieldDef.private.Name, false)}
			define = op(ir.OpPrivateFieldAdd, elemPos, l.use(this, elemPos), name, value)
		case fieldDef.keyTemp != nil:
			define = op(ir.OpDefineField, elemPos, l.use(this, elemPos), l.use(fieldDef.keyTemp, elemPos), value)
		default:
			define = op(ir.OpDefineField, elemPos, l.use(this, elemPos), fieldDef.key, value)
		}
		function.Body.List = append(function.Body.List, exprStmt(define))
	}
	return function
}

// fieldValue lowers the initializer of a field, or undefined without one.
func (l *lowerer) fieldValue(fieldDef *field) ir.Expr {
	p := pos(fieldDef.el)
	if fieldDef.el.Value == nil {
		return undefined(p)
	}
	init := fieldDef.el.Value.ExprBody
	switch {
	case fieldDef.keyTemp == nil || !syntax.IsAnonymousFunctionDefinition(init):
		return l.namedValue(init, fieldDef.name)
	case isClassExpr(init):
		// The static elements of the class see its name, so it is named while it is defined, through an object
		// literal of the one property, which reading back has no observable step.
		holder := &ir.ObjectLit{Meta: ir.Meta{P: p}, Props: []ir.Prop{{
			Kind: ir.PropInit, Key: l.use(fieldDef.keyTemp, p), Value: l.expr(init), SetName: true, P: p,
		}}}
		return &ir.Member{Meta: ir.Meta{P: p}, Obj: holder, Key: l.use(fieldDef.keyTemp, p)}
	}
	return op(ir.OpSetFunctionName, p, l.expr(init), l.use(fieldDef.keyTemp, p))
}

func isClassExpr(e syntax.Expr) bool {
	_, ok := syntax.Unparen(e).(*syntax.Class)
	return ok
}

// classInitArguments returns the arguments object of the class initializer, which a direct eval in a static block
// reads as the arguments object of the block. The initializer is called with no arguments, as a static block is.
func (l *lowerer) classInitArguments() *ir.Local {
	f := l.fn.f
	if f.Arguments == nil {
		f.Arguments = f.NewLocal(f.ParamScope, "arguments", ir.LocalArguments, f.P)
		f.Arguments.Boxed = true
	}
	return f.Arguments
}

// staticBlock lowers a static block as a block of the static initializer, with its declarations in its scope.
func (l *lowerer) staticBlock(node *syntax.Function) ir.Stmt {
	blockFn := l.info.Functions[node]
	s := &ir.Scope{}
	for _, b := range blockFn.ParamScope.Decls {
		switch {
		case b.Kind != scope.BindArguments:
			l.declare(s, b)
		case blockFn.ArgsUsed:
			l.locals[b] = l.classInitArguments()
		}
	}
	for _, decl := range blockFn.VarScope.Funcs {
		local := l.locals[blockFn.VarScope.Names[decl.Name.Name]]
		s.Funcs = append(s.Funcs, ir.FuncInit{Target: ir.RefTo(l.fn.f, local), Fn: l.function(decl, "")})
	}
	return block(pos(node), s, l.stmtList(node.Body)...)
}
