// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"errors"
	"math"
	"strings"

	"github.com/tom96da/re7"
	re7es "github.com/tom96da/re7/es"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// RegExp (Regular Expression) Objects (22.2).

// regExpObject is a RegExp with its [[RegExpMatcher]]. The matcher always gives the positions of the groups, so it
// has the d flag whether flags, the [[OriginalFlags]], have it or not. A call of it for Latin-1 text and one for
// UTF-16 text each have a listener of their own, which avoids an allocation for one that they share.
type regExpObject struct {
	es.Object

	matcher *re7es.Regexp
	flags   re7es.Flag
	text    string // The [[OriginalFlags]] as they were written.
}

var regExpKind = &es.ObjectKind{Name: "RegExp"}

// asRegExp returns the RegExp in v, and false when v has no [[RegExpMatcher]].
func asRegExp(_ *es.Agent, v value.Value) (*regExpObject, bool) {
	return es.OfKind[regExpObject](v, regExpKind)
}

var (
	keyExec      = value.KeyFromGo("exec")
	keyFlags     = value.KeyFromGo("flags")
	keyGroups    = value.KeyFromGo("groups")
	keyIndex     = value.KeyFromGo("index")
	keyIndices   = value.KeyFromGo("indices")
	keyInput     = value.KeyFromGo("input")
	keyLastIndex = value.KeyFromGo("lastIndex")
	keySource    = value.KeyFromGo("source")
	keyMatch     = value.AtomKey(value.SymbolMatch.Symbol())
	keyMatchAll  = value.AtomKey(value.SymbolMatchAll.Symbol())
	keyReplace   = value.AtomKey(value.SymbolReplace.Symbol())
	keySearch    = value.AtomKey(value.SymbolSearch.Symbol())
	keySplit     = value.AtomKey(value.SymbolSplit.Symbol())
)

// regExpFlag is a flag with the property that tells it, in the order in which the flags property reads them.
type regExpFlag struct {
	letter string
	name   string
}

var regExpFlags = []regExpFlag{
	{"d", "hasIndices"},
	{"g", "global"},
	{"i", "ignoreCase"},
	{"m", "multiline"},
	{"s", "dotAll"},
	{"u", "unicode"},
	{"v", "unicodeSets"},
	{"y", "sticky"},
}

// regExpConstructor is the this value of the functions of RegExp.
type regExpConstructor struct{ this value.Value }

func asRegExpConstructor(_ *es.Agent, v value.Value) (regExpConstructor, bool) {
	return regExpConstructor{v}, true
}

// regExpPrototype is the this value of the methods of RegExp.prototype that take any object.
type regExpPrototype struct{ *es.Object }

func asRegExpPrototype(_ *es.Agent, v value.Value) (regExpPrototype, bool) {
	obj := es.ObjectOf(v)
	return regExpPrototype{obj}, obj != nil
}

// regExpSource is the this value of the getters of the source and the flags, which is a RegExp, or nothing for
// %RegExp.prototype%.
type regExpSource struct{ *regExpObject }

func asRegExpSource(c *es.Agent, v value.Value) (regExpSource, bool) {
	obj := es.ObjectOf(v)
	if obj != nil && obj == c.Realm().Intrinsic(es.RegExpPrototype) {
		return regExpSource{}, true
	}
	re, ok := asRegExp(c, v)
	return regExpSource{re}, ok
}

