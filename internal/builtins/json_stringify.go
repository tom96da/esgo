// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"slices"

	"github.com/tom96da/esgo/internal/chars"
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

var keyToJSON = value.KeyFromGo("toJSON")

// maxJSONGap is the most code units of an indentation step.
const maxJSONGap = 10

func (jsonFunctions) stringify(a *es.Agent, args []value.Value) value.Value {
	replacer, space := es.Argument(args, 1), es.Argument(args, 2)
	state := jsonSerializationRecord{agent: a}
	if es.IsCallable(replacer) {
		state.replacerFunction = es.ObjectOf(replacer)
	} else if es.IsArray(a, replacer) {
		state.hasPropertyList = true
		state.propertyList = jsonPropertyList(a, es.ObjectOf(replacer))
	}
	state.gap = jsonGap(a, space)
	wrapper := es.OrdinaryObjectCreate(a, a.Realm().Intrinsic(es.ObjectPrototype))
	key := value.KeyFromGo("")
	es.CreateDataPropertyOrThrow(a, wrapper, key, es.Argument(args, 0))
	return state.serializeJSONProperty(wrapper, key)
}

// jsonPropertyList returns the keys that the array replacer names, each once.
func jsonPropertyList(a *es.Agent, replacer *es.Object) []value.Key {
	var list []value.Key
	seen := map[value.Key]bool{}
	length := es.LengthOfArrayLike(a, replacer)
	for k := float64(0); k < length; k++ {
		a.Safepoint()
		v := replacer.Get(a, value.KeyFromNumber(k), replacer.Value())
		_, isString := primitiveOf(v, value.KindString)
		_, isNumber := primitiveOf(v, value.KindNumber)
		if !isString && !isNumber {
			continue
		}
		if key := value.KeyFromString(es.ToString(a, v)); !seen[key] {
			seen[key] = true
			list = append(list, key)
		}
	}
	return list
}

// jsonGap returns the indentation step that the argument space asks for.
func jsonGap(a *es.Agent, space value.Value) value.String {
	if _, ok := primitiveOf(space, value.KindNumber); ok {
		count := clamp(es.ToIntegerOrInfinity(a, space), maxJSONGap)
		return es.GoString("          ").Sub(0, int(count))
	}
	if _, ok := primitiveOf(space, value.KindString); ok {
		gap := es.ToString(a, space)
		return gap.Sub(0, min(gap.Len(), maxJSONGap))
	}
	return value.Empty()
}

// jsonSerializationRecord is a JSON Serialization Record with the text that it makes. Keeps the Go stack from growing
// with the depth of the value, as the objects that are open are kept in a list.
type jsonSerializationRecord struct {
	agent            *es.Agent
	replacerFunction *es.Object // Nil for none.
	hasPropertyList  bool
	propertyList     []value.Key
	gap              value.String

	hasRun  bool // Whether code of the program ran since the innermost object began to open.
	stack   []jsonSerializedObject
	onStack map[*es.Object]bool    // The objects of a long stack, and nil for a short one.
	keys    *es.EnumerableKeyCache // Nil before the second object.
	text    value.Builder
}

// jsonSerializedObject is an object whose elements or properties are being serialized.
type jsonSerializedObject struct {
	walk      jsonWalk
	partial   bool // Whether an element or a property was written.
	isCounted bool // Whether the level counts as a call.
}

// serializeJSONProperty is SerializeJSONProperty for the property key of holder.
func (state *jsonSerializationRecord) serializeJSONProperty(holder *es.Object, key value.Key) value.Value {
	whole := state.prepare(holder, key)
	if !hasJSONText(whole) {
		return value.Undefined()
	}
	state.write(whole)
	for len(state.stack) > 0 {
		state.agent.Safepoint()
		if state.text.Len() > value.MaxLength {
			es.ThrowInvalidStringLength(state.agent)
		}
		if key, ok := state.innermost().walk.next(); ok {
			state.serializePart(key)
		} else {
			state.closeObject()
		}
	}
	return buildString(state.agent, &state.text).Value()
}

func (state *jsonSerializationRecord) innermost() *jsonSerializedObject {
	return &state.stack[len(state.stack)-1]
}

