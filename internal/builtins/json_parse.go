// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"math"
	"slices"
	"strconv"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

func (jsonFunctions) parse(a *es.Agent, args []value.Value) value.Value {
	text, reviver := es.ToString(a, es.Argument(args, 0)), es.Argument(args, 1)
	if !es.IsCallable(reviver) {
		return parseJSON(a, text, nil)
	}
	var record jsonParseRecord
	unfiltered := parseJSON(a, text, &record)
	root := es.OrdinaryObjectCreate(a, a.Realm().Intrinsic(es.ObjectPrototype))
	rootName := value.KeyFromGo("")
	es.CreateDataPropertyOrThrow(a, root, rootName, unfiltered)
	run := jsonReviver{agent: a, reviver: reviver, text: text}
	return run.internalizeJSONProperty(root, rootName, &record)
}

// jsonParseRecord is a JSON Parse Record without its key, which the one that holds it knows.
type jsonParseRecord struct {
	start, end int // The source text of a primitive value.
	value      value.Value
	elements   []jsonParseRecord
	entries    map[value.Key]*jsonParseRecord
}

// ParseJSON returns the value of text in the current realm, and throws SyntaxError when text is not valid JSON.
func ParseJSON(a *es.Agent, text value.String) value.Value { return parseJSON(a, text, nil) }

// parseJSON is ParseJSON. It fills record unless that is nil.
//
//nolint:revive // one operation with the exported one, which leaves out the record that only this package reads
func parseJSON(a *es.Agent, text value.String, record *jsonParseRecord) value.Value {
	if units, ok := text.Latin1(); ok {
		parser := jsonParser[byte]{agent: a, source: text, text: units}
		return parser.parse(record)
	}
	parser := jsonParser[uint16]{agent: a, source: text, text: sharedUTF16(text)}
	return parser.parse(record)
}

// jsonParser parses source, whose code units are text. Keeps the Go stack from growing with the depth of the text, as
// what is open is kept in lists.
type jsonParser[T byte | uint16] struct {
	agent    *es.Agent
	source   value.String
	text     []T
	position int

	open     []jsonContainer
	elements []value.Value // The elements of all open arrays.

	keyCount int
	keys     *[jsonKeySlots]jsonKey // Keys read before, once there were enough to make it worth its memory.
}

const (
	jsonKeySlots = 64 // The most keys that are kept.
	jsonKeyStart = 16 // The count of keys from which on they are kept.
)

// jsonKey is a key with its place in the text.
type jsonKey struct {
	start, length int
	key           value.Key
}

// jsonContainer is an array or an object whose end the parser has not reached.
type jsonContainer struct {
	object *es.Object // Nil for an array.
	key    value.Key  // The key of the property whose value comes next.
	first  int        // The index of the first element of an array.
	record *jsonParseRecord
}

func (p *jsonParser[T]) parse(record *jsonParseRecord) value.Value {
	for {
		result, isOpen := p.startValue(record)
		for !isOpen {
			p.skipWhiteSpace()
			if len(p.open) == 0 {
				if p.position < len(p.text) {
					p.throwUnexpected()
				}
				return result
			}
			result, isOpen = p.addToContainer(result)
		}
		if p.innermost().object == nil {
			record = p.startElement()
		} else {
			record = p.startProperty()
		}
	}
}

func (p *jsonParser[T]) innermost() *jsonContainer { return &p.open[len(p.open)-1] }

// startValue parses a value up to its end, or up to the first element or property of one that has any, for which it
// returns true.
func (p *jsonParser[T]) startValue(record *jsonParseRecord) (value.Value, bool) {
	p.agent.Safepoint()
	p.skipWhiteSpace()
	container := jsonContainer{first: len(p.elements), record: record}
	var result value.Value
	start, end := p.position, 0
	switch p.unit() {
	case '{':
		container.object = es.OrdinaryObjectCreate(p.agent, p.agent.Realm().Intrinsic(es.ObjectPrototype))
		end = '}'
	case '[':
		end = ']'
	default:
		result = p.parsePrimitive()
	}
	if end != 0 {
		p.position++
		p.skipWhiteSpace()
		if p.unit() != end {
			p.open = appendDoubling(p.open, container)
			return value.Value{}, true
		}
		p.position++
		result = p.finish(container)
	}
	if record != nil {
		*record = jsonParseRecord{value: result, start: start, end: p.position}
	}
	return result, false
}

