// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import (
	"math"
	"strconv"
	"sync"
	"unsafe"

	"github.com/tom96da/esgo/internal/value"
)

// A definition of a built-in object is a package variable that the linker lays out complete, with methods of a Go type
// as its functions. A type ending in Base takes the types of the agent and of the values as A and V, which have the
// memory layout of the engine's agent and values.

type PropertyBase[T, A, V any] struct {
	Name   string
	Symbol value.WellKnown // The key when Name is empty.
	Length int
	Method func(recv T, a A, args []V) V // The arguments last only until the method returns.
	Getter func(recv T, a A) V
	Setter func(recv T, a A, v V)
	// Value is a constant of Go, or a value of one of the types that stand for what a realm has or makes.
	Value any
	// Attrs are the attributes that differ from those the specification gives by default.
	Attrs PropertyAttrs
}

// Property is a property of a built-in object. It is a function when Method is set, an accessor when Getter or Setter
// is, and otherwise what Value says.
type Property[T any] = PropertyBase[T, *Agent, value.Value]

// Accessor is the value of an accessor property whose functions are intrinsics.
type Accessor struct{ Getter, Setter Intrinsic }

// SameAs is the value of the earlier property of the name.
type SameAs string

// SpecialValue is a value that no constant of Go stands for.
type SpecialValue uint8

const (
	UndefinedValue SpecialValue = iota
	NaNValue
	InfinityValue
	NegativeInfinityValue
	GlobalThis // The global object of the realm.
)

// PropertyAttrs says which attributes a property of a built-in object has.
type PropertyAttrs uint8

const (
	DefaultAttrs      PropertyAttrs = iota // Writable and configurable, or configurable for an accessor.
	ConstantAttrs                          // None.
	ConfigurableAttrs                      // Configurable.
	AllAttrs                               // Writable, enumerable and configurable.
)

type BuiltinObjectBase[T, A, V any] struct {
	Name      string // How messages name the object. A prototype without one takes it from its class.
	Intrinsic Intrinsic
	Proto     Intrinsic // Its [[Prototype]], NoIntrinsic for %Object.prototype%, or NullProto.
	// New makes the object when it is not an ordinary one.
	New func(a A, proto *Object) *Object
	// This returns the receiver of a call with the this value v, and false when v is not What. Without it, the
	// receiver is the zero T.
	This       func(a A, v V) (T, bool)
	What       string
	Properties []PropertyBase[T, A, V]
	Also       builtinMethods

	contents contents
}

// BuiltinObject is a built-in object that is no constructor, such as Math, or the prototype of a built-in class.
type BuiltinObject[T any] BuiltinObjectBase[T, *Agent, value.Value]

type MethodsBase[T, A, V any] struct {
	This       func(a A, v V) (T, bool)
	What       string
	Properties []PropertyBase[T, A, V]
	Also       builtinMethods
}

// Methods are more properties of a built-in object, whose methods take another receiver.
type Methods[T any] MethodsBase[T, *Agent, value.Value]

// BuiltinConstructor is the constructor of a BuiltinClass.
type BuiltinConstructor[T any] struct {
	Intrinsic Intrinsic
	Proto     Intrinsic // Its [[Prototype]], or NoIntrinsic for %Function.prototype%.
	Length    int
	Self      T // The receiver of Construct, and of the methods when there is no This.
	// Construct runs a call or a construction. The new target is nil for a call.
	Construct  func(recv T, a *Agent, args []value.Value, newTarget *Object) value.Value
	This       func(a *Agent, v value.Value) (T, bool)
	What       string
	Properties []Property[T]

	once     sync.Once
	code     constructorCode[T]
	contents contents
}

// BuiltinClass is a built-in constructor with the object of its prototype property, which is nil when it has none.
type BuiltinClass struct {
	Name        string
	Constructor builtinConstructor
	Prototype   builtinPrototype
}

// BuiltinFunction is a built-in function that is an intrinsic of its own.
type BuiltinFunction[T any] struct {
	Object    string // How messages name the object that has the function.
	Intrinsic Intrinsic
	Name      string
	Length    int
	This      func(a *Agent, v value.Value) (T, bool)
	What      string
	Method    func(recv T, a *Agent, args []value.Value) value.Value
	Fixed     bool // Its length and name cannot change, and it is not extensible.

	once    sync.Once
	code    methodCode[T]
	content content
}

