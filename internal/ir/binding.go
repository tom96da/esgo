// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package ir

// LocalKind is the kind of a local binding of a function frame.
type LocalKind uint8

const (
	LocalVar         LocalKind = iota // Starts undefined.
	LocalLet                          // Starts in its temporal dead zone.
	LocalConst                        // Starts in its temporal dead zone, and assigning to it throws TypeError.
	LocalClass                        // The outer binding of a class declaration.
	LocalClassInner                   // The inner name of a class, which assigning to throws TypeError.
	LocalFuncName                     // The self binding of a named function expression.
	LocalParam                        // A formal parameter.
	LocalCatch                        // A catch parameter.
	LocalUsing                        // A binding of using or await using.
	LocalTemp                         // A temporary that no source declaration makes, never in a temporal dead zone.
	LocalThis                         // The this binding, uninitialized in a derived constructor.
	LocalNewTarget                    // The new.target binding.
	LocalHome                         // The home object of the running method.
	LocalArguments                    // The arguments object.
	LocalSelf                         // The running function object.
	LocalPrivateName                  // A Private Name created by a class evaluation.
	LocalWithObject                   // The binding object of a with statement.
	LocalEvalVars                     // The variable object of a non-strict direct eval in this function.
)

func (k LocalKind) Immutable() bool {
	switch k {
	case LocalConst, LocalClassInner, LocalFuncName, LocalUsing, LocalThis, LocalNewTarget, LocalHome, LocalSelf,
		LocalPrivateName, LocalWithObject, LocalEvalVars:
		return true
	case LocalVar, LocalLet, LocalClass, LocalParam, LocalCatch, LocalTemp, LocalArguments:
	}
	return false
}

// PrivateKind is the kind of a private name, where an accessor may have only a getter or only a setter.
type PrivateKind uint8

const (
	PrivateField PrivateKind = iota
	PrivateMethod
	PrivateAccessor
	PrivateGetter
	PrivateSetter
)

// PrivateInfo describes a private name that a class declares.
type PrivateInfo struct {
	Kind   PrivateKind
	Static bool
}

// Local is a binding of a function frame, declared in exactly one scope of its function.
type Local struct {
	Name    string
	Kind    LocalKind
	Index   int       // The frame slot, which is the position in the function's Locals.
	Boxed   bool      // Captured by an inner function, eval or a mapped arguments object, so it lives in a cell.
	Uninit  bool      // Starts in its temporal dead zone.
	Fn      *Function // The owner.
	Scope   *Scope    // The declaring scope.
	Private *PrivateInfo
	P       Pos
	T       *TypeAnn
}

// RefKind is how a reference to a binding is resolved.
type RefKind uint8

const (
	RefNone    RefKind = iota // Invalid.
	RefLocal                  // A local of the current function.
	RefCapture                // An entry of the current function's captures.
	RefCell                   // A module cell, own or imported, by its key.
	RefGlobal                 // The global lexical declarations, then the global object.
	RefDynamic                // A lookup by name through with objects and eval variable objects, then a fallback.
)

// Ref is a resolved reference to a binding.
type Ref struct {
	Kind     RefKind
	Local    *Local // For RefLocal.
	Index    int    // For RefCapture.
	Name     string // The cell key for RefCell, and the name for RefGlobal and RefDynamic.
	Scopes   []Ref  // For RefDynamic, the with objects and eval variable objects to consult, innermost first.
	Fallback *Ref   // For RefDynamic, the static resolution when no scope has the name.
	Check    bool   // The access checks the temporal dead zone.
}

// IsBinding reports whether r refers to a binding that the function holds, its own local, a capture or a module
// cell, rather than a global or a dynamic name.
func (r Ref) IsBinding() bool { return r.Kind == RefLocal || r.Kind == RefCapture || r.Kind == RefCell }

func LocalRef(l *Local) Ref { return Ref{Kind: RefLocal, Local: l, Name: l.Name, Check: l.Uninit} }

func CaptureRef(f *Function, i int) Ref {
	c := f.Captures[i]
	return Ref{Kind: RefCapture, Index: i, Name: c.Name, Check: c.Local.Uninit}
}

// RefTo returns the reference to local from the function site. A local of an enclosing function is boxed and
// captured down to site.
func RefTo(site *Function, local *Local) Ref {
	if local.Fn == site {
		return LocalRef(local)
	}
	if site.Parent == nil {
		//nolint:forbidigo // an unreachable state, as a reference names only a local of an enclosing function
		panic("ir: the local " + local.Name + " is not in a function enclosing the reference")
	}
	local.Boxed = true
	for i, c := range site.Captures {
		if c.Local == local {
			return CaptureRef(site, i)
		}
	}
	from := RefTo(site.Parent, local)
	from.Check = false // The capture copies the cell, which holds the binding even in its temporal dead zone.
	return CaptureRef(site, site.AddCapture(Capture{Name: local.Name, Local: local, From: from}))
}

func CellRef(key string, check bool) Ref { return Ref{Kind: RefCell, Name: key, Check: check} }

func GlobalRef(name string) Ref { return Ref{Kind: RefGlobal, Name: name, Check: true} }

// Capture is an entry of a function's capture list.
type Capture struct {
	Name string
	// Local is the captured binding, never nil, and for eval code a boxed Local without an owner.
	Local *Local
	// From is how the enclosing function reaches the binding, and RefNone for eval code, which matches by name.
	From Ref
}

// Scope is a set of bindings created together on entry to a block, a parameter list or a class, which then
// initializes Funcs in order.
type Scope struct {
	Locals []*Local
	Funcs  []FuncInit
}

func (s *Scope) Declare(l *Local) *Local {
	s.Locals = append(s.Locals, l)
	l.Scope = s
	return l
}

// FuncInit is a hoisted function declaration, whose Target receives a new closure of Fn.
type FuncInit struct {
	Target Ref
	Fn     *Function
}

// DeclaresFunc reports whether one of funcs declares the function name.
func DeclaresFunc(funcs []FuncInit, name string) bool {
	for _, init := range funcs {
		if init.Target.Name == name {
			return true
		}
	}
	return false
}
