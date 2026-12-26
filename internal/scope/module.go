// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package scope

import (
	"github.com/tom96da/esgo/internal/chars"
	"github.com/tom96da/esgo/internal/syntax"
)

// declareImports declares the import bindings of a module before anything else.
func (an *analyzer) declareImports(prog *syntax.Program, top *Scope) {
	for _, s := range prog.Body {
		if d, ok := s.(*syntax.ImportDecl); ok {
			for _, id := range syntax.BoundNames(nil, d) {
				an.declare(top, id.Name, BindImport, true, id, id.Start)
			}
		}
	}
}

// checkExports applies the early errors that the ExportedNames of a module have a duplicate, and that an
// ExportedBinding is not declared.
func (an *analyzer) checkExports(prog *syntax.Program, top *Scope) {
	seen := map[string]bool{}
	for _, e := range prog.ExportEntries {
		if !e.Star {
			if seen[e.ExportName] {
				an.fail(e.Pos, "the export name "+chars.Quote(e.ExportName)+" is repeated")
			}
			seen[e.ExportName] = true
		}
		if e.ModuleRequest < 0 && top.Names[e.LocalName] == nil {
			an.fail(e.Pos, "the exported binding "+chars.Quote(e.LocalName)+" is not declared in the module")
		}
	}
}

func (an *analyzer) exportDefault(s *syntax.ExportDefault) {
	switch x := s.Value.(type) {
	case *syntax.Function:
		an.function(x)
	case *syntax.Class:
		an.class(x)
	case syntax.Expr:
		an.expr(x)
	}
}
