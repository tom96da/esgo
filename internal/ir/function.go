// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package ir

// FuncKind is the kind of a function or of top-level code.
type FuncKind uint8

const (
	FuncNormal      FuncKind = iota // A function declaration or expression.
	FuncArrow                       // Takes this, arguments, new.target and the home object from its surroundings.
	FuncMethod                      // A method of an object or a class, with a home object.
	FuncGetter                      // A get accessor.
	FuncSetter                      // A set accessor.
	FuncClassCtor                   // The constructor of a base class.
	FuncDerivedCtor                 // The constructor of a derived class, whose this starts uninitialized.
	FuncClassInit                   // The initializer of class fields and static elements, with this as the target.
	FuncScript                      // The top level of a script.
	FuncModule                      // The top level of a module.
	FuncEval                        // The top level of eval code.
)

func (k FuncKind) IsTop() bool { return k == FuncScript || k == FuncModule || k == FuncEval }

// Function is the code of one function or of top-level code.
type Function struct {
	Meta

	End  Pos // The end of the source text of the function.
	ID   int // Unique within its unit.
	Name string
	Kind FuncKind

	Generator bool
	Async     bool
	Strict    bool
	Length    int // The value of the length property.

	Params     []*Local // Params[i] receives argument i, and undefined when it is missing.
	Rest       *Local   // Receives an array of the remaining arguments.
	ParamScope *Scope   // The parameters, the rest parameter, the special bindings and parameter temporaries.
	ParamInit  []Stmt   // Defaults and destructuring of the parameters, run before Body.
	Body       *Block

	Locals   []*Local  // Every local of the frame, in slot order.
	Captures []Capture // The free variables, in the order closures copy them.

	// The special bindings are nil when unused. An arrow has no this, new.target, home object or arguments of its
	// own, and captures those of its surroundings.
	This            *Local
	NewTarget       *Local
	HomeObject      *Local
	Arguments       *Local
	MappedArguments bool   // The arguments object aliases the parameters.
	Self            *Local // The running function object, or the self binding of a named function expression.
	EvalVars        *Local // The variable object of a non-strict direct eval, in the parameter scope.
	BodyEvalVars    *Local // The variable object of a non-strict direct eval in a body with a var scope of its own.
	Completion      *Local // The completion value of script and eval code.

	HasDirectEval bool // The function itself, not a nested one, contains a direct eval.

	// DefaultCtor marks a synthesized constructor, which passes its arguments on without iterating them.
	DefaultCtor bool

	Parent *Function
}

// NewLocal creates a local of f in the slot after the last and declares it in s, which may be nil.
func (f *Function) NewLocal(s *Scope, name string, kind LocalKind, p Pos) *Local {
	local := &Local{Name: name, Kind: kind, Index: len(f.Locals), Fn: f, P: p}
	switch kind {
	case LocalLet, LocalConst, LocalClass, LocalClassInner, LocalUsing:
		local.Uninit = true
	case LocalVar, LocalFunctionName, LocalParam, LocalCatch, LocalTemp, LocalThis, LocalNewTarget, LocalHomeObject,
		LocalArguments, LocalSelf, LocalPrivateName, LocalWithObject, LocalEvalVars:
	}
	f.Locals = append(f.Locals, local)
	if s != nil {
		s.Declare(local)
	}
	return local
}

// AddCapture returns the index of the new capture.
func (f *Function) AddCapture(c Capture) int {
	f.Captures = append(f.Captures, c)
	return len(f.Captures) - 1
}
