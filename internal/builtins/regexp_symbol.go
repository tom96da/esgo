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

func getFlags(a *es.Agent, obj *es.Object) matchFlags {
	text := es.ToString(a, obj.Get(a, keyFlags, obj.Value()))
	flags := text.ToWTF8()
	return matchFlags{
		text: text, global: strings.Contains(flags, "g"), sticky: strings.Contains(flags, "y"),
		unicode: strings.ContainsAny(flags, "uv"),
	}
}

// unmodifiedGlobalRegExp returns the RegExp of obj for a method that matches the whole text by flags, when the result
// of a match reaches no code of a program and the RegExp's own flags make it match as flags do.
func unmodifiedGlobalRegExp(a *es.Agent, obj *es.Object, flags matchFlags) (*regExpObject, bool) {
	if !flags.global {
		return nil, false
	}
	re, ok := unmodifiedRegExp(a, obj)
	return re, ok && re.flags&re7es.Global != 0 && flags.unicode == (re.flags&(re7es.Unicode|re7es.UnicodeSets) != 0)
}

// advancePastEmptyMatch moves the lastIndex of obj past a match that is empty, and returns the text of the match.
func advancePastEmptyMatch(a *es.Agent, obj, result *es.Object, s value.String, unicode bool) value.String {
	matched := es.ToString(a, result.Get(a, value.IndexKey(0), result.Value()))
	if matched.Len() == 0 {
		setLastIndex(a, obj, advanceStringIndex(s, getLastIndex(a, obj), unicode))
	}
	return matched
}

func (obj regExpPrototype) match(a *es.Agent, args []value.Value) value.Value {
	s := es.ToString(a, es.Argument(args, 0))
	flags := getFlags(a, obj.Object)
	if !flags.global {
		return orNull(regExpExec(a, obj.Object, s))
	}
	setLastIndex(a, obj.Object, 0)
	// Avoids an array for each match.
	if re, ok := unmodifiedGlobalRegExp(a, obj.Object, flags); ok {
		return re.matchDirect(a, s)
	}
	var matches []value.Value
	for {
		a.Safepoint()
		result := regExpExec(a, obj.Object, s)
		if result == nil {
			break
		}
		matches = append(matches, advancePastEmptyMatch(a, obj.Object, result, s, flags.unicode).Value())
	}
	if matches == nil {
		return value.Null()
	}
	return es.CreateArrayFromList(a, matches).Value()
}

func (obj *regExpObject) matchDirect(a *es.Agent, s value.String) value.Value {
	var matches []value.Value
	if text, ok := s.Latin1(); ok {
		view := obj.matcher.Latin1()
		view.Hooks = re7es.Hooks[byte]{
			re7.OnCheckpoint(a.SafepointFunc()),
			re7.OnResult(func(p re7.Piece[byte]) { matches = append(matches, s.Sub(p.Start, p.End).Value()) }),
		}
		view.Match(text)
	} else {
		view := obj.matcher.UTF16()
		view.Hooks = re7es.Hooks[uint16]{
			re7.OnCheckpoint(a.SafepointFunc()),
			re7.OnResult(func(p re7.Piece[uint16]) { matches = append(matches, s.Sub(p.Start, p.End).Value()) }),
		}
		view.Match(sharedUTF16(s))
	}
	if matches == nil {
		return value.Null()
	}
	return es.CreateArrayFromList(a, matches).Value()
}

func (obj regExpPrototype) matchAll(a *es.Agent, args []value.Value) value.Value {
	s := es.ToString(a, es.Argument(args, 0))
	ctor := es.SpeciesConstructor(a, obj.Object, a.Realm().Intrinsic(es.RegExpConstructor))
	flags := getFlags(a, obj.Object)
	matcher := es.ObjectOf(es.Construct(a, ctor, []value.Value{obj.Value(), flags.text.Value()}, nil))
	setLastIndex(a, matcher, getLastIndex(a, obj.Object))
	proto := a.Realm().Intrinsic(es.RegExpStringIteratorPrototype)
	iter := es.Create(a, proto, regExpStringIteratorKind, &regExpStringIteratorObject{
		iteratingRegExp: matcher, iteratedString: s, global: flags.global, unicode: flags.unicode,
	})
	return iter.Value()
}

