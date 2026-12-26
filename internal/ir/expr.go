// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package ir

type LitKind uint8

const (
	LitUndefined LitKind = iota
	LitNull
	LitBoolean
	LitString
	LitNumber
	LitBigInt
)

// Lit is a primitive literal.
type Lit struct {
	Meta

	Kind LitKind
	Bool bool
	Num  float64
	// The text of a LitString, and the text of a LitBigInt without numeric separators and the n suffix, decimal or
	// with a base prefix, with a minus sign when negative.
	Str string
}

// Ident reads a binding, or is the reference where one is expected, such as the target of Assign.
type Ident struct {
	Meta

	Ref Ref
}

// Member is the property reference Obj[Key].
type Member struct {
	Meta

	Obj        Expr
	SourceName string // The name of Obj in the source, for messages, or empty.
	Key        Expr
}

// SuperMember is the reference super[Key].
type SuperMember struct {
	Meta

	HomeObject Ref // A home object binding, own or captured.
	This       Ref // A this binding, own or captured.
	Key        Expr
}

// PrivateMember is the reference Obj.#name.
type PrivateMember struct {
	Meta

	Obj        Expr
	SourceName string // The name of Obj in the source, for messages, or empty.
	Name       Ref    // A private name binding.
}

// Call passes the this value that the reference Callee gives, or This, evaluated first, when it is set.
type Call struct {
	Meta

	Callee     Expr
	SourceName string // The name of Callee in the source, for messages, or empty.
	This       Expr
	Args       []Expr // May contain *Spread.
	Tail       bool   // In tail position in strict code.
}

// New is new Callee(Args).
type New struct {
	Meta

	Callee     Expr
	SourceName string // The name of Callee in the source, for messages, or empty.
	Args       []Expr // May contain *Spread.
}

// SuperCall is super(Args) in a derived constructor or in an arrow inside one.
type SuperCall struct {
	Meta

	Self      Ref    // The constructor's self binding.
	NewTarget Ref    // The constructor's new.target binding.
	This      Ref    // The constructor's this binding, which the result initializes.
	Func      Expr   // The super constructor read earlier, when the normal form keeps it across a suspension.
	Args      []Expr // May contain *Spread.
}

// EvalBinding is a binding that direct eval code may reach by name.
type EvalBinding struct {
	Name    string // The source name, or "this", "new.target", "%home", "%self" or "#name".
	Ref     Ref
	Kind    LocalKind
	Lexical bool // A lexical binding between the eval and its variable scope, for the conflict check.
	// InVarEnv marks a binding of the variable environment of non-strict eval code, which a var of the same name reuses.
	InVarEnv bool
	// Shadowed marks a var of the calling function that a catch parameter of the same name hides, which eval code
	// reaches only through its variable environment.
	Shadowed bool
}

// DirectEval calls the name eval, which is a direct eval only when its value is %eval%.
type DirectEval struct {
	Meta

	// The name eval, or in the normal form a temporary holding the reference of a dynamic name, which gives the this
	// value of an ordinary call.
	Callee                  Ref
	CalleeValue             Expr   // The callee value read earlier, when the normal form keeps it across a suspension.
	Args                    []Expr // May contain *Spread.
	Visible                 []EvalBinding
	VarEnv                  *Ref // Receives the var declarations of non-strict eval code, and nil means the global object.
	Strict                  bool
	FuncKind                FuncKind // Of the closest non-arrow function, which decides whether new.target and super work.
	InClassFieldInitializer bool     // In a class field initializer, where eval code may not use arguments.
	// In the parameter list of the closest function, where eval may not declare arguments.
	InParams bool
}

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

// Unary applies Op to X, which delete and typeof take as a reference.
type Unary struct {
	Meta

	Op UnaryOp
	X  Expr
}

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

// Binary evaluates L, then R, and applies Op, which never short-circuits.
type Binary struct {
	Meta

	Op         BinaryOp
	L, R       Expr
	SourceName string // The name of R in the source, which in and instanceof report, or empty.
}

type LogicalOp uint8

const (
	LogicalAnd LogicalOp = iota
	LogicalOr
	LogicalCoalesce
)

// Logical short-circuits and gives the value of one of its operands.
type Logical struct {
	Meta

	Op   LogicalOp
	L, R Expr
}

// Cond is Test ? Then : Else.
type Cond struct {
	Meta

	Test, Then, Else Expr
}

// Seq evaluates List in order and gives the value of the last.
type Seq struct {
	Meta

	List []Expr
}

// StmtExpr runs Body and then gives the value of Result. Body neither returns nor breaks out of itself.
type StmtExpr struct {
	Meta

	Body   *Block
	Result Expr
}

type AssignOp uint8

const (
	AssignInit     AssignOp = iota // InitializeBinding of a declaration.
	AssignSet                      // =
	AssignCompound                 // An operator with =, which Assign.Bin names.
	AssignAnd                      // &&=
	AssignOr                       // ||=
	AssignCoalesce                 // ??=
)