var regExpBuiltin = es.BuiltinClass{
	Name: "RegExp",
	Constructor: &es.BuiltinConstructor[regExpConstructor]{
		Intrinsic: es.RegExpConstructor,
		Length:    2,
		This:      asRegExpConstructor,
		Construct: regExpConstructor.construct,
		Properties: []es.Property[regExpConstructor]{
			{Name: "escape", Length: 1, Method: regExpConstructor.escape},
			{Name: "prototype", Value: es.RegExpPrototype, Attrs: es.ConstantAttrs},
			{Symbol: value.SymbolSpecies, Getter: regExpConstructor.species},
		},
	},
	Prototype: &es.BuiltinObject[regExpPrototype]{
		Intrinsic: es.RegExpPrototype,
		This:      asRegExpPrototype,
		What:      "an object",
		Properties: []es.Property[regExpPrototype]{
			{Name: "constructor", Value: es.RegExpConstructor},
			{Name: "flags", Getter: regExpPrototype.flags},
			{Symbol: value.SymbolMatch, Length: 1, Method: regExpPrototype.match},
			{Symbol: value.SymbolMatchAll, Length: 1, Method: regExpPrototype.matchAll},
			{Symbol: value.SymbolReplace, Length: 2, Method: regExpPrototype.replace},
			{Symbol: value.SymbolSearch, Length: 1, Method: regExpPrototype.search},
			{Symbol: value.SymbolSplit, Length: 2, Method: regExpPrototype.split},
			{Name: "test", Length: 1, Method: regExpPrototype.test},
			{Name: "toString", Method: regExpPrototype.toString},
		},
		Also: &es.Methods[*regExpObject]{
			This: asRegExp,
			What: "a RegExp",
			Properties: []es.Property[*regExpObject]{
				{Name: "exec", Value: es.RegExpPrototypeExec},
				{Name: "compile", Length: 2, Method: (*regExpObject).compile},
			},
			Also: &es.Methods[regExpSource]{
				This: asRegExpSource,
				What: "a RegExp",
				Properties: []es.Property[regExpSource]{
					{Name: "dotAll", Getter: regExpSource.dotAll},
					{Name: "global", Getter: regExpSource.global},
					{Name: "hasIndices", Getter: regExpSource.hasIndices},
					{Name: "ignoreCase", Getter: regExpSource.ignoreCase},
					{Name: "multiline", Getter: regExpSource.multiline},
					{Name: "source", Getter: regExpSource.source},
					{Name: "sticky", Getter: regExpSource.sticky},
					{Name: "unicode", Getter: regExpSource.unicode},
					{Name: "unicodeSets", Getter: regExpSource.unicodeSets},
				},
			},
		},
	},
}

var regExpPrototypeExecBuiltin = es.BuiltinFunction[*regExpObject]{
	Object:    "RegExp.prototype",
	Intrinsic: es.RegExpPrototypeExec,
	Name:      "exec",
	Length:    1,
	This:      asRegExp,
	What:      "a RegExp",
	Method:    (*regExpObject).exec,
}

// regExpCreate is RegExpCreate.
func regExpCreate(c *es.Agent, pattern, flags value.Value) *es.Object {
	return &regExpInitialize(c, regExpAlloc(c, c.Realm().Intrinsic(es.RegExpConstructor)), pattern, flags).Object
}

// regExpAlloc is RegExpAlloc.
func regExpAlloc(c *es.Agent, newTarget *es.Object) *regExpObject {
	proto := es.GetPrototypeFromConstructor(c, newTarget, es.RegExpPrototype)
	obj := es.Create(c, proto, regExpKind, &regExpObject{})
	es.DefinePropertyOrThrow(c, &obj.Object, keyLastIndex, es.DataDescriptor(value.Number(0), es.AttrWritable))
	return obj
}

// regExpInitialize is RegExpInitialize.
func regExpInitialize(c *es.Agent, obj *regExpObject, pattern, flags value.Value) *regExpObject {
	var source, flagsText string
	if !pattern.IsUndefined() {
		source = es.ToString(c, pattern).ToWTF8()
	}
	if !flags.IsUndefined() {
		flagsText = es.ToString(c, flags).ToWTF8()
	}
	obj.initialize(c, flagsText, func(set re7es.Flag) (*re7es.Regexp, error) { return re7es.Compile(source, set) })
	return obj
}