// serializePart writes the element or the property key of the innermost object. A property without a JSON text is left
// out, and an element without one is null.
func (state *jsonSerializationRecord) serializePart(key value.Key) {
	top := state.innermost()
	part := state.prepare(top.walk.object, key)
	if !hasJSONText(part) {
		if !top.walk.isArray {
			return
		}
		part = value.Null()
	}
	if top.partial {
		state.text.AddUnit(',')
	}
	top.partial = true
	state.breakLine()
	if !top.walk.isArray {
		state.quoteJSONString(key.Value().Str())
		state.text.AddUnit(':')
		if state.gap.Len() > 0 {
			state.text.AddUnit(' ')
		}
	}
	state.write(part)
}

// prepare returns the value of the property key of holder that is to be serialized, after toJSON and the replacer, and
// as a primitive when it is an object that wraps one.
func (state *jsonSerializationRecord) prepare(holder *es.Object, key value.Key) value.Value {
	a := state.agent
	a.CodeRan = false
	part := holder.Get(a, key, holder.Value())
	if part.IsObject() || part.IsBigInt() {
		if toJSON := es.GetV(a, part, keyToJSON, ""); es.IsCallable(toJSON) {
			part = es.Call(a, toJSON, part, key.Value())
			state.hasRun = true
		}
	}
	state.hasRun = state.hasRun || a.CodeRan || state.replacerFunction != nil
	if state.replacerFunction != nil {
		part = es.Call(a, state.replacerFunction.Value(), holder.Value(), key.Value(), part)
	}
	obj := es.ObjectOf(part)
	if obj == nil {
		return part
	}
	primitive, ok := es.PrimitiveOf(obj)
	switch {
	case !ok, primitive.IsSymbol():
		return part
	case primitive.IsNumber():
		state.hasRun = true // The conversion may call a method of the program.
		return value.Number(es.ToNumber(a, part))
	case primitive.IsString():
		state.hasRun = true
		return es.ToString(a, part).Value()
	}
	return primitive
}

// hasJSONText reports whether v has a JSON text, or is a BigInt, which throws.
func hasJSONText(v value.Value) bool { return !v.IsUndefined() && !v.IsSymbol() && !es.IsCallable(v) }

// write adds the text of part, which has one, and only the start of it for an object, which goes onto the stack.
func (state *jsonSerializationRecord) write(part value.Value) {
	a := state.agent
	switch {
	case part.IsString():
		state.quoteJSONString(part.Str())
	case part.IsNumber() && isFinite(part.Float()):
		state.text.AddNumber(part.Float())
	case part.IsNumber():
		state.add(es.GoString("null"))
	case part.IsBigInt():
		a.ThrowTypeError("a BigInt has no JSON text")
	case !part.IsObject():
		state.add(es.ToString(a, part))
	case isRawJSONObject(es.ObjectOf(part)):
		state.add(es.ObjectOf(part).Get(a, keyRawJSON, part).Str())
	default:
		state.openObject(es.ObjectOf(part))
	}
}

func (state *jsonSerializationRecord) add(s value.String) { addString(state.agent, &state.text, s) }

// breakLine starts a line with the indentation of the stack, unless there is no gap.
func (state *jsonSerializationRecord) breakLine() {
	if state.gap.Len() == 0 {
		return
	}
	state.text.AddUnit('\n')
	for range state.stack {
		state.agent.Safepoint()
		state.add(state.gap)
	}
}

// quoteJSONString adds QuoteJSONString(s).
func (state *jsonSerializationRecord) quoteJSONString(s value.String) {
	state.text.AddUnit('"')
	if units, ok := s.Latin1(); ok {
		quoteJSONUnits(state, s, units)
	} else {
		quoteJSONUnits(state, s, sharedUTF16(s))
	}
	state.text.AddUnit('"')
}

// quoteJSONUnits adds s, whose code units are units, with escapes where they are needed.
func quoteJSONUnits[T byte | uint16](state *jsonSerializationRecord, s value.String, units []T) {
	start := 0 // Keeps the text between two escapes from being added one code unit at a time.
	for block := 0; block < len(units); block += unitBlock {
		state.agent.Safepoint() // Avoids a safepoint for each code unit.
		for i, unit := range units[block:min(block+unitBlock, len(units))] {
			if unit >= ' ' && unit != '"' && unit != '\\' && !isLoneSurrogate(units, block+i) {
				continue
			}
			addSubstring(state.agent, &state.text, s, start, block+i)
			state.escape(uint16(unit))
			start = block + i + 1
		}
	}
	addSubstring(state.agent, &state.text, s, start, len(units))
}

