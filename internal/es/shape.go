// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import (
	"sync"
	"sync/atomic"

	"github.com/tom96da/esgo/internal/value"
)

// Attributes of a property.
const (
	AttrWritable     uint8 = 1 << iota // May be changed by assignment.
	AttrEnumerable                     // Listed by for-in and Object.keys.
	AttrConfigurable                   // May be deleted or redefined.
	AttrAccessor                       // The slot holds an accessor pair, and AttrWritable is unused.

	AttrDefault = AttrWritable | AttrEnumerable | AttrConfigurable
)

const (
	shapeExtensible uint8 = 1 << iota // Properties may be added.
	shapeUnique                       // Never shared, as the shape of a prototype must not be cached in another object.
)

// linearFindMax is the most properties a shape searches without its key index.
const linearFindMax = 8

type property struct {
	key   *value.Atom
	attrs uint8
}

type transitionKey struct {
	key   *value.Atom
	attrs uint8
	op    uint8
}

const (
	opAdd uint8 = iota
	opAttrs
	opPreventExtensions
	opRemove
)

type transition struct {
	key  transitionKey
	next *Shape
}

// Shape is an immutable description of an object's prototype, kind, extensibility and named properties, whose
// values sit in the object's slots in the order of props. Objects that gain the same properties in the same order
// share a shape. Shapes are process-wide.
type Shape struct {
	proto  *Object
	kind   *ObjectKind
	props  []property
	parent *Shape
	id     uint32
	flags  uint8

	transitions map[transitionKey]*Shape            // Guarded by shapeMu.
	last        atomic.Pointer[transition]          // Avoids shapeMu for a transition taken again right away.
	index       atomic.Pointer[map[*value.Atom]int] // Built on the first search of a shape over linearFindMax.
}

// shapeMu guards the transitions of every shape.
//
//nolint:gochecknoglobals // The shape tree is process-wide by design, shared by every agent.
var (
	shapeMu     sync.Mutex
	lastShapeID atomic.Uint32
)

func newShape(proto *Object, kind *ObjectKind, props []property, flags uint8) *Shape {
	return &Shape{proto: proto, kind: kind, props: props, id: lastShapeID.Add(1), flags: flags}
}

// rootShape returns the empty extensible shape for objects of kind with prototype proto. The roots of a prototype
// are kept on the prototype, which only its own agent touches, and the roots without a prototype on the agent. This
// keeps every allocation free of a process-wide lock, and no process-wide table holds an object.
func rootShape(c *Agent, proto *Object, kind *ObjectKind) *Shape {
	if proto == nil {
		if c.nullRoots == nil {
			c.nullRoots = map[*ObjectKind]*Shape{}
		}
		return rootIn(c.nullRoots, nil, kind)
	}
	ext := proto.extension()
	if kind != ordinaryKind {
		if ext.roots == nil {
			ext.roots = map[*ObjectKind]*Shape{}
		}
		return rootIn(ext.roots, proto, kind)
	}
	if ext.ordinaryRoot == nil {
		ext.ordinaryRoot = newShape(proto, kind, nil, shapeExtensible)
	}
	return ext.ordinaryRoot // Avoids the map lookup for the most common kind.
}

func rootIn(roots map[*ObjectKind]*Shape, proto *Object, kind *ObjectKind) *Shape {
	s := roots[kind]
	if s == nil {
		s = newShape(proto, kind, nil, shapeExtensible)
		roots[kind] = s
	}
	return s
}

func (s *Shape) Proto() *Object    { return s.proto }
func (s *Shape) Kind() *ObjectKind { return s.kind }
func (s *Shape) ID() uint32        { return s.id }

func (s *Shape) extensible() bool { return s.flags&shapeExtensible != 0 }

// find returns the position of key in props, and -1 if the shape has no such property.
func (s *Shape) find(key *value.Atom) int {
	if len(s.props) <= linearFindMax {
		for i := range s.props {
			if s.props[i].key == key {
				return i
			}
		}
		return -1
	}
	index := s.index.Load()
	if index == nil {
		m := make(map[*value.Atom]int, len(s.props))
		for i, p := range s.props {
			m[p.key] = i
		}
		index = &m
		s.index.Store(index)
	}
	if i, ok := (*index)[key]; ok {
		return i
	}
	return -1
}

// derive returns the shape that key leads to from s, building it with build on first use. A unique shape is never
// shared, so its successor is built every time.
func (s *Shape) derive(key transitionKey, build func() *Shape) *Shape {
	if t := s.last.Load(); t != nil && t.key == key {
		return t.next
	}
	if s.flags&shapeUnique != 0 {
		next := build()
		next.flags |= shapeUnique
		return next
	}
	shapeMu.Lock()
	next := s.transitions[key]
	if next == nil {
		next = build()
		if s.transitions == nil {
			s.transitions = map[transitionKey]*Shape{}
		}
		s.transitions[key] = next
	}
	shapeMu.Unlock()
	s.last.Store(&transition{key: key, next: next})
	return next
}

// withAdded leads to a shape whose new property takes the next slot.
func (s *Shape) withAdded(key *value.Atom, attrs uint8) *Shape {
	return s.derive(transitionKey{key: key, attrs: attrs, op: opAdd}, func() *Shape {
		props := make([]property, len(s.props), len(s.props)+1)
		copy(props, s.props)
		props = append(props, property{key: key, attrs: attrs})
		next := newShape(s.proto, s.kind, props, s.flags)
		next.parent = s
		return next
	})
}

// withAttrs leads to a shape in which the property at i keeps its slot.
func (s *Shape) withAttrs(i int, attrs uint8) *Shape {
	return s.derive(transitionKey{key: s.props[i].key, attrs: attrs, op: opAttrs}, func() *Shape {
		props := append([]property(nil), s.props...)
		props[i].attrs = attrs
		return newShape(s.proto, s.kind, props, s.flags)
	})
}

// withoutExtensions leads to a shape in which every property keeps its slot.
func (s *Shape) withoutExtensions() *Shape {
	return s.derive(transitionKey{op: opPreventExtensions}, func() *Shape {
		return newShape(s.proto, s.kind, s.props, s.flags&^shapeExtensible)
	})
}

// withRemoved returns the shape without the property at i, whose slot the object removes as well.
func (s *Shape) withRemoved(i int) *Shape {
	if i == len(s.props)-1 && s.parent != nil {
		return s.parent
	}
	return s.derive(transitionKey{key: s.props[i].key, op: opRemove}, func() *Shape {
		props := append(append([]property(nil), s.props[:i]...), s.props[i+1:]...)
		return newShape(s.proto, s.kind, props, s.flags)
	})
}

// withProto returns a shape like s with another prototype. It rebuilds the properties from the new root, so that
// objects that change their prototype the same way share shapes again.
func (s *Shape) withProto(c *Agent, proto *Object) *Shape {
	next := rootShape(c, proto, s.kind)
	for _, p := range s.props {
		next = next.withAdded(p.key, p.attrs)
	}
	if !s.extensible() {
		next = next.withoutExtensions()
	}
	if s.flags&shapeUnique != 0 {
		next = next.unique()
	}
	return next
}

// unique returns a copy of s that no other object shares.
func (s *Shape) unique() *Shape {
	return newShape(s.proto, s.kind, s.props, s.flags|shapeUnique)
}
