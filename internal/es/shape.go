// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import (
	"sync/atomic"
	"weak"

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
	// Unique and changed in place, which keeps many changes from taking time and memory quadratic in the number of
	// properties. A deleted property leaves a hole whose key is nil.
	shapeDictionary
)

// linearFindMax is the most properties a shape searches without its key index, up to which comparing the atom
// pointers in turn is faster than the map.
const linearFindMax = 12

// dictionaryAfter is the number of properties past which an addition turns the shape into a dictionary. Past it, the
// chain of shapes of a layout, which grows with the square of its length, takes more memory than objects that share
// the layout lose as dictionaries.
const dictionaryAfter = 64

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
)

// Shape describes an object's prototype, kind, extensibility and named properties, whose values sit in the object's
// slots in the order of props. Objects that gain the same properties in the same order share a shape. A tree of shapes
// grows from a root on a prototype or on an agent, so only that agent touches it, and its transitions need no lock. A
// shape holds its parent, and its transitions hold their shapes weakly, so a shape that no object and no successor uses
// is freed. A shape never changes, apart from a dictionary shape, which belongs to one object and changes with it, so a
// cache keyed by shapes must not keep one.
type Shape struct {
	proto  *Object
	kind   *ObjectKind
	props  []property
	parent *Shape
	id     uint64
	flags  uint8
	holes  int // The deleted properties of a dictionary that props still holds.

	transitions map[transitionKey]weak.Pointer[Shape]
	sweepAt     int // The size of transitions at which the transitions to freed shapes are removed.
	// The transition taken last, which avoids the map for a run of objects built alike.
	lastKey  transitionKey
	lastNext *Shape
	index    map[*value.Atom]int // Built on the first search of a shape over linearFindMax.
}

// lastShapeID numbers the shapes of every agent, so that an ID names one shape in the process. It is 64 bits wide, as
// shapes are freed and made again without end.
//
//nolint:gochecknoglobals // shape IDs are unique in the process, across agents
var lastShapeID atomic.Uint64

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
func (s *Shape) ID() uint64        { return s.id }

func (s *Shape) extensible() bool { return s.flags&shapeExtensible != 0 }

// find returns the position of key in props, and -1 if the shape has no such property.
func (s *Shape) find(key *value.Atom) int {
	if s.index == nil && len(s.props) <= linearFindMax {
		for i := range s.props {
			if s.props[i].key == key {
				return i
			}
		}
		return -1
	}
	if s.index == nil {
		s.buildIndex()
	}
	if i, ok := s.index[key]; ok {
		return i
	}
	return -1
}

func (s *Shape) buildIndex() {
	s.index = make(map[*value.Atom]int, len(s.props))
	for i, p := range s.props {
		if p.key != nil {
			s.index[p.key] = i
		}
	}
}

func (s *Shape) dictionary() bool { return s.flags&shapeDictionary != 0 }

// toDictionary returns a dictionary shape with the properties of s.
func (s *Shape) toDictionary() *Shape {
	// Avoids a copy of the properties at each of the next additions.
	props := make([]property, len(s.props), 2*len(s.props)+1)
	copy(props, s.props)
	d := newShape(s.proto, s.kind, props, s.flags|shapeUnique|shapeDictionary)
	d.buildIndex()
	return d
}

// derive returns the shape that key leads to from s, building it with build on first use. A unique shape is never
// shared, so its successor is built every time.
func (s *Shape) derive(key transitionKey, build func() *Shape) *Shape {
	if s.lastNext != nil && s.lastKey == key {
		return s.lastNext
	}
	if s.flags&shapeUnique != 0 {
		next := build()
		next.flags |= shapeUnique
		return next
	}
	next := s.transitions[key].Value()
	if next == nil {
		next = build()
		s.addTransition(key, next)
	}
	s.lastKey, s.lastNext = key, next
	return next
}

// minSweep is the size of a transition map below which it is never swept, as a sweep of a few entries costs more than
// the entries.
const minSweep = 8

// addTransition records the transition to next, and removes the transitions to freed shapes each time the map has
// doubled since the last sweep, which keeps a sweep's cost to about one step per added transition. A removed entry
// also stops holding its key's atom.
func (s *Shape) addTransition(key transitionKey, next *Shape) {
	if s.transitions == nil {
		s.transitions = map[transitionKey]weak.Pointer[Shape]{}
	}
	if len(s.transitions) >= max(s.sweepAt, minSweep) {
		for k, w := range s.transitions {
			if w.Value() == nil {
				delete(s.transitions, k)
			}
		}
		s.sweepAt = len(s.transitions) << 1
	}
	s.transitions[key] = weak.Make(next)
}

// withAdded leads to a shape whose new property takes the next slot.
func (s *Shape) withAdded(key *value.Atom, attrs uint8) *Shape {
	if !s.dictionary() && len(s.props) >= dictionaryAfter {
		s = s.toDictionary()
	}
	if s.dictionary() {
		s.index[key] = len(s.props)
		s.props = append(s.props, property{key: key, attrs: attrs})
		return s
	}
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
	if s.dictionary() {
		s.props[i].attrs = attrs
		return s
	}
	return s.derive(transitionKey{key: s.props[i].key, attrs: attrs, op: opAttrs}, func() *Shape {
		props := append([]property(nil), s.props...)
		props[i].attrs = attrs
		return newShape(s.proto, s.kind, props, s.flags)
	})
}

// withoutExtensions leads to a shape in which every property keeps its slot.
func (s *Shape) withoutExtensions() *Shape {
	if s.dictionary() {
		s.flags &^= shapeExtensible
		return s
	}
	return s.derive(transitionKey{op: opPreventExtensions}, func() *Shape {
		return newShape(s.proto, s.kind, s.props, s.flags&^shapeExtensible)
	})
}

// withRemoved returns the shape without the property at i. The last property added goes back to the parent shape,
// and the object removes its slot. Another one leaves a hole in a dictionary, and the object clears its slot.
func (s *Shape) withRemoved(i int) *Shape {
	if !s.dictionary() && i == len(s.props)-1 && s.parent != nil {
		return s.parent
	}
	if !s.dictionary() {
		s = s.toDictionary()
	}
	delete(s.index, s.props[i].key)
	s.props[i] = property{}
	s.holes++
	return s
}

// withProto returns a shape like s with another prototype. It rebuilds the properties from the new root, so that
// objects that change their prototype the same way share shapes again.
func (s *Shape) withProto(c *Agent, proto *Object) *Shape {
	if s.dictionary() {
		s.proto = proto
		return s
	}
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
	if s.dictionary() {
		return s
	}
	return newShape(s.proto, s.kind, s.props, s.flags|shapeUnique)
}
