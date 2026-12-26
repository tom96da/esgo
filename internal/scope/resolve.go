// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package scope

import (
	"github.com/tom96da/esgo/internal/chars"
	"github.com/tom96da/esgo/internal/syntax"
)

// resolve resolves an identifier to the binding of the innermost scope that declares it, and records the dynamic
// scopes on the way. A reference needs no check of the temporal dead zone where it provably follows the
// initialization, which is in the same function, after the end of the initialization, outside a switch and with no
// dynamic scope between.
func (an *analyzer) resolve(id *syntax.Identifier) {
	ref := &Reference{Function: an.fn}
	for s := an.cur; s != nil; s = s.Parent {
		if b := s.Names[id.Name]; b != nil {
			ref.Binding = b
			break
		}
		if s.Dynamic != nil {
			ref.Dynamic = append(ref.Dynamic, s.Dynamic)
		}
	}
	an.info.References[id] = ref
	b := ref.Binding
	if b == nil {
		return
	}
	if b.Kind == BindArguments {
		b.Function.ArgumentsUsed = true
	}
	ref.Check = b.Uninit && !an.initialized(b, ref, id.Start)
}

// initialized reports whether a reference at pos provably runs after the initialization of b.
func (an *analyzer) initialized(b *Binding, ref *Reference, pos syntax.Pos) bool {
	return b.Function == an.fn && b.InitEnd != 0 && pos >= b.InitEnd && len(ref.Dynamic) == 0 &&
		b.Scope.Kind != KindSwitch && b.Scope.Kind != KindScript && b.Kind != BindImport && b.Kind != BindOuter
}

// resolvePrivate resolves a private name, which the parser checked an enclosing class to declare.
func (an *analyzer) resolvePrivate(name *syntax.PrivateIdentifier) {
	for s := an.cur; s != nil; s = s.Parent {
		if b := s.Names[name.Name]; b != nil && b.Kind == BindPrivateName {
			an.info.Private[name] = b
			return
		}
	}
	an.fail(name.Start, "the private name "+chars.Quote(name.Name)+" is not declared by an enclosing class")
}