type builtinMethods interface {
	prepare(t *contents, object string)
}

func (m *Methods[T]) prepare(t *contents, object string) {
	prepare(t, object, m.Properties, m.This, m.What, *new(T))
	if m.Also != nil {
		m.Also.prepare(t, object)
	}
}

type builtinConstructor interface {
	createConstructor(a *Agent, r *Realm, name string)
}

type builtinPrototype interface {
	createPrototype(a *Agent, r *Realm, name string)
}

// Create makes the objects of the realm r.
func (b *BuiltinClass) Create(a *Agent, r *Realm) {
	if b.Prototype != nil {
		b.Prototype.createPrototype(a, r, b.Name+".prototype")
	}
	b.Constructor.createConstructor(a, r, b.Name)
}

// Create makes the object of the realm r.
func (b *BuiltinObject[T]) Create(a *Agent, r *Realm) { b.createPrototype(a, r, b.Name) }

// Create makes the function of the realm r.
func (b *BuiltinFunction[T]) Create(a *Agent, r *Realm) {
	b.once.Do(func() {
		b.code = methodCode[T]{method: b.Method, this: b.This, object: b.Object, what: b.What, key: value.KeyFromGo(b.Name)}
		b.code.CallN = callMethod[T]
		b.content = content{v: GoString(b.Name).Value(), code: &b.code.Code, length: b.Length}
	})
	function := &r.newBuiltinFunction(a, &b.content).Object
	if b.Fixed {
		fixed := PropertyDescriptor{Has: HasWritable | HasEnumerable | HasConfigurable}
		function.DefineOwnProperty(a, keyLength, fixed)
		function.DefineOwnProperty(a, keyName, fixed)
		function.PreventExtensions(a)
	}
	r.SetIntrinsic(b.Intrinsic, function)
}

func (r *Realm) newBuiltinFunction(a *Agent, p *content) *Function {
	if r.builtinShape == nil {
		r.builtinShape = rootShape(a, r.defined(FunctionPrototype), functionKind).
			withAdded(keyLength.Atom(), AttrConfigurable).withAdded(keyName.Atom(), AttrConfigurable)
	}
	f := &Function{Code: p.code, Realm: r}
	f.shape = r.builtinShape
	f.inline[0], f.inline[1] = value.Number(float64(p.length)), p.v
	f.slots = f.inline[:2:functionSlots]
	return f
}

// createPrototype makes the object of the realm r, unless the realm has it already, and leaves its properties to the
// first operation that observes them.
func (b *BuiltinObject[T]) createPrototype(a *Agent, r *Realm, name string) {
	if b.Name != "" {
		name = b.Name
	}
	obj, proto := r.Intrinsic(b.Intrinsic), b.proto(r)
	switch {
	case obj == nil && b.New != nil:
		obj = b.New(a, proto)
	case obj == nil:
		obj = OrdinaryObjectCreate(a, proto)
	case obj.shape.proto != proto:
		definitionMistake("the [[Prototype]] of " + name + " is not the one it was made with")
	}
	r.SetIntrinsic(b.Intrinsic, obj)
	obj.MakePrototype()
	b.addProperties(r, obj, name)
}

func definitionMistake(what string) {
	//nolint:forbidigo // a misuse that the author of a definition rules out
	panic("esgo: a definition of a built-in object is wrong: " + what)
}

// proto returns the [[Prototype]] of the object of the realm r.
func (b *BuiltinObject[T]) proto(r *Realm) *Object {
	if b.Proto == NullProto {
		return nil
	}
	if b.Proto == NoIntrinsic {
		return r.defined(ObjectPrototype)
	}
	return r.defined(b.Proto)
}

