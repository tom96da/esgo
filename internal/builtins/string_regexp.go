// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"strings"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// The methods of String.prototype that take a regular expression (22.1.3), with GetSubstitution.

// stringCoercible is the this value of the methods that take a regular expression, which may get it before it becomes a
// string.
type stringCoercible struct{ this value.Value }

func asStringCoercible(_ *es.Agent, v value.Value) (stringCoercible, bool) {
	return stringCoercible{v}, !v.IsNullish()
}

// callPattern calls the method k of pattern with args when pattern is an object that has one, and reports whether it
// did.
func callPattern(c *es.Agent, pattern value.Value, k value.Key, args ...value.Value) (value.Value, bool) {
	if !pattern.IsObject() {
		return value.Undefined(), false
	}
	method := es.GetMethod(c, pattern, k)
	if method.IsUndefined() {
		return value.Undefined(), false
	}
	return es.Call(c, method, pattern, args...), true
}

// requireGlobal throws TypeError when pattern is a regular expression without the g flag.
func requireGlobal(c *es.Agent, pattern value.Value, method string) {
	if !pattern.IsObject() || !isRegExp(c, pattern) {
		return
	}
	flags := es.ObjectOf(pattern).Get(c, keyFlags, pattern)
	if flags.IsNullish() {
		c.ThrowTypeError(es.NotA("the flags of the regular expression", flags, "a string"))
	}
	if !strings.Contains(es.ToString(c, flags).ToWTF8(), "g") {
		c.ThrowTypeError("the regular expression of " + method + " has no g flag")
	}
}

// invokeRegExp calls the method k of a new RegExp of pattern with s.
func invokeRegExp(c *es.Agent, k value.Key, s value.String, pattern, flags value.Value) value.Value {
	obj := regExpCreate(c, pattern, flags)
	return es.Call(c, obj.Get(c, k, obj.Value()), obj.Value(), s.Value())
}

func (recv stringCoercible) match(c *es.Agent, args []value.Value) value.Value {
	if v, ok := callPattern(c, es.Argument(args, 0), keyMatch, recv.this); ok {
		return v
	}
	return invokeRegExp(c, keyMatch, es.ToString(c, recv.this), es.Argument(args, 0), value.Undefined())
}

func (recv stringCoercible) matchAll(c *es.Agent, args []value.Value) value.Value {
	requireGlobal(c, es.Argument(args, 0), "String.prototype.matchAll")
	if v, ok := callPattern(c, es.Argument(args, 0), keyMatchAll, recv.this); ok {
		return v
	}
	return invokeRegExp(c, keyMatchAll, es.ToString(c, recv.this), es.Argument(args, 0), goValue("g"))
}

func (recv stringCoercible) replace(c *es.Agent, args []value.Value) value.Value {
	if v, ok := callPattern(c, es.Argument(args, 0), keyReplace, recv.this, es.Argument(args, 1)); ok {
		return v
	}
	s := es.ToString(c, recv.this)
	search := es.ToString(c, es.Argument(args, 0))
	replace := newReplacer(c, es.Argument(args, 1))
	position := s.IndexOf(search, 0)
	if position < 0 {
		return s.Value()
	}
	match := &matchedText{s: s, matched: search, position: position, groups: value.Undefined()}
	replacement := replace.replacement(c, match)
	var builder value.Builder
	addSubstring(c, &builder, s, 0, position)
	addString(c, &builder, replacement)
	addSubstring(c, &builder, s, position+search.Len(), s.Len())
	return buildString(c, &builder).Value()
}

func (recv stringCoercible) replaceAll(c *es.Agent, args []value.Value) value.Value {
	requireGlobal(c, es.Argument(args, 0), "String.prototype.replaceAll")
	if v, ok := callPattern(c, es.Argument(args, 0), keyReplace, recv.this, es.Argument(args, 1)); ok {
		return v
	}
	s := es.ToString(c, recv.this)
	search := es.ToString(c, es.Argument(args, 0))
	replace := newReplacer(c, es.Argument(args, 1))
	var positions []int
	for from := 0; from <= s.Len(); {
		c.Safepoint()
		position := s.IndexOf(search, from)
		if position < 0 {
			break
		}
		positions = append(positions, position)
		from = position + max(1, search.Len())
	}
	var builder value.Builder
	end := 0
	for _, position := range positions {
		c.Safepoint()
		match := &matchedText{s: s, matched: search, position: position, groups: value.Undefined()}
		replacement := replace.replacement(c, match)
		addSubstring(c, &builder, s, end, position)
		addString(c, &builder, replacement)
		end = position + search.Len()
	}
	addSubstring(c, &builder, s, end, s.Len())
	return buildString(c, &builder).Value()
}

func (recv stringCoercible) search(c *es.Agent, args []value.Value) value.Value {
	if v, ok := callPattern(c, es.Argument(args, 0), keySearch, recv.this); ok {
		return v
	}
	return invokeRegExp(c, keySearch, es.ToString(c, recv.this), es.Argument(args, 0), value.Undefined())
}