// initialize is the part of RegExpInitialize once the pattern and the flags are strings. The matcher comes from
// compile.
func (obj *regExpObject) initialize(c *es.Agent, flags string, compile func(set re7es.Flag) (*re7es.Regexp, error)) {
	set, err := re7es.ParseFlags(flags)
	if err != nil {
		reason := err.Error()
		if flagError, ok := errors.AsType[*re7es.FlagError](err); ok {
			reason = flagError.Msg
		}
		c.ThrowSyntaxError("invalid regular expression flags " + es.QuoteName(flags) + ": " + reason)
	}
	matcher, err := compile(set | re7es.HasIndices)
	if err != nil {
		throwPatternError(c, err)
	}
	obj.matcher, obj.flags, obj.text = matcher, set, flags
	setLastIndex(c, &obj.Object, 0)
}

// throwPatternError throws what the error err of compiling a pattern becomes. A pattern that is valid but beyond what
// the matcher runs is a RangeError.
func throwPatternError(c *es.Agent, err error) {
	if syntaxError, ok := errors.AsType[*re7.SyntaxError](err); ok {
		c.ThrowSyntaxError("invalid regular expression: " + syntaxError.Msg)
	}
	if errors.Is(err, re7.ErrTooLarge) {
		c.ThrowRangeError("the regular expression is too large") // Keeps the whole pattern out of the message.
	}
	c.ThrowRangeError("the regular expression cannot be run: " + strings.TrimPrefix(err.Error(), "re7: "))
}

// regExpLiteral evaluates the regular expression literal at a site, which keeps the matcher.
func regExpLiteral(c *es.Agent, pattern, flags value.String, site *any) *es.Object {
	obj := regExpAlloc(c, c.Realm().Intrinsic(es.RegExpConstructor))
	first, ok := (*site).(*regExpObject)
	if !ok {
		regExpInitialize(c, obj, pattern.Value(), flags.Value())
		*site = &regExpObject{matcher: obj.matcher, flags: obj.flags, text: obj.text}
		return &obj.Object
	}
	matcher, err := first.matcher.Clone()
	if err != nil {
		throwPatternError(c, err)
	}
	obj.matcher, obj.flags, obj.text = matcher, first.flags, first.text
	return &obj.Object
}

// setLastIndex sets the lastIndex property of a RegExp.
func setLastIndex(c *es.Agent, obj *es.Object, index float64) {
	es.Set(c, obj, keyLastIndex, value.Number(index), true)
}

// getLastIndex returns the lastIndex property of a RegExp as a length.
func getLastIndex(c *es.Agent, obj *es.Object) float64 {
	return es.ToLength(c, obj.Get(c, keyLastIndex, obj.Value()))
}

func (regExpConstructor) construct(c *es.Agent, args []value.Value, newTarget *es.Object) value.Value {
	pattern, flags := es.Argument(args, 0), es.Argument(args, 1)
	patternIsRegExp := isRegExp(c, pattern)
	if newTarget == nil {
		newTarget = c.Realm().Intrinsic(es.RegExpConstructor)
		if patternIsRegExp && flags.IsUndefined() {
			patternCtor := es.ObjectOf(pattern).Get(c, keyConstructor, pattern)
			if value.SameValue(newTarget.Value(), patternCtor) {
				return pattern
			}
		}
	}
	if from, ok := asRegExp(c, pattern); ok {
		matcher, flagsText := from.matcher, from.text
		obj := regExpAlloc(c, newTarget)
		if !flags.IsUndefined() {
			flagsText = es.ToString(c, flags).ToWTF8()
		}
		obj.initialize(c, flagsText, func(set re7es.Flag) (*re7es.Regexp, error) { return matcher.Clone(set) })
		return obj.Value()
	}
	source := pattern
	if patternIsRegExp {
		source = es.ObjectOf(pattern).Get(c, keySource, pattern)
		if flags.IsUndefined() {
			flags = es.ObjectOf(pattern).Get(c, keyFlags, pattern)
		}
	}
	return regExpInitialize(c, regExpAlloc(c, newTarget), source, flags).Value()
}

