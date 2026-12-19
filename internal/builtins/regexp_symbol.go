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

// advancePastEmptyMatch moves the lastIndex of obj past a match that is empty, and returns the text of the match.
func advancePastEmptyMatch(c *es.Agent, obj, result *es.Object, s value.String, unicode bool) value.String {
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
		matches = append(matches, advancePastEmptyMatch(c, obj.Object, result, s, flags.unicode).Value())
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
			re7.OnCheckpoint(c.SafepointFunc()),
			re7.OnResult(func(p re7.Piece[byte]) { matches = append(matches, s.Sub(p.Start, p.End).Value()) }),
		}
		view.Match(text)
	} else {
		view := obj.matcher.UTF16()
		view.Hooks = re7es.Hooks[uint16]{
			re7.OnCheckpoint(c.SafepointFunc()),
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
	if re, ok := unmodifiedGlobalRegExp(c, obj.Object, flags); ok {
		return re.replaceDirect(c, s, replace)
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
		advancePastEmptyMatch(c, obj.Object, result, s, flags.unicode)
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
	return buildString(c, &builder).Value()
}

func (obj *regExpObject) replaceDirect(c *es.Agent, s value.String, replace *replacer) value.Value {
	if replace.function.IsUndefined() {
		return obj.replaceTemplateDirect(c, s, replace.template)
	}
	return obj.replaceFunctionDirect(c, s, replace)
}

func (obj *regExpObject) replaceTemplateDirect(c *es.Agent, s, template value.String) value.Value {
	var builder value.Builder
	text, isLatin1 := s.Latin1()
	if replacement, ok := template.Latin1(); ok && isLatin1 {
		view := obj.matcher.Latin1()
		view.Hooks = re7es.Hooks[byte]{
			re7.OnCheckpoint(c.SafepointFunc()),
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
			re7.OnCheckpoint(c.SafepointFunc()),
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
	return buildString(c, &builder).Value()
}

func (obj *regExpObject) replaceFunctionDirect(c *es.Agent, s value.String, replace *replacer) value.Value {
	var builder value.Builder
	if text, ok := s.Latin1(); ok {
		view := obj.matcher.Latin1()
		view.Hooks = re7es.Hooks[byte]{
			re7.OnCheckpoint(c.SafepointFunc()),
			re7.OnResult(func(p re7.Piece[byte]) { addSubstring(c, &builder, s, p.Start, p.End) }),
		}
		view.ReplaceFunc(text, func(args re7es.ReplacerArgs[byte]) []byte {
			addString(c, &builder, replace.replacement(c, readReplacerArgs(c, args, s, s.SubOfLatin1)))
			return nil // Avoids a copy of the replacement, which the builder has already.
		})
	} else {
		view := obj.matcher.UTF16()
		view.Hooks = re7es.Hooks[uint16]{
			re7.OnCheckpoint(c.SafepointFunc()),
			re7.OnResult(func(p re7.Piece[uint16]) { addSubstring(c, &builder, s, p.Start, p.End) }),
		}
		view.ReplaceFunc(sharedUTF16(s), func(args re7es.ReplacerArgs[uint16]) []uint16 {
			addString(c, &builder, replace.replacement(c, readReplacerArgs(c, args, s, s.SubOfUTF16)))
			return nil // Avoids a copy of the replacement, which the builder has already.
		})
	}
	return buildString(c, &builder).Value()
}

// readReplacerArgs reads a match of s that re7 gives to a replacement function, where stringOf makes the string of a
// part of s.
func readReplacerArgs[S byte | uint16](c *es.Agent, args re7es.ReplacerArgs[S], s value.String,
	stringOf func(part []S) value.String,
) *matchedText {
	substring := func(part []S) value.Value {
		if part == nil {
			return value.Undefined()
		}
		return stringOf(part).Value()
	}
	captures := make([]value.Value, len(args.Captures))
	for i, capture := range args.Captures {
		captures[i] = substring(capture)
	}
	groups := groupsObject(c, args.Groups, func(g re7es.Group[S]) (string, value.Value) {
		return g.Name, substring(g.Value)
	})
	return &matchedText{s: s, matched: stringOf(args.Match), position: args.Offset, captures: captures, groups: groups}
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
		return re.searchDirect(c, s)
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

func (obj *regExpObject) searchDirect(c *es.Agent, s value.String) value.Value {
	var index int
	if text, ok := s.Latin1(); ok {
		view := obj.matcher.Latin1()
		view.Hooks = re7es.Hooks[byte]{re7.OnCheckpoint(c.SafepointFunc())}
		index = view.Search(text)
	} else {
		view := obj.matcher.UTF16()
		view.Hooks = re7es.Hooks[uint16]{re7.OnCheckpoint(c.SafepointFunc())}
		index = view.Search(sharedUTF16(s))
	}
	return value.Number(float64(index))
}

// lastIndexWritable reports whether a write of lastIndex succeeds.
func (obj *regExpObject) lastIndexWritable(c *es.Agent) bool {
	desc, ok := obj.GetOwnProperty(c, keyLastIndex)
	return ok && desc.Attrs&es.AttrWritable != 0
}

//nolint:gocognit,funlen // the specification's steps in order, to be checked against it
func (obj regExpPrototype) split(c *es.Agent, args []value.Value) value.Value {
	s := es.ToString(c, es.Argument(args, 0))
	ctor := es.SpeciesConstructor(c, obj.Object, c.Realm().Intrinsic(es.RegExpConstructor))
	flags := getFlags(c, obj.Object)
	splitFlags := flags.text
	if !flags.sticky {
		splitFlags = es.Concat(c, splitFlags, es.GoString("y"))
	}
	making := startSplitter(c, ctor, obj.Object, splitFlags)
	limit := splitLimit(c, es.Argument(args, 1))
	// Avoids the splitter, and an array for each match.
	if re, ok := making.unmodifiedSplitter(c); ok {
		return re.splitDirect(c, s, limit)
	}
	splitter := making.finish(c)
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

func (obj *regExpObject) splitDirect(c *es.Agent, s value.String, limit float64) value.Value {
	if limit == 0 {
		return es.CreateArrayFromList(c, nil).Value()
	}
	n := -1
	if limit < maxSplitLimit {
		n = int(limit)
	}
	var parts []value.Value
	if text, ok := s.Latin1(); ok {
		view := obj.matcher.Latin1()
		view.Hooks = re7es.Hooks[byte]{
			re7.OnCheckpoint(c.SafepointFunc()),
			re7.OnResult(func(p re7.Piece[byte]) {
				part := value.Undefined()
				if p.Kind != re7.PieceMissing {
					part = s.Sub(p.Start, p.End).Value()
				}
				parts = append(parts, part)
			}),
		}
		view.Split(text, n)
	} else {
		view := obj.matcher.UTF16()
		view.Hooks = re7es.Hooks[uint16]{
			re7.OnCheckpoint(c.SafepointFunc()),
			re7.OnResult(func(p re7.Piece[uint16]) {
				part := value.Undefined()
				if p.Kind != re7.PieceMissing {
					part = s.Sub(p.Start, p.End).Value()
				}
				parts = append(parts, part)
			}),
		}
		view.Split(sharedUTF16(s), n)
	}
	return es.CreateArrayFromList(c, parts).Value()
}

// splitterMaking is the Construct of the splitter of a split, whose last part, which no code of a program sees, is
// left until the splitter is needed.
type splitterMaking struct {
	splitter *es.Object // Nil until it is made.
	re       *regExpObject
	matcher  *re7es.Regexp // The matcher of re when Construct read it, which compile may replace later.
	flags    string
}

// startSplitter does what a program sees of the Construct of ctor with obj and flags.
func startSplitter(c *es.Agent, ctor, obj *es.Object, flags value.String) splitterMaking {
	re, ok := asRegExp(c, obj.Value())
	if !ok || ctor != c.Realm().Intrinsic(es.RegExpConstructor) {
		splitter := es.Construct(c, ctor, []value.Value{obj.Value(), flags.Value()}, nil)
		return splitterMaking{splitter: es.ObjectOf(splitter)}
	}
	isRegExp(c, obj.Value()) // Reads @@match, whose getter may compile the RegExp again.
	making := splitterMaking{re: re, matcher: re.matcher, flags: flags.ToWTF8()}
	if !re.hasSplitFlags(making.flags) {
		making.finish(c) // Throws for wrong flags before the limit is read.
	}
	return making
}

// finish returns the splitter, and makes it the first time.
func (making *splitterMaking) finish(c *es.Agent) *es.Object {
	if making.splitter == nil {
		matcher := making.matcher // Keeps the closure from moving making to the heap.
		splitter := regExpAlloc(c, c.Realm().Intrinsic(es.RegExpConstructor))
		splitter.initialize(c, making.flags, func(set re7es.Flag) (*re7es.Regexp, error) { return matcher.Clone(set) })
		making.splitter = &splitter.Object
	}
	return making.splitter
}

// unmodifiedSplitter returns the RegExp that the splitter would be made from, when it matches as the splitter would and
// the result of a match of the splitter would reach no code of a program.
func (making *splitterMaking) unmodifiedSplitter(c *es.Agent) (*regExpObject, bool) {
	return making.re, making.splitter == nil && making.re.matcher == making.matcher && unmodifiedExec(c)
}

// hasSplitFlags reports whether the flags text are those of the RegExp, apart from the flags that a split ignores.
func (obj *regExpObject) hasSplitFlags(text string) bool {
	const ignored = re7es.Global | re7es.Sticky | re7es.HasIndices
	set, err := re7es.ParseFlags(text)
	return err == nil && set&^ignored == obj.flags&^ignored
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
		advancePastEmptyMatch(c, iter.iteratingRegExp, match, iter.iteratedString, iter.unicode)
	} else {
		iter.done = true
	}
	return es.CreateIteratorResultObject(c, match.Value(), false).Value()
}
