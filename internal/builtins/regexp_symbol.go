// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"strings"

	"github.com/tom96da/re7"
	re7es "github.com/tom96da/re7/es"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// The methods of RegExp.prototype that the methods of strings call by their symbols (22.2.6), and the RegExp String
// Iterator Objects (22.2.9).

// maxSplitLimit is 2^32 - 1, the limit of a split without one.
const maxSplitLimit = 1<<32 - 1

// matchFlags is the flags property of a RegExp, with what the methods ask of it.
type matchFlags struct {
	text           value.String
	global, sticky bool
	unicode        bool // Whether a match takes whole code points.
}

func getFlags(c *es.Agent, obj *es.Object) matchFlags {
	text := es.ToString(c, obj.Get(c, keyFlags, obj.Value()))
	flags := text.ToWTF8()
	return matchFlags{
		text: text, global: strings.Contains(flags, "g"), sticky: strings.Contains(flags, "y"),
		unicode: strings.ContainsAny(flags, "uv"),
	}
}

// unmodifiedGlobalRegExp returns the RegExp of obj for a method that matches the whole text by flags, when the result
// of a match reaches no code of a program and the RegExp's own flags make it match as flags do.
func unmodifiedGlobalRegExp(c *es.Agent, obj *es.Object, flags matchFlags) (*regExpObject, bool) {
	if !flags.global {
		return nil, false
	}
	re, ok := unmodifiedRegExp(c, obj)
	return re, ok && re.flags&re7es.Global != 0 && flags.unicode == (re.flags&(re7es.Unicode|re7es.UnicodeSets) != 0)
}

// matchedString returns the text of a match, and moves the lastIndex of obj past an empty one.
func matchedString(c *es.Agent, obj, result *es.Object, s value.String, unicode bool) value.String {
	matched := es.ToString(c, result.Get(c, value.IndexKey(0), result.Value()))
	if matched.Len() == 0 {
		setLastIndex(c, obj, advanceStringIndex(s, getLastIndex(c, obj), unicode))
	}
	return matched
}

func (obj regExpPrototype) match(c *es.Agent, args []value.Value) value.Value {
	s := es.ToString(c, es.Argument(args, 0))
	flags := getFlags(c, obj.Object)
	if !flags.global {
		return orNull(regExpExec(c, obj.Object, s))
	}
	setLastIndex(c, obj.Object, 0)
	// Avoids an array for each match.
	if re, ok := unmodifiedGlobalRegExp(c, obj.Object, flags); ok {
		return re.matchDirect(c, s)
	}
	var matches []value.Value
	for {
		c.Safepoint()
		result := regExpExec(c, obj.Object, s)
		if result == nil {
			break
		}
		matches = append(matches, matchedString(c, obj.Object, result, s, flags.unicode).Value())
	}
	if matches == nil {
		return value.Null()
	}
	return es.CreateArrayFromList(c, matches).Value()
}

func (obj *regExpObject) matchDirect(c *es.Agent, s value.String) value.Value {
	var matches []value.Value
	if text, ok := s.Latin1(); ok {
		view := obj.matcher.Latin1()
		view.Hooks = re7es.Hooks[byte]{
			re7.OnResult(func(p re7.Piece[byte]) { matches = append(matches, s.Sub(p.Start, p.End).Value()) }),
		}
		view.Match(text)
	} else {
		view := obj.matcher.UTF16()
		view.Hooks = re7es.Hooks[uint16]{
			re7.OnResult(func(p re7.Piece[uint16]) { matches = append(matches, s.Sub(p.Start, p.End).Value()) }),
		}
		view.Match(sharedUTF16(s))
	}
	if matches == nil {
		return value.Null()
	}
	return es.CreateArrayFromList(c, matches).Value()
}

func (obj regExpPrototype) matchAll(c *es.Agent, args []value.Value) value.Value {
	s := es.ToString(c, es.Argument(args, 0))
	ctor := es.SpeciesConstructor(c, obj.Object, c.Realm().Intrinsic(es.RegExpConstructor))
	flags := getFlags(c, obj.Object)
	matcher := es.ObjectOf(es.Construct(c, ctor, []value.Value{obj.Value(), flags.text.Value()}, nil))
	setLastIndex(c, matcher, getLastIndex(c, obj.Object))
	proto := c.Realm().Intrinsic(es.RegExpStringIteratorPrototype)
	iter := es.Create(c, proto, regExpStringIteratorKind, &regExpStringIteratorObject{
		iteratingRegExp: matcher, iteratedString: s, global: flags.global, unicode: flags.unicode,
	})
	return iter.Value()
}

