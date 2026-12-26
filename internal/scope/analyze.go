// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package scope

import (
	"slices"

	"github.com/tom96da/esgo/internal/chars"
	"github.com/tom96da/esgo/internal/syntax"
)

// Analyze builds the scopes of a parsed program, resolves its identifiers and returns the first early error that
// needs the declarations, as a *syntax.Error.
func Analyze(prog *syntax.Program, opts Options) (*Info, error) {
	analysis := &analyzer{
		info: &Info{
			Program:     prog,
			Options:     opts,
			References:  map[*syntax.Identifier]*Reference{},
			Functions:   map[*syntax.Function]*Function{},
			Scopes:      map[syntax.Node]*Scope{},
			AnnexB:      map[*syntax.Function]*Binding{},
			Private:     map[*syntax.PrivateIdentifier]*Binding{},
			DirectEvals: map[*syntax.CallExpr]*Scope{},
		},
		file: prog.File,
	}
	analysis.program(prog)
	if analysis.err != nil {
		return nil, analysis.err
	}
	return analysis.info, nil
}

type analyzer struct {
	info *Info
	file *syntax.File
	cur  *Scope
	fn   *Function
	err  *syntax.Error // The first early error, after which the walk stops where it can.
}

func (an *analyzer) fail(pos syntax.Pos, msg string) {
	if an.err == nil {
		an.err = syntax.NewError(an.file, pos, msg, nil)
	}
}

func (an *analyzer) failRedeclaration(pos syntax.Pos, name string) {
	an.fail(pos, chars.Quote(name)+" is already declared")
}

func (an *analyzer) push(kind Kind, node syntax.Node) *Scope {
	s := &Scope{Kind: kind, Node: node, Parent: an.cur, Function: an.fn, Names: map[string]*Binding{}}
	if an.fn != nil {
		s.Strict = an.fn.Strict
	}
	if node != nil {
		an.info.Scopes[node] = s
	}
	an.cur = s
	return s
}

func (an *analyzer) pop() { an.cur = an.cur.Parent }

func newBinding(s *Scope, name string, kind BindingKind, lexical bool, id *syntax.Identifier, pos syntax.Pos) *Binding {
	b := &Binding{Name: name, Kind: kind, Scope: s, Function: s.Function, Decl: id, Pos: pos, Lexical: lexical}
	switch kind {
	case BindLet, BindConst, BindClass, BindClassInner, BindUsing, BindImport:
		b.Uninit = true
	case BindVar, BindFunction, BindParam, BindCatch, BindFunctionName, BindArguments, BindWithObject, BindEvalVars,
		BindOuter, BindPrivateName:
	}
	return b
}

func (s *Scope) add(b *Binding) {
	s.Names[b.Name] = b
	s.Decls = append(s.Decls, b)
}

// declare adds a binding to s by the rules of redeclaration, and returns the binding that the name has then.
func (an *analyzer) declare(s *Scope, name string, kind BindingKind, lexical bool, id *syntax.Identifier,
	pos syntax.Pos,
) *Binding {
	old := s.Names[name]
	if old == nil {
		b := newBinding(s, name, kind, lexical, id, pos)
		s.add(b)
		return b
	}
	switch {
	case !old.Lexical && !lexical:
		// Vars, functions, parameters and arguments of one scope are one binding.
		if kind == BindFunction && old.Kind != BindParam && old.Kind != BindArguments {
			old.Kind = BindFunction
		}
		if kind == BindParam {
			old.Decl = id
		}
	case old.Lexical && lexical && old.Kind == BindFunction && kind == BindFunction && repeatableFunctionScope(s) &&
		!old.AsyncOrGenerator:
		// Non-strict code may repeat a plain function declaration in a block (B.3.2).
	default:
		an.failRedeclaration(pos, name)
	}
	return old
}

// repeatableFunctionScope reports whether s may declare a plain function twice (B.3.2).
func repeatableFunctionScope(s *Scope) bool {
	if s.Strict {
		return false
	}
	switch s.Kind {
	case KindBlock, KindSwitch:
		return true
	case KindScript, KindModule, KindEval, KindEvalOuter, KindFunctionName, KindParams, KindBody, KindCatch, KindFor,
		KindClass, KindWith:
	}
	return false
}

func (an *analyzer) program(prog *syntax.Program) {
	opts := an.info.Options
	top := &Function{Top: true, Strict: prog.Strict || opts.Strict}
	an.fn = top
	an.info.TopFunction = top
	if opts.Eval && len(opts.Outer) > 0 {
		an.evalOuterScopes(top, opts.Outer)
	}
	var scope *Scope
	switch {
	case prog.Module:
		scope = an.push(KindModule, prog)
	case opts.Eval:
		scope = an.push(KindEval, prog)
	default:
		scope = an.push(KindScript, prog)
	}
	scope.Strict = top.Strict
	an.info.Top = scope
	top.VarScope = scope
	if prog.Module {
		an.declareImports(prog, scope)
	}
	// The var declarations of non-strict eval code go to the caller's variable environment, so they are only listed.
	declareVars := !opts.Eval || top.Strict
	an.hoist(top, prog.Body, scope, declareVars)
	an.lexicals(prog.Body, scope, true)
	an.stmts(prog.Body)
	if prog.Module {
		an.checkExports(prog, scope)
	}
	an.pop()
}

// evalOuterScopes makes the scopes of the bindings visible at a direct eval, outermost first. A with object or an
// eval variable object gets a scope of its own, so that lookups consult it in its place in the chain.
func (an *analyzer) evalOuterScopes(top *Function, outer []OuterEntry) {
	var group *Scope
	for i, entry := range slices.Backward(outer) {
		if entry.Kind == OuterWith || entry.Kind == OuterEvalVars {
			s := an.push(KindEvalOuter, nil)
			b := &Binding{Name: entry.Name, Kind: BindOuter, Scope: s, Function: top, Outer: i, OuterOf: entry.Kind}
			s.Decls = append(s.Decls, b)
			s.Dynamic = b
			group = nil
			continue
		}
		key := entry.Name
		if entry.Kind == OuterSpecial {
			key = " " + key // No identifier matches it.
		}
		if group == nil || group.Names[key] != nil {
			group = an.push(KindEvalOuter, nil) // An inner entry shadows an outer one of the same name.
		}
		b := &Binding{
			Name: entry.Name, Kind: BindOuter, Scope: group, Function: top, Outer: i, OuterOf: entry.Kind,
			Uninit: entry.Uninit, Lexical: entry.Lexical,
		}
		if entry.Kind == OuterPrivate {
			b.Kind = BindPrivateName
		}
		group.Names[key] = b
		group.Decls = append(group.Decls, b)
	}
}
