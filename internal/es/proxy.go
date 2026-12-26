// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import (
	"slices"

	"github.com/tom96da/esgo/internal/value"
)

// Proxy Object Internal Methods and Internal Slots (10.5).

// proxy is a Proxy exotic object. Its target and its handler are nil once it is revoked.
type proxy struct {
	Object

	target, handler *Object
}

//nolint:gochecknoglobals // a kind is a fixed table that every agent shares
var (
	proxyKind            = newProxyKind(nil, nil)
	callableProxyKind    = newProxyKind(proxyCall, nil)
	constructorProxyKind = newProxyKind(proxyCall, proxyConstruct)
)

func newProxyKind(
	call func(a *Agent, o *Object, this value.Value, args []value.Value) value.Value,
	construct func(a *Agent, o *Object, args []value.Value, newTarget *Object) value.Value,
) *ObjectKind {
	return &ObjectKind{
		Name:              "Proxy",
		GetPrototypeOf:    proxyGetPrototypeOf,
		SetPrototypeOf:    proxySetPrototypeOf,
		IsExtensible:      proxyIsExtensible,
		PreventExtensions: proxyPreventExtensions,
		GetOwnProperty:    proxyGetOwnProperty,
		DefineOwnProperty: proxyDefineOwnProperty,
		HasProperty:       proxyHasProperty,
		Get:               proxyGet,
		Set:               proxySet,
		Delete:            proxyDelete,
		OwnPropertyKeys:   proxyOwnPropertyKeys,
		Call:              call,
		Construct:         construct,
		proxy:             true,
	}
}

//nolint:gochecknoglobals // the names of the traps, interned once for the process
var (
	keyGetPrototypeOf           = value.KeyFromGo("getPrototypeOf")
	keySetPrototypeOf           = value.KeyFromGo("setPrototypeOf")
	keyIsExtensible             = value.KeyFromGo("isExtensible")
	keyPreventExtensions        = value.KeyFromGo("preventExtensions")
	keyGetOwnPropertyDescriptor = value.KeyFromGo("getOwnPropertyDescriptor")
	keyDefineProperty           = value.KeyFromGo("defineProperty")
	keyHas                      = value.KeyFromGo("has")
	keyDeleteProperty           = value.KeyFromGo("deleteProperty")
	keyOwnKeys                  = value.KeyFromGo("ownKeys")
	keyApply                    = value.KeyFromGo("apply")
	keyConstruct                = value.KeyFromGo("construct")
)

// proxyOperation is an internal method of a proxy that runs. The trap is undefined when the target runs the method
// instead.
type proxyOperation struct {
	target, handler *Object
	trap            value.Value
}

// enterProxy starts the internal method of o whose trap is called name, and leave ends it.
func enterProxy(a *Agent, o *Object, name value.Key) proxyOperation {
	a.Enter(a.realm, 1) // Bounds the nesting of proxies, which takes Go stack without a call of the program.
	for {               // Keeps a chain of proxies that lack the trap from taking Go stack.
		a.Safepoint()
		p := validateNonRevokedProxy(a, o)
		call := proxyOperation{target: p.target, handler: p.handler}
		call.trap = GetMethod(a, call.handler.Value(), name, "", "the handler of the proxy", nil)
		if !call.trap.IsUndefined() || !call.target.shape.kind.proxy {
			return call
		}
		o = call.target
	}
}

func (*proxyOperation) leave(a *Agent) { a.Leave(a.realm, 1) }

// run calls the trap with the target and args.
func (call *proxyOperation) run(a *Agent, args ...value.Value) value.Value {
	mark := a.Stack.Mark()
	list := a.Stack.Alloc(1 + len(args)) // Avoids a list on the heap for each call.
	list[0] = call.target.Value()
	copy(list[1:], args)
	result := Call(a, call.trap, call.handler.Value(), list...)
	a.Stack.Release(mark)
	a.CodeRan = true
	return result
}

func proxyGetPrototypeOf(a *Agent, o *Object) *Object {
	call := enterProxy(a, o, keyGetPrototypeOf)
	if call.trap.IsUndefined() {
		proto := call.target.GetPrototypeOf(a)
		call.leave(a)
		return proto
	}
	result := call.run(a)
	proto := ObjectOf(result)
	if proto == nil && !result.IsNull() {
		a.ThrowTypeError(NotA("the result of the getPrototypeOf trap", result, "an object or null"))
	}
	if !call.target.IsExtensible(a) && call.target.GetPrototypeOf(a) != proto {
		a.ThrowTypeError("the getPrototypeOf trap must return the prototype of a target that is not extensible")
	}
	call.leave(a)
	return proto
}

