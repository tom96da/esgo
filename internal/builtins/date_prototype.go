// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"math"

	"github.com/tom96da/esgo/internal/datetime"
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// Properties of the Date Prototype Object (21.4.4).

var datePrototypeBuiltin = es.BuiltinObject[*dateObject]{
	Intrinsic: es.DatePrototype,
	This:      asDate,
	What:      "a Date",
	Properties: []es.Property[*dateObject]{
		{Name: "constructor", Value: es.DateConstructor},
		{Name: "getDate", Method: (*dateObject).getDate},
		{Name: "getDay", Method: (*dateObject).getDay},
		{Name: "getFullYear", Method: (*dateObject).getFullYear},
		{Name: "getHours", Method: (*dateObject).getHours},
		{Name: "getMilliseconds", Method: (*dateObject).getMilliseconds},
		{Name: "getMinutes", Method: (*dateObject).getMinutes},
		{Name: "getMonth", Method: (*dateObject).getMonth},
		{Name: "getSeconds", Method: (*dateObject).getSeconds},
		{Name: "getTime", Method: (*dateObject).valueOf},
		{Name: "getTimezoneOffset", Method: (*dateObject).getTimezoneOffset},
		{Name: "getUTCDate", Method: (*dateObject).getUTCDate},
		{Name: "getUTCDay", Method: (*dateObject).getUTCDay},
		{Name: "getUTCFullYear", Method: (*dateObject).getUTCFullYear},
		{Name: "getUTCHours", Method: (*dateObject).getUTCHours},
		{Name: "getUTCMilliseconds", Method: (*dateObject).getUTCMilliseconds},
		{Name: "getUTCMinutes", Method: (*dateObject).getUTCMinutes},
		{Name: "getUTCMonth", Method: (*dateObject).getUTCMonth},
		{Name: "getUTCSeconds", Method: (*dateObject).getUTCSeconds},
		{Name: "setDate", Length: 1, Method: (*dateObject).setDate},
		{Name: "setFullYear", Length: 3, Method: (*dateObject).setFullYear},
		{Name: "setHours", Length: 4, Method: (*dateObject).setHours},
		{Name: "setMilliseconds", Length: 1, Method: (*dateObject).setMilliseconds},
		{Name: "setMinutes", Length: 3, Method: (*dateObject).setMinutes},
		{Name: "setMonth", Length: 2, Method: (*dateObject).setMonth},
		{Name: "setSeconds", Length: 2, Method: (*dateObject).setSeconds},
		{Name: "setTime", Length: 1, Method: (*dateObject).setTime},
		{Name: "setUTCDate", Length: 1, Method: (*dateObject).setUTCDate},
		{Name: "setUTCFullYear", Length: 3, Method: (*dateObject).setUTCFullYear},
		{Name: "setUTCHours", Length: 4, Method: (*dateObject).setUTCHours},
		{Name: "setUTCMilliseconds", Length: 1, Method: (*dateObject).setUTCMilliseconds},
		{Name: "setUTCMinutes", Length: 3, Method: (*dateObject).setUTCMinutes},
		{Name: "setUTCMonth", Length: 2, Method: (*dateObject).setUTCMonth},
		{Name: "setUTCSeconds", Length: 2, Method: (*dateObject).setUTCSeconds},
		{Name: "toDateString", Method: (*dateObject).toDateString},
		{Name: "toISOString", Method: (*dateObject).toISOString},
		// Without a locale these three give what the methods of the same names without Locale give.
		{Name: "toLocaleDateString", Method: (*dateObject).toDateString},
		{Name: "toLocaleString", Method: (*dateObject).toString},
		{Name: "toLocaleTimeString", Method: (*dateObject).toTimeString},
		{Name: "toString", Method: (*dateObject).toString},
		{Name: "toTimeString", Method: (*dateObject).toTimeString},
		{Name: "toUTCString", Method: (*dateObject).toUTCString},
		{Name: "valueOf", Method: (*dateObject).valueOf},
	},
	Also: &es.Methods[anyValue]{
		This: asAnyValue,
		Properties: []es.Property[anyValue]{
			{Name: "toJSON", Length: 1, Method: anyValue.dateToJSON},
		},
		Also: &es.Methods[anyObject]{
			This: asAnyObject,
			What: "an object",
			Properties: []es.Property[anyObject]{
				{
					Symbol: value.SymbolToPrimitive, Length: 1, Method: anyObject.dateToPrimitive,
					Attrs: es.ConfigurableAttrs,
				},
			},
			Also: &dateAdditionalMethods,
		},
	},
}

