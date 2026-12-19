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
	callableProxyKind    = newProxyKind(callProxy, nil)
	constructorProxyKind = newProxyKind(callProxy, constructProxy)
)

func newProxyKind(
	call func(c *Agent, o *Object, this value.Value, args []value.Value) value.Value,
	construct func(c *Agent, o *Object, args []value.Value, newTarget *Object) value.Value,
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

// enterProxy starts the internal method of obj whose trap is called name, and leave ends it.
func enterProxy(c *Agent, obj *Object, name value.Key) proxyOperation {
	c.Enter(c.realm, 1) // Bounds the nesting of proxies, which takes Go stack without a call of the program.
	for {               // Keeps a chain of proxies that lack the trap from taking Go stack.
		c.Safepoint()
		p := validateNonRevokedProxy(c, obj)
		call := proxyOperation{target: p.target, handler: p.handler}
		call.trap = GetMethod(c, call.handler.Value(), name)
		if !call.trap.IsUndefined() || !call.target.shape.kind.proxy {
			return call
		}
		obj = call.target
	}
}

func (*proxyOperation) leave(c *Agent) { c.Leave(c.realm, 1) }

// run calls the trap with the target and args.
func (call *proxyOperation) run(c *Agent, args ...value.Value) value.Value {
	mark := c.Stack.Mark()
	list := c.Stack.Alloc(1 + len(args)) // Avoids a list on the heap for each call.
	list[0] = call.target.Value()
	copy(list[1:], args)
	result := Call(c, call.trap, call.handler.Value(), list...)
	c.Stack.Release(mark)
	c.CodeRan = true
	return result
}

func proxyGetPrototypeOf(c *Agent, o *Object) *Object {
	call := enterProxy(c, o, keyGetPrototypeOf)
	if call.trap.IsUndefined() {
		proto := call.target.GetPrototypeOf(c)
		call.leave(c)
		return proto
	}
	result := call.run(c)
	proto := ObjectOf(result)
	if proto == nil && !result.IsNull() {
		c.ThrowTypeError(NotA("the result of the getPrototypeOf trap", result, "an object or null"))
	}
	if !call.target.IsExtensible(c) && call.target.GetPrototypeOf(c) != proto {
		c.ThrowTypeError("the getPrototypeOf trap must return the prototype of the target, which is not extensible")
	}
	call.leave(c)
	return proto
}

func proxySetPrototypeOf(c *Agent, o, proto *Object) bool {
	call := enterProxy(c, o, keySetPrototypeOf)
	if call.trap.IsUndefined() {
		ok := call.target.SetPrototypeOf(c, proto)
		call.leave(c)
		return ok
	}
	v := value.Null()
	if proto != nil {
		v = proto.Value()
	}
	ok := ToBoolean(call.run(c, v))
	if ok && !call.target.IsExtensible(c) && call.target.GetPrototypeOf(c) != proto {
		c.ThrowTypeError("the setPrototypeOf trap cannot report a new prototype of the target, which is not extensible")
	}
	call.leave(c)
	return ok
}

func proxyIsExtensible(c *Agent, o *Object) bool {
	call := enterProxy(c, o, keyIsExtensible)
	if call.trap.IsUndefined() {
		extensible := call.target.IsExtensible(c)
		call.leave(c)
		return extensible
	}
	extensible := ToBoolean(call.run(c))
	if call.target.IsExtensible(c) != extensible {
		c.ThrowTypeError("the isExtensible trap must return whether the target is extensible")
	}
	call.leave(c)
	return extensible
}

func proxyPreventExtensions(c *Agent, o *Object) bool {
	call := enterProxy(c, o, keyPreventExtensions)
	if call.trap.IsUndefined() {
		ok := call.target.PreventExtensions(c)
		call.leave(c)
		return ok
	}
	ok := ToBoolean(call.run(c))
	if ok && call.target.IsExtensible(c) {
		c.ThrowTypeError("the preventExtensions trap cannot report success while the target is extensible")
	}
	call.leave(c)
	return ok
}

func proxyGetOwnProperty(c *Agent, o *Object, k value.Key) (PropertyDescriptor, bool) {
	call := enterProxy(c, o, keyGetOwnPropertyDescriptor)
	if call.trap.IsUndefined() {
		desc, ok := call.target.GetOwnProperty(c, k)
		call.leave(c)
		return desc, ok
	}
	result := call.run(c, k.Value())
	if !result.IsObject() && !result.IsUndefined() {
		c.ThrowTypeError(NotA("the result of the getOwnPropertyDescriptor trap", result, "an object or undefined"))
	}
	if result.IsUndefined() {
		checkDenied(c, call.target, k, "getOwnPropertyDescriptor")
		call.leave(c)
		return PropertyDescriptor{}, false
	}
	current, found := call.target.GetOwnProperty(c, k)
	extensible := call.target.IsExtensible(c)
	desc := completed(ToPropertyDescriptor(c, result))
	if !isCompatiblePropertyDescriptor(extensible, desc, current, found) {
		throwIncompatible(c, "getOwnPropertyDescriptor", k)
	}
	if desc.Attrs&AttrConfigurable == 0 {
		becomesReadOnly := desc.IsData() && desc.Attrs&AttrWritable == 0 && current.Attrs&AttrWritable != 0
		if !found || current.Attrs&AttrConfigurable != 0 || becomesReadOnly {
			throwIncompatible(c, "getOwnPropertyDescriptor", k)
		}
	}
	call.leave(c)
	return desc, true
}

// checkDenied throws TypeError when target has the property k and must show it, though the trap denies it.
func checkDenied(c *Agent, target *Object, k value.Key, trap string) {
	current, found := target.GetOwnProperty(c, k)
	if found && (current.Attrs&AttrConfigurable == 0 || !target.IsExtensible(c)) {
		throwDenied(c, trap, k)
	}
}

// throwDenied throws TypeError for a trap that denies the property k, which the target still has and must show.
func throwDenied(c *Agent, trap string, k value.Key) {
	c.ThrowTypeError("the " + trap + " trap cannot deny the property " + QuoteKey(k) + ", which the target still has")
}

// throwIncompatible throws TypeError for a trap that describes the property k as the target cannot have it.
func throwIncompatible(c *Agent, trap string, k value.Key) {
	c.ThrowTypeError("the " + trap + " trap describes the property " + QuoteKey(k) + " as the target cannot have it")
}

func proxyDefineOwnProperty(c *Agent, o *Object, k value.Key, desc PropertyDescriptor) bool {
	call := enterProxy(c, o, keyDefineProperty)
	if call.trap.IsUndefined() {
		ok := call.target.DefineOwnProperty(c, k, desc)
		call.leave(c)
		return ok
	}
	ok := ToBoolean(call.run(c, k.Value(), FromPropertyDescriptor(c, desc).Value()))
	if ok {
		checkDefined(c, call.target, k, desc)
	}
	call.leave(c)
	return ok
}

// checkDefined throws TypeError when target cannot have got the property k with desc, as the defineProperty trap
// reports.
func checkDefined(c *Agent, target *Object, k value.Key, desc PropertyDescriptor) {
	current, found := target.GetOwnProperty(c, k)
	extensible := target.IsExtensible(c)
	if !isCompatiblePropertyDescriptor(extensible, desc, current, found) {
		throwIncompatible(c, "defineProperty", k)
	}
	if desc.has(HasConfigurable) && desc.Attrs&AttrConfigurable == 0 &&
		(!found || current.Attrs&AttrConfigurable != 0) {
		throwIncompatible(c, "defineProperty", k)
	}
	if found && current.IsData() && current.Attrs&(AttrConfigurable|AttrWritable) == AttrWritable &&
		desc.has(HasWritable) && desc.Attrs&AttrWritable == 0 {
		throwIncompatible(c, "defineProperty", k)
	}
}

func proxyHasProperty(c *Agent, o *Object, k value.Key) bool {
	call := enterProxy(c, o, keyHas)
	if call.trap.IsUndefined() {
		has := call.target.HasProperty(c, k)
		call.leave(c)
		return has
	}
	has := ToBoolean(call.run(c, k.Value()))
	if !has {
		checkDenied(c, call.target, k, "has")
	}
	call.leave(c)
	return has
}

func proxyGet(c *Agent, o *Object, k value.Key, receiver value.Value) value.Value {
	call := enterProxy(c, o, keyGet)
	if call.trap.IsUndefined() {
		v := call.target.Get(c, k, receiver)
		call.leave(c)
		return v
	}
	result := call.run(c, k.Value(), receiver)
	if current, found := call.target.nonConfigurableProperty(c, k); found {
		isConstant := current.IsData() && current.Attrs&AttrWritable == 0
		if isConstant && !value.SameValue(result, current.Value) ||
			current.IsAccessor() && current.Get.IsUndefined() && !result.IsUndefined() {
			c.ThrowTypeError("the get trap must return the value that the property " + QuoteKey(k) +
				" of the target has and cannot change")
		}
	}
	call.leave(c)
	return result
}

// nonConfigurableProperty returns the own property k when there is one that is not configurable.
func (o *Object) nonConfigurableProperty(c *Agent, k value.Key) (PropertyDescriptor, bool) {
	if !o.mayHaveNonConfigurable(k) {
		return PropertyDescriptor{}, false // Avoids a descriptor for the most common properties.
	}
	desc, ok := o.GetOwnProperty(c, k)
	return desc, ok && desc.Attrs&AttrConfigurable == 0
}

// mayHaveNonConfigurable is false when the shape or the dense elements of o show that it has no own property k, or a
// configurable one.
func (o *Object) mayHaveNonConfigurable(k value.Key) bool {
	if o.flags&objectLazy != 0 || o.shape.kind.GetOwnProperty != nil {
		return true
	}
	if k.IsIndex() {
		dense := o.elems.slice()
		return int64(k.Index()) >= int64(len(dense)) || dense[k.Index()].IsHole()
	}
	i := o.shape.find(k.Atom())
	return i >= 0 && o.shape.props[i].attrs&AttrConfigurable == 0
}

func proxySet(c *Agent, o *Object, k value.Key, val, receiver value.Value) bool {
	call := enterProxy(c, o, keySet)
	if call.trap.IsUndefined() {
		ok := call.target.Set(c, k, val, receiver)
		call.leave(c)
		return ok
	}
	ok := ToBoolean(call.run(c, k.Value(), val, receiver))
	if ok {
		if current, found := call.target.nonConfigurableProperty(c, k); found {
			isConstant := current.IsData() && current.Attrs&AttrWritable == 0
			if isConstant && !value.SameValue(val, current.Value) || current.IsAccessor() && current.Set.IsUndefined() {
				c.ThrowTypeError("the set trap cannot report a new value of the property " + QuoteKey(k) +
					", which the target cannot change")
			}
		}
	}
	call.leave(c)
	return ok
}

func proxyDelete(c *Agent, o *Object, k value.Key) bool {
	call := enterProxy(c, o, keyDeleteProperty)
	if call.trap.IsUndefined() {
		ok := call.target.Delete(c, k)
		call.leave(c)
		return ok
	}
	ok := ToBoolean(call.run(c, k.Value()))
	if ok {
		checkDenied(c, call.target, k, "deleteProperty")
	}
	call.leave(c)
	return ok
}

func proxyOwnPropertyKeys(c *Agent, o *Object) []value.Key {
	call := enterProxy(c, o, keyOwnKeys)
	if call.trap.IsUndefined() {
		keys := call.target.OwnPropertyKeys(c)
		call.leave(c)
		return keys
	}
	keys := readOwnKeys(c, call.run(c))
	checkOwnKeys(c, call.target, keys)
	call.leave(c)
	return keys
}

// readOwnKeys returns the property keys in list, the array-like object that an ownKeys trap returned.
func readOwnKeys(c *Agent, list value.Value) []value.Key {
	o := ObjectOf(list)
	if o == nil {
		c.ThrowTypeError(NotA("the result of the ownKeys trap", list, "an object"))
	}
	var keys []value.Key
	n := LengthOfArrayLike(c, o)
	for i := float64(0); i < n; i++ {
		c.Safepoint()
		element := o.Get(c, value.KeyFromNumber(i), list)
		if !element.IsString() && !element.IsSymbol() {
			c.ThrowTypeError(NotA("a key of the ownKeys trap", element, "a string or a symbol"))
		}
		keys = append(keys, ToPropertyKey(c, element))
	}
	return keys
}

// checkOwnKeys throws TypeError when keys repeats a key or cannot be the own keys of target, as the ownKeys trap
// reports.
func checkOwnKeys(c *Agent, target *Object, keys []value.Key) {
	unchecked := make(map[value.Key]bool, len(keys))
	for _, k := range keys {
		if unchecked[k] {
			c.ThrowTypeError("the ownKeys trap cannot return the key " + QuoteKey(k) + " twice")
		}
		unchecked[k] = true
	}
	extensible := target.IsExtensible(c)
	var configurable, fixed []value.Key
	for _, k := range target.OwnPropertyKeys(c) {
		c.Safepoint()
		if desc, ok := target.GetOwnProperty(c, k); ok && desc.Attrs&AttrConfigurable == 0 {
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
			throwDenied(c, "ownKeys", k)
		}
		delete(unchecked, k)
	}
	if !extensible && len(unchecked) > 0 {
		c.ThrowTypeError("the ownKeys trap cannot add a key to those of the target, which is not extensible")
	}
}

func callProxy(c *Agent, o *Object, this value.Value, args []value.Value) value.Value {
	call := enterProxy(c, o, keyApply)
	if call.trap.IsUndefined() {
		result := Call(c, call.target.Value(), this, args...)
		call.leave(c)
		return result
	}
	list := CreateArrayFromList(c, slices.Clone(args)) // The array keeps the list, and args may be on the value stack.
	result := call.run(c, this, list.Value())
	call.leave(c)
	return result
}

func constructProxy(c *Agent, o *Object, args []value.Value, newTarget *Object) value.Value {
	call := enterProxy(c, o, keyConstruct)
	if call.trap.IsUndefined() {
		result := Construct(c, call.target, args, newTarget)
		call.leave(c)
		return result
	}
	list := CreateArrayFromList(c, slices.Clone(args)) // The array keeps the list, and args may be on the value stack.
	result := call.run(c, list.Value(), newTarget.Value())
	if !result.IsObject() {
		c.ThrowTypeError(NotA("the result of the construct trap", result, "an object"))
	}
	call.leave(c)
	return result
}

// validateNonRevokedProxy is ValidateNonRevokedProxy, which returns o as a proxy.
func validateNonRevokedProxy(c *Agent, o *Object) *proxy {
	p := As[proxy](o)
	if p.target == nil {
		c.ThrowTypeError("a proxy that was revoked cannot be used")
	}
	return p
}

// ProxyCreate is ProxyCreate.
func ProxyCreate(c *Agent, target, handler value.Value) *Object {
	if !target.IsObject() {
		c.ThrowTypeError(NotA("the target of the proxy", target, "an object"))
	}
	if !handler.IsObject() {
		c.ThrowTypeError(NotA("the handler of the proxy", handler, "an object"))
	}
	p := &proxy{target: ObjectOf(target), handler: ObjectOf(handler)}
	kind := proxyKind
	switch {
	case p.target.IsConstructor():
		kind = constructorProxyKind
	case p.target.IsCallable():
		kind = callableProxyKind
	}
	return &Create(c, nil, kind, p).Object
}

// RevokeProxy takes the target and the handler from the proxy o.
func RevokeProxy(o *Object) {
	p := As[proxy](o)
	p.target, p.handler = nil, nil
}
