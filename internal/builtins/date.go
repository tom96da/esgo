// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"math"
	"time"

	"github.com/tom96da/esgo/internal/datetime"
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// Date Objects (21.4).

// dateObject is a Date object with its [[DateValue]].
type dateObject struct {
	es.Object

	value float64
}

var dateKind = &es.ObjectKind{Name: "Date"}

// asDate returns the Date in v, and false when v is none.
func asDate(_ *es.Agent, v value.Value) (*dateObject, bool) {
	return es.OfKind[dateObject](v, dateKind)
}

func now() float64 { return float64(time.Now().UnixMilli()) }

// dateConstructor is the Date constructor. Its methods are the functions of Date.
type dateConstructor struct{}

var dateBuiltin = es.BuiltinClass{
	Name: "Date",
	Constructor: &es.BuiltinConstructor[dateConstructor]{
		Intrinsic: es.DateConstructor,
		Length:    7,
		Construct: dateConstructor.construct,
		Properties: []es.Property[dateConstructor]{
			{Name: "now", Method: dateConstructor.now},
			{Name: "prototype", Value: es.DatePrototype, Attrs: es.ConstantAttrs},
			{Name: "UTC", Length: 7, Method: dateConstructor.utc},
		},
	},
	Prototype: &datePrototypeBuiltin,
}

func (dateConstructor) construct(c *es.Agent, args []value.Value, newTarget *es.Object) value.Value {
	if newTarget == nil {
		return toDateString(now()).Value()
	}
	var dateValue float64
	switch len(args) {
	case 0:
		dateValue = now()
	case 1:
		dateValue = datetime.TimeClip(dateValueOf(c, args[0]))
	default:
		dateValue = datetime.TimeClip(datetime.UTC(timeFromParts(c, args)))
	}
	proto := es.GetPrototypeFromConstructor(c, newTarget, es.DatePrototype)
	return es.Create(c, proto, dateKind, &dateObject{value: dateValue}).Value()
}

// dateValueOf returns the time value of a Date, of a string that it parses, or of a number.
func dateValueOf(c *es.Agent, v value.Value) float64 {
	if date, ok := asDate(c, v); ok {
		return date.value
	}
	primitive := es.ToPrimitive(c, v, es.HintDefault)
	if primitive.IsString() {
		c.ThrowTypeError("a Date cannot be made from a string")
	}
	return es.ToNumber(c, primitive)
}

func (dateConstructor) now(*es.Agent, []value.Value) value.Value { return value.Number(now()) }

func (dateConstructor) utc(c *es.Agent, args []value.Value) value.Value {
	return value.Number(datetime.TimeClip(timeFromParts(c, args)))
}

// timeFromParts returns the time of a date given in parts from the year on, of which only the year must be there.
func timeFromParts(c *es.Agent, args []value.Value) float64 {
	parts := [7]float64{2: 1}
	toNumbers(c, args, parts[:])
	day := datetime.MakeDay(datetime.MakeFullYear(parts[0]), parts[1], parts[2])
	return datetime.MakeDate(day, datetime.MakeTime(parts[3], parts[4], parts[5], parts[6]))
}

// toNumbers converts the first argument into parts, also when it is missing, and those after it that are there.
func toNumbers(c *es.Agent, args []value.Value, parts []float64) {
	parts[0] = es.ToNumber(c, es.Argument(args, 0))
	for i := 1; i < min(len(args), len(parts)); i++ {
		parts[i] = es.ToNumber(c, args[i])
	}
}

// toDateString is ToDateString, in the local time zone of the host.
func toDateString(tv float64) value.String {
	if math.IsNaN(tv) {
		return es.GoString("Invalid Date")
	}
	t := time.UnixMilli(int64(tv))
	text := t.Format("Mon Jan 02 2006 15:04:05 GMT-0700")
	if zone, _ := t.Zone(); zone != "" {
		text += " (" + zone + ")"
	}
	return es.GoString(text)
}
