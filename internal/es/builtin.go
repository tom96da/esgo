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

// The definitions of the built-in objects. A definition is a package variable that the linker lays out complete, and
// each realm makes its own objects of it. The functions of a built-in object are methods of a Go type, whose value a
// call takes from the this value.

// Property is a property of a built-in object. It is a function when Method is set, an accessor when Getter or Setter
// is, and otherwise what Value says.
type Property[T any] struct {
	Name   string
	Symbol value.WellKnown // The key when Name is empty.
	Length int
	Method func(recv T, c *Agent, args []value.Value) value.Value
	Getter func(recv T, c *Agent) value.Value
	Setter func(recv T, c *Agent, v value.Value)
	// Value is a constant of Go, or one of the types of this file that stand for what a realm has or makes.
	Value any
	// Attrs are the attributes that differ from those the specification gives by default.
	Attrs PropertyAttrs
}

// Accessor is the value of an accessor property whose functions are intrinsics.
type Accessor struct{ Get, Set Intrinsic }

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
	DefaultAttrs     PropertyAttrs = iota // Writable and configurable, or configurable for an accessor.
	ConstantAttrs                         // None.
	ConfigurableOnly                      // Configurable.
	AllAttrs                              // Writable, enumerable and configurable.
)

// BuiltinObject is a built-in object that is no constructor, such as Math, or the prototype of a BuiltinClass.
type BuiltinObject[T any] struct {
	Name      string // How messages name the object. A prototype takes it from its class.
	Intrinsic Intrinsic
	Proto     Intrinsic // Its [[Prototype]], NoIntrinsic for %Object.prototype%, or NullProto.
	// New makes the object when it is not an ordinary one.
	New func(c *Agent, proto *Object) *Object
	// This returns the receiver of a call with the this value v, and false when v is not What. Without it, the
	// receiver is the zero T.
	This       func(c *Agent, v value.Value) (T, bool)
	What       string
	Properties []Property[T]
	Also       builtinMethods

	contents contents
}

// Methods are more properties of a BuiltinObject, whose methods take another receiver.
type Methods[T any] struct {
	This       func(c *Agent, v value.Value) (T, bool)
	What       string
	Properties []Property[T]
	Also       builtinMethods
}

// BuiltinConstructor is the constructor of a BuiltinClass.
type BuiltinConstructor[T any] struct {
	Intrinsic Intrinsic
	Proto     Intrinsic // Its [[Prototype]], or NoIntrinsic for %Function.prototype%.
	Length    int
	Self      T // The receiver of Construct, and of the methods when there is no This.
	// Construct runs a call or a construction. The new target is nil for a call.
	Construct  func(recv T, c *Agent, args []value.Value, newTarget *Object) value.Value
	This       func(c *Agent, v value.Value) (T, bool)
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
	This      func(c *Agent, v value.Value) (T, bool)
	What      string
	Method    func(recv T, c *Agent, args []value.Value) value.Value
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
	createConstructor(c *Agent, r *Realm, name string)
}

type builtinPrototype interface {
	createPrototype(c *Agent, r *Realm, name string)
}

// Create makes the objects of the realm r.
func (b *BuiltinClass) Create(c *Agent, r *Realm) {
	if b.Prototype != nil {
		b.Prototype.createPrototype(c, r, b.Name+".prototype")
	}
	b.Constructor.createConstructor(c, r, b.Name)
}

// Create makes the object of the realm r.
func (b *BuiltinObject[T]) Create(c *Agent, r *Realm) { b.createPrototype(c, r, b.Name) }

// Create makes the function of the realm r.
func (b *BuiltinFunction[T]) Create(c *Agent, r *Realm) {
	b.once.Do(func() {
		b.code = methodCode[T]{method: b.Method, this: b.This, object: b.Object, what: b.What, key: value.KeyFromGo(b.Name)}
		b.code.CallN = callMethod[T]
		b.content = content{v: GoString(b.Name).Value(), code: &b.code.Code, length: b.Length}
	})
	function := &r.newBuiltinFunction(c, &b.content).Object
	if b.Fixed {
		fixed := PropertyDescriptor{Has: HasWritable | HasEnumerable | HasConfigurable}
		function.DefineOwnProperty(c, keyLength, fixed)
		function.DefineOwnProperty(c, keyName, fixed)
		function.PreventExtensions(c)
	}
	r.SetIntrinsic(b.Intrinsic, function)
}

