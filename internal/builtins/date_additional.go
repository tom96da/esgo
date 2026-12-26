// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"math"

	"github.com/tom96da/esgo/internal/datetime"
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// Additional Properties of the Date.prototype Object (B.2.3).

var dateAdditionalMethods = es.Methods[*dateObject]{
	This: asDate,
	What: "a Date",
	Properties: []es.Property[*dateObject]{
		{Name: "getYear", Method: (*dateObject).getYear},
		{Name: "setYear", Length: 1, Method: (*dateObject).setYear},
		{Name: "toGMTString", Value: es.SameAs("toUTCString")},
	},
}

func (date *dateObject) getYear(*es.Agent, []value.Value) value.Value {
	const century = 1900
	return date.part(datetime.LocalTime, func(f datetime.Fields) int { return f.Year - century })
}

func (date *dateObject) setYear(a *es.Agent, args []value.Value) value.Value {
	t := datetime.LocalTime(date.dateValue)
	if math.IsNaN(t) {
		t = 0
	}
	f := datetime.FieldsOf(t)
	fullYear := datetime.MakeFullYear(es.ToNumber(a, es.Argument(args, 0)))
	day := datetime.MakeDay(fullYear, float64(f.Month), float64(f.Date))
	return date.store(datetime.UTC(datetime.MakeDate(day, datetime.TimeWithinDay(t))))
}
