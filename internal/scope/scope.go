// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

// Package scope resolves the names of a syntax tree and raises the early errors that need its declarations.
package scope

import (
	"slices"

	"github.com/tom96da/esgo/internal/syntax"
)

// Kind is the kind of a scope, which stands for one environment of the specification.
type Kind uint8

const (
	KindScript       Kind = iota // The top level of a script, whose declarations are global.
	KindModule                   // The top level of a module.
	KindEval                     // The top level of eval code, whose var declarations stay in it when it is strict.
	KindEvalOuter                // The bindings visible at a direct eval, made for its code.
	KindFunctionName             // The own name of a named function expression.
	KindParams                   // The parameters, which are also the body's when the parameters have no expressions.
	KindBody                     // The var and top-level lexical declarations of a body whose parameters have expressions.
	KindBlock                    // A block, or a function declaration in an if that is treated as one (B.3.3).
	KindCatch                    // The parameter of a catch clause.
	KindFor                      // The lexical declarations of a for head.
	KindSwitch                   // The case block of a switch.
	KindClass                    // The inner name and the private names of a class.
	KindWith                     // The object of a with statement.
)

// BindingKind is the kind of a declared name.
type BindingKind uint8

const (
	BindVar          BindingKind = iota // A var declaration, or the var copy of a function in a block (B.3.2).
	BindLet                             // A let declaration.
	BindConst                           // A const declaration.
	BindClass                           // The outer binding of a class declaration.
	BindClassInner                      // The inner name of a class, which cannot be assigned.
	BindFunction                        // A function declaration.
	BindParam                           // A formal parameter.
	BindCatch                           // A catch parameter.
	BindImport                          // An import binding of a module.
	BindFunctionName                    // The own name of a named function expression.
	BindUsing                           // A using or an await using declaration.
	BindArguments                       // The arguments object.
	BindWith                            // The object of a with statement, under a name that no identifier has.
	BindEvalVars                        // The variable object of a non-strict direct eval, named as no identifier is.
	BindOuter                           // A binding visible at a direct eval, in the eval code.
	BindPrivate                         // A private name of a class, whose name has the #.
)

// Binding is a declared name.
type Binding struct {
	Name     string
	Kind     BindingKind
	Scope    *Scope
	Function *Function          // The owner.
	Decl     *syntax.Identifier // The declaring identifier, the last one for a merged var, and nil when implicit.
	Pos      syntax.Pos
	Lexical  bool                // A lexically scoped declaration, for the rules of redeclaration.
	FuncDecl *syntax.Function    // The last declaration of a BindFunction.
	Async    bool                // A BindFunction declared async or as a generator, which cannot repeat (B.3.2).
	Uninit   bool                // Starts in its temporal dead zone.
	InitEnd  syntax.Pos          // Where references stop needing a check of the temporal dead zone, and 0 for never.
	Outer    int                 // For BindOuter, the index into Options.Outer.
	OuterOf  OuterKind           // For BindOuter, the kind of the outer entry.
	Private  *syntax.PrivateDecl // For BindPrivate.
	Getter   bool                // For BindPrivate, an accessor with a getter.
	Setter   bool                // For BindPrivate, an accessor with a setter.
}

// Scope is an environment and the bindings it declares.
type Scope struct {
	Kind     Kind
	Node     syntax.Node // The node that makes the scope, and nil for a scope of eval or a function.
	Parent   *Scope
	Function *Function
	Names    map[string]*Binding
	Decls    []*Binding         // In the order of declaration.
	Funcs    []*syntax.Function // The function declarations that entering the scope initializes, in order.
	Strict   bool
	// SimpleCatch tells that a catch parameter is one name, which a var of the same name may redeclare (B.3.4).
	SimpleCatch bool
	// Dynamic is the with object, the variable object of a non-strict direct eval, or an outer entry of either, which a
	// lookup consults at run time for a name that the scope does not declare.
	Dynamic *Binding
}

// Lookup returns the binding that s itself declares for name.
func (s *Scope) Lookup(name string) *Binding { return s.Names[name] }