// timeScale is local time or UTC.
type timeScale struct {
	fromUTC func(tv float64) float64
	toUTC   func(t float64) float64
}

var (
	localScale = timeScale{datetime.LocalTime, datetime.UTC}
	utcScale   = timeScale{sameTime, sameTime}
)

func sameTime(t float64) float64 { return t }

// part returns one of the parts of the time, or NaN for an invalid Date.
func (date *dateObject) part(fromUTC func(tv float64) float64, choose func(f datetime.Fields) int) value.Value {
	if math.IsNaN(date.dateValue) {
		return value.Number(date.dateValue)
	}
	return value.Number(float64(choose(datetime.FieldsOf(fromUTC(date.dateValue)))))
}

// The places of the parts of a day, counted from the largest.
const (
	yearPart = iota
	monthPart
	datePart
	dayParts
)

// The places of the parts of a time of day, counted from the largest.
const (
	hourPart = iota
	minutePart
	secondPart
	millisecondPart
	clockParts
)

// setCalendar sets the parts of the day from first on that args has. Setting the year makes an invalid Date valid.
func (date *dateObject) setCalendar(a *es.Agent, args []value.Value, scale timeScale, first int) value.Value {
	t := scale.fromUTC(date.dateValue)
	if math.IsNaN(t) && first == yearPart {
		t = 0
	}
	f := fieldsOrZero(t)
	parts := [dayParts]float64{float64(f.Year), float64(f.Month), float64(f.Date)}
	toNumbers(a, args, parts[first:])
	if math.IsNaN(t) {
		return value.Number(t)
	}
	day := datetime.MakeDay(parts[yearPart], parts[monthPart], parts[datePart])
	return date.store(scale.toUTC(datetime.MakeDate(day, datetime.TimeWithinDay(t))))
}

// setClock sets the parts of the time of day from first on that args has.
func (date *dateObject) setClock(a *es.Agent, args []value.Value, scale timeScale, first int) value.Value {
	t := scale.fromUTC(date.dateValue)
	f := fieldsOrZero(t)
	parts := [clockParts]float64{float64(f.Hour), float64(f.Minute), float64(f.Second), float64(f.Millisecond)}
	toNumbers(a, args, parts[first:])
	if math.IsNaN(t) {
		return value.Number(t)
	}
	time := datetime.MakeTime(parts[hourPart], parts[minutePart], parts[secondPart], parts[millisecondPart])
	return date.store(scale.toUTC(datetime.MakeDate(datetime.Day(t), time)))
}

func fieldsOrZero(t float64) datetime.Fields {
	if math.IsNaN(t) {
		return datetime.Fields{}
	}
	return datetime.FieldsOf(t)
}

// store keeps a time, cut to the range of time values, and returns it.
func (date *dateObject) store(tv float64) value.Value {
	date.dateValue = datetime.TimeClip(tv)
	return value.Number(date.dateValue)
}

func (date *dateObject) getDate(*es.Agent, []value.Value) value.Value {
	return date.part(datetime.LocalTime, func(f datetime.Fields) int { return f.Date })
}

func (date *dateObject) getDay(*es.Agent, []value.Value) value.Value {
	return date.part(datetime.LocalTime, func(f datetime.Fields) int { return f.WeekDay })
}

