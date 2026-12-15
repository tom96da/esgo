// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package syntax

import "github.com/tom96da/esgo/internal/chars"

// privateScope holds the private names that a class body declares and the references to private names in it, which
// AllPrivateIdentifiersValid checks once the body ends.
type privateScope struct {
	declared   map[string]privateDeclared
	references []privateReference
}

type privateDeclared struct {
	kind           ClassElementKind
	static         bool
	getter, setter bool
}

type privateReference struct {
	name string
	pos  Pos
}

// enterEvalPrivateNames makes the private names visible at a direct eval the outermost private scope.
func (p *parser) enterEvalPrivateNames(names []string) {
	if len(names) == 0 {
		return
	}
	scope := &privateScope{declared: make(map[string]privateDeclared, len(names))}
	for _, name := range names {
		scope.declared[name] = privateDeclared{}
	}
	p.classes = append(p.classes, scope)
}

// usePrivateName records a reference to a private name, which an enclosing class must declare.
func (p *parser) usePrivateName(name string, pos Pos) {
	if len(p.classes) == 0 {
		p.fail(pos, "the private name "+chars.Quote(name)+" is not declared by an enclosing class")
	}
	scope := p.classes[len(p.classes)-1]
	scope.references = append(scope.references, privateReference{name: name, pos: pos})
}

// resolvePrivateNames checks the references of a finished private scope. A name that the scope does not declare
// moves to the enclosing scope, and is an error in the outermost one.
func (p *parser) resolvePrivateNames(scope *privateScope, outermost bool) {
	for _, ref := range scope.references {
		if _, ok := scope.declared[ref.name]; ok {
			continue
		}
		if outermost {
			p.fail(ref.pos, "the private name "+chars.Quote(ref.name)+" is not declared by an enclosing class")
		}
		enclosing := p.classes[len(p.classes)-1]
		enclosing.references = append(enclosing.references, ref)
	}
}

// declarePrivateName applies the early errors of a private name that a class element declares, which are #constructor
// and a duplicate other than a getter and a setter of the same placement.
func (p *parser) declarePrivateName(scope *privateScope, name *PrivateIdentifier, kind ClassElementKind,
	static bool,
) {
	if name.Name == "#constructor" {
		p.fail(name.Start, `"#constructor" is not a valid private name`)
	}
	old, exists := scope.declared[name.Name]
	if !exists {
		scope.declared[name.Name] = privateDeclared{
			kind: kind, static: static, getter: kind == ElementGetter, setter: kind == ElementSetter,
		}
		return
	}
	accessor := old.kind == ElementGetter || old.kind == ElementSetter
	switch {
	case old.static == static && accessor && kind == ElementGetter && old.setter && !old.getter:
		old.getter = true
	case old.static == static && accessor && kind == ElementSetter && old.getter && !old.setter:
		old.setter = true
	default:
		p.fail(name.Start, "the private name "+chars.Quote(name.Name)+" is already declared")
	}
	scope.declared[name.Name] = old
}