// createPrototype makes the object of the realm r, and leaves its properties to the first operation that observes
// them. The realm has the first objects already, as no object can be made without them.
func (b *BuiltinObject[T]) createPrototype(c *Agent, r *Realm, name string) {
	obj, proto := r.Intrinsic(b.Intrinsic), b.proto(r)
	switch {
	case obj == nil && b.New != nil:
		obj = b.New(c, proto)
	case obj == nil:
		obj = NewObject(c, proto)
	case obj.shape.proto != proto:
		definitionMistake("the [[Prototype]] of " + name + " is not the one it was made with")
	}
	r.SetIntrinsic(b.Intrinsic, obj)
	obj.MakePrototype()
	b.addProperties(r, obj, name)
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

// Extend gives obj, an object that the realm r has, the properties of the definition on the first operation that
// observes them, after those of the definitions that extended it before.
func (b *BuiltinObject[T]) Extend(r *Realm, obj *Object) { b.addProperties(r, obj, b.Name) }

// newObject returns a new object of the definition, which is the value of a property.
func (b *BuiltinObject[T]) newObject(c *Agent, r *Realm) *Object {
	obj := NewObject(c, b.proto(r))
	b.Extend(r, obj)
	return obj
}

func (b *BuiltinObject[T]) addProperties(r *Realm, obj *Object, name string) {
	var before func(c *Agent, obj *Object)
	if obj.flags&objectLazy != 0 {
		before = obj.ext.lazy
	}
	obj.SetLazy(func(c *Agent, obj *Object) {
		if before != nil {
			before(c, obj)
		}
		b.contents.once.Do(func() {
			all := Methods[T]{This: b.This, What: b.What, Properties: b.Properties, Also: b.Also}
			all.prepare(&b.contents, name)
		})
		b.contents.fill(c, r, obj)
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

func definitionMistake(what string) {
	panic("esgo: a definition of a built-in object is wrong: " + what) //nolint:forbidigo // a mistake in the engine
}

func (b *BuiltinConstructor[T]) createConstructor(c *Agent, r *Realm, name string) {
	b.once.Do(func() {
		b.code = constructorCode[T]{
			Code: Code{CallN: callConstructor[T], Construct: constructConstructor[T]}, self: b.Self, construct: b.Construct,
		}
	})
	parent := b.Proto
	if parent == NoIntrinsic {
		parent = FunctionPrototype
	}
	o := &NewFunction(c, r.defined(parent), &b.code.Code, r).Object
	r.SetIntrinsic(b.Intrinsic, o)
	o.SetLazy(func(c *Agent, o *Object) {
		b.contents.once.Do(func() {
			b.contents.add(keyLength, AttrConfigurable, content{v: value.Number(float64(b.Length))})
			b.contents.add(keyName, AttrConfigurable, content{v: GoString(name).Value()})
			prepare(&b.contents, name, b.Properties, b.This, b.What, b.Self)
		})
		b.contents.fill(c, r, o)
	})
}

// constructorCode is the code of a built-in constructor. Its Code comes first, so that a call finds it from the
// function object.
type constructorCode[T any] struct {
	Code

	self      T
	construct func(recv T, c *Agent, args []value.Value, newTarget *Object) value.Value
}

func callConstructor[T any](c *Agent, f *Function, _ value.Value, args []value.Value) value.Value {
	return constructConstructor[T](c, f, args, nil)
}

func constructConstructor[T any](c *Agent, f *Function, args []value.Value, newTarget *Object) value.Value {
	code := (*constructorCode[T])(unsafe.Pointer(f.Code))
	saved := c.Enter(f.Realm, 1)
	c.Safepoint() // Lets a loop that calls only built-ins be interrupted.
	v := code.construct(code.self, c, args, newTarget)
	c.Leave(saved, 1) // Avoids a defer per call, as Catch restores the depth and the realm after a throw.
	return v
}

// methodCode is the code of a built-in function. Its Code comes first, so that a call finds it from the function
// object.
type methodCode[T any] struct {
	Code

	self   T
	method func(recv T, c *Agent, args []value.Value) value.Value
	getter func(recv T, c *Agent) value.Value
	setter func(recv T, c *Agent, v value.Value)
	this   func(c *Agent, v value.Value) (T, bool)
	object string
	what   string
	key    value.Key
}

func callMethod[T any](c *Agent, f *Function, this value.Value, args []value.Value) value.Value {
	code := (*methodCode[T])(unsafe.Pointer(f.Code))
	saved := c.Enter(f.Realm, 1)
	c.Safepoint() // Lets a loop that calls only built-ins be interrupted.
	recv := code.self
	if code.this != nil {
		var ok bool
		if recv, ok = code.this(c, this); !ok {
			c.ThrowTypeError(NotA("the this value of "+code.functionName(), this, code.what))
		}
	}
	result := value.Undefined()
	switch {
	case code.method != nil:
		result = code.method(recv, c, args)
	case code.getter != nil:
		result = code.getter(recv, c)
	default:
		code.setter(recv, c, Argument(args, 0))
	}
	c.Leave(saved, 1) // Avoids a defer per call, as Catch restores the depth and the realm after a throw.
	return result
}

// functionName returns how a message names the function.
func (m *methodCode[T]) functionName() string {
	if m.key.IsSymbol() {
		return m.object + "[" + m.key.Atom().Str().ToGo() + "]"
	}
	return m.object + "." + m.key.Value().Str().ToGo()
}

// contents is what the objects that the realms make of one definition share.
type contents struct {
	once   sync.Once
	props  []property
	values []content
	index  map[*value.Atom]int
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
	newObject(c *Agent, r *Realm) *Object
}

func (t *contents) add(k value.Key, attrs uint8, v content) {
	t.props = append(t.props, property{key: k.Atom(), attrs: attrs})
	t.values = append(t.values, v)
}

// prepare adds props to t, with names as atoms, which only a running process has.
func prepare[T any](t *contents, object string, props []Property[T], this func(*Agent, value.Value) (T, bool),
	what string, self T,
) {
	n := len(t.props) + len(props)
	t.props = append(make([]property, 0, n), t.props...)
	t.values = append(make([]content, 0, n), t.values...)
	shared := methodCode[T]{Code: Code{CallN: callMethod[T]}, self: self, this: this, object: object, what: what}
	for i := range props {
		p := &props[i]
		shared.key = value.AtomKey(p.Symbol.Symbol())
		if p.Name != "" {
			shared.key = value.KeyFromGo(p.Name)
		}
		var has content
		if p.Method != nil || p.Getter != nil || p.Setter != nil {
			has = p.functions(shared)
		} else {
			has = t.contentOf(p.Value)
		}
		attrs := p.Attrs.bits(AttrWritable | AttrConfigurable)
		if has.accessor != nil {
			attrs = p.Attrs.bits(AttrConfigurable) | AttrAccessor
		}
		t.add(shared.key, attrs, has)
	}
	if n > linearFindMax {
		t.index = make(map[*value.Atom]int, n)
		for i, p := range t.props {
			t.index[p.key] = i
		}
	}
}

// functions returns the function or the accessor that p is, with code of its own made from shared.
func (p *Property[T]) functions(shared methodCode[T]) content {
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

func (a PropertyAttrs) bits(byDefault uint8) uint8 {
	switch a {
	case ConstantAttrs:
		return 0
	case ConfigurableOnly:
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
		return content{v: value.Number(constant)}
	case value.WellKnown:
		return content{v: value.FromSymbol(constant.Symbol())}
	case Intrinsic:
		return content{link: constant}
	case Accessor:
		return content{accessor: &accessorContent{get: content{link: constant.Get}, set: content{link: constant.Set}}}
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

// fill gives obj the properties of t. An object without any of its own takes them at once, with a shape that shares
// the keys and the index of t. Any other, such as a global object that a host extends, gets them one by one, as what
// it has differs between realms.
func (t *contents) fill(c *Agent, r *Realm, obj *Object) {
	slots := make([]value.Value, len(t.values))
	for i := range t.values {
		slots[i] = t.values[i].valueIn(c, r, slots)
	}
	if len(obj.shape.props) == 0 && !obj.shape.dictionary() {
		obj.shape = newShape(obj.shape.proto, obj.shape.kind, t.props, obj.shape.flags|shapeUnique)
		obj.shape.index = t.index
		obj.slots = slots
		return
	}
	for i, p := range t.props {
		desc := DataDescriptor(slots[i], p.attrs)
		if p.attrs&AttrAccessor != 0 {
			pair := pairOf(slots[i])
			desc = AccessorDescriptor(pair.get, pair.set, p.attrs&^AttrAccessor)
		}
		DefinePropertyOrThrow(c, obj, value.AtomKey(p.key), desc)
	}
}

// valueIn returns what the slot of a property holds for the realm r. The slots before it are filled.
func (p *content) valueIn(c *Agent, r *Realm, slots []value.Value) value.Value {
	switch {
	case p.code != nil:
		return r.newBuiltinFunction(c, p).Value()
	case p.accessor != nil:
		return pairValue(p.accessor.get.valueIn(c, r, slots), p.accessor.set.valueIn(c, r, slots))
	case p.same != 0:
		return slots[p.same-1]
	case p.link != NoIntrinsic:
		return r.defined(p.link).Value()
	case p.global:
		return r.global.Value()
	case p.object != nil:
		return p.object.newObject(c, r).Value()
	default:
		return p.v
	}
}

func (r *Realm) newBuiltinFunction(c *Agent, p *content) *Function {
	if r.builtinShape == nil {
		r.builtinShape = rootShape(c, r.defined(FunctionPrototype), functionKind).
			withAdded(keyLength.Atom(), AttrConfigurable).withAdded(keyName.Atom(), AttrConfigurable)
	}
	f := &Function{Code: p.code, Realm: r}
	f.shape = r.builtinShape
	f.inline[0], f.inline[1] = value.Number(float64(p.length)), p.v
	f.slots = f.inline[:2:functionSlots]
	return f
}
