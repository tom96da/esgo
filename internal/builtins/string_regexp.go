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
// did. A message names pattern by role.
func callPattern(a *es.Agent, pattern value.Value, k value.Key, role string, args ...value.Value) (value.Value, bool) {
	if !pattern.IsObject() {
		return value.Undefined(), false
	}
	method := es.GetMethod(a, pattern, k, "", role, nil)
	if method.IsUndefined() {
		return value.Undefined(), false
	}
	return es.Call(a, method, pattern, args...), true
}

// requireGlobal throws TypeError when pattern is a regular expression without the g flag.
func requireGlobal(a *es.Agent, pattern value.Value, role string) {
	if !pattern.IsObject() || !isRegExp(a, pattern) {
		return
	}
	flags := es.ObjectOf(pattern).Get(a, keyFlags, pattern)
	es.RequireObjectCoercible(a, flags, "", `the property "flags" of `+role)
	if !strings.Contains(es.ToString(a, flags).ToWTF8(), "g") {
		a.ThrowTypeError(role + " has no g flag")
	}
}

// invokeRegExp calls the method k of a new RegExp of pattern with s.
func invokeRegExp(a *es.Agent, k value.Key, s value.String, pattern, flags value.Value) value.Value {
	obj := regExpCreate(a, pattern, flags)
	return es.Call(a, obj.Get(a, k, obj.Value()), obj.Value(), s.Value())
}

func (recv stringCoercible) match(a *es.Agent, args []value.Value) value.Value {
	v, ok := callPattern(a, es.Argument(args, 0), keyMatch, "the regexp or pattern of String.prototype.match", recv.this)
	if ok {
		return v
	}
	return invokeRegExp(a, keyMatch, es.ToString(a, recv.this), es.Argument(args, 0), value.Undefined())
}

func (recv stringCoercible) matchAll(a *es.Agent, args []value.Value) value.Value {
	requireGlobal(a, es.Argument(args, 0), "the regexp or pattern of String.prototype.matchAll")
	v, ok := callPattern(a, es.Argument(args, 0), keyMatchAll, "the regexp or pattern of String.prototype.matchAll",
		recv.this)
	if ok {
		return v
	}
	return invokeRegExp(a, keyMatchAll, es.ToString(a, recv.this), es.Argument(args, 0), goValue("g"))
}

func (recv stringCoercible) replace(a *es.Agent, args []value.Value) value.Value {
	v, ok := callPattern(a, es.Argument(args, 0), keyReplace, "the search value of String.prototype.replace", recv.this,
		es.Argument(args, 1))
	if ok {
		return v
	}
	s := es.ToString(a, recv.this)
	search := es.ToString(a, es.Argument(args, 0))
	replace := newReplacer(a, es.Argument(args, 1))
	position := s.IndexOf(search, 0)
	if position < 0 {
		return s.Value()
	}
	match := &matchedText{s: s, matched: search, position: position, groups: value.Undefined()}
	replacement := replace.replacement(a, match)
	var builder value.Builder
	addSubstring(a, &builder, s, 0, position)
	addString(a, &builder, replacement)
	addSubstring(a, &builder, s, position+search.Len(), s.Len())
	return buildString(a, &builder).Value()
}

func (recv stringCoercible) replaceAll(a *es.Agent, args []value.Value) value.Value {
	requireGlobal(a, es.Argument(args, 0), "the search value of String.prototype.replaceAll")
	v, ok := callPattern(a, es.Argument(args, 0), keyReplace, "the search value of String.prototype.replaceAll",
		recv.this, es.Argument(args, 1))
	if ok {
		return v
	}
	s := es.ToString(a, recv.this)
	search := es.ToString(a, es.Argument(args, 0))
	replace := newReplacer(a, es.Argument(args, 1))
	var positions []int
	for from := 0; from <= s.Len(); {
		a.Safepoint()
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
		a.Safepoint()
		match := &matchedText{s: s, matched: search, position: position, groups: value.Undefined()}
		replacement := replace.replacement(a, match)
		addSubstring(a, &builder, s, end, position)
		addString(a, &builder, replacement)
		end = position + search.Len()
	}
	addSubstring(a, &builder, s, end, s.Len())
	return buildString(a, &builder).Value()
}