func proxySetPrototypeOf(a *Agent, o, proto *Object) bool {
	call := enterProxy(a, o, keySetPrototypeOf)
	if call.trap.IsUndefined() {
		ok := call.target.SetPrototypeOf(a, proto)
		call.leave(a)
		return ok
	}
	v := value.Null()
	if proto != nil {
		v = proto.Value()
	}
	ok := ToBoolean(call.run(a, v))
	if ok && !call.target.IsExtensible(a) && call.target.GetPrototypeOf(a) != proto {
		a.ThrowTypeError("the setPrototypeOf trap cannot report a new prototype of a target that is not extensible")
	}
	call.leave(a)
	return ok
}

func proxyIsExtensible(a *Agent, o *Object) bool {
	call := enterProxy(a, o, keyIsExtensible)
	if call.trap.IsUndefined() {
		extensible := call.target.IsExtensible(a)
		call.leave(a)
		return extensible
	}
	extensible := ToBoolean(call.run(a))
	if call.target.IsExtensible(a) != extensible {
		a.ThrowTypeError("the isExtensible trap must return whether the target is extensible")
	}
	call.leave(a)
	return extensible
}

func proxyPreventExtensions(a *Agent, o *Object) bool {
	call := enterProxy(a, o, keyPreventExtensions)
	if call.trap.IsUndefined() {
		ok := call.target.PreventExtensions(a)
		call.leave(a)
		return ok
	}
	ok := ToBoolean(call.run(a))
	if ok && call.target.IsExtensible(a) {
		a.ThrowTypeError("the preventExtensions trap cannot report success while the target is extensible")
	}
	call.leave(a)
	return ok
}

func proxyGetOwnProperty(a *Agent, o *Object, k value.Key) (PropertyDescriptor, bool) {
	call := enterProxy(a, o, keyGetOwnPropertyDescriptor)
	if call.trap.IsUndefined() {
		desc, ok := call.target.GetOwnProperty(a, k)
		call.leave(a)
		return desc, ok
	}
	result := call.run(a, k.Value())
	if !result.IsObject() && !result.IsUndefined() {
		a.ThrowTypeError(NotA("the result of the getOwnPropertyDescriptor trap", result, "an object or undefined"))
	}
	if result.IsUndefined() {
		checkDenied(a, call.target, k, "getOwnPropertyDescriptor")
		call.leave(a)
		return PropertyDescriptor{}, false
	}
	current, found := call.target.GetOwnProperty(a, k)
	extensible := call.target.IsExtensible(a)
	desc := completePropertyDescriptor(
		ToPropertyDescriptor(a, result, "the result of the getOwnPropertyDescriptor trap", nil))
	if !isCompatiblePropertyDescriptor(extensible, desc, current, found) {
		throwIncompatible(a, "getOwnPropertyDescriptor", k)
	}
	if desc.Attrs&AttrConfigurable == 0 {
		becomesReadOnly := desc.IsData() && desc.Attrs&AttrWritable == 0 && current.Attrs&AttrWritable != 0
		if !found || current.Attrs&AttrConfigurable != 0 || becomesReadOnly {
			throwIncompatible(a, "getOwnPropertyDescriptor", k)
		}
	}
	call.leave(a)
	return desc, true
}

// checkDenied throws TypeError when target has the property k and must show it, though the trap denies it.
func checkDenied(a *Agent, target *Object, k value.Key, trap string) {
	current, found := target.GetOwnProperty(a, k)
	if found && (current.Attrs&AttrConfigurable == 0 || !target.IsExtensible(a)) {
		throwDenied(a, trap, k)
	}
}

// throwDenied throws TypeError for a trap that denies the property k that the target still has and must show.
func throwDenied(a *Agent, trap string, k value.Key) {
	a.ThrowTypeError("the " + trap + " trap cannot deny the property " + QuoteKey(k) + " that the target still has")
}

// throwIncompatible throws TypeError for a trap that describes the property k as the target cannot have it.
func throwIncompatible(a *Agent, trap string, k value.Key) {
	a.ThrowTypeError("the " + trap + " trap describes the property " + QuoteKey(k) + " as the target cannot have it")
}

func proxyDefineOwnProperty(a *Agent, o *Object, k value.Key, desc PropertyDescriptor) bool {
	call := enterProxy(a, o, keyDefineProperty)
	if call.trap.IsUndefined() {
		ok := call.target.DefineOwnProperty(a, k, desc)
		call.leave(a)
		return ok
	}
	ok := ToBoolean(call.run(a, k.Value(), FromPropertyDescriptor(a, desc).Value()))
	if ok {
		checkDefined(a, call.target, k, desc)
	}
	call.leave(a)
	return ok
}

