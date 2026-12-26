// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package syntax

// ThisExpr is this.
type ThisExpr struct{ Span }

// ArrayLit is an array literal, whose elements are nil for a hole and SpreadElement for a spread.
type ArrayLit struct {
	Span

	Elements []Expr
	// A comma after the last element sets trailingComma, and that element then cannot become a rest element.
	trailingComma bool
}

// PropertyKind is in the order of the specification's PropertyDefinition.
type PropertyKind uint8

const (
	PropertyShorthand PropertyKind = iota // A name, whose Value is the Identifier, or name = default in a cover.
	PropertyInit                          // The form key: value.
	PropertyProto                         // The form __proto__: value without brackets, which sets the prototype.
	PropertyMethod                        // The form key() {}, whose Value is a Function.
	PropertyGetter                        // The form get key() {}, whose Value is a Function.
	PropertySetter                        // The form set key() {}, whose Value is a Function.
	PropertySpread                        // The form ...value, without a key.
)

// PropertyDefinition is a PropertyDefinition of an object literal.
type PropertyDefinition struct {
	Span

	Kind     PropertyKind
	Key      Node // An IdentifierName, StringLit, NumericLit or BigIntLit, or an Expr when Computed.
	Computed bool
	Value    Expr
}

// ObjectLit is an object literal.
type ObjectLit struct {
	Span

	Properties []*PropertyDefinition
	// A comma after the last property sets trailingComma, and that property then cannot become a rest property.
	trailingComma bool
}

// ParenExpr is (X).
type ParenExpr struct {
	Span

	X Expr
}

// MemberExpr is Object.name, Object.#name or Object[expr].
type MemberExpr struct {
	Span

	Object   Expr
	Property Node // An IdentifierName, a PrivateIdentifier, or an Expr when Computed.
	Computed bool
	Optional bool // The access is a link of an optional chain, written with a question mark and a dot.
}

// NewExpr is new Callee(Args), where the argument list may be absent.
type NewExpr struct {
	Span

	Callee Expr
	Args   []Expr // May hold SpreadElement.
}

// CallExpr is a call. A direct eval candidate is a call of the unparenthesized name eval that is not optional.
type CallExpr struct {
	Span

	Callee   Expr
	Args     []Expr // May hold SpreadElement.
	Optional bool   // The call is a link of an optional chain, written with a question mark and a dot.
}

// SuperProperty is super.name or super[expr].
type SuperProperty struct {
	Span

	Property Node // An IdentifierName, or an Expr when Computed.
	Computed bool
}

// SuperCall is super(Args).
type SuperCall struct {
	Span

	Args []Expr // May hold SpreadElement.
}

// SpreadElement is ...X in an argument list or an array literal.
type SpreadElement struct {
	Span

	X Expr
}

// OptionalExpr is a whole optional chain, whose links before the first optional one run before the chain may stop.
type OptionalExpr struct {
	Span

	X Expr
}

// ImportCall is import(Specifier) or import(Specifier, Options).
type ImportCall struct {
	Span

	Specifier Expr
	Options   Expr // May be nil.
}

// TaggedTemplate is Tag`template`.
type TaggedTemplate struct {
	Span

	Tag      Expr
	Template *TemplateLit
}

// NewTarget is new.target.
type NewTarget struct{ Span }

// ImportMeta is import.meta.
type ImportMeta struct{ Span }

// UpdateExpr is ++ or -- on the simple assignment target X.
type UpdateExpr struct {
	Span

	Inc    bool
	Prefix bool
	X      Expr
}

// UnaryOp is in the order of the specification's UnaryExpression.
type UnaryOp uint8

const (
	UnaryDelete UnaryOp = iota
	UnaryVoid
	UnaryTypeof
	UnaryPlus
	UnaryMinus
	UnaryBitNot
	UnaryNot
)

// UnaryExpr is a unary operator applied to X.
type UnaryExpr struct {
	Span

	Op UnaryOp
	X  Expr
}

// BinaryOp is in the order of the specification's expressions, from ExponentiationExpression to
// BitwiseORExpression.
type BinaryOp uint8

const (
	BinaryExp BinaryOp = iota
	BinaryMul
	BinaryDiv
	BinaryRemainder
	BinaryAdd
	BinarySub
	BinaryShl
	BinaryShr
	BinaryUShr
	BinaryLt
	BinaryGt
	BinaryLe
	BinaryGe
	BinaryInstanceof
	BinaryIn
	BinaryEq
	BinaryNe
	BinaryStrictEq
	BinaryStrictNe
	BinaryBitAnd
	BinaryBitXor
	BinaryBitOr
)

// BinaryExpr is X Op Y for an operator that does not short-circuit.
type BinaryExpr struct {
	Span

	Op   BinaryOp
	X, Y Expr
}

// PrivateInExpr is #name in X.
type PrivateInExpr struct {
	Span

	Name *PrivateIdentifier
	X    Expr
}

// LogicalOp is in the order of the specification's ShortCircuitExpression.
type LogicalOp uint8

const (
	LogicalAnd LogicalOp = iota
	LogicalOr
	LogicalCoalesce
)

// LogicalExpr is X && Y, X || Y or X ?? Y.
type LogicalExpr struct {
	Span

	Op   LogicalOp
	X, Y Expr
}

// ConditionalExpr is Test ? Then : Else.
type ConditionalExpr struct {
	Span

	Test, Then, Else Expr
}

// AssignOp is in the order of the specification's AssignmentExpression.
type AssignOp uint8

const (
	AssignSet      AssignOp = iota // The operator =.
	AssignCompound                 // An operator with =, which AssignExpr.Binary names.
	AssignAnd                      // The operator &&=.
	AssignOr                       // The operator ||=.
	AssignCoalesce                 // The operator ??=.
)

// AssignExpr is an assignment. The Target of = is a pattern or a simple assignment target, and that of the other
// operators a simple assignment target.
type AssignExpr struct {
	Span

	Op     AssignOp
	Binary BinaryOp // For AssignCompound.
	Target Node
	Value  Expr
}

// SequenceExpr is the comma operator over List.
type SequenceExpr struct {
	Span

	List []Expr
}

// YieldExpr is yield, yield X or yield* X.
type YieldExpr struct {
	Span

	X        Expr // May be nil.
	Delegate bool
}

// AwaitExpr is await X.
type AwaitExpr struct {
	Span

	X Expr
}

func (*ThisExpr) exprNode()        {}
func (*ArrayLit) exprNode()        {}
func (*ObjectLit) exprNode()       {}
func (*ParenExpr) exprNode()       {}
func (*MemberExpr) exprNode()      {}
func (*NewExpr) exprNode()         {}
func (*CallExpr) exprNode()        {}
func (*SuperProperty) exprNode()   {}
func (*SuperCall) exprNode()       {}
func (*SpreadElement) exprNode()   {}
func (*OptionalExpr) exprNode()    {}
func (*ImportCall) exprNode()      {}
func (*TaggedTemplate) exprNode()  {}
func (*NewTarget) exprNode()       {}
func (*ImportMeta) exprNode()      {}
func (*UpdateExpr) exprNode()      {}
func (*UnaryExpr) exprNode()       {}
func (*BinaryExpr) exprNode()      {}
func (*PrivateInExpr) exprNode()   {}
func (*LogicalExpr) exprNode()     {}
func (*ConditionalExpr) exprNode() {}
func (*AssignExpr) exprNode()      {}
func (*SequenceExpr) exprNode()    {}
func (*YieldExpr) exprNode()       {}
func (*AwaitExpr) exprNode()       {}
