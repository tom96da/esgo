// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// Additional Properties of the String.prototype Object (B.2.2).

var stringAdditionalMethods = es.Methods[stringPrototype]{
	This: asStringPrototype,
	What: "a value that converts to an object",
	Properties: []es.Property[stringPrototype]{
		{Name: "substr", Length: 2, Method: stringPrototype.substr},
		{Name: "anchor", Length: 1, Method: stringPrototype.anchor},
		{Name: "big", Method: stringPrototype.big},
		{Name: "blink", Method: stringPrototype.blink},
		{Name: "bold", Method: stringPrototype.bold},
		{Name: "fixed", Method: stringPrototype.fixed},
		{Name: "fontcolor", Length: 1, Method: stringPrototype.fontcolor},
		{Name: "fontsize", Length: 1, Method: stringPrototype.fontsize},
		{Name: "italics", Method: stringPrototype.italics},
		{Name: "link", Length: 1, Method: stringPrototype.link},
		{Name: "small", Method: stringPrototype.small},
		{Name: "strike", Method: stringPrototype.strike},
		{Name: "sub", Method: stringPrototype.sub},
		{Name: "sup", Method: stringPrototype.sup},
		{Name: "trimLeft", Value: es.SameAs("trimStart")},
		{Name: "trimRight", Value: es.SameAs("trimEnd")},
	},
}

func (s stringPrototype) substr(c *es.Agent, args []value.Value) value.Value {
	size := float64(s.Len())
	start := es.ToClampedIndex(c, es.Argument(args, 0), size)
	length := size
	if l := es.Argument(args, 1); !l.IsUndefined() {
		length = clamp(es.ToIntegerOrInfinity(c, l), size)
	}
	return s.Sub(int(start), int(min(start+length, size))).Value()
}

func (s stringPrototype) anchor(c *es.Agent, args []value.Value) value.Value {
	return s.createHTML(c, "a", "name", es.Argument(args, 0))
}

func (s stringPrototype) big(c *es.Agent, _ []value.Value) value.Value {
	return s.createHTML(c, "big", "", value.Undefined())
}

func (s stringPrototype) blink(c *es.Agent, _ []value.Value) value.Value {
	return s.createHTML(c, "blink", "", value.Undefined())
}

func (s stringPrototype) bold(c *es.Agent, _ []value.Value) value.Value {
	return s.createHTML(c, "b", "", value.Undefined())
}

func (s stringPrototype) fixed(c *es.Agent, _ []value.Value) value.Value {
	return s.createHTML(c, "tt", "", value.Undefined())
}

func (s stringPrototype) fontcolor(c *es.Agent, args []value.Value) value.Value {
	return s.createHTML(c, "font", "color", es.Argument(args, 0))
}

func (s stringPrototype) fontsize(c *es.Agent, args []value.Value) value.Value {
	return s.createHTML(c, "font", "size", es.Argument(args, 0))
}

func (s stringPrototype) italics(c *es.Agent, _ []value.Value) value.Value {
	return s.createHTML(c, "i", "", value.Undefined())
}

func (s stringPrototype) link(c *es.Agent, args []value.Value) value.Value {
	return s.createHTML(c, "a", "href", es.Argument(args, 0))
}

func (s stringPrototype) small(c *es.Agent, _ []value.Value) value.Value {
	return s.createHTML(c, "small", "", value.Undefined())
}

func (s stringPrototype) strike(c *es.Agent, _ []value.Value) value.Value {
	return s.createHTML(c, "strike", "", value.Undefined())
}

func (s stringPrototype) sub(c *es.Agent, _ []value.Value) value.Value {
	return s.createHTML(c, "sub", "", value.Undefined())
}

func (s stringPrototype) sup(c *es.Agent, _ []value.Value) value.Value {
	return s.createHTML(c, "sup", "", value.Undefined())
}

// createHTML is CreateHTML, where attr is empty for a tag without an attribute.
func (s stringPrototype) createHTML(c *es.Agent, tag, attr string, attrValue value.Value) value.Value {
	parts := []value.String{es.GoString("<" + tag)}
	if attr != "" {
		parts = append(parts, es.GoString(" "+attr+`="`), escapeQuotes(c, es.ToString(c, attrValue)), es.GoString(`"`))
	}
	parts = append(parts, es.GoString(">"), s.String, es.GoString("</"+tag+">"))
	return es.Concat(c, parts...).Value()
}

// escapeQuotes returns s with &quot; in the place of each quotation mark.
func escapeQuotes(c *es.Agent, s value.String) value.String {
	quote, escaped := value.FromUnit('"'), es.GoString("&quot;")
	var builder value.Builder
	start := 0
	for at := s.IndexOf(quote, 0); at >= 0; at = s.IndexOf(quote, start) {
		c.Safepoint()
		addSubstring(c, &builder, s, start, at)
		addString(c, &builder, escaped)
		start = at + 1
	}
	if start == 0 {
		return s
	}
	addSubstring(c, &builder, s, start, s.Len())
	return buildString(c, &builder)
}