// checkDefined throws TypeError when target cannot have got the property k with desc, as the defineProperty trap
// reports.
func checkDefined(a *Agent, target *Object, k value.Key, desc PropertyDescriptor) {
	current, found := target.GetOwnProperty(a, k)
	extensible := target.IsExtensible(a)
	if !isCompatiblePropertyDescriptor(extensible, desc, current, found) {
		throwIncompatible(a, "defineProperty", k)
	}
	if desc.has(HasConfigurable) && desc.Attrs&AttrConfigurable == 0 &&
		(!found || current.Attrs&AttrConfigurable != 0) {
		throwIncompatible(a, "defineProperty", k)
	}
	if found && current.IsData() && current.Attrs&(AttrConfigurable|AttrWritable) == AttrWritable &&
		desc.has(HasWritable) && desc.Attrs&AttrWritable == 0 {
		throwIncompatible(a, "defineProperty", k)
	}
}

func proxyHasProperty(a *Agent, o *Object, k value.Key) bool {
	call := enterProxy(a, o, keyHas)
	if call.trap.IsUndefined() {
		has := call.target.HasProperty(a, k)
		call.leave(a)
		return has
	}
	has := ToBoolean(call.run(a, k.Value()))
	if !has {
		checkDenied(a, call.target, k, "has")
	}
	call.leave(a)
	return has
}

func proxyGet(a *Agent, o *Object, k value.Key, receiver value.Value) value.Value {
	call := enterProxy(a, o, keyGet)
	if call.trap.IsUndefined() {
		v := call.target.Get(a, k, receiver)
		call.leave(a)
		return v
	}
	result := call.run(a, k.Value(), receiver)
	if current, found := call.target.nonConfigurableProperty(a, k); found {
		isConstant := current.IsData() && current.Attrs&AttrWritable == 0
		if isConstant && !value.SameValue(result, current.Value) ||
			current.IsAccessor() && current.Getter.IsUndefined() && !result.IsUndefined() {
			a.ThrowTypeError("the get trap must return the value that the property " + QuoteKey(k) +
				" of the target has and cannot change")
		}
	}
	call.leave(a)
	return result
}

// nonConfigurableProperty returns the own property k when there is one that is not configurable.
func (o *Object) nonConfigurableProperty(a *Agent, k value.Key) (PropertyDescriptor, bool) {
	if !o.mayHaveNonConfigurable(k) {
		return PropertyDescriptor{}, false // Avoids a descriptor for the most common properties.
	}
	desc, ok := o.GetOwnProperty(a, k)
	return desc, ok && desc.Attrs&AttrConfigurable == 0
}

// mayHaveNonConfigurable is false when the shape or the dense elements of o show that it has no own property k, or a
// configurable one.
func (o *Object) mayHaveNonConfigurable(k value.Key) bool {
	if !o.plain() {
		return true
	}
	if k.IsIndex() {
		dense := o.elems.slice()
		return int64(k.Index()) >= int64(len(dense)) || dense[k.Index()].IsHole()
	}
	i := o.shape.find(k.Atom())
	return i >= 0 && o.shape.props[i].attrs&AttrConfigurable == 0
}

func proxySet(a *Agent, o *Object, k value.Key, val, receiver value.Value) bool {
	call := enterProxy(a, o, keySet)
	if call.trap.IsUndefined() {
		ok := call.target.Set(a, k, val, receiver)
		call.leave(a)
		return ok
	}
	ok := ToBoolean(call.run(a, k.Value(), val, receiver))
	if ok {
		if current, found := call.target.nonConfigurableProperty(a, k); found {
			isConstant := current.IsData() && current.Attrs&AttrWritable == 0
			if isConstant && !value.SameValue(val, current.Value) || current.IsAccessor() && current.Setter.IsUndefined() {
				a.ThrowTypeError("the set trap cannot report a new value of the property " + QuoteKey(k) +
					" that the target cannot change")
			}
		}
	}
	call.leave(a)
	return ok
}

func proxyDelete(a *Agent, o *Object, k value.Key) bool {
	call := enterProxy(a, o, keyDeleteProperty)
	if call.trap.IsUndefined() {
		ok := call.target.Delete(a, k)
		call.leave(a)
		return ok
	}
	ok := ToBoolean(call.run(a, k.Value()))
	if ok {
		checkDenied(a, call.target, k, "deleteProperty")
	}
	call.leave(a)
	return ok
}