// Extend gives obj, an object that the realm r has, the properties of the definition. An ordinary object that is
// extensible and has none gets them when they are first observed, and another object gets them at once.
func (b *BuiltinObject[T]) Extend(r *Realm, obj *Object) {
	if obj.plain() && obj.shape.kind.DefineOwnProperty == nil && obj.shape.extensible() && len(obj.shape.props) == 0 &&
		!obj.shape.dictionary() {
		b.addProperties(r, obj, b.Name)
		return
	}
	a := r.AgentSignifier()
	obj.materialize(a)
	b.prepare(b.Name)
	b.contents.define(a, obj, b.contents.slotsIn(a, r))
}

// Check panics for a wrong definition at once, before any object gets its properties.
func (b *BuiltinObject[T]) Check() { b.prepare(b.Name) }

// newObject returns a new object of the definition, which is the value of a property.
func (b *BuiltinObject[T]) newObject(a *Agent, r *Realm) *Object {
	obj := OrdinaryObjectCreate(a, b.proto(r))
	b.Extend(r, obj)
	return obj
}

func (b *BuiltinObject[T]) addProperties(r *Realm, obj *Object, name string) {
	var before func(a *Agent, obj *Object)
	if obj.flags&objectLazy != 0 {
		before = obj.ext.lazy
	}
	obj.SetLazy(func(a *Agent, obj *Object) {
		if before != nil {
			before(a, obj)
		}
		b.prepare(name)
		b.contents.fill(a, r, obj)
	})
}

func (b *BuiltinObject[T]) prepare(name string) {
	b.contents.once.Do(func() {
		all := Methods[T]{This: b.This, What: b.What, Properties: b.Properties, Also: b.Also}
		all.prepare(&b.contents, name)
	})
}

// defined returns the intrinsic i that a definition names, which the realm must have by then.
func (r *Realm) defined(i Intrinsic) *Object {
	obj := r.Intrinsic(i)
	if obj == nil {
		definitionMistake("it names intrinsic " + strconv.Itoa(int(i)) + ", which the realm does not have yet")
	}
	return obj
}

func (b *BuiltinConstructor[T]) createConstructor(a *Agent, r *Realm, name string) {
	b.once.Do(func() {
		b.code = constructorCode[T]{
			Code: Code{CallN: callConstructor[T], Construct: constructConstructor[T]}, self: b.Self, construct: b.Construct,
		}
	})
	parent := b.Proto
	if parent == NoIntrinsic {
		parent = FunctionPrototype
	}
	o := &NewFunction(a, r.defined(parent), &b.code.Code, r).Object
	r.SetIntrinsic(b.Intrinsic, o)
	o.SetLazy(func(a *Agent, o *Object) {
		b.contents.once.Do(func() {
			b.contents.add(keyLength, AttrConfigurable, content{v: value.Number(float64(b.Length))})
			b.contents.add(keyName, AttrConfigurable, content{v: GoString(name).Value()})
			prepare(&b.contents, name, b.Properties, b.This, b.What, b.Self)
		})
		b.contents.fill(a, r, o)
	})
}

// constructorCode is the code of a built-in constructor. Its Code comes first, so that a call finds it from the
// function object.
type constructorCode[T any] struct {
	Code

	self      T
	construct func(recv T, a *Agent, args []value.Value, newTarget *Object) value.Value
}

func callConstructor[T any](a *Agent, f *Function, _ value.Value, args []value.Value) value.Value {
	return constructConstructor[T](a, f, args, nil)
}

func constructConstructor[T any](a *Agent, f *Function, args []value.Value, newTarget *Object) value.Value {
	code := (*constructorCode[T])(unsafe.Pointer(f.Code))
	saved := a.Enter(f.Realm, 1)
	a.Safepoint() // Lets a loop that calls only built-ins be interrupted.
	v := code.construct(code.self, a, args, newTarget)
	a.Leave(saved, 1) // Avoids a defer per call, as Catch restores the depth and the realm after a throw.
	return v
}

// methodCode is the code of a built-in function. Its Code comes first, so that a call finds it from the function
// object.
type methodCode[T any] struct {
	Code

	self   T
	method func(recv T, a *Agent, args []value.Value) value.Value
	getter func(recv T, a *Agent) value.Value
	setter func(recv T, a *Agent, v value.Value)
	this   func(a *Agent, v value.Value) (T, bool)
	object string
	what   string
	key    value.Key
}