func (recv stringCoercible) split(c *es.Agent, args []value.Value) value.Value {
	if v, ok := callPattern(c, es.Argument(args, 0), keySplit, recv.this, es.Argument(args, 1)); ok {
		return v
	}
	s := es.ToString(c, recv.this)
	limit := splitLimit(c, es.Argument(args, 1))
	separator := es.ToString(c, es.Argument(args, 0))
	switch {
	case limit == 0:
		return es.CreateArrayFromList(c, nil).Value()
	case es.Argument(args, 0).IsUndefined():
		return es.CreateArrayFromList(c, []value.Value{s.Value()}).Value()
	case separator.Len() == 0:
		parts := make([]value.Value, int(min(limit, float64(s.Len()))))
		for i := range parts {
			c.Safepoint()
			parts[i] = s.Sub(i, i+1).Value()
		}
		return es.CreateArrayFromList(c, parts).Value()
	}
	var parts []value.Value
	start := 0
	for {
		c.Safepoint()
		i := s.IndexOf(separator, start)
		if i < 0 {
			break
		}
		parts = append(parts, s.Sub(start, i).Value())
		if float64(len(parts)) == limit {
			return es.CreateArrayFromList(c, parts).Value()
		}
		start = i + separator.Len()
	}
	parts = append(parts, s.Sub(start, s.Len()).Value())
	return es.CreateArrayFromList(c, parts).Value()
}

// matchedText is a match to replace. The captures are strings or undefined, and groups holds the named ones or is
// undefined.
type matchedText struct {
	s        value.String
	matched  value.String
	position int
	captures []value.Value
	groups   value.Value
}

// replacer is the replacement value of a replace method, which is a function or a template.
type replacer struct {
	function value.Value // Undefined for a template.
	template value.String
	// What a search for each match would find again.
	firstDollar int // The first "$" of the template, and -1 without one.
	lastGreater int // The last ">" of the template, and -1 without one.
}

func newReplacer(c *es.Agent, v value.Value) *replacer {
	if es.IsCallable(v) {
		return &replacer{function: v}
	}
	template := es.ToString(c, v)
	return &replacer{
		function: value.Undefined(), template: template, firstDollar: template.IndexOf(value.FromUnit('$'), 0),
		lastGreater: template.LastIndexOf(value.FromUnit('>'), template.Len()),
	}
}

// replacement returns the text that replaces match.
func (r *replacer) replacement(c *es.Agent, match *matchedText) value.String {
	if r.function.IsUndefined() {
		groups := match.groups
		if !groups.IsUndefined() {
			groups = es.ToObject(c, groups).Value()
		}
		return r.getSubstitution(c, match, es.ObjectOf(groups))
	}
	args := append([]value.Value{match.matched.Value()}, match.captures...)
	args = append(args, value.Number(float64(match.position)), match.s.Value())
	if !match.groups.IsUndefined() {
		args = append(args, match.groups)
	}
	return es.ToString(c, es.Call(c, r.function, value.Undefined(), args...))
}

// getSubstitution is GetSubstitution, with groups nil for no named captures.
//
//nolint:cyclop // each case is one step of the specification, in its order, to be checked against it
func (r *replacer) getSubstitution(c *es.Agent, match *matchedText, groups *es.Object) value.String {
	template, dollar := r.template, value.FromUnit('$')
	if r.firstDollar < 0 {
		return template
	}
	var builder value.Builder
	add := func(s value.String, from, to int) { addSubstring(c, &builder, s, from, to) }
	pos := 0
	for next := r.firstDollar; next >= 0; next = template.IndexOf(dollar, pos) {
		c.Safepoint()
		add(template, pos, next)
		pos = next + 2
		switch unit := template.CharCodeAt(next + 1); {
		case unit == '$':
			add(dollar, 0, 1)
		case unit == '`':
			add(match.s, 0, match.position)
		case unit == '&':
			add(match.matched, 0, match.matched.Len())
		case unit == '\'':
			add(match.s, min(match.position+match.matched.Len(), match.s.Len()), match.s.Len())
		case unit >= '0' && unit <= '9':
			index, end := captureIndex(template, next, len(match.captures))
			pos = end
			if index < 1 || index > len(match.captures) {
				add(template, next, end)
			} else if capture := match.captures[index-1]; !capture.IsUndefined() {
				add(capture.Str(), 0, capture.Str().Len())
			}
		case unit == '<' && groups != nil && pos <= r.lastGreater:
			end := template.IndexOf(value.FromUnit('>'), pos)
			capture := groups.Get(c, value.KeyFromString(template.Sub(pos, end)), groups.Value())
			if !capture.IsUndefined() {
				s := es.ToString(c, capture)
				add(s, 0, s.Len())
			}
			pos = end + 1
		default:
			add(dollar, 0, 1)
			pos = next + 1
		}
	}
	add(template, pos, template.Len())
	return buildString(c, &builder)
}

// captureIndex reads the number of a capture after the dollar sign at dollar, and returns it with where it ends. It
// has two digits only when there are as many captures.
func captureIndex(template value.String, dollar, captures int) (int, int) {
	const base = 10
	index := template.CharCodeAt(dollar+1) - '0'
	if second := template.CharCodeAt(dollar + 2); second >= '0' && second <= '9' {
		if two := base*index + second - '0'; two <= captures {
			return two, dollar + 3
		}
	}
	return index, dollar + 2
}