// Function is the scope information of a function or of the top level.
type Function struct {
	Node         *syntax.Function // Nil for the top level.
	Parent       *Function
	Strict       bool
	Arrow        bool
	Top          bool
	NameScope    *Scope // The scope of the own name of a named function expression.
	ParamScope   *Scope // Nil for the top level.
	VarScope     *Scope // The ParamScope unless the parameters have expressions.
	ParamExprs   bool   // The parameters have expressions, so the var declarations have their own scope.
	SelfName     *Binding
	Arguments    *Binding // The implicit arguments binding, and nil when the function has none.
	ArgsUsed     bool     // The arguments object is referenced or visible to a direct eval.
	Mapped       bool     // The arguments object is mapped to the parameters.
	DirectEval   bool     // The function's own code has a direct eval.
	EvalVars     *Binding // The variable object of a non-strict direct eval, in the parameter scope.
	BodyEvalVars *Binding // The variable object of a non-strict direct eval in a body with a var scope of its own.
}

// Reference is the resolution of an identifier.
type Reference struct {
	Binding  *Binding   // The static target, and nil for a global or an unresolvable name.
	Dynamic  []*Binding // The with objects and eval variable objects consulted first, innermost first.
	Check    bool       // An access checks the temporal dead zone.
	Function *Function  // The function where the identifier is.
	Decl     bool       // The identifier declares the binding, which InitializeBinding sets.
}

// OuterKind is the kind of a binding visible at a direct eval.
type OuterKind uint8

const (
	OuterBinding  OuterKind = iota // A declared name.
	OuterWith                      // A with object.
	OuterEvalVars                  // An eval variable object.
	OuterPrivate                   // A private name, with the #.
	OuterSpecial                   // A binding that is not a name, such as this or new.target.
)

// OuterEntry is a binding visible at a direct eval, as the caller passes it in Options.Outer.
type OuterEntry struct {
	Name    string
	Kind    OuterKind
	Uninit  bool
	Lexical bool
}

// Options select the code that Analyze analyzes.
type Options struct {
	Module bool
	Eval   bool         // Eval code, direct or indirect.
	Strict bool         // Eval code of a strict caller.
	Outer  []OuterEntry // For a direct eval, the bindings visible at the call, innermost first.
}

// Info is the result of Analyze.
type Info struct {
	Program     *syntax.Program
	Options     Options
	Top         *Scope
	TopFunction *Function
	References  map[*syntax.Identifier]*Reference
	Functions   map[*syntax.Function]*Function
	// Scopes maps a node that makes a scope to it. A function declaration that is the branch of an if (B.3.3) maps
	// to the block made for it.
	Scopes map[syntax.Node]*Scope
	// AnnexB maps a function declaration in a block to the var binding that its evaluation copies it into.
	AnnexB      map[*syntax.Function]*Binding
	Private     map[*syntax.PrivateIdentifier]*Binding
	DirectEvals map[*syntax.CallExpr]*Scope // The scope at each direct eval.
	// The lists of GlobalDeclarationInstantiation and EvalDeclarationInstantiation.
	VarNames    []string           // The var declared names that are not top-level functions, in order.
	TopFuncs    []*syntax.Function // The functions to initialize, the last declaration of each name, in order.
	AnnexBNames []string           // The names of functions in blocks that are declared as vars (B.3.2).
}

// Visible returns the bindings visible at s, innermost first, up to but not including the top level of a script or a
// module. With objects and eval variable objects stand where they are in the chain. A shadowed name is left out
// unless it is a var-scoped binding of the function at s, which eval code still declares into past a catch parameter.
func Visible(s *Scope) []*Binding {
	seen := map[string]bool{}
	var out []*Binding
	fn := s.Function
	for ; s != nil && s.Kind != KindScript && s.Kind != KindModule; s = s.Parent {
		for _, b := range slices.Backward(s.Decls) {
			if isDynamicOrSpecial(b) || seen[b.Name] && b.Function == fn && isVarScoped(b) {
				out = append(out, b)
				continue
			}
			if !seen[b.Name] {
				seen[b.Name] = true
				out = append(out, b)
			}
		}
	}
	return out
}

func isVarScoped(b *Binding) bool {
	switch b.Kind {
	case BindVar, BindFunction, BindParam, BindArguments:
		return true
	case BindLet, BindConst, BindClass, BindClassInner, BindCatch, BindImport, BindFunctionName, BindUsing,
		BindPrivate, BindWith, BindEvalVars, BindOuter:
	}
	return false
}

func isDynamicOrSpecial(b *Binding) bool {
	switch b.Kind {
	case BindWith, BindEvalVars:
		return true
	case BindOuter:
		return b.OuterOf == OuterWith || b.OuterOf == OuterEvalVars || b.OuterOf == OuterSpecial
	case BindVar, BindLet, BindConst, BindClass, BindClassInner, BindFunction, BindParam, BindCatch, BindImport,
		BindFunctionName, BindUsing, BindArguments, BindPrivate:
	}
	return false
}
