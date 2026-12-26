// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package exec

import (
	"slices"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/ir"
	"github.com/tom96da/esgo/internal/value"
)

// Script is a Script Record.
type Script struct {
	Realm          *es.Realm
	ECMAScriptCode *ir.Script
	Prepared       any // What the tier makes of the code on its first use. It lives as long as the record.
}

// GlobalDeclarationInstantiation is the part of GlobalDeclarationInstantiation before the functions and variables are
// created, which may throw. It returns the names that functions in blocks declared as vars (B.3.2).
func GlobalDeclarationInstantiation(a *es.Agent, script *ir.Script, r *es.Realm) map[string]bool {
	checkGlobalDeclarations(a, r, script)
	defs := map[string]bool{}
	if !script.Strict {
		for _, n := range script.AnnexBNames {
			name := value.Intern(n)
			if !r.HasLexicalDeclaration(name) && r.CanDeclareGlobalVar(a, name) {
				r.CreateGlobalVarBinding(a, name, false)
				defs[n] = true
			}
		}
	}
	for _, lex := range script.LexNames {
		if lex.Const {
			r.CreateImmutableBinding(value.Intern(lex.Name))
		} else {
			r.CreateMutableBinding(value.Intern(lex.Name))
		}
	}
	return defs
}

// checkGlobalDeclarations throws when a declaration of a script conflicts with the global environment.
func checkGlobalDeclarations(a *es.Agent, r *es.Realm, script *ir.Script) {
	for _, lex := range script.LexNames {
		name := value.Intern(lex.Name)
		if r.HasLexicalDeclaration(name) || r.HasRestrictedGlobalProperty(a, name) {
			a.ThrowSyntaxError("the global " + es.QuoteName(lex.Name) + " is already declared")
		}
	}
	for _, n := range append(slices.Clone(script.VarNames), FuncNames(script.Funcs)...) {
		if r.HasLexicalDeclaration(value.Intern(n)) {
			a.ThrowSyntaxError("the global " + es.QuoteName(n) + " is already declared")
		}
	}
	CheckGlobalDefinable(a, r, script.Funcs, script.VarNames)
}

// FuncNames returns the names of the functions that funcs declare.
func FuncNames(funcs []ir.FuncInit) []string {
	names := make([]string, len(funcs))
	for i, init := range funcs {
		names[i] = init.Target.Name
	}
	return names
}

// CheckGlobalDefinable throws TypeError when the global object cannot take a function or a var of global code.
func CheckGlobalDefinable(a *es.Agent, r *es.Realm, funcs []ir.FuncInit, varNames []string) {
	for _, init := range funcs {
		if !r.CanDeclareGlobalFunction(a, value.Intern(init.Target.Name)) {
			a.ThrowTypeError("cannot declare the global function " + es.QuoteName(init.Target.Name))
		}
	}
	for _, n := range varNames {
		if !r.CanDeclareGlobalVar(a, value.Intern(n)) {
			a.ThrowTypeError("cannot declare the global variable " + es.QuoteName(n))
		}
	}
}

// Referrer is what GetActiveScriptOrModule gives for the code that calls import(), with the current realm in place
// of null, as HostLoadImportedModule takes it.
type Referrer struct {
	Script *Script
	Module *Module
	Realm  *es.Realm // Set only when there is neither a script nor a module.
}

// Hooks are the host-defined operations that running code calls.
type Hooks struct {
	// FillImportMeta fills a new import.meta object of a module, as HostGetImportMetaProperties and
	// HostFinalizeImportMeta do. Nil leaves it empty.
	FillImportMeta func(a *es.Agent, meta *es.Object, mod *Module)
	// LoadImportedModule is HostLoadImportedModule. The host finishes the load with payload, at once or later. Nil
	// fails every load with a TypeError.
	LoadImportedModule func(a *es.Agent, referrer Referrer, request ir.ModuleRequest, payload *Payload)
	// SupportedImportAttributes is the result of HostGetSupportedImportAttributes.
	SupportedImportAttributes []string
}
