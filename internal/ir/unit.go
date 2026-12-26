// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package ir

// Unit is a Script, a Module or an Eval.
type Unit interface {
	unit()
}

// Template is a template literal site, whose object GetTemplateObject caches per site and realm.
type Template struct {
	Raw    []string
	Cooked []*string // A nil entry is undefined, for an invalid escape in a tagged template.
}

// LexName is a lexically declared top-level name of a script.
type LexName struct {
	Name  string
	Const bool
}

// Script is the code of a Script Record.
type Script struct {
	File        string
	Strict      bool
	LexNames    []LexName  // The let, const and class names.
	VarNames    []string   // The var-declared names that are not functions.
	Funcs       []FuncInit // The functions to initialize, in order, whose targets are RefGlobal.
	AnnexBNames []string   // Functions in blocks made global variables where the environment allows (B.3.2).
	Templates   []*Template
	Body        *Function // A FuncScript.
}

// ModuleRequest is an entry of [[RequestedModules]].
type ModuleRequest struct {
	Specifier  string
	Attributes [][2]string
	Phase      string // Empty for evaluation, or "source" or "defer".
}

// ModuleBinding is a binding of a module environment.
type ModuleBinding struct {
	Key    string    // A stable key, the local name, or "*default*" for an export default expression.
	Kind   LocalKind // LocalVar, LocalLet, LocalConst, LocalClass or LocalUsing, and LocalConst for an import.
	Uninit bool
	Import *ImportEntry // Set for an import binding, which linking resolves.
}

// ImportEntry is an ImportEntry Record, whose local name is the key of the binding that holds it.
type ImportEntry struct {
	ModuleRequest int    // An index into Module.Requests.
	ImportName    string // Empty for a namespace import.
	Namespace     bool   // An import of the whole namespace, as import * as ns makes.
}

// ExportEntry is a local or indirect export.
type ExportEntry struct {
	ExportName    string
	ModuleRequest int    // The request index of an indirect export, and -1 for a local one.
	ImportName    string // The imported name of an indirect export.
	LocalName     string // The cell key of a local export.
	Namespace     bool   // An indirect export of the whole namespace, as export * as ns from makes.
}

// Module is the code of a Source Text Module Record.
type Module struct {
	File             string
	RequestedModules []ModuleRequest
	Bindings         []*ModuleBinding
	LocalExports     []ExportEntry // They never name an import cell, whose export is an indirect export instead.
	IndirectExports  []ExportEntry
	StarExports      []int      // The request indexes of export * from.
	Funcs            []FuncInit // The hoisted function declarations, whose targets are RefCell.
	Templates        []*Template
	Body             *Function // A FuncModule, which is async when it has top-level await.

	byKey map[string]*ModuleBinding // Avoids a search of the bindings for each reference.
}

// HasTopLevelAwait reports whether the body is async, which only top-level await makes it.
func (m *Module) HasTopLevelAwait() bool { return m.Body != nil && m.Body.Async }

func (m *Module) AddBinding(b *ModuleBinding) {
	if m.byKey == nil {
		m.byKey = map[string]*ModuleBinding{}
	}
	m.Bindings = append(m.Bindings, b)
	m.byKey[b.Key] = b
}

func (m *Module) Binding(k string) *ModuleBinding { return m.byKey[k] }

// Eval is eval code.
type Eval struct {
	File        string
	Strict      bool
	Direct      bool
	VarNames    []string   // The var-declared names that are not functions.
	Funcs       []FuncInit // The functions to initialize, whose targets resolve into the variable environment.
	AnnexBNames []string   // Functions in blocks made variables where the environment allows (B.3.2).
	Templates   []*Template
	Body        *Function // A FuncEval, whose captures are the bindings of DirectEval.Visible that Outer names.
	Outer       []int     // For each capture of Body, the index in DirectEval.Visible of the binding it captures.
}

func (*Script) unit() {}
func (*Module) unit() {}
func (*Eval) unit()   {}