func (obj regExpPrototype) replace(c *es.Agent, args []value.Value) value.Value {
	s := es.ToString(c, es.Argument(args, 0))
	replace := newReplacer(c, es.Argument(args, 1))
	flags := getFlags(c, obj.Object)
	if flags.global {
		setLastIndex(c, obj.Object, 0)
	}
	// Avoids an array for each match.
	if re, ok := unmodifiedGlobalRegExp(c, obj.Object, flags); ok && replace.function.IsUndefined() {
		return re.replaceTemplateDirect(c, s, replace.template)
	}
	var results []*es.Object
	for {
		c.Safepoint()
		result := regExpExec(c, obj.Object, s)
		if result == nil {
			break
		}
		results = append(results, result)
		if !flags.global {
			break
		}
		matchedString(c, obj.Object, result, s, flags.unicode)
	}
	var builder value.Builder
	next := 0
	for _, result := range results {
		c.Safepoint()
		match := readMatch(c, result, s)
		replacement := replace.replacement(c, match)
		if match.position >= next {
			addSubstring(c, &builder, s, next, match.position)
			addString(c, &builder, replacement)
			next = match.position + match.matched.Len()
		}
	}
	if next < s.Len() {
		addSubstring(c, &builder, s, next, s.Len())
	}
	return build(c, &builder).Value()
}

func (obj *regExpObject) replaceTemplateDirect(c *es.Agent, s, template value.String) value.Value {
	var builder value.Builder
	text, isLatin1 := s.Latin1()
	if replacement, ok := template.Latin1(); ok && isLatin1 {
		view := obj.matcher.Latin1()
		view.Hooks = re7es.Hooks[byte]{
			re7.OnResult(func(p re7.Piece[byte]) {
				from := s
				if p.Kind == re7.PieceReplacement {
					from = template
				}
				addSubstring(c, &builder, from, p.Start, p.End)
			}),
		}
		view.Replace(text, replacement)
	} else {
		view := obj.matcher.UTF16()
		view.Hooks = re7es.Hooks[uint16]{
			re7.OnResult(func(p re7.Piece[uint16]) {
				from := s
				if p.Kind == re7.PieceReplacement {
					from = template
				}
				addSubstring(c, &builder, from, p.Start, p.End)
			}),
		}
		view.Replace(sharedUTF16(s), sharedUTF16(template))
	}
	return build(c, &builder).Value()
}

// readMatch reads the result of a match of s, which may be any object, as RegExp.prototype[Symbol.replace] does.
func readMatch(c *es.Agent, result *es.Object, s value.String) *matchedText {
	length := es.LengthOfArrayLike(c, result)
	match := &matchedText{s: s, matched: es.ToString(c, result.Get(c, value.IndexKey(0), result.Value()))}
	position := es.ToIntegerOrInfinity(c, result.Get(c, keyIndex, result.Value()))
	match.position = int(clamp(position, float64(s.Len())))
	for n := float64(1); n < length; n++ {
		c.Safepoint()
		capture := result.Get(c, value.KeyFromNumber(n), result.Value())
		if !capture.IsUndefined() {
			capture = es.ToString(c, capture).Value()
		}
		match.captures = append(match.captures, capture)
	}
	match.groups = result.Get(c, keyGroups, result.Value())
	return match
}

func (obj regExpPrototype) search(c *es.Agent, args []value.Value) value.Value {
	s := es.ToString(c, es.Argument(args, 0))
	// Avoids an array for the match. The steps restore lastIndex, so they show only when it cannot be written.
	if re, ok := unmodifiedRegExp(c, obj.Object); ok && re.lastIndexWritable(c) {
		return re.searchDirect(s)
	}
	previous := obj.Get(c, keyLastIndex, obj.Value())
	if !value.SameValue(previous, value.Number(0)) {
		setLastIndex(c, obj.Object, 0)
	}
	result := regExpExec(c, obj.Object, s)
	if current := obj.Get(c, keyLastIndex, obj.Value()); !value.SameValue(current, previous) {
		es.Set(c, obj.Object, keyLastIndex, previous, true)
	}
	if result == nil {
		return value.Number(-1)
	}
	return result.Get(c, keyIndex, result.Value())
}

func (obj *regExpObject) searchDirect(s value.String) value.Value {
	var index int
	if text, ok := s.Latin1(); ok {
		index = obj.matcher.Latin1().Search(text)
	} else {
		index = obj.matcher.UTF16().Search(sharedUTF16(s))
	}
	return value.Number(float64(index))
}

// lastIndexWritable reports whether a write of lastIndex succeeds.
func (obj *regExpObject) lastIndexWritable(c *es.Agent) bool {
	desc, ok := obj.GetOwnProperty(c, keyLastIndex)
	return ok && desc.Attrs&es.AttrWritable != 0
}