// isRegExp is IsRegExp.
func isRegExp(c *es.Agent, v value.Value) bool {
	obj := es.ObjectOf(v)
	if obj == nil {
		return false
	}
	if matcher := obj.Get(c, keyMatch, v); !matcher.IsUndefined() {
		return es.ToBoolean(matcher)
	}
	return obj.Kind() == regExpKind
}

func (regExpConstructor) escape(c *es.Agent, args []value.Value) value.Value {
	v := es.Argument(args, 0)
	if !v.IsString() {
		c.ThrowTypeError(es.NotA("the argument of RegExp.escape", v, "a string"))
	}
	s, ok := value.FromUTF16(re7es.EscapeUTF16(v.Str().ToUTF16()))
	if !ok {
		es.ThrowInvalidStringLength(c)
	}
	return s.Value()
}

func (ctor regExpConstructor) species(*es.Agent) value.Value { return ctor.this }

func (obj *regExpObject) exec(c *es.Agent, args []value.Value) value.Value {
	return orNull(obj.builtinExec(c, es.ToString(c, es.Argument(args, 0))))
}

func (obj regExpPrototype) flags(c *es.Agent) value.Value {
	var flags strings.Builder
	for _, f := range regExpFlags {
		if es.ToBoolean(obj.Get(c, value.KeyFromGo(f.name), obj.Value())) {
			flags.WriteString(f.letter)
		}
	}
	return goValue(flags.String())
}

func (obj regExpSource) dotAll(*es.Agent) value.Value     { return obj.hasFlag(re7es.DotAll) }
func (obj regExpSource) global(*es.Agent) value.Value     { return obj.hasFlag(re7es.Global) }
func (obj regExpSource) hasIndices(*es.Agent) value.Value { return obj.hasFlag(re7es.HasIndices) }
func (obj regExpSource) ignoreCase(*es.Agent) value.Value { return obj.hasFlag(re7es.IgnoreCase) }
func (obj regExpSource) multiline(*es.Agent) value.Value  { return obj.hasFlag(re7es.Multiline) }

func (obj regExpSource) source(c *es.Agent) value.Value {
	if obj.regExpObject == nil {
		return goValue("(?:)")
	}
	s, ok := value.FromWTF8(obj.matcher.Source())
	if !ok {
		es.ThrowInvalidStringLength(c)
	}
	return s.Value()
}

func (obj regExpSource) sticky(*es.Agent) value.Value      { return obj.hasFlag(re7es.Sticky) }
func (obj regExpSource) unicode(*es.Agent) value.Value     { return obj.hasFlag(re7es.Unicode) }
func (obj regExpSource) unicodeSets(*es.Agent) value.Value { return obj.hasFlag(re7es.UnicodeSets) }

// hasFlag is RegExpHasFlag.
func (obj regExpSource) hasFlag(flag re7es.Flag) value.Value {
	if obj.regExpObject == nil {
		return value.Undefined()
	}
	return value.Bool(obj.flags&flag != 0)
}

func (obj regExpPrototype) test(c *es.Agent, args []value.Value) value.Value {
	s := es.ToString(c, es.Argument(args, 0))
	// Avoids an array for the match.
	if re, ok := unmodifiedRegExp(c, obj.Object); ok {
		return re.testDirect(c, s)
	}
	return value.Bool(regExpExec(c, obj.Object, s) != nil)
}

func (obj *regExpObject) testDirect(c *es.Agent, s value.String) value.Value {
	return value.Bool(obj.withLastIndex(c, s, func(lastIndex int) (int, bool) {
		obj.matcher.SetLastIndex(lastIndex)
		var found bool
		if text, ok := s.Latin1(); ok {
			view := obj.matcher.Latin1()
			view.Hooks = re7es.Hooks[byte]{re7.OnCheckpoint(c.SafepointFunc())}
			found = view.Test(text)
		} else {
			view := obj.matcher.UTF16()
			view.Hooks = re7es.Hooks[uint16]{re7.OnCheckpoint(c.SafepointFunc())}
			found = view.Test(sharedUTF16(s))
		}
		return obj.matcher.LastIndex(), found
	}))
}