func (obj regExpPrototype) replace(a *es.Agent, args []value.Value) value.Value {
	s := es.ToString(a, es.Argument(args, 0))
	replace := newReplacer(a, es.Argument(args, 1))
	flags := getFlags(a, obj.Object)
	if flags.global {
		setLastIndex(a, obj.Object, 0)
	}
	// Avoids an array for each match.
	if re, ok := unmodifiedGlobalRegExp(a, obj.Object, flags); ok {
		return re.replaceDirect(a, s, replace)
	}
	var results []*es.Object
	for {
		a.Safepoint()
		result := regExpExec(a, obj.Object, s)
		if result == nil {
			break
		}
		results = append(results, result)
		if !flags.global {
			break
		}
		advancePastEmptyMatch(a, obj.Object, result, s, flags.unicode)
	}
	var builder value.Builder
	next := 0
	for _, result := range results {
		a.Safepoint()
		match := readMatch(a, result, s)
		replacement := replace.replacement(a, match)
		if match.position >= next {
			addSubstring(a, &builder, s, next, match.position)
			addString(a, &builder, replacement)
			next = match.position + match.matched.Len()
		}
	}
	if next < s.Len() {
		addSubstring(a, &builder, s, next, s.Len())
	}
	return buildString(a, &builder).Value()
}

func (obj *regExpObject) replaceDirect(a *es.Agent, s value.String, replace *replacer) value.Value {
	if replace.function.IsUndefined() {
		return obj.replaceTemplateDirect(a, s, replace.template)
	}
	return obj.replaceFunctionDirect(a, s, replace)
}

func (obj *regExpObject) replaceTemplateDirect(a *es.Agent, s, template value.String) value.Value {
	var builder value.Builder
	text, isLatin1 := s.Latin1()
	if replacement, ok := template.Latin1(); ok && isLatin1 {
		view := obj.matcher.Latin1()
		view.Hooks = re7es.Hooks[byte]{
			re7.OnCheckpoint(a.SafepointFunc()),
			re7.OnResult(func(p re7.Piece[byte]) {
				from := s
				if p.Kind == re7.PieceReplacement {
					from = template
				}
				addSubstring(a, &builder, from, p.Start, p.End)
			}),
		}
		view.Replace(text, replacement)
	} else {
		view := obj.matcher.UTF16()
		view.Hooks = re7es.Hooks[uint16]{
			re7.OnCheckpoint(a.SafepointFunc()),
			re7.OnResult(func(p re7.Piece[uint16]) {
				from := s
				if p.Kind == re7.PieceReplacement {
					from = template
				}
				addSubstring(a, &builder, from, p.Start, p.End)
			}),
		}
		view.Replace(sharedUTF16(s), sharedUTF16(template))
	}
	return buildString(a, &builder).Value()
}

func (obj *regExpObject) replaceFunctionDirect(a *es.Agent, s value.String, replace *replacer) value.Value {
	var builder value.Builder
	if text, ok := s.Latin1(); ok {
		view := obj.matcher.Latin1()
		view.Hooks = re7es.Hooks[byte]{
			re7.OnCheckpoint(a.SafepointFunc()),
			re7.OnResult(func(p re7.Piece[byte]) { addSubstring(a, &builder, s, p.Start, p.End) }),
		}
		view.ReplaceFunc(text, func(args re7es.ReplacerArgs[byte]) []byte {
			addString(a, &builder, replace.replacement(a, readReplacerArgs(a, args, s, s.SubOfLatin1)))
			return nil // Avoids a copy of the replacement, which the builder has already.
		})
	} else {
		view := obj.matcher.UTF16()
		view.Hooks = re7es.Hooks[uint16]{
			re7.OnCheckpoint(a.SafepointFunc()),
			re7.OnResult(func(p re7.Piece[uint16]) { addSubstring(a, &builder, s, p.Start, p.End) }),
		}
		view.ReplaceFunc(sharedUTF16(s), func(args re7es.ReplacerArgs[uint16]) []uint16 {
			addString(a, &builder, replace.replacement(a, readReplacerArgs(a, args, s, s.SubOfUTF16)))
			return nil // Avoids a copy of the replacement, which the builder has already.
		})
	}
	return buildString(a, &builder).Value()
}

// readReplacerArgs reads a match of s that re7 gives to a replacement function, where stringOf makes the string of a
// part of s.
func readReplacerArgs[S byte | uint16](a *es.Agent, args re7es.ReplacerArgs[S], s value.String,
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
	groups := groupsObject(a, args.Groups, func(g re7es.Group[S]) (string, value.Value) {
		return g.Name, substring(g.Value)
	})
	return &matchedText{s: s, matched: stringOf(args.Match), position: args.Offset, captures: captures, groups: groups}
}