func callMethod[T any](a *Agent, f *Function, this value.Value, args []value.Value) value.Value {
	code := (*methodCode[T])(unsafe.Pointer(f.Code))
	saved := a.Enter(f.Realm, 1)
	a.Safepoint() // Lets a loop that calls only built-ins be interrupted.
	recv := code.self
	if code.this != nil {
		var ok bool
		if recv, ok = code.this(a, this); !ok {
			a.ThrowTypeError(NotA("the this value of "+code.messageName(), this, code.what))
		}
	}
	result := value.Undefined()
	switch {
	case code.method != nil:
		result = code.method(recv, a, args)
	case code.getter != nil:
		result = code.getter(recv, a)
	default:
		code.setter(recv, a, Argument(args, 0))
	}
	a.Leave(saved, 1) // Avoids a defer per call, as Catch restores the depth and the realm after a throw.
	return result
}

// messageName returns how a message names the function.
func (m *methodCode[T]) messageName() string {
	if m.key.IsSymbol() {
		return m.object + "[" + m.key.Atom().Str().ToGo() + "]"
	}
	return m.object + "." + m.key.Value().Str().ToGo()
}

// contents is what the objects that the realms make of one definition share.
type contents struct {
	once   sync.Once
	props  []shapeProperty
	values []content
	places placeTable
}

// content is the value of a property. It is what the first of the fields after v that is set says, and v when none is.
type content struct {
	v        value.Value // The value, or the name of the function when code is set.
	code     *Code       // A function with this code and with length.
	length   int
	accessor *accessorContent // An accessor.
	same     int              // The value of an earlier property, counted from 1.
	link     Intrinsic        // The intrinsic of the realm.
	global   bool             // The global object of the realm.
	object   builtinValue     // A new object of the definition.
}

type accessorContent struct{ get, set content }

// builtinValue is a definition whose objects are the values of a property.
type builtinValue interface {
	newObject(a *Agent, r *Realm) *Object
}

func (t *contents) add(k value.Key, attrs uint8, v content) {
	t.props = append(t.props, shapeProperty{key: k.Atom(), attrs: attrs})
	t.values = append(t.values, v)
}

// prepare adds props to t, with names as atoms, which only a running process has.
func prepare[T any](t *contents, object string, props []Property[T], this func(*Agent, value.Value) (T, bool),
	what string, self T,
) {
	n := len(t.props) + len(props)
	t.props = append(make([]shapeProperty, 0, n), t.props...)
	t.values = append(make([]content, 0, n), t.values...)
	shared := methodCode[T]{Code: Code{CallN: callMethod[T]}, self: self, this: this, object: object, what: what}
	for i := range props {
		p := &props[i]
		switch {
		case p.Name != "":
			shared.key = value.KeyFromGo(p.Name)
		case p.Symbol != 0:
			shared.key = value.AtomKey(p.Symbol.Symbol())
		case object != "":
			definitionMistake("a property of " + object + " has neither Name nor Symbol")
		default:
			definitionMistake("a property has neither Name nor Symbol")
		}
		var has content
		if p.Method != nil || p.Getter != nil || p.Setter != nil {
			has = functionsOf(p, shared)
		} else {
			has = t.contentOf(p.Value)
		}
		attrs := p.Attrs.bits(AttrWritable | AttrConfigurable)
		if has.accessor != nil {
			attrs = p.Attrs.bits(AttrConfigurable) | AttrAccessor
		}
		t.add(shared.key, attrs, has)
	}
	t.places = newPlaceTable(t.props)
}

// functionsOf returns the function or the accessor that p is, with code of its own made from shared.
func functionsOf[T any](p *Property[T], shared methodCode[T]) content {
	function := func(code methodCode[T], prefix string, length int) content {
		name := functionName(nil, code.key.Value(), prefix)
		return content{v: name.Value(), code: &code.Code, length: length}
	}
	if p.Method != nil {
		shared.method = p.Method
		return function(shared, "", p.Length)
	}
	pair := &accessorContent{get: content{v: value.Undefined()}, set: content{v: value.Undefined()}}
	if p.Getter != nil {
		getter := shared
		getter.getter = p.Getter
		pair.get = function(getter, "get", 0)
	}
	if p.Setter != nil {
		setter := shared
		setter.setter = p.Setter
		pair.set = function(setter, "set", 1)
	}
	return content{accessor: pair}
}