func (date *dateObject) getFullYear(*es.Agent, []value.Value) value.Value {
	return date.part(datetime.LocalTime, func(f datetime.Fields) int { return f.Year })
}

func (date *dateObject) getHours(*es.Agent, []value.Value) value.Value {
	return date.part(datetime.LocalTime, func(f datetime.Fields) int { return f.Hour })
}

func (date *dateObject) getMilliseconds(*es.Agent, []value.Value) value.Value {
	return date.part(datetime.LocalTime, func(f datetime.Fields) int { return f.Millisecond })
}

func (date *dateObject) getMinutes(*es.Agent, []value.Value) value.Value {
	return date.part(datetime.LocalTime, func(f datetime.Fields) int { return f.Minute })
}

func (date *dateObject) getMonth(*es.Agent, []value.Value) value.Value {
	return date.part(datetime.LocalTime, func(f datetime.Fields) int { return f.Month })
}

func (date *dateObject) getSeconds(*es.Agent, []value.Value) value.Value {
	return date.part(datetime.LocalTime, func(f datetime.Fields) int { return f.Second })
}

func (date *dateObject) getTimezoneOffset(*es.Agent, []value.Value) value.Value {
	if math.IsNaN(date.dateValue) {
		return value.Number(date.dateValue)
	}
	return value.Number((date.dateValue - datetime.LocalTime(date.dateValue)) / datetime.MillisecondsPerMinute)
}

func (date *dateObject) getUTCDate(*es.Agent, []value.Value) value.Value {
	return date.part(sameTime, func(f datetime.Fields) int { return f.Date })
}

func (date *dateObject) getUTCDay(*es.Agent, []value.Value) value.Value {
	return date.part(sameTime, func(f datetime.Fields) int { return f.WeekDay })
}

func (date *dateObject) getUTCFullYear(*es.Agent, []value.Value) value.Value {
	return date.part(sameTime, func(f datetime.Fields) int { return f.Year })
}

func (date *dateObject) getUTCHours(*es.Agent, []value.Value) value.Value {
	return date.part(sameTime, func(f datetime.Fields) int { return f.Hour })
}

func (date *dateObject) getUTCMilliseconds(*es.Agent, []value.Value) value.Value {
	return date.part(sameTime, func(f datetime.Fields) int { return f.Millisecond })
}

func (date *dateObject) getUTCMinutes(*es.Agent, []value.Value) value.Value {
	return date.part(sameTime, func(f datetime.Fields) int { return f.Minute })
}

func (date *dateObject) getUTCMonth(*es.Agent, []value.Value) value.Value {
	return date.part(sameTime, func(f datetime.Fields) int { return f.Month })
}

func (date *dateObject) getUTCSeconds(*es.Agent, []value.Value) value.Value {
	return date.part(sameTime, func(f datetime.Fields) int { return f.Second })
}

func (date *dateObject) setDate(a *es.Agent, args []value.Value) value.Value {
	return date.setCalendar(a, args, localScale, datePart)
}

func (date *dateObject) setFullYear(a *es.Agent, args []value.Value) value.Value {
	return date.setCalendar(a, args, localScale, yearPart)
}

func (date *dateObject) setHours(a *es.Agent, args []value.Value) value.Value {
	return date.setClock(a, args, localScale, hourPart)
}

func (date *dateObject) setMilliseconds(a *es.Agent, args []value.Value) value.Value {
	return date.setClock(a, args, localScale, millisecondPart)
}

func (date *dateObject) setMinutes(a *es.Agent, args []value.Value) value.Value {
	return date.setClock(a, args, localScale, minutePart)
}

func (date *dateObject) setMonth(a *es.Agent, args []value.Value) value.Value {
	return date.setCalendar(a, args, localScale, monthPart)
}

func (date *dateObject) setSeconds(a *es.Agent, args []value.Value) value.Value {
	return date.setClock(a, args, localScale, secondPart)
}

