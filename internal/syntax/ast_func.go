// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package syntax

// A pattern of a declaration, a parameter or a catch clause binds, and a pattern of an assignment or of a for-in or
// for-of head without a declaration assigns, where a member expression may also appear.

// PatternProperty is key: target, or a shorthand name, of an object pattern.
type PatternProperty struct {
	Span

	Key       Node // An IdentifierName, StringLit, NumericLit or BigIntLit, or an Expr when Computed.
	Computed  bool
	Value     Node // The target, which may be an AssignPattern.
	Shorthand bool
}

// ObjectPattern is an ObjectBindingPattern or an ObjectAssignmentPattern.
type ObjectPattern struct {
	Span

	Properties []*PatternProperty
	Rest       Node // May be nil.
}

// ArrayPattern is an ArrayBindingPattern or an ArrayAssignmentPattern, whose elements are nil for an elision.
type ArrayPattern struct {
	Span

	Elements []Node
	Rest     Node // May be nil.
}

// AssignPattern is a target with an initializer, which applies when the value is undefined.
type AssignPattern struct {
	Span

	Target      Node
	Initializer Expr
}

type FuncKind uint8

const (
	FuncNormal      FuncKind = iota // A function declaration or expression.
	FuncArrow                       // An arrow function.
	FuncMethod                      // A method of an object literal or a class.
	FuncGetter                      // A get accessor.
	FuncSetter                      // A set accessor.
	FuncClassCtor                   // The constructor that a base class declares.
	FuncDerivedCtor                 // The constructor that a class with a heritage declares.
	FuncFieldInit                   // The initializer of a class field, whose ExprBody is the initializer.
	FuncStaticBlock                 // A static block of a class.
)

// Function is every function-like construct, such as a declaration, an expression, an arrow, a method, an accessor,
// a constructor, a field initializer or a static block.
type Function struct {
	Span

	Kind        FuncKind
	Async       bool
	Generator   bool
	Declaration bool        // A declaration, which also stands as the body of an if or a label in non-strict code.
	Name        *Identifier // The binding identifier of a declaration or a named function expression.
	Params      []Node      // Binding identifiers or patterns, with or without an initializer.
	Rest        Node        // The binding identifier or pattern of the rest parameter, and nil without one.
	ParamsEnd   Pos         // The end of the closing parenthesis of the parameters, unset for an arrow.
	Body        []Stmt      // A directive stays as an ExprStmt of a StringLit.
	ExprBody    Expr        // The concise body of an arrow, or the initializer of a field.
	Strict      bool        // By the enclosing code or the body's directives, which also apply to the name and parameters.
	// SimpleParams is IsSimpleParameterList, which is false when a parameter has a pattern, a default or rest.
	SimpleParams bool
	Static       bool // A static method, accessor, field initializer or static block.
	// HasDirectEval tells that the function's own code, not a nested function's, has a direct eval candidate.
	HasDirectEval bool
}

// ClassElementKind is in the order of the specification's ClassElement, with the constructor, which the static
// semantics ClassElementKind tells apart, last.
type ClassElementKind uint8

const (
	ElementMethod ClassElementKind = iota
	ElementGetter
	ElementSetter
	ElementField
	ElementStaticBlock
	ElementConstructor
)

type ClassElement struct {
	Span

	Kind   ClassElementKind
	Static bool
	// An IdentifierName, StringLit, NumericLit, BigIntLit or PrivateIdentifier, or an Expr when Computed, and nil
	// for a static block.
	Key      Node
	Computed bool
	Value    *Function // The method, the field initializer, which is nil without one, or the static block.
}

// PrivateDecl is a private name that an element of a class declares.
type PrivateDecl struct {
	Name   string // With the #.
	Kind   ClassElementKind
	Static bool
	Pos    Pos
}

type Class struct {
	Span

	Declaration  bool
	Name         *Identifier // May be nil for an expression and for export default.
	Heritage     Expr        // The expression after extends, and nil without one.
	Elements     []*ClassElement
	Constructor  *ClassElement // Nil when the class declares none.
	PrivateNames []PrivateDecl // In the order of the elements, where a getter and a setter of one name are two.
}

// IsAnonymousFunctionDefinition reports whether e, inside any parentheses, is a function, an arrow or a class
// without a name, which NamedEvaluation names.
func IsAnonymousFunctionDefinition(e Expr) bool {
	switch f := Unparen(e).(type) {
	case *Function:
		return f.Name == nil
	case *Class:
		return f.Name == nil
	}
	return false
}

// BoundNames appends the identifiers that a binding pattern or an import declaration binds.
func BoundNames(dst []*Identifier, pattern Node) []*Identifier {
	switch p := pattern.(type) {
	case *Identifier:
		dst = append(dst, p)
	case *ObjectPattern:
		for _, prop := range p.Properties {
			dst = BoundNames(dst, prop.Value)
		}
		if p.Rest != nil {
			dst = BoundNames(dst, p.Rest)
		}
	case *ArrayPattern:
		for _, e := range p.Elements {
			if e != nil {
				dst = BoundNames(dst, e)
			}
		}
		if p.Rest != nil {
			dst = BoundNames(dst, p.Rest)
		}
	case *AssignPattern:
		dst = BoundNames(dst, p.Target)
	case *ImportDecl:
		dst = importBoundNames(dst, p)
	}
	return dst
}

// importBoundNames appends the identifiers that an import declaration binds, in the order of the source.
func importBoundNames(dst []*Identifier, decl *ImportDecl) []*Identifier {
	if decl.Default != nil {
		dst = append(dst, decl.Default)
	}
	if decl.Namespace != nil {
		dst = append(dst, decl.Namespace)
	}
	for _, s := range decl.Specifiers {
		dst = append(dst, s.Local)
	}
	return dst
}

func (*Function) exprNode() {}
func (*Class) exprNode()    {}
func (*Function) stmtNode() {}
func (*Class) stmtNode()    {}
