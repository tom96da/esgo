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
		{Name: "valueOf", Method: (*dateObject).valueOf},
	},
}

func sameTime(t float64) float64 { return t }

// part returns one of the parts of the time, or NaN for an invalid Date.
func (date *dateObject) part(fromUTC func(tv float64) float64, choose func(f datetime.Fields) int) value.Value {
	if math.IsNaN(date.value) {
		return value.Number(date.value)
	}
	return value.Number(float64(choose(datetime.FieldsOf(fromUTC(date.value)))))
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
	if math.IsNaN(date.value) {
		return value.Number(date.value)
	}
	return value.Number((date.value - datetime.LocalTime(date.value)) / datetime.MillisecondsPerMinute)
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

func (date *dateObject) valueOf(*es.Agent, []value.Value) value.Value {
	return value.Number(date.value)
}