func (date *dateObject) setTime(a *es.Agent, args []value.Value) value.Value {
	date.dateValue = datetime.TimeClip(es.ToNumber(a, es.Argument(args, 0)))
	return value.Number(date.dateValue)
}

func (date *dateObject) setUTCDate(a *es.Agent, args []value.Value) value.Value {
	return date.setCalendar(a, args, utcScale, datePart)
}

func (date *dateObject) setUTCFullYear(a *es.Agent, args []value.Value) value.Value {
	return date.setCalendar(a, args, utcScale, yearPart)
}

func (date *dateObject) setUTCHours(a *es.Agent, args []value.Value) value.Value {
	return date.setClock(a, args, utcScale, hourPart)
}

func (date *dateObject) setUTCMilliseconds(a *es.Agent, args []value.Value) value.Value {
	return date.setClock(a, args, utcScale, millisecondPart)
}

func (date *dateObject) setUTCMinutes(a *es.Agent, args []value.Value) value.Value {
	return date.setClock(a, args, utcScale, minutePart)
}

func (date *dateObject) setUTCMonth(a *es.Agent, args []value.Value) value.Value {
	return date.setCalendar(a, args, utcScale, monthPart)
}

func (date *dateObject) setUTCSeconds(a *es.Agent, args []value.Value) value.Value {
	return date.setClock(a, args, utcScale, secondPart)
}

func (date *dateObject) toDateString(*es.Agent, []value.Value) value.Value {
	return date.text(func(tv float64) string { return datetime.DateString(datetime.FieldsOf(datetime.LocalTime(tv))) })
}

func (date *dateObject) toISOString(a *es.Agent, _ []value.Value) value.Value {
	if math.IsNaN(date.dateValue) {
		a.ThrowRangeError("an invalid Date has no ISO string")
	}
	return goValue(datetime.ISOString(datetime.FieldsOf(date.dateValue)))
}

func (v anyValue) dateToJSON(a *es.Agent, _ []value.Value) value.Value {
	obj := es.ToObject(a, v.Value, "the this value of Date.prototype.toJSON").Value()
	if tv := es.ToPrimitive(a, obj, es.HintNumber); tv.IsNumber() && !isFinite(tv.Float()) {
		return value.Null()
	}
	return es.Invoke(a, obj, keyToISOString)
}

var keyToISOString = value.KeyFromGo("toISOString")

func (date *dateObject) toString(*es.Agent, []value.Value) value.Value {
	return date.text(datetime.ToDateString)
}

func (date *dateObject) toTimeString(*es.Agent, []value.Value) value.Value {
	return date.text(datetime.TimeAndZoneString)
}

func (date *dateObject) toUTCString(*es.Agent, []value.Value) value.Value {
	return date.text(func(tv float64) string { return datetime.UTCString(datetime.FieldsOf(tv)) })
}

// text returns a string of a valid Date, and Invalid Date for one that is not.
func (date *dateObject) text(of func(tv float64) string) value.Value {
	if math.IsNaN(date.dateValue) {
		return goValue("Invalid Date")
	}
	return goValue(of(date.dateValue))
}

func (date *dateObject) valueOf(*es.Agent, []value.Value) value.Value {
	return value.Number(date.dateValue)
}

func (obj anyObject) dateToPrimitive(a *es.Agent, args []value.Value) value.Value {
	hint := es.HintString
	switch name := es.Argument(args, 0); {
	case !name.IsString():
		a.ThrowTypeError(es.NotA("the hint of Date.prototype[Symbol.toPrimitive]", name, "string, number or default"))
	case name.Str().ToGo() == "number":
		hint = es.HintNumber
	case name.Str().ToGo() != "string" && name.Str().ToGo() != "default":
		a.ThrowTypeError(es.NotA("the hint of Date.prototype[Symbol.toPrimitive]", name, "string, number or default"))
	}
	return es.OrdinaryToPrimitive(a, obj.Object, hint)
}