func (attrs PropertyAttrs) bits(byDefault uint8) uint8 {
	switch attrs {
	case ConstantAttrs:
		return 0
	case ConfigurableAttrs:
		return AttrConfigurable
	case AllAttrs:
		return AttrDefault
	case DefaultAttrs:
	}
	return byDefault
}

// contentOf returns the content for the Value of a property.
func (t *contents) contentOf(v any) content {
	switch constant := v.(type) {
	case bool:
		return content{v: value.Bool(constant)}
	case string:
		return content{v: GoString(constant).Value()}
	case float64:
		return content{v: value.NumberFromBits(math.Float64bits(constant))}
	case value.WellKnown:
		return content{v: value.FromSymbol(constant.Symbol())}
	case Intrinsic:
		return content{link: constant}
	case Accessor:
		return content{accessor: &accessorContent{get: content{link: constant.Getter}, set: content{link: constant.Setter}}}
	case SpecialValue:
		return constant.content()
	case builtinValue:
		return content{object: constant}
	case SameAs:
		return t.sameAs(value.KeyFromGo(string(constant)).Atom())
	default:
		definitionMistake("a property has no value")
	}
	return content{}
}

func (v SpecialValue) content() content {
	switch v {
	case UndefinedValue:
		return content{v: value.Undefined()}
	case NaNValue:
		return content{v: value.NaN()}
	case InfinityValue:
		return content{v: value.Number(math.Inf(1))}
	case NegativeInfinityValue:
		return content{v: value.Number(math.Inf(-1))}
	case GlobalThis:
		return content{global: true}
	}
	return content{}
}

func (t *contents) sameAs(name *value.Atom) content {
	for i := range t.props {
		if t.props[i].key == name {
			return content{same: i + 1}
		}
	}
	definitionMistake("no earlier property has the name " + name.Str().ToGo())
	return content{}
}

// fill gives obj the properties of t. An extensible object without any shares the keys and the table of t, and another
// one gets them one by one.
func (t *contents) fill(a *Agent, r *Realm, obj *Object) {
	slots := t.slotsIn(a, r)
	if len(obj.shape.props) == 0 && !obj.shape.dictionary() && obj.shape.extensible() {
		obj.shape = newShape(obj.shape.proto, obj.shape.kind, t.props, obj.shape.flags|shapeUnique)
		obj.shape.places = t.places
		obj.slots = slots
		return
	}
	t.define(a, obj, slots)
}

// slotsIn returns what the slots of the properties hold for the realm r.
func (t *contents) slotsIn(a *Agent, r *Realm) []value.Value {
	slots := make([]value.Value, len(t.values))
	for i := range t.values {
		slots[i] = t.values[i].valueIn(a, r, slots)
	}
	return slots
}

// define gives obj the properties of t one by one, with the values in slots.
func (t *contents) define(a *Agent, obj *Object, slots []value.Value) {
	for i, p := range t.props {
		desc := DataDescriptor(slots[i], p.attrs)
		if p.attrs&AttrAccessor != 0 {
			pair := pairOf(slots[i])
			desc = AccessorDescriptor(pair.getter, pair.setter, p.attrs&^AttrAccessor)
		}
		DefinePropertyOrThrow(a, obj, value.AtomKey(p.key), desc)
	}
}

// valueIn returns what the slot of a property holds for the realm r. The slots before it are filled.
func (p *content) valueIn(a *Agent, r *Realm, slots []value.Value) value.Value {
	switch {
	case p.code != nil:
		return r.newBuiltinFunction(a, p).Value()
	case p.accessor != nil:
		return pairValue(p.accessor.get.valueIn(a, r, slots), p.accessor.set.valueIn(a, r, slots))
	case p.same != 0:
		return slots[p.same-1]
	case p.link != NoIntrinsic:
		return r.defined(p.link).Value()
	case p.global:
		return r.globalObject.Value()
	case p.object != nil:
		return p.object.newObject(a, r).Value()
	default:
		return p.v
	}
}