func proxyOwnPropertyKeys(a *Agent, o *Object) []value.Key {
	call := enterProxy(a, o, keyOwnKeys)
	if call.trap.IsUndefined() {
		keys := call.target.OwnPropertyKeys(a)
		call.leave(a)
		return keys
	}
	keys := readOwnKeys(a, call.run(a))
	checkOwnKeys(a, call.target, keys)
	call.leave(a)
	return keys
}

// readOwnKeys returns the property keys in list, the array-like object that an ownKeys trap returned.
func readOwnKeys(a *Agent, list value.Value) []value.Key {
	o := ObjectOf(list)
	if o == nil {
		a.ThrowTypeError(NotA("the result of the ownKeys trap", list, "an object"))
	}
	var keys []value.Key
	n := LengthOfArrayLike(a, o)
	for i := float64(0); i < n; i++ {
		a.Safepoint()
		element := o.Get(a, value.KeyFromNumber(i), list)
		if !element.IsString() && !element.IsSymbol() {
			a.ThrowTypeError(NotA("a key of the ownKeys trap", element, "a string or a symbol"))
		}
		keys = append(keys, ToPropertyKey(a, element))
	}
	return keys
}

// checkOwnKeys throws TypeError when keys repeats a key or cannot be the own keys of target, as the ownKeys trap
// reports.
func checkOwnKeys(a *Agent, target *Object, keys []value.Key) {
	unchecked := make(map[value.Key]bool, len(keys))
	for _, k := range keys {
		if unchecked[k] {
			a.ThrowTypeError("the ownKeys trap cannot return the key " + QuoteKey(k) + " twice")
		}
		unchecked[k] = true
	}
	extensible := target.IsExtensible(a)
	var configurable, fixed []value.Key
	for _, k := range target.OwnPropertyKeys(a) {
		a.Safepoint()
		if desc, ok := target.GetOwnProperty(a, k); ok && desc.Attrs&AttrConfigurable == 0 {
			fixed = append(fixed, k)
		} else {
			configurable = append(configurable, k)
		}
	}
	required := fixed
	if !extensible {
		required = append(required, configurable...)
	}
	for _, k := range required {
		if !unchecked[k] {
			throwDenied(a, "ownKeys", k)
		}
		delete(unchecked, k)
	}
	if !extensible && len(unchecked) > 0 {
		a.ThrowTypeError("the ownKeys trap cannot add a key to those of a target that is not extensible")
	}
}

func proxyCall(a *Agent, o *Object, this value.Value, args []value.Value) value.Value {
	call := enterProxy(a, o, keyApply)
	if call.trap.IsUndefined() {
		result := Call(a, call.target.Value(), this, args...)
		call.leave(a)
		return result
	}
	list := CreateArrayFromList(a, slices.Clone(args)) // The array keeps the list, and args may be on the value stack.
	result := call.run(a, this, list.Value())
	call.leave(a)
	return result
}

func proxyConstruct(a *Agent, o *Object, args []value.Value, newTarget *Object) value.Value {
	call := enterProxy(a, o, keyConstruct)
	if call.trap.IsUndefined() {
		result := Construct(a, call.target, args, newTarget)
		call.leave(a)
		return result
	}
	list := CreateArrayFromList(a, slices.Clone(args)) // The array keeps the list, and args may be on the value stack.
	result := call.run(a, list.Value(), newTarget.Value())
	if !result.IsObject() {
		a.ThrowTypeError(NotA("the result of the construct trap", result, "an object"))
	}
	call.leave(a)
	return result
}

// validateNonRevokedProxy is ValidateNonRevokedProxy, which returns o as a proxy.
func validateNonRevokedProxy(a *Agent, o *Object) *proxy {
	p := As[proxy](o)
	if p.target == nil {
		a.ThrowTypeError("a proxy that was revoked cannot be used")
	}
	return p
}

// ProxyCreate is ProxyCreate.
func ProxyCreate(a *Agent, target, handler value.Value, name string) *Object {
	if !target.IsObject() {
		a.ThrowTypeError(NotA("the target of "+name, target, "an object"))
	}
	if !handler.IsObject() {
		a.ThrowTypeError(NotA("the handler of "+name, handler, "an object"))
	}
	p := &proxy{target: ObjectOf(target), handler: ObjectOf(handler)}
	kind := proxyKind
	switch {
	case p.target.IsConstructor():
		kind = constructorProxyKind
	case p.target.IsCallable():
		kind = callableProxyKind
	}
	return &Create(a, nil, kind, p).Object
}

// RevokeProxy takes the target and the handler from the proxy o.
func RevokeProxy(o *Object) {
	p := As[proxy](o)
	p.target, p.handler = nil, nil
}