// readMatch reads the result of a match of s, which may be any object, as RegExp.prototype[Symbol.replace] does.
func readMatch(a *es.Agent, result *es.Object, s value.String) *matchedText {
	length := es.LengthOfArrayLike(a, result)
	match := &matchedText{s: s, matched: es.ToString(a, result.Get(a, value.IndexKey(0), result.Value()))}
	position := es.ToIntegerOrInfinity(a, result.Get(a, keyIndex, result.Value()))
	match.position = int(clamp(position, float64(s.Len())))
	for n := float64(1); n < length; n++ {
		a.Safepoint()
		capture := result.Get(a, value.KeyFromNumber(n), result.Value())
		if !capture.IsUndefined() {
			capture = es.ToString(a, capture).Value()
		}
		match.captures = append(match.captures, capture)
	}
	match.groups = result.Get(a, keyGroups, result.Value())
	return match
}

func (obj regExpPrototype) search(a *es.Agent, args []value.Value) value.Value {
	s := es.ToString(a, es.Argument(args, 0))
	// Avoids an array for the match. The steps restore lastIndex, so they show only when it cannot be written.
	if re, ok := unmodifiedRegExp(a, obj.Object); ok && re.lastIndexWritable(a) {
		return re.searchDirect(a, s)
	}
	previous := obj.Get(a, keyLastIndex, obj.Value())
	if !value.SameValue(previous, value.Number(0)) {
		setLastIndex(a, obj.Object, 0)
	}
	result := regExpExec(a, obj.Object, s)
	if current := obj.Get(a, keyLastIndex, obj.Value()); !value.SameValue(current, previous) {
		es.Set(a, obj.Object, keyLastIndex, previous, true)
	}
	if result == nil {
		return value.Number(-1)
	}
	return result.Get(a, keyIndex, result.Value())
}

func (obj *regExpObject) searchDirect(a *es.Agent, s value.String) value.Value {
	var index int
	if text, ok := s.Latin1(); ok {
		view := obj.matcher.Latin1()
		view.Hooks = re7es.Hooks[byte]{re7.OnCheckpoint(a.SafepointFunc())}
		index = view.Search(text)
	} else {
		view := obj.matcher.UTF16()
		view.Hooks = re7es.Hooks[uint16]{re7.OnCheckpoint(a.SafepointFunc())}
		index = view.Search(sharedUTF16(s))
	}
	return value.Number(float64(index))
}

// lastIndexWritable reports whether a write of lastIndex succeeds.
func (obj *regExpObject) lastIndexWritable(a *es.Agent) bool {
	desc, ok := obj.GetOwnProperty(a, keyLastIndex)
	return ok && desc.Attrs&es.AttrWritable != 0
}

//nolint:gocognit,funlen // the specification's steps in order, to be checked against it
func (obj regExpPrototype) split(a *es.Agent, args []value.Value) value.Value {
	s := es.ToString(a, es.Argument(args, 0))
	ctor := es.SpeciesConstructor(a, obj.Object, a.Realm().Intrinsic(es.RegExpConstructor))
	flags := getFlags(a, obj.Object)
	splitFlags := flags.text
	if !flags.sticky {
		splitFlags = es.Concat(a, splitFlags, es.GoString("y"))
	}
	making := startSplitter(a, ctor, obj.Object, splitFlags)
	limit := splitLimit(a, es.Argument(args, 1))
	// Avoids the splitter, and an array for each match.
	if re, ok := making.unmodifiedSplitter(a); ok {
		return re.splitDirect(a, s, limit)
	}
	splitter := making.finish(a)
	if limit == 0 {
		return es.CreateArrayFromList(a, nil).Value()
	}
	if s.Len() == 0 {
		if regExpExec(a, splitter, s) != nil {
			return es.CreateArrayFromList(a, nil).Value()
		}
		return es.CreateArrayFromList(a, []value.Value{s.Value()}).Value()
	}
	var parts []value.Value
	lastMatchEnd := 0
	for searchIndex := 0; searchIndex < s.Len(); {
		a.Safepoint()
		setLastIndex(a, splitter, float64(searchIndex))
		result := regExpExec(a, splitter, s)
		matchEnd := lastMatchEnd
		if result != nil {
			matchEnd = int(min(getLastIndex(a, splitter), float64(s.Len())))
		}
		if matchEnd == lastMatchEnd {
			searchIndex = int(advanceStringIndex(s, float64(searchIndex), flags.unicode))
			continue
		}
		parts = append(parts, s.Sub(lastMatchEnd, searchIndex).Value())
		if float64(len(parts)) == limit {
			return es.CreateArrayFromList(a, parts).Value()
		}
		lastMatchEnd = matchEnd
		length := es.LengthOfArrayLike(a, result)
		for n := float64(1); n < length; n++ {
			a.Safepoint()
			parts = append(parts, result.Get(a, value.KeyFromNumber(n), result.Value()))
			if float64(len(parts)) == limit {
				return es.CreateArrayFromList(a, parts).Value()
			}
		}
		searchIndex = lastMatchEnd
	}
	parts = append(parts, s.Sub(lastMatchEnd, s.Len()).Value())
	return es.CreateArrayFromList(a, parts).Value()
}