//nolint:gocognit // the specification's steps in order, to be checked against it
func (obj regExpPrototype) split(c *es.Agent, args []value.Value) value.Value {
	s := es.ToString(c, es.Argument(args, 0))
	ctor := es.SpeciesConstructor(c, obj.Object, c.Realm().Intrinsic(es.RegExpConstructor))
	flags := getFlags(c, obj.Object)
	splitFlags := flags.text
	if !flags.sticky {
		splitFlags = es.Concat(c, splitFlags, es.GoString("y"))
	}
	splitter := es.ObjectOf(es.Construct(c, ctor, []value.Value{obj.Value(), splitFlags.Value()}, nil))
	limit := splitLimit(c, es.Argument(args, 1))
	if limit == 0 {
		return es.CreateArrayFromList(c, nil).Value()
	}
	if s.Len() == 0 {
		if regExpExec(c, splitter, s) != nil {
			return es.CreateArrayFromList(c, nil).Value()
		}
		return es.CreateArrayFromList(c, []value.Value{s.Value()}).Value()
	}
	var parts []value.Value
	lastMatchEnd := 0
	for searchIndex := 0; searchIndex < s.Len(); {
		c.Safepoint()
		setLastIndex(c, splitter, float64(searchIndex))
		result := regExpExec(c, splitter, s)
		matchEnd := lastMatchEnd
		if result != nil {
			matchEnd = int(min(getLastIndex(c, splitter), float64(s.Len())))
		}
		if matchEnd == lastMatchEnd {
			searchIndex = int(advanceStringIndex(s, float64(searchIndex), flags.unicode))
			continue
		}
		parts = append(parts, s.Sub(lastMatchEnd, searchIndex).Value())
		if float64(len(parts)) == limit {
			return es.CreateArrayFromList(c, parts).Value()
		}
		lastMatchEnd = matchEnd
		length := es.LengthOfArrayLike(c, result)
		for n := float64(1); n < length; n++ {
			c.Safepoint()
			parts = append(parts, result.Get(c, value.KeyFromNumber(n), result.Value()))
			if float64(len(parts)) == limit {
				return es.CreateArrayFromList(c, parts).Value()
			}
		}
		searchIndex = lastMatchEnd
	}
	parts = append(parts, s.Sub(lastMatchEnd, s.Len()).Value())
	return es.CreateArrayFromList(c, parts).Value()
}

// splitLimit returns the limit of the parts of a split.
func splitLimit(c *es.Agent, v value.Value) float64 {
	if v.IsUndefined() {
		return maxSplitLimit
	}
	return float64(value.ToUint32(es.ToNumber(c, v)))
}

// regExpStringIteratorObject is a RegExp String Iterator with its internal slots.
type regExpStringIteratorObject struct {
	es.Object

	iteratingRegExp *es.Object
	iteratedString  value.String
	global          bool
	unicode         bool
	done            bool
}

var regExpStringIteratorKind = &es.ObjectKind{Name: "RegExp String Iterator"}

// asRegExpStringIterator returns the RegExp String Iterator in v, and false when v is none.
func asRegExpStringIterator(_ *es.Agent, v value.Value) (*regExpStringIteratorObject, bool) {
	return es.OfKind[regExpStringIteratorObject](v, regExpStringIteratorKind)
}

var regExpStringIteratorPrototypeBuiltin = es.BuiltinObject[*regExpStringIteratorObject]{
	Name:      "%RegExpStringIteratorPrototype%",
	Intrinsic: es.RegExpStringIteratorPrototype,
	Proto:     es.IteratorPrototype,
	This:      asRegExpStringIterator,
	What:      "a RegExp String Iterator",
	Properties: []es.Property[*regExpStringIteratorObject]{
		{Name: "next", Method: (*regExpStringIteratorObject).next},
		{Symbol: value.SymbolToStringTag, Value: "RegExp String Iterator", Attrs: es.ConfigurableOnly},
	},
}

func (iter *regExpStringIteratorObject) next(c *es.Agent, _ []value.Value) value.Value {
	if iter.done {
		return es.CreateIteratorResultObject(c, value.Undefined(), true).Value()
	}
	match := regExpExec(c, iter.iteratingRegExp, iter.iteratedString)
	if match == nil {
		iter.done = true
		return es.CreateIteratorResultObject(c, value.Undefined(), true).Value()
	}
	if iter.global {
		matchedString(c, iter.iteratingRegExp, match, iter.iteratedString, iter.unicode)
	} else {
		iter.done = true
	}
	return es.CreateIteratorResultObject(c, match.Value(), false).Value()
}