// finish returns the object or the array of container, whose elements it takes off the list.
func (p *jsonParser[T]) finish(container jsonContainer) value.Value {
	if container.object != nil {
		return container.object.Value()
	}
	elements := p.elements[container.first:]
	if container.first == 0 && len(elements) > cap(elements)/2 {
		p.elements = nil
		return es.CreateArrayFromList(p.agent, elements).Value() // Avoids a copy when the list has no other elements.
	}
	array := es.CreateArrayFromList(p.agent, slices.Clone(elements)).Value()
	clear(elements)
	p.elements = p.elements[:container.first]
	return array
}

// addToContainer gives element to the innermost container. It returns true when another one follows, and otherwise the
// container, which ends there.
func (p *jsonParser[T]) addToContainer(element value.Value) (value.Value, bool) {
	container := *p.innermost()
	end := ']'
	if container.object == nil {
		p.elements = appendDoubling(p.elements, element)
	} else {
		end = '}'
		es.CreateDataPropertyOrThrow(p.agent, container.object, container.key, element)
	}
	switch p.unit() {
	case ',':
		p.position++
		return value.Value{}, true
	case int(end):
		p.position++
	default:
		p.throwUnexpected()
	}
	result := p.finish(container)
	if container.record != nil {
		container.record.value = result
	}
	*p.innermost() = jsonContainer{}
	p.open = p.open[:len(p.open)-1]
	return result, false
}

// startElement returns the record for the next element of the innermost array, or nil.
func (p *jsonParser[T]) startElement() *jsonParseRecord {
	record := p.innermost().record
	if record == nil {
		return nil
	}
	record.elements = appendDoubling(record.elements, jsonParseRecord{})
	return &record.elements[len(record.elements)-1]
}

// startProperty reads the key of a property of the innermost object, up to its value, and returns the record for it, or
// nil.
func (p *jsonParser[T]) startProperty() *jsonParseRecord {
	p.skipWhiteSpace()
	if p.unit() != '"' {
		p.throwUnexpected()
	}
	top := p.innermost()
	top.key = p.parseKey()
	p.skipWhiteSpace()
	if p.unit() != ':' {
		p.throwUnexpected()
	}
	p.position++
	if top.record == nil {
		return nil
	}
	if top.record.entries == nil {
		top.record.entries = map[value.Key]*jsonParseRecord{}
	}
	record := new(jsonParseRecord)
	top.record.entries[top.key] = record // A later property of the same key replaces the one before.
	return record
}

// parseKey reads the string that is a key. Avoids making and interning the string of a key that was read before.
func (p *jsonParser[T]) parseKey() value.Key {
	p.keyCount++
	if p.keys == nil {
		if p.keyCount < jsonKeyStart {
			return value.KeyFromString(p.parseString())
		}
		p.keys = new([jsonKeySlots]jsonKey)
	}
	start := p.position + 1
	p.position = start
	p.skipPlainUnits()
	length := p.position - start
	if p.unit() != '"' || length == 0 {
		p.position = start - 1
		return value.KeyFromString(p.parseString())
	}
	p.position++
	text := p.text[start : start+length]
	known := &p.keys[(length+int(text[0])+int(text[length-1])<<1+int(text[length/2])<<2)%jsonKeySlots]
	if known.length != length || !slices.Equal(p.text[known.start:known.start+length], text) {
		*known = jsonKey{start, length, value.KeyFromString(p.source.Sub(start, start+length))}
	}
	return known.key
}

// unit returns the code unit at the position, and -1 at the end of the text.
func (p *jsonParser[T]) unit() int {
	if p.position >= len(p.text) {
		return -1
	}
	return int(p.text[p.position])
}

// block returns the next code units, and none at the end of the text.
func (p *jsonParser[T]) block() []T {
	p.agent.Safepoint() // Avoids a safepoint for each code unit.
	return p.text[p.position:min(p.position+unitBlock, len(p.text))]
}

func (p *jsonParser[T]) skipWhiteSpace() {
	if p.unit() > ' ' {
		return // Avoids the loop before most values and marks.
	}
	for block := p.block(); len(block) > 0; block = p.block() {
		for i, unit := range block {
			if unit != ' ' && unit != '\t' && unit != '\n' && unit != '\r' {
				p.position += i
				return
			}
		}
		p.position += len(block)
	}
}

func (p *jsonParser[T]) throwUnexpected() {
	unit := p.unit()
	if unit < 0 {
		p.agent.ThrowSyntaxError("unexpected end of the JSON text")
	}
	end := p.position + 1
	if p.source.CodePointAt(p.position) > math.MaxUint16 {
		end++
	}
	p.agent.ThrowSyntaxError("unexpected " + es.DescribeValue(p.source.Sub(p.position, end).Value()) +
		" at position " + strconv.Itoa(p.position) + " of the JSON text")
}