// isLoneSurrogate reports whether the code unit at i is half of a pair whose other half is not next to it.
func isLoneSurrogate[T byte | uint16](units []T, i int) bool {
	unit := uint16(units[i])
	switch {
	case chars.IsLead(unit):
		return i+1 == len(units) || !chars.IsTrail(uint16(units[i+1]))
	case chars.IsTrail(unit):
		return i == 0 || !chars.IsLead(uint16(units[i-1]))
	}
	return false
}

// escape adds the escape of unit, in the short form if there is one.
func (state *jsonSerializationRecord) escape(unit uint16) {
	const hexDigits = "0123456789abcdef"
	state.text.AddUnit('\\')
	switch unit {
	case '\b':
		state.text.AddUnit('b')
	case '\t':
		state.text.AddUnit('t')
	case '\n':
		state.text.AddUnit('n')
	case '\f':
		state.text.AddUnit('f')
	case '\r':
		state.text.AddUnit('r')
	case '"', '\\':
		state.text.AddUnit(unit)
	default:
		state.text.AddUnit('u')
		for shift := 12; shift >= 0; shift -= 4 {
			state.text.AddUnit(uint16(hexDigits[unit>>shift&0xF]))
		}
	}
}

// jsonStackSetLength is the longest stack in which an object is sought one by one.
const jsonStackSetLength = 32

func (state *jsonSerializationRecord) openObject(obj *es.Object) {
	a := state.agent
	if state.isOnStack(obj) {
		a.ThrowTypeError("an object that contains itself has no JSON text")
	}
	entry := jsonSerializedObject{
		walk: jsonWalk{object: obj, isArray: es.IsArray(a, obj.Value())}, isCounted: state.hasRun,
	}
	if entry.isCounted {
		a.Enter(a.Realm(), 1) // Counts the level as a call, as a program that runs at each can make them without end.
	}
	a.CodeRan = false
	switch {
	case entry.walk.isArray:
		state.text.AddUnit('[')
		entry.walk.length = es.LengthOfArrayLike(a, obj)
	case state.hasPropertyList:
		state.text.AddUnit('{')
		entry.walk.keys = state.propertyList
	default:
		state.text.AddUnit('{')
		if len(state.stack) == 0 {
			entry.walk.keys, _ = es.EnumerableOwnProperties(a, obj, false) // Avoids the cache for a single object.
			break
		}
		if state.keys == nil {
			state.keys = new(es.EnumerableKeyCache)
		}
		entry.walk.keys = state.keys.Keys(a, obj)
	}
	state.hasRun = a.CodeRan // Reading the keys or the length runs the traps of a proxy.
	state.stack = appendDoubling(state.stack, entry)
	if state.onStack != nil {
		state.onStack[obj] = true
	}
}

func (state *jsonSerializationRecord) isOnStack(obj *es.Object) bool {
	if state.onStack != nil {
		return state.onStack[obj]
	}
	if len(state.stack) < jsonStackSetLength {
		return slices.ContainsFunc(state.stack, func(open jsonSerializedObject) bool { return open.walk.object == obj })
	}
	state.onStack = map[*es.Object]bool{}
	for _, open := range state.stack {
		state.onStack[open.walk.object] = true
	}
	return state.onStack[obj]
}

func (state *jsonSerializationRecord) closeObject() {
	top := *state.innermost()
	*state.innermost() = jsonSerializedObject{}
	state.stack = state.stack[:len(state.stack)-1]
	if state.onStack != nil {
		delete(state.onStack, top.walk.object)
	}
	if top.isCounted {
		state.agent.Leave(state.agent.Realm(), 1)
		state.hasRun = true // Code ran since the object around this one was opened.
	}
	if top.partial {
		state.breakLine()
	}
	if top.walk.isArray {
		state.text.AddUnit(']')
	} else {
		state.text.AddUnit('}')
	}
}