func (obj regExpPrototype) toString(c *es.Agent, _ []value.Value) value.Value {
	pattern := es.ToString(c, obj.Get(c, keySource, obj.Value()))
	flags := es.ToString(c, obj.Get(c, keyFlags, obj.Value()))
	return es.Concat(c, es.GoString("/"), pattern, es.GoString("/"), flags).Value()
}

// regExpExec is RegExpExec, which returns nil for no match.
func regExpExec(c *es.Agent, obj *es.Object, s value.String) *es.Object {
	exec := obj.Get(c, keyExec, obj.Value())
	if es.IsCallable(exec) {
		result := es.Call(c, exec, obj.Value(), s.Value())
		if !result.IsObject() && !result.IsNull() {
			c.ThrowTypeError(es.NotA("the result of the exec method", result, "an object or null"))
		}
		return es.ObjectOf(result)
	}
	re, ok := asRegExp(c, obj.Value())
	if !ok {
		c.ThrowTypeError(es.NotA("an object without a callable exec method", obj.Value(), "a RegExp"))
	}
	return re.builtinExec(c, s)
}

// unmodifiedRegExp returns the RegExp of obj when RegExpExec of obj would find the built-in exec, through data
// properties only. The result of a match then reaches no code of a program, so a method whose name ends in Direct may
// take all of its matches from the matcher in one call.
func unmodifiedRegExp(c *es.Agent, obj *es.Object) (*regExpObject, bool) {
	re, ok := asRegExp(c, obj.Value())
	if !ok || obj.GetPrototypeOf(c) != c.Realm().Intrinsic(es.RegExpPrototype) {
		return nil, false
	}
	if _, own := obj.GetOwnProperty(c, keyExec); own {
		return nil, false
	}
	return re, unmodifiedExec(c)
}

// unmodifiedExec reports whether %RegExp.prototype% of the current realm has the built-in exec as a data property.
func unmodifiedExec(c *es.Agent) bool {
	r := c.Realm()
	exec, ok := r.Intrinsic(es.RegExpPrototype).GetOwnProperty(c, keyExec)
	return ok && exec.IsData() && es.ObjectOf(exec.Value) == r.Intrinsic(es.RegExpPrototypeExec)
}

// builtinExec is RegExpBuiltinExec, which returns nil for no match.
func (obj *regExpObject) builtinExec(c *es.Agent, s value.String) *es.Object {
	var match *regExpMatch
	if !obj.withLastIndex(c, s, func(lastIndex int) (int, bool) {
		if match = obj.execFrom(c, s, lastIndex); match == nil {
			return 0, false
		}
		return match.indices[0][1], true
	}) {
		return nil
	}
	return obj.matchArray(c, s, match)
}

// withLastIndex reads and writes lastIndex as RegExpBuiltinExec does, before and after find, which looks for a match
// of s from an index and returns where it ends. Without g and y, the end is not used.
func (obj *regExpObject) withLastIndex(c *es.Agent, s value.String, find func(lastIndex int) (int, bool)) bool {
	lastIndex := getLastIndex(c, &obj.Object)
	counts := obj.flags&(re7es.Global|re7es.Sticky) != 0
	if !counts {
		lastIndex = 0
	}
	end, found := 0, false
	if lastIndex <= float64(s.Len()) {
		end, found = find(int(lastIndex))
	}
	if counts {
		if !found {
			end = 0
		}
		setLastIndex(c, &obj.Object, float64(end))
	}
	return found
}

// regExpMatch holds the positions of a match and of its groups, which are -1 for a group that took no part.
type regExpMatch struct {
	indices [][2]int
	groups  []re7es.IndexGroup
}