func (p *jsonParser[T]) parsePrimitive() value.Value {
	switch unit := p.unit(); {
	case unit == '"':
		return p.parseString().Value()
	case unit == '-' || unit >= '0' && unit <= '9':
		return value.Number(p.parseNumber())
	case unit == 't':
		p.expect("true")
		return value.True()
	case unit == 'f':
		p.expect("false")
		return value.False()
	}
	p.expect("null")
	return value.Null()
}

func (p *jsonParser[T]) expect(word string) {
	for i := range len(word) {
		if p.unit() != int(word[i]) {
			p.throwUnexpected()
		}
		p.position++
	}
}

// parseNumber reads a number. The quotient of two exact numbers is rounded once, which makes it the nearest one. Avoids
// the slower general conversion for most numbers with a fraction.
func (p *jsonParser[T]) parseNumber() float64 {
	const maxDigits = len(exactPowersOfTen) // Up to here, every integer is exact.
	start := p.position
	sign := float64(1)
	if p.unit() == '-' {
		sign = -1
		p.position++
	}
	integer := p.position
	digits := p.parseDigits(0)
	if p.text[integer] == '0' && p.position > integer+1 {
		p.position = integer + 1
		p.throwUnexpected()
	}
	count, power := p.position-integer, 0
	if p.unit() == '.' {
		p.position++
		fraction := p.position
		digits = p.parseDigits(digits)
		power = p.position - fraction
		count += power
	}
	isSimple := count <= maxDigits
	if unit := p.unit(); unit == 'e' || unit == 'E' {
		isSimple = false
		p.position++
		if unit := p.unit(); unit == '+' || unit == '-' {
			p.position++
		}
		p.parseDigits(0)
	}
	if isSimple {
		return sign * float64(digits) / exactPowersOfTen[power]
	}
	// The error is only that of a magnitude too large, for which the result is Infinity.
	var buffer [32]byte // Avoids an allocation for a number of usual length.
	literal := buffer[:0]
	for _, unit := range p.text[start:p.position] {
		literal = append(literal, byte(unit))
	}
	number, _ := strconv.ParseFloat(string(literal), 64)
	return number
}

// exactPowersOfTen has the powers of 10 for the fraction of a number of up to 15 digits. They have no rounding error.
var exactPowersOfTen = [...]float64{1e0, 1e1, 1e2, 1e3, 1e4, 1e5, 1e6, 1e7, 1e8, 1e9, 1e10, 1e11, 1e12, 1e13, 1e14}

// parseDigits reads one or more digits after the number that the ones before them give, which wraps past 2^64.
func (p *jsonParser[T]) parseDigits(number uint64) uint64 {
	const radix = 10
	if digit := p.unit() - '0'; digit < 0 || digit >= radix {
		p.throwUnexpected()
	}
	for block := p.block(); len(block) > 0; block = p.block() {
		for i, unit := range block {
			digit := unit - '0'
			if digit >= radix {
				p.position += i
				return number
			}
			number = number*radix + uint64(digit)
		}
		p.position += len(block)
	}
	return number
}

func (p *jsonParser[T]) parseString() value.String {
	p.position++
	start := p.position
	p.skipPlainUnits()
	if p.unit() == '"' {
		p.position++
		return p.source.Sub(start, p.position-1) // Avoids a builder for a string without an escape.
	}
	var builder value.Builder
	for {
		addSubstring(p.agent, &builder, p.source, start, p.position)
		switch p.unit() {
		case '"':
			p.position++
			return buildString(p.agent, &builder)
		case '\\':
			p.position++
			builder.AddUnit(p.parseEscape())
		default:
			p.throwUnexpected()
		}
		start = p.position
		p.skipPlainUnits()
	}
}

// skipPlainUnits skips the code units of a string that stand for themselves.
func (p *jsonParser[T]) skipPlainUnits() {
	for block := p.block(); len(block) > 0; block = p.block() {
		for i, unit := range block {
			if unit < ' ' || unit == '"' || unit == '\\' {
				p.position += i
				return
			}
		}
		p.position += len(block)
	}
}

// parseEscape reads an escape after its reverse solidus, and returns the code unit that it stands for.
func (p *jsonParser[T]) parseEscape() uint16 {
	var unit uint16
	switch p.unit() {
	case '"', '\\', '/':
		unit = uint16(p.text[p.position])
	case 'b':
		unit = '\b'
	case 'f':
		unit = '\f'
	case 'n':
		unit = '\n'
	case 'r':
		unit = '\r'
	case 't':
		unit = '\t'
	case 'u':
		return p.parseUnicodeEscape()
	default:
		p.throwUnexpected()
	}
	p.position++
	return unit
}