func (recv stringCoercible) search(a *es.Agent, args []value.Value) value.Value {
	v, ok := callPattern(a, es.Argument(args, 0), keySearch, "the regexp or pattern of String.prototype.search", recv.this)
	if ok {
		return v
	}
	return invokeRegExp(a, keySearch, es.ToString(a, recv.this), es.Argument(args, 0), value.Undefined())
}

func (recv stringCoercible) split(a *es.Agent, args []value.Value) value.Value {
	v, ok := callPattern(a, es.Argument(args, 0), keySplit, "the separator of String.prototype.split", recv.this,
		es.Argument(args, 1))
	if ok {
		return v
	}
	s := es.ToString(a, recv.this)
	limit := splitLimit(a, es.Argument(args, 1))
	separator := es.ToString(a, es.Argument(args, 0))
	switch {
	case limit == 0:
		return es.CreateArrayFromList(a, nil).Value()
	case es.Argument(args, 0).IsUndefined():
		return es.CreateArrayFromList(a, []value.Value{s.Value()}).Value()
	case separator.Len() == 0:
		parts := make([]value.Value, int(min(limit, float64(s.Len()))))
		for i := range parts {
			a.Safepoint()
			parts[i] = s.Sub(i, i+1).Value()
		}
		return es.CreateArrayFromList(a, parts).Value()
	}
	var parts []value.Value
	start := 0
	for {
		a.Safepoint()
		i := s.IndexOf(separator, start)
		if i < 0 {
			break
		}
		parts = append(parts, s.Sub(start, i).Value())
		if float64(len(parts)) == limit {
			return es.CreateArrayFromList(a, parts).Value()
		}
		start = i + separator.Len()
	}
	parts = append(parts, s.Sub(start, s.Len()).Value())
	return es.CreateArrayFromList(a, parts).Value()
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

func newReplacer(a *es.Agent, v value.Value) *replacer {
	if es.IsCallable(v) {
		return &replacer{function: v}
	}
	template := es.ToString(a, v)
	return &replacer{
		function: value.Undefined(), template: template, firstDollar: template.IndexOf(value.FromUnit('$'), 0),
		lastGreater: template.LastIndexOf(value.FromUnit('>'), template.Len()),
	}
}

// replacement returns the text that replaces match.
func (r *replacer) replacement(a *es.Agent, match *matchedText) value.String {
	if r.function.IsUndefined() {
		groups := match.groups
		if !groups.IsUndefined() {
			groups = es.ToObject(a, groups, `the property "groups" of the result of the exec method`).Value()
		}
		return r.getSubstitution(a, match, es.ObjectOf(groups))
	}
	args := append([]value.Value{match.matched.Value()}, match.captures...)
	args = append(args, value.Number(float64(match.position)), match.s.Value())
	if !match.groups.IsUndefined() {
		args = append(args, match.groups)
	}
	return es.ToString(a, es.Call(a, r.function, value.Undefined(), args...))
}

// getSubstitution is GetSubstitution, with groups nil for no named captures.
//
//nolint:cyclop // each case is one step of the specification, in its order, to be checked against it
func (r *replacer) getSubstitution(a *es.Agent, match *matchedText, groups *es.Object) value.String {
	template, dollar := r.template, value.FromUnit('$')
	if r.firstDollar < 0 {
		return template
	}
	var builder value.Builder
	add := func(s value.String, from, to int) { addSubstring(a, &builder, s, from, to) }
	pos := 0
	for next := r.firstDollar; next >= 0; next = template.IndexOf(dollar, pos) {
		a.Safepoint()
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
			capture := groups.Get(a, value.KeyFromString(template.Sub(pos, end)), groups.Value())
			if !capture.IsUndefined() {
				s := es.ToString(a, capture)
				add(s, 0, s.Len())
			}
			pos = end + 1
		default:
			add(dollar, 0, 1)
			pos = next + 1
		}
	}
	add(template, pos, template.Len())
	return buildString(a, &builder)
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