func (obj *regExpObject) splitDirect(a *es.Agent, s value.String, limit float64) value.Value {
	if limit == 0 {
		return es.CreateArrayFromList(a, nil).Value()
	}
	n := -1
	if limit < maxSplitLimit {
		n = int(limit)
	}
	var parts []value.Value
	if text, ok := s.Latin1(); ok {
		view := obj.matcher.Latin1()
		view.Hooks = re7es.Hooks[byte]{
			re7.OnCheckpoint(a.SafepointFunc()),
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
			re7.OnCheckpoint(a.SafepointFunc()),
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
	return es.CreateArrayFromList(a, parts).Value()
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
func startSplitter(a *es.Agent, ctor, obj *es.Object, flags value.String) splitterMaking {
	re, ok := asRegExp(a, obj.Value())
	if !ok || ctor != a.Realm().Intrinsic(es.RegExpConstructor) {
		splitter := es.Construct(a, ctor, []value.Value{obj.Value(), flags.Value()}, nil)
		return splitterMaking{splitter: es.ObjectOf(splitter)}
	}
	isRegExp(a, obj.Value()) // Reads @@match, whose getter may compile the RegExp again.
	making := splitterMaking{re: re, matcher: re.matcher, flags: flags.ToWTF8()}
	if !re.hasSplitFlags(making.flags) {
		making.finish(a) // Throws for wrong flags before the limit is read.
	}
	return making
}

// finish returns the splitter, and makes it the first time.
func (making *splitterMaking) finish(a *es.Agent) *es.Object {
	if making.splitter == nil {
		matcher := making.matcher // Keeps the closure from moving making to the heap.
		splitter := regExpAlloc(a, a.Realm().Intrinsic(es.RegExpConstructor))
		splitter.initialize(a, making.flags, func(set re7es.Flag) (*re7es.Regexp, error) { return matcher.Clone(set) })
		making.splitter = &splitter.Object
	}
	return making.splitter
}

// unmodifiedSplitter returns the RegExp that the splitter would be made from, when it matches as the splitter would and
// the result of a match of the splitter would reach no code of a program.
func (making *splitterMaking) unmodifiedSplitter(a *es.Agent) (*regExpObject, bool) {
	return making.re, making.splitter == nil && making.re.matcher == making.matcher && unmodifiedExec(a)
}

// hasSplitFlags reports whether the flags text are those of the RegExp, apart from the flags that a split ignores.
func (obj *regExpObject) hasSplitFlags(text string) bool {
	const ignored = re7es.Global | re7es.Sticky | re7es.HasIndices
	set, err := re7es.ParseFlags(text)
	return err == nil && set&^ignored == obj.flags&^ignored
}

// splitLimit returns the limit of the parts of a split.
func splitLimit(a *es.Agent, v value.Value) float64 {
	if v.IsUndefined() {
		return maxSplitLimit
	}
	return float64(value.ToUint32(es.ToNumber(a, v)))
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
		{Symbol: value.SymbolToStringTag, Value: "RegExp String Iterator", Attrs: es.ConfigurableAttrs},
	},
}

func (iter *regExpStringIteratorObject) next(a *es.Agent, _ []value.Value) value.Value {
	if iter.done {
		return es.CreateIteratorResultObject(a, value.Undefined(), true).Value()
	}
	match := regExpExec(a, iter.iteratingRegExp, iter.iteratedString)
	if match == nil {
		iter.done = true
		return es.CreateIteratorResultObject(a, value.Undefined(), true).Value()
	}
	if iter.global {
		advancePastEmptyMatch(a, iter.iteratingRegExp, match, iter.iteratedString, iter.unicode)
	} else {
		iter.done = true
	}
	return es.CreateIteratorResultObject(a, match.Value(), false).Value()
}