// Assign evaluates the reference Target once and gives the stored value, or the current value without storing when a
// logical form short-circuits.
type Assign struct {
	Meta

	Op     AssignOp
	Bin    BinaryOp // For AssignCompound.
	Target Expr     // An Ident, Member, SuperMember or PrivateMember.
	Value  Expr
}

// Update is ++ or -- on a reference.
type Update struct {
	Meta

	Inc    bool
	Prefix bool
	Target Expr // An Ident, Member, SuperMember or PrivateMember.
}

type PropKind uint8

const (
	PropInit   PropKind = iota // The form key: value.
	PropProto                  // The form __proto__: value.
	PropGetter                 // The form get key() {}.
	PropSetter                 // The form set key() {}.
	PropSpread                 // The form ...value.
)

// Prop is a property definition of an object literal.
type Prop struct {
	Kind    PropKind
	Key     Expr // A Lit for a static key, and nil for PropSpread and PropProto.
	Value   Expr
	SetName bool // An anonymous function or class Value takes the runtime key as its name.
	P       Pos
}

// ObjectLit evaluates Props in order.
type ObjectLit struct {
	Meta

	Props []Prop
}

// ArrayLit makes an array in the order of Elems.
type ArrayLit struct {
	Meta

	Elems []Expr // May contain *Spread, and nil for a hole.
}

// Spread iterates X, or with List takes the elements of the internal list X.
type Spread struct {
	Meta

	X          Expr
	SourceName string // The name of X in the source, for messages, or empty.
	List       bool
}

// Closure creates a function object for Fn, copying its captures from the current function.
type Closure struct {
	Meta

	Fn *Function
}

type ClassElemKind uint8

const (
	ClassMethod   ClassElemKind = iota // A method, or a private method.
	ClassGetter                        // A get accessor.
	ClassSetter                        // A set accessor.
	ClassFieldKey                      // A computed field key, which is stored in KeyTemp.
)

// ClassElem is an element of a class, evaluated in order during the class definition.
type ClassElem struct {
	Kind    ClassElemKind
	Static  bool
	Key     Expr      // A Lit for a static key, and nil for a private element.
	Private *Ref      // The private name binding of a #name element.
	Fn      *Function // The method, getter or setter.
	KeyTemp *Ref      // For ClassFieldKey.
	P       Pos
}

// Class is ClassDefinitionEvaluation.
type Class struct {
	Meta

	Name         string    // The name for SetFunctionName, empty when anonymous or set at run time.
	Scope        *Scope    // The inner name, the private names and the field key temporaries.
	ScopeEntered bool      // An enclosing Block entered Scope, so that parts of the class run in it beforehand.
	Inner        *Local    // The inner name, nil when anonymous.
	Heritage     Expr      // Nil for a base class, or the internal result of %ClassHeritage in the normal form.
	HeritageName string    // The name of Heritage in the source, for messages, or empty.
	Ctor         *Function // A FuncClassCtor, or a FuncDerivedCtor when there is a heritage.
	Elems        []ClassElem
	InstanceInit *Function // A FuncClassInit, or nil.
	StaticInit   *Function // A FuncClassInit, or nil.
}

// Yield is yield X, or yield* X when Delegate is set.
type Yield struct {
	Meta

	X          Expr   // Nil for undefined.
	SourceName string // The name of X in the source for yield*, for messages, or empty.
	Delegate   bool
}

// Await suspends until X settles.
type Await struct {
	Meta

	X Expr
}

// OpCall calls an abstract operation of the operation table.
type OpCall struct {
	Meta

	Op         Op
	Args       []Expr
	SourceName string // The name in the source of the value that the operation checks, for messages, or empty.
}

func (*Lit) exprNode()           {}
func (*Ident) exprNode()         {}
func (*Member) exprNode()        {}
func (*SuperMember) exprNode()   {}
func (*PrivateMember) exprNode() {}
func (*Call) exprNode()          {}
func (*New) exprNode()           {}
func (*SuperCall) exprNode()     {}
func (*DirectEval) exprNode()    {}
func (*Unary) exprNode()         {}
func (*Binary) exprNode()        {}
func (*Logical) exprNode()       {}
func (*Cond) exprNode()          {}
func (*Seq) exprNode()           {}
func (*StmtExpr) exprNode()      {}
func (*Assign) exprNode()        {}
func (*Update) exprNode()        {}
func (*ObjectLit) exprNode()     {}
func (*ArrayLit) exprNode()      {}
func (*Spread) exprNode()        {}
func (*Closure) exprNode()       {}
func (*Class) exprNode()         {}
func (*Yield) exprNode()         {}
func (*Await) exprNode()         {}
func (*OpCall) exprNode()        {}
