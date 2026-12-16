// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"math"
	"time"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// Date Objects (21.4).

// maxTimeValue is the largest magnitude of a time value in milliseconds, 10^8 days.
const maxTimeValue = 8.64e15

// dateObject is a Date object with its [[DateValue]].
type dateObject struct {
	es.Object

	value float64
}

var dateKind = &es.ObjectKind{Name: "Date"}

// now returns the time value of the current time.
func now() float64 {
	return float64(time.Now().UnixMilli())
}

// timeClip is TimeClip.
func timeClip(t float64) float64 {
	if math.IsInf(t, 0) || math.IsNaN(t) || math.Abs(t) > maxTimeValue {
		return math.NaN()
	}
	return value.IntegerOrInfinity(t) + 0
}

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
		},
	},
	Prototype: &es.BuiltinObject[*dateObject]{
		Intrinsic: es.DatePrototype,
		Properties: []es.Property[*dateObject]{
			{Name: "constructor", Value: es.DateConstructor},
		},
	},
}

// construct throws TypeError for a date string and for the components of a date, which nothing parses or composes.
func (dateConstructor) construct(c *es.Agent, args []value.Value, newTarget *es.Object) value.Value {
	if newTarget == nil {
		return toDateString(now()).Value()
	}
	timeValue := now()
	switch len(args) {
	case 0:
	case 1:
		if date, ok := es.OfKind[dateObject](args[0], dateKind); ok {
			timeValue = date.value
			break
		}
		v := es.ToPrimitive(c, args[0], es.HintDefault)
		if v.IsString() {
			c.ThrowTypeError("a Date cannot be made from a string")
		}
		timeValue = timeClip(es.ToNumber(c, v))
	default:
		c.ThrowTypeError("a Date cannot be made from the components of a date")
	}
	proto := es.GetPrototypeFromConstructor(c, newTarget, es.DatePrototype)
	d := es.Create(c, proto, dateKind, &dateObject{value: timeValue})
	return d.Value()
}

func (dateConstructor) now(*es.Agent, []value.Value) value.Value {
	return value.Number(now())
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
