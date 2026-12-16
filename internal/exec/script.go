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
	Realm *es.Realm
	Code  *ir.Script
}

// GlobalDeclarationInstantiation is the part of GlobalDeclarationInstantiation before the functions and variables are
// created, which may throw. It returns the names that functions in blocks declared as vars (B.3.2).
func GlobalDeclarationInstantiation(c *es.Agent, r *es.Realm, script *ir.Script) map[string]bool {
	checkGlobalDeclarations(c, r, script)
	defs := map[string]bool{}
	if !script.Strict {
		for _, n := range script.AnnexBNames {
			name := value.Intern(n)
			if !r.HasLexicalDeclaration(name) && r.CanDeclareGlobalVar(c, name) {
				r.CreateGlobalVarBinding(c, name, false)
				defs[n] = true
			}
		}
	}
	for _, lex := range script.LexNames {
		r.CreateLexical(value.Intern(lex.Name), lex.Const)
	}
	return defs
}

// checkGlobalDeclarations throws when a declaration of a script conflicts with the global environment.
func checkGlobalDeclarations(c *es.Agent, r *es.Realm, script *ir.Script) {
	for _, lex := range script.LexNames {
		name := value.Intern(lex.Name)
		if r.HasLexicalDeclaration(name) || r.HasRestrictedGlobalProperty(c, name) {
			c.ThrowSyntaxError("the global " + es.QuoteName(lex.Name) + " is already declared")
		}
	}
	for _, n := range append(slices.Clone(script.VarNames), initNames(script.Funcs)...) {
		if r.HasLexicalDeclaration(value.Intern(n)) {
			c.ThrowSyntaxError("the global " + es.QuoteName(n) + " is already declared")
		}
	}
	CheckGlobalDefinable(c, r, script.Funcs, script.VarNames)
}

// CheckGlobalDefinable throws TypeError when the global object cannot take a function or a var of global code.
func CheckGlobalDefinable(c *es.Agent, r *es.Realm, funcs []ir.FuncInit, varNames []string) {
	for _, init := range funcs {
		if !r.CanDeclareGlobalFunction(c, value.Intern(init.Target.Name)) {
			c.ThrowTypeError("cannot declare the global function " + es.QuoteName(init.Target.Name))
		}
	}
	for _, n := range varNames {
		if !ir.DeclaresFunc(funcs, n) && !r.CanDeclareGlobalVar(c, value.Intern(n)) {
			c.ThrowTypeError("cannot declare the global variable " + es.QuoteName(n))
		}
	}
}

func initNames(funcs []ir.FuncInit) []string {
	names := make([]string, len(funcs))
	for i, init := range funcs {
		names[i] = init.Target.Name
	}
	return names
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
	// LoadImportedModule is HostLoadImportedModule. The host finishes the load with payload, at once or later. Nil
	// fails every load with a TypeError.
	LoadImportedModule func(c *es.Agent, referrer Referrer, request ir.ModuleRequest, payload *Payload)
	// ImportAttributes is HostGetSupportedImportAttributes, the keys of import attributes that the host supports.
	ImportAttributes []string
	// ImportMeta fills a new import.meta object of a module, as HostGetImportMetaProperties and
	// HostFinalizeImportMeta do. Nil leaves it empty.
	ImportMeta func(c *es.Agent, meta *es.Object, m *Module)
}
