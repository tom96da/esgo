// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// The JSON Object (25.5).

// jsonFunctions has the functions of JSON as its methods.
type jsonFunctions struct{}

var jsonBuiltin = es.BuiltinObject[jsonFunctions]{
	Name:      "JSON",
	Intrinsic: es.JSON,
	Properties: []es.Property[jsonFunctions]{
		{Name: "isRawJSON", Length: 1, Method: jsonFunctions.isRawJSON},
		{Name: "parse", Length: 2, Method: jsonFunctions.parse},
		{Name: "rawJSON", Length: 1, Method: jsonFunctions.rawJSON},
		{Name: "stringify", Length: 3, Method: jsonFunctions.stringify},
		{Symbol: value.SymbolToStringTag, Value: "JSON", Attrs: es.ConfigurableOnly},
	},
}

var keyRawJSON = value.KeyFromGo("rawJSON")

// rawJSONKind is the kind of the objects with an [[IsRawJSON]] internal slot.
var rawJSONKind = &es.ObjectKind{Name: "Object"}

func isRawJSONObject(obj *es.Object) bool { return obj.Kind() == rawJSONKind }

func (jsonFunctions) isRawJSON(_ *es.Agent, args []value.Value) value.Value {
	obj := es.ObjectOf(es.Argument(args, 0))
	return value.Bool(obj != nil && isRawJSONObject(obj))
}

func (jsonFunctions) rawJSON(c *es.Agent, args []value.Value) value.Value {
	text := es.ToString(c, es.Argument(args, 0))
	// The text of an object or of an array, and white space around a text, start and end with other code units.
	if !isRawJSONEdge(text.CharCodeAt(0)) && text.CharCodeAt(0) != '-' || !isRawJSONEdge(text.CharCodeAt(text.Len()-1)) {
		c.ThrowSyntaxError(es.NotA("the argument of JSON.rawJSON", text.Value(), "the JSON text of a primitive value"))
	}
	parseJSON(c, text, nil)
	obj := es.Create(c, nil, rawJSONKind, new(es.Object))
	es.CreateDataPropertyOrThrow(c, obj, keyRawJSON, text.Value())
	es.SetIntegrityLevel(c, obj, es.Frozen)
	return obj.Value()
}

// isRawJSONEdge reports whether unit is a lower-case ASCII letter, a digit or a quotation mark.
func isRawJSONEdge(unit int) bool {
	return unit >= 'a' && unit <= 'z' || unit >= '0' && unit <= '9' || unit == '"'
}

// jsonBlock is how many code units are read or written before the next safepoint. Lets a long run of them be
// interrupted without a check for each.
const jsonBlock = 1 << 12

// jsonWalk goes through the elements of an array, or through the properties of any other object.
type jsonWalk struct {
	object  *es.Object
	isArray bool
	length  float64     // Of an array.
	keys    []value.Key // Of any other object.
	index   float64
}

// next returns the key of the next element or property, and false after the last.
func (walk *jsonWalk) next() (value.Key, bool) {
	at := walk.index
	walk.index++
	if walk.isArray {
		return value.KeyFromNumber(at), at < walk.length
	}
	if int(at) < len(walk.keys) {
		return walk.keys[int(at)], true
	}
	return value.Key{}, false
}
