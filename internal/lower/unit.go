// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package lower

import (
	"github.com/tom96da/esgo/internal/ir"
	"github.com/tom96da/esgo/internal/scope"
	"github.com/tom96da/esgo/internal/syntax"
)

// Script lowers a script that Analyze analyzed.
func Script(info *scope.Info) *ir.Script { return newLowerer(info).script() }

func (l *lowerer) script() *ir.Script {
	info := l.info
	prog := info.Program
	body := l.newFunc(ir.FuncScript, "", prog.Span)
	body.Strict = prog.Strict
	unit := &ir.Script{File: prog.File.Name, Strict: prog.Strict, Body: body}
	fc := l.enter(body)
	fc.completion = body.NewLocal(body.ParamScope, "%completion", ir.LocalTemp, body.P)
	body.Completion = fc.completion
	fc.temps = body.Body.Scope
	unit.VarNames = append(unit.VarNames, info.VarNames...)
	for _, b := range info.Top.Decls {
		if b.Kind == scope.BindLet || b.Kind == scope.BindClass || b.Kind == scope.BindConst {
			unit.LexNames = append(unit.LexNames, ir.LexName{Name: b.Name, Const: b.Kind == scope.BindConst})
		}
	}
	for _, decl := range info.TopFuncs {
		target := ir.GlobalRef(decl.Name.Name)
		target.Check = false
		unit.Funcs = append(unit.Funcs, ir.FuncInit{Target: target, Fn: l.function(decl, "")})
	}
	unit.AnnexBNames = append(unit.AnnexBNames, info.AnnexBNames...)
	body.Body.List = l.stmtList(prog.Body)
	l.leave()
	unit.Templates = l.templates
	return unit
}

// Module lowers a module that Analyze analyzed.
func Module(info *scope.Info) *ir.Module { return newLowerer(info).moduleUnit() }

func (l *lowerer) moduleUnit() *ir.Module {
	info := l.info
	prog := info.Program
	mod := &ir.Module{File: prog.File.Name}
	l.module = mod
	for _, r := range prog.ModuleRequests {
		req := ir.ModuleRequest{Specifier: r.Specifier}
		for _, a := range r.Attributes {
			req.Attributes = append(req.Attributes, [2]string{a.Key, a.Value})
		}
		mod.Requests = append(mod.Requests, req)
	}
	imports := map[string]*syntax.ImportEntry{}
	for i := range prog.ImportEntries {
		imports[prog.ImportEntries[i].LocalName] = &prog.ImportEntries[i]
	}
	for _, b := range info.Top.Decls {
		mod.Bindings = append(mod.Bindings, moduleBinding(b, imports[b.Name]))
	}
	moduleExports(mod, prog, imports)
	body := l.newFunc(ir.FuncModule, "", prog.Span)
	body.Strict = true
	body.Async = prog.HasTopLevelAwait
	mod.Body = body
	fc := l.enter(body)
	fc.temps = body.Body.Scope
	for _, decl := range info.Top.Funcs {
		name := ""
		if decl.Name == nil {
			name = "default"
		}
		mod.Funcs = append(mod.Funcs, ir.FuncInit{Target: ir.CellRef(declName(decl), false), Fn: l.function(decl, name)})
	}
	body.Body.List = l.stmtList(prog.Body)
	l.leave()
	mod.Templates = l.templates
	return mod
}

func moduleBinding(b *scope.Binding, entry *syntax.ImportEntry) *ir.ModuleBinding {
	binding := &ir.ModuleBinding{Key: b.Name, Kind: ir.LocalVar}
	switch b.Kind {
	case scope.BindLet:
		binding.Kind = ir.LocalLet
	case scope.BindConst:
		binding.Kind = ir.LocalConst
	case scope.BindClass:
		binding.Kind = ir.LocalClass
	case scope.BindUsing:
		binding.Kind = ir.LocalUsing
	case scope.BindImport:
		binding.Kind = ir.LocalConst
		binding.Import = &ir.ImportEntry{Request: entry.Request, ImportName: entry.ImportName, Namespace: entry.Namespace}
	case scope.BindVar, scope.BindClassInner, scope.BindFunction, scope.BindParam, scope.BindCatch,
		scope.BindFunctionName, scope.BindArguments, scope.BindWith, scope.BindEvalVars, scope.BindOuter,
		scope.BindPrivate:
	}
	binding.Uninit = binding.Kind != ir.LocalVar
	return binding
}

// moduleExports sorts the export entries as ParseModule does, where a local export of an import becomes the
// indirect export of what the import names.
func moduleExports(mod *ir.Module, prog *syntax.Program, imports map[string]*syntax.ImportEntry) {
	for _, entry := range prog.ExportEntries {
		switch {
		case entry.Star:
			mod.StarExports = append(mod.StarExports, entry.Request)
		case entry.Request >= 0:
			mod.IndirectExports = append(mod.IndirectExports, ir.ExportEntry{
				ExportName: entry.ExportName, Request: entry.Request, ImportName: entry.ImportName, Namespace: entry.Namespace,
			})
		case imports[entry.LocalName] != nil:
			ie := imports[entry.LocalName]
			mod.IndirectExports = append(mod.IndirectExports, ir.ExportEntry{
				ExportName: entry.ExportName, Request: ie.Request, ImportName: ie.ImportName, Namespace: ie.Namespace,
			})
		default:
			mod.LocalExports = append(mod.LocalExports, ir.ExportEntry{
				ExportName: entry.ExportName, Key: entry.LocalName, Request: -1,
			})
		}
	}
}

func (l *lowerer) exportDefault(s *syntax.ExportDefault, out *[]ir.Stmt) {
	p := pos(s)
	switch value := s.Value.(type) {
	case *syntax.Function:
	case *syntax.Class:
		name, key := "default", syntax.DefaultBinding
		if value.Name != nil {
			name, key = value.Name.Name, value.Name.Name
		}
		*out = append(*out, exprStmt(initialize(l.cell(key, p), l.class(value, name), p)))
	case syntax.Expr:
		*out = append(*out, exprStmt(initialize(l.cell(syntax.DefaultBinding, p), l.namedValue(value, "default"), p)))
	}
}

func (*lowerer) cell(key string, p ir.Pos) *ir.Ident {
	return &ir.Ident{Meta: ir.Meta{P: p}, Ref: ir.CellRef(key, false)}
}