func (p *jsonParser[T]) parseUnicodeEscape() uint16 {
	const digits, radix = 4, 16
	unit := 0
	for range digits {
		p.position++
		digit := value.DigitAt(p.source, p.position)
		if digit >= radix {
			p.throwUnexpected()
		}
		unit = unit*radix + digit
	}
	p.position++
	return uint16(unit)
}

// jsonReviver runs InternalizeJSONProperty. Keeps the Go stack from growing with the depth of the value, as the calls
// that wait for another are kept in a list.
type jsonReviver struct {
	agent   *es.Agent
	reviver value.Value
	text    value.String // The source text of the records.
	waiting []jsonInternalization
}

// jsonInternalization is an InternalizeJSONProperty that waits for those of the elements or properties of its value.
type jsonInternalization struct {
	holder  *es.Object
	name    value.Key
	context *es.Object
	record  *jsonParseRecord // Nil once the value is not the parsed one.

	walk    jsonWalk  // Through the value.
	current value.Key // Of the element or property that is waited for.
}

// internalizeJSONProperty is InternalizeJSONProperty for the property name of holder.
func (r *jsonReviver) internalizeJSONProperty(holder *es.Object, name value.Key, record *jsonParseRecord) value.Value {
	for {
		result, isOpen := r.start(holder, name, record)
		for {
			if isOpen {
				if name, isOpen = r.innermost().walk.next(); isOpen {
					break
				}
				result = r.finish()
			}
			if len(r.waiting) == 0 {
				return result
			}
			r.innermost().take(r.agent, result)
			isOpen = true
		}
		holder, record = r.innermost().waitFor(name)
	}
}

func (r *jsonReviver) innermost() *jsonInternalization { return &r.waiting[len(r.waiting)-1] }

// start internalizes the property name of holder up to its end, or up to the first element or property of an object,
// for which it returns true.
func (r *jsonReviver) start(holder *es.Object, name value.Key, record *jsonParseRecord) (value.Value, bool) {
	r.agent.Safepoint()
	current := holder.Get(r.agent, name, holder.Value())
	if record != nil && !value.SameValue(record.value, current) {
		record = nil
	}
	internalization := jsonInternalization{holder: holder, name: name, record: record}
	internalization.context = es.OrdinaryObjectCreate(r.agent, r.agent.Realm().Intrinsic(es.ObjectPrototype))
	obj := es.ObjectOf(current)
	if obj == nil {
		if record != nil {
			source := r.text.Sub(record.start, record.end)
			es.CreateDataPropertyOrThrow(r.agent, internalization.context, keySource, source.Value())
		}
		return r.call(&internalization, current), false
	}
	internalization.walk = jsonWalk{object: obj, isArray: es.IsArray(r.agent, current)}
	if internalization.walk.isArray {
		internalization.walk.length = es.LengthOfArrayLike(r.agent, obj)
	} else {
		internalization.walk.keys, _ = es.EnumerableOwnProperties(r.agent, obj, false)
	}
	if record == nil {
		r.agent.Enter(r.agent.Realm(), 1) // Counts the level as a call, as a program can make them without end.
	}
	r.waiting = appendDoubling(r.waiting, internalization)
	return value.Value{}, true
}

// finish ends the innermost internalization, whose elements or properties are done.
func (r *jsonReviver) finish() value.Value {
	call := *r.innermost()
	*r.innermost() = jsonInternalization{}
	r.waiting = r.waiting[:len(r.waiting)-1]
	if call.record == nil {
		r.agent.Leave(r.agent.Realm(), 1)
	}
	return r.call(&call, call.walk.object.Value())
}

func (r *jsonReviver) call(call *jsonInternalization, current value.Value) value.Value {
	return es.Call(r.agent, r.reviver, call.holder.Value(), call.name.Value(), current, call.context.Value())
}

// waitFor waits for the element or property key of the value, and returns the value with the record of that.
func (call *jsonInternalization) waitFor(key value.Key) (*es.Object, *jsonParseRecord) {
	call.current = key
	switch at := int(call.walk.index) - 1; {
	case call.record == nil:
		return call.walk.object, nil
	case !call.walk.isArray:
		return call.walk.object, call.record.entries[key]
	case at < len(call.record.elements):
		return call.walk.object, &call.record.elements[at]
	}
	return call.walk.object, nil
}

// take gives the value the new element or property in place of the one that was waited for.
func (call *jsonInternalization) take(a *es.Agent, element value.Value) {
	if element.IsUndefined() {
		call.walk.object.Delete(a, call.current)
	} else {
		es.CreateDataProperty(a, call.walk.object, call.current, element)
	}
}
