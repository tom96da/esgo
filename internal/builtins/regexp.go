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
// has the d flag whether the [[OriginalFlags]] have it or not.
type regExpObject struct {
	es.Object

	matcher       *re7es.Regexp
	flags         re7es.Flag
	originalFlags string // As they were written.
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

// regExpOrPrototype is the this value of the getters of the source and the flags, which is a RegExp, or nothing for
// regExpOrPrototype is a RegExp, or nil for %RegExp.prototype%.
type regExpOrPrototype struct{ *regExpObject }

func asRegExpOrPrototype(a *es.Agent, v value.Value) (regExpOrPrototype, bool) {
	obj := es.ObjectOf(v)
	if obj != nil && obj == a.Realm().Intrinsic(es.RegExpPrototype) {
		return regExpOrPrototype{}, true
	}
	re, ok := asRegExp(a, v)
	return regExpOrPrototype{re}, ok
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
			Also: &es.Methods[regExpOrPrototype]{
				This: asRegExpOrPrototype,
				What: "a RegExp",
				Properties: []es.Property[regExpOrPrototype]{
					{Name: "dotAll", Getter: regExpOrPrototype.dotAll},
					{Name: "global", Getter: regExpOrPrototype.global},
					{Name: "hasIndices", Getter: regExpOrPrototype.hasIndices},
					{Name: "ignoreCase", Getter: regExpOrPrototype.ignoreCase},
					{Name: "multiline", Getter: regExpOrPrototype.multiline},
					{Name: "source", Getter: regExpOrPrototype.source},
					{Name: "sticky", Getter: regExpOrPrototype.sticky},
					{Name: "unicode", Getter: regExpOrPrototype.unicode},
					{Name: "unicodeSets", Getter: regExpOrPrototype.unicodeSets},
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
func regExpCreate(a *es.Agent, pattern, flags value.Value) *es.Object {
	return &regExpInitialize(a, regExpAlloc(a, a.Realm().Intrinsic(es.RegExpConstructor)), pattern, flags).Object
}

// regExpAlloc is RegExpAlloc.
func regExpAlloc(a *es.Agent, newTarget *es.Object) *regExpObject {
	proto := es.GetPrototypeFromConstructor(a, newTarget, es.RegExpPrototype)
	obj := es.Create(a, proto, regExpKind, &regExpObject{})
	es.DefinePropertyOrThrow(a, &obj.Object, keyLastIndex, es.DataDescriptor(value.Number(0), es.AttrWritable))
	return obj
}

// regExpInitialize is RegExpInitialize.
func regExpInitialize(a *es.Agent, obj *regExpObject, pattern, flags value.Value) *regExpObject {
	var source, flagsText string
	if !pattern.IsUndefined() {
		source = es.ToString(a, pattern).ToWTF8()
	}
	if !flags.IsUndefined() {
		flagsText = es.ToString(a, flags).ToWTF8()
	}
	obj.initialize(a, flagsText, func(set re7es.Flag) (*re7es.Regexp, error) { return re7es.Compile(source, set) })
	return obj
}

// initialize is the part of RegExpInitialize once the pattern and the flags are strings. The matcher comes from
// compile.
func (obj *regExpObject) initialize(a *es.Agent, flags string, compile func(set re7es.Flag) (*re7es.Regexp, error)) {
	set, err := re7es.ParseFlags(flags)
	if err != nil {
		reason := err.Error()
		if flagError, ok := errors.AsType[*re7es.FlagError](err); ok {
			reason = flagError.Msg
		}
		a.ThrowSyntaxError("invalid regular expression flags " + es.QuoteName(flags) + ": " + reason)
	}
	matcher, err := compile(set | re7es.HasIndices)
	if err != nil {
		throwPatternError(a, err)
	}
	obj.matcher, obj.flags, obj.originalFlags = matcher, set, flags
	setLastIndex(a, &obj.Object, 0)
}

// throwPatternError throws what the error err of compiling a pattern becomes. A pattern that is valid but beyond what
// the matcher runs is a RangeError.
func throwPatternError(a *es.Agent, err error) {
	if syntaxError, ok := errors.AsType[*re7.SyntaxError](err); ok {
		a.ThrowSyntaxError("invalid regular expression: " + syntaxError.Msg)
	}
	if errors.Is(err, re7.ErrTooLarge) {
		a.ThrowRangeError("the regular expression is too large") // Keeps the whole pattern out of the message.
	}
	a.ThrowRangeError("the regular expression cannot be run: " + strings.TrimPrefix(err.Error(), "re7: "))
}

// regExpLiteral evaluates the regular expression literal at a site, which keeps the matcher.
func regExpLiteral(a *es.Agent, pattern, flags value.String, site *any) *es.Object {
	obj := regExpAlloc(a, a.Realm().Intrinsic(es.RegExpConstructor))
	first, ok := (*site).(*regExpObject)
	if !ok {
		regExpInitialize(a, obj, pattern.Value(), flags.Value())
		*site = &regExpObject{matcher: obj.matcher, flags: obj.flags, originalFlags: obj.originalFlags}
		return &obj.Object
	}
	matcher, err := first.matcher.Clone()
	if err != nil {
		throwPatternError(a, err)
	}
	obj.matcher, obj.flags, obj.originalFlags = matcher, first.flags, first.originalFlags
	return &obj.Object
}

// setLastIndex sets the lastIndex property of a RegExp.
func setLastIndex(a *es.Agent, obj *es.Object, index float64) {
	es.Set(a, obj, keyLastIndex, value.Number(index), true)
}

// getLastIndex returns the lastIndex property of a RegExp as a length.
func getLastIndex(a *es.Agent, obj *es.Object) float64 {
	return es.ToLength(a, obj.Get(a, keyLastIndex, obj.Value()))
}

func (regExpConstructor) construct(a *es.Agent, args []value.Value, newTarget *es.Object) value.Value {
	pattern, flags := es.Argument(args, 0), es.Argument(args, 1)
	patternIsRegExp := isRegExp(a, pattern)
	if newTarget == nil {
		newTarget = a.Realm().Intrinsic(es.RegExpConstructor)
		if patternIsRegExp && flags.IsUndefined() {
			patternCtor := es.ObjectOf(pattern).Get(a, keyConstructor, pattern)
			if value.SameValue(newTarget.Value(), patternCtor) {
				return pattern
			}
		}
	}
	if from, ok := asRegExp(a, pattern); ok {
		matcher, flagsText := from.matcher, from.originalFlags
		obj := regExpAlloc(a, newTarget)
		if !flags.IsUndefined() {
			flagsText = es.ToString(a, flags).ToWTF8()
		}
		obj.initialize(a, flagsText, func(set re7es.Flag) (*re7es.Regexp, error) { return matcher.Clone(set) })
		return obj.Value()
	}
	source := pattern
	if patternIsRegExp {
		source = es.ObjectOf(pattern).Get(a, keySource, pattern)
		if flags.IsUndefined() {
			flags = es.ObjectOf(pattern).Get(a, keyFlags, pattern)
		}
	}
	return regExpInitialize(a, regExpAlloc(a, newTarget), source, flags).Value()
}

// isRegExp is IsRegExp.
func isRegExp(a *es.Agent, v value.Value) bool {
	obj := es.ObjectOf(v)
	if obj == nil {
		return false
	}
	if matcher := obj.Get(a, keyMatch, v); !matcher.IsUndefined() {
		return es.ToBoolean(matcher)
	}
	return obj.Kind() == regExpKind
}

func (regExpConstructor) escape(a *es.Agent, args []value.Value) value.Value {
	v := es.Argument(args, 0)
	if !v.IsString() {
		a.ThrowTypeError(es.NotA("the string of RegExp.escape", v, "a string"))
	}
	s, ok := value.FromUTF16(re7es.EscapeUTF16(v.Str().ToUTF16()))
	if !ok {
		es.ThrowInvalidStringLength(a)
	}
	return s.Value()
}

func (ctor regExpConstructor) species(*es.Agent) value.Value { return ctor.this }

func (obj *regExpObject) exec(a *es.Agent, args []value.Value) value.Value {
	return orNull(obj.regExpBuiltinExec(a, es.ToString(a, es.Argument(args, 0))))
}

func (obj regExpPrototype) flags(a *es.Agent) value.Value {
	var flags strings.Builder
	for _, f := range regExpFlags {
		if es.ToBoolean(obj.Get(a, value.KeyFromGo(f.name), obj.Value())) {
			flags.WriteString(f.letter)
		}
	}
	return goValue(flags.String())
}

func (re regExpOrPrototype) dotAll(*es.Agent) value.Value { return re.regExpHasFlag(re7es.DotAll) }
func (re regExpOrPrototype) global(*es.Agent) value.Value { return re.regExpHasFlag(re7es.Global) }
func (re regExpOrPrototype) hasIndices(*es.Agent) value.Value {
	return re.regExpHasFlag(re7es.HasIndices)
}

func (re regExpOrPrototype) ignoreCase(*es.Agent) value.Value {
	return re.regExpHasFlag(re7es.IgnoreCase)
}

func (re regExpOrPrototype) multiline(*es.Agent) value.Value {
	return re.regExpHasFlag(re7es.Multiline)
}

func (re regExpOrPrototype) source(a *es.Agent) value.Value {
	if re.regExpObject == nil {
		return goValue("(?:)")
	}
	s, ok := value.FromWTF8(re.matcher.Source())
	if !ok {
		es.ThrowInvalidStringLength(a)
	}
	return s.Value()
}

func (re regExpOrPrototype) sticky(*es.Agent) value.Value  { return re.regExpHasFlag(re7es.Sticky) }
func (re regExpOrPrototype) unicode(*es.Agent) value.Value { return re.regExpHasFlag(re7es.Unicode) }

func (re regExpOrPrototype) unicodeSets(*es.Agent) value.Value {
	return re.regExpHasFlag(re7es.UnicodeSets)
}

func (re regExpOrPrototype) regExpHasFlag(flag re7es.Flag) value.Value {
	if re.regExpObject == nil {
		return value.Undefined()
	}
	return value.Bool(re.flags&flag != 0)
}

func (obj regExpPrototype) test(a *es.Agent, args []value.Value) value.Value {
	s := es.ToString(a, es.Argument(args, 0))
	// Avoids an array for the match.
	if re, ok := unmodifiedRegExp(a, obj.Object); ok {
		return re.testDirect(a, s)
	}
	return value.Bool(regExpExec(a, obj.Object, s) != nil)
}

func (obj *regExpObject) testDirect(a *es.Agent, s value.String) value.Value {
	return value.Bool(obj.withLastIndex(a, s, func(lastIndex int) (int, bool) {
		obj.matcher.SetLastIndex(lastIndex)
		var found bool
		if text, ok := s.Latin1(); ok {
			view := obj.matcher.Latin1()
			view.Hooks = re7es.Hooks[byte]{re7.OnCheckpoint(a.SafepointFunc())}
			found = view.Test(text)
		} else {
			view := obj.matcher.UTF16()
			view.Hooks = re7es.Hooks[uint16]{re7.OnCheckpoint(a.SafepointFunc())}
			found = view.Test(sharedUTF16(s))
		}
		return obj.matcher.LastIndex(), found
	}))
}

func (obj regExpPrototype) toString(a *es.Agent, _ []value.Value) value.Value {
	pattern := es.ToString(a, obj.Get(a, keySource, obj.Value()))
	flags := es.ToString(a, obj.Get(a, keyFlags, obj.Value()))
	return es.Concat(a, es.GoString("/"), pattern, es.GoString("/"), flags).Value()
}

// regExpExec is RegExpExec, which returns nil for no match.
func regExpExec(a *es.Agent, obj *es.Object, s value.String) *es.Object {
	exec := obj.Get(a, keyExec, obj.Value())
	if es.IsCallable(exec) {
		result := es.Call(a, exec, obj.Value(), s.Value())
		if !result.IsObject() && !result.IsNull() {
			a.ThrowTypeError(es.NotA("the result of the exec method", result, "an object or null"))
		}
		return es.ObjectOf(result)
	}
	re, ok := asRegExp(a, obj.Value())
	if !ok {
		a.ThrowTypeError(es.NotA("an object without a callable exec method", obj.Value(), "a RegExp"))
	}
	return re.regExpBuiltinExec(a, s)
}

// unmodifiedRegExp returns the RegExp of obj when RegExpExec of obj would find the built-in exec, through data
// properties only. The result of a match then reaches no code of a program, so a method whose name ends in Direct may
// take all of its matches from the matcher in one call.
func unmodifiedRegExp(a *es.Agent, obj *es.Object) (*regExpObject, bool) {
	re, ok := asRegExp(a, obj.Value())
	if !ok || obj.GetPrototypeOf(a) != a.Realm().Intrinsic(es.RegExpPrototype) {
		return nil, false
	}
	if _, own := obj.GetOwnProperty(a, keyExec); own {
		return nil, false
	}
	return re, unmodifiedExec(a)
}

// unmodifiedExec reports whether %RegExp.prototype% of the current realm has the built-in exec as a data property.
func unmodifiedExec(a *es.Agent) bool {
	r := a.Realm()
	exec, ok := r.Intrinsic(es.RegExpPrototype).GetOwnProperty(a, keyExec)
	return ok && exec.IsData() && es.ObjectOf(exec.Value) == r.Intrinsic(es.RegExpPrototypeExec)
}

// regExpBuiltinExec returns nil where the specification returns null.
func (obj *regExpObject) regExpBuiltinExec(a *es.Agent, s value.String) *es.Object {
	var match *regExpMatch
	if !obj.withLastIndex(a, s, func(lastIndex int) (int, bool) {
		if match = obj.execFrom(a, s, lastIndex); match == nil {
			return 0, false
		}
		return match.indices[0][1], true
	}) {
		return nil
	}
	return obj.matchArray(a, s, match)
}

// withLastIndex reads and writes lastIndex as RegExpBuiltinExec does, before and after find, which looks for a match
// of s from an index and returns where it ends. Without g and y, the end is not used.
func (obj *regExpObject) withLastIndex(a *es.Agent, s value.String, find func(lastIndex int) (int, bool)) bool {
	lastIndex := getLastIndex(a, &obj.Object)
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
		setLastIndex(a, &obj.Object, float64(end))
	}
	return found
}

// regExpMatch holds the positions of a match and of its groups, which are -1 for a group that took no part.
type regExpMatch struct {
	indices [][2]int
	groups  []re7es.IndexGroup
}

// execFrom runs the matcher on s from lastIndex, and returns nil for no match.
func (obj *regExpObject) execFrom(a *es.Agent, s value.String, lastIndex int) *regExpMatch {
	obj.matcher.SetLastIndex(lastIndex)
	if text, ok := s.Latin1(); ok {
		view := obj.matcher.Latin1()
		view.Hooks = re7es.Hooks[byte]{re7.OnCheckpoint(a.SafepointFunc())}
		if result := view.Exec(text); result != nil {
			return &regExpMatch{indices: result.Indices, groups: result.IndexGroups}
		}
		return nil
	}
	view := obj.matcher.UTF16()
	view.Hooks = re7es.Hooks[uint16]{re7.OnCheckpoint(a.SafepointFunc())}
	if result := view.Exec(sharedUTF16(s)); result != nil {
		return &regExpMatch{indices: result.Indices, groups: result.IndexGroups}
	}
	return nil
}

// matchArray makes the array that a match of s gives.
func (obj *regExpObject) matchArray(a *es.Agent, s value.String, match *regExpMatch) *es.Object {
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
	array := es.CreateArrayFromList(a, items)
	es.CreateDataPropertyOrThrow(a, array, keyIndex, value.Number(float64(match.indices[0][0])))
	es.CreateDataPropertyOrThrow(a, array, keyInput, s.Value())
	groups := groupsObject(a, match.groups, func(g re7es.IndexGroup) (string, value.Value) {
		return g.Name, substring(g.Start, g.End)
	})
	es.CreateDataPropertyOrThrow(a, array, keyGroups, groups)
	if obj.flags&re7es.HasIndices != 0 {
		pair := func(start, end int) value.Value {
			if start < 0 {
				return value.Undefined()
			}
			bounds := []value.Value{value.Number(float64(start)), value.Number(float64(end))}
			return es.CreateArrayFromList(a, bounds).Value()
		}
		pairs := make([]value.Value, len(match.indices))
		for i, p := range match.indices {
			pairs[i] = pair(p[0], p[1])
		}
		indices := es.CreateArrayFromList(a, pairs)
		groups := groupsObject(a, match.groups, func(g re7es.IndexGroup) (string, value.Value) {
			return g.Name, pair(g.Start, g.End)
		})
		es.CreateDataPropertyOrThrow(a, indices, keyGroups, groups)
		es.CreateDataPropertyOrThrow(a, array, keyIndices, indices.Value())
	}
	return array
}

// groupsObject makes the object of the named groups with the name and the value that of gives for each, or undefined
// without any.
func groupsObject[G any](a *es.Agent, groups []G, nameAndValue func(group G) (string, value.Value)) value.Value {
	if groups == nil {
		return value.Undefined()
	}
	obj := es.OrdinaryObjectCreate(a, nil)
	for _, group := range groups {
		name, v := nameAndValue(group)
		es.CreateDataPropertyOrThrow(a, obj, value.KeyFromGo(name), v)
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
func (obj *regExpObject) compile(a *es.Agent, args []value.Value) value.Value {
	from, ok := asRegExp(a, es.Argument(args, 0))
	if !ok {
		return regExpInitialize(a, obj, es.Argument(args, 0), es.Argument(args, 1)).Value()
	}
	if flags := es.Argument(args, 1); !flags.IsUndefined() {
		a.ThrowTypeError(es.NotA("the flags of RegExp.prototype.compile with a RegExp", flags, "undefined"))
	}
	obj.initialize(a, from.originalFlags, func(re7es.Flag) (*re7es.Regexp, error) { return from.matcher.Clone() })
	return obj.Value()
}