// execFrom runs the matcher on s from lastIndex, and returns nil for no match.
func (obj *regExpObject) execFrom(c *es.Agent, s value.String, lastIndex int) *regExpMatch {
	obj.matcher.SetLastIndex(lastIndex)
	if text, ok := s.Latin1(); ok {
		view := obj.matcher.Latin1()
		view.Hooks = re7es.Hooks[byte]{re7.OnCheckpoint(c.SafepointFunc())}
		if result := view.Exec(text); result != nil {
			return &regExpMatch{indices: result.Indices, groups: result.IndexGroups}
		}
		return nil
	}
	view := obj.matcher.UTF16()
	view.Hooks = re7es.Hooks[uint16]{re7.OnCheckpoint(c.SafepointFunc())}
	if result := view.Exec(sharedUTF16(s)); result != nil {
		return &regExpMatch{indices: result.Indices, groups: result.IndexGroups}
	}
	return nil
}

// matchArray makes the array that a match of s gives.
func (obj *regExpObject) matchArray(c *es.Agent, s value.String, match *regExpMatch) *es.Object {
	substring := func(start, end int) value.Value {
		if start < 0 {
			return value.Undefined()
		}
		return s.Sub(start, end).Value()
	}
	items := make([]value.Value, len(match.indices))
	for i, p := range match.indices {
		items[i] = substring(p[0], p[1])
	}
	array := es.CreateArrayFromList(c, items)
	es.CreateDataPropertyOrThrow(c, array, keyIndex, value.Number(float64(match.indices[0][0])))
	es.CreateDataPropertyOrThrow(c, array, keyInput, s.Value())
	groups := groupsObject(c, match.groups, func(g re7es.IndexGroup) (string, value.Value) {
		return g.Name, substring(g.Start, g.End)
	})
	es.CreateDataPropertyOrThrow(c, array, keyGroups, groups)
	if obj.flags&re7es.HasIndices != 0 {
		pair := func(start, end int) value.Value {
			if start < 0 {
				return value.Undefined()
			}
			bounds := []value.Value{value.Number(float64(start)), value.Number(float64(end))}
			return es.CreateArrayFromList(c, bounds).Value()
		}
		pairs := make([]value.Value, len(match.indices))
		for i, p := range match.indices {
			pairs[i] = pair(p[0], p[1])
		}
		indices := es.CreateArrayFromList(c, pairs)
		groups := groupsObject(c, match.groups, func(g re7es.IndexGroup) (string, value.Value) {
			return g.Name, pair(g.Start, g.End)
		})
		es.CreateDataPropertyOrThrow(c, indices, keyGroups, groups)
		es.CreateDataPropertyOrThrow(c, array, keyIndices, indices.Value())
	}
	return array
}

// groupsObject makes the object of the named groups with the name and the value that of gives for each, or undefined
// without any.
func groupsObject[G any](c *es.Agent, groups []G, of func(group G) (string, value.Value)) value.Value {
	if groups == nil {
		return value.Undefined()
	}
	obj := es.NewObject(c, nil)
	for _, group := range groups {
		name, v := of(group)
		es.CreateDataPropertyOrThrow(c, obj, value.KeyFromGo(name), v)
	}
	return obj.Value()
}

// advanceStringIndex is AdvanceStringIndex.
func advanceStringIndex(s value.String, index float64, unicode bool) float64 {
	if unicode && index+1 < float64(s.Len()) && s.CodePointAt(int(index)) > math.MaxUint16 {
		return index + 2
	}
	return index + 1
}

// compile is RegExp.prototype.compile (B.2.4.1).
func (obj *regExpObject) compile(c *es.Agent, args []value.Value) value.Value {
	from, ok := asRegExp(c, es.Argument(args, 0))
	if !ok {
		return regExpInitialize(c, obj, es.Argument(args, 0), es.Argument(args, 1)).Value()
	}
	if flags := es.Argument(args, 1); !flags.IsUndefined() {
		c.ThrowTypeError(es.NotA("the flags for a regular expression that has its own", flags, "undefined"))
	}
	obj.initialize(c, from.text, func(re7es.Flag) (*re7es.Regexp, error) { return from.matcher.Clone() })
	return obj.Value()
}
