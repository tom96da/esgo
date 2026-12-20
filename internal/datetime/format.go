// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package datetime

import (
	"strconv"
	"time"
)

//nolint:gochecknoglobals // fixed tables
var (
	dayNames   = [daysPerWeek]string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}
	monthNames = [monthsPerYear]string{
		"January", "February", "March", "April", "May", "June",
		"July", "August", "September", "October", "November", "December",
	}
)

// shortName is the length of a short name.
const shortName = 3

// appendPadded is ToZeroPaddedDecimalString, with the sign of a negative number before the digits.
func appendPadded(text []byte, n, minLength int) []byte {
	if n < 0 {
		text, n = append(text, '-'), -n
	}
	const decimal = 10
	// Counting the zeros before the digits avoids a string for each number.
	for limit := decimal; minLength > 1; minLength, limit = minLength-1, limit*decimal {
		if n < limit {
			text = append(text, '0')
		}
	}
	return strconv.AppendInt(text, int64(n), decimal)
}

const (
	twoDigits         = 2
	millisecondDigits = 3
	yearDigits        = 4
)

// textSize is the size of the buffer of a string of a date, which most names of zones fit in.
const textSize = 96

// ISOString returns the string in the Date Time String Format.
func ISOString(fields Fields) string {
	const expandedDigits, lastYear = 6, 9999
	text := make([]byte, 0, textSize)
	switch {
	case fields.Year >= 0 && fields.Year <= lastYear:
		text = appendPadded(text, fields.Year, yearDigits)
	case fields.Year > lastYear:
		text = appendPadded(append(text, '+'), fields.Year, expandedDigits)
	default:
		text = appendPadded(text, fields.Year, expandedDigits)
	}
	text = appendPadded(append(text, '-'), fields.Month+1, twoDigits)
	text = append(appendPadded(append(text, '-'), fields.Date, twoDigits), 'T')
	text = append(appendTime(text, fields), '.')
	return string(append(appendPadded(text, fields.Millisecond, millisecondDigits), 'Z'))
}

func appendTime(text []byte, f Fields) []byte {
	text = append(appendPadded(text, f.Hour, twoDigits), ':')
	text = append(appendPadded(text, f.Minute, twoDigits), ':')
	return appendPadded(text, f.Second, twoDigits)
}

func appendTimeString(text []byte, fields Fields) []byte {
	return append(appendTime(text, fields), " GMT"...)
}

// DateString returns the short names of the weekday and the month, the date and the year.
func DateString(fields Fields) string {
	return string(appendDateString(make([]byte, 0, textSize), fields))
}

func appendDateString(text []byte, fields Fields) []byte {
	text = append(append(text, dayNames[fields.WeekDay][:shortName]...), ' ')
	text = append(append(text, monthNames[fields.Month][:shortName]...), ' ')
	text = append(appendPadded(text, fields.Date, twoDigits), ' ')
	return appendPadded(text, fields.Year, yearDigits)
}

func appendTimeZoneString(text []byte, tv float64) []byte {
	t := time.UnixMilli(int64(tv))
	_, offset := t.Zone()
	sign := byte('+')
	if offset < 0 {
		sign, offset = '-', -offset
	}
	minutes := offset / secondsPerMinute
	text = appendPadded(append(text, sign), minutes/minutesPerHour, twoDigits)
	text = appendPadded(text, minutes%minutesPerHour, twoDigits)
	if name, _ := t.Zone(); name != "" {
		text = append(append(append(text, " ("...), name...), ')')
	}
	return text
}

// ToDateString is ToDateString for a Date that is valid.
func ToDateString(tv float64) string {
	fields := FieldsOf(LocalTime(tv))
	// One buffer for the whole string avoids an allocation for each part.
	text := append(appendDateString(make([]byte, 0, textSize), fields), ' ')
	return string(appendTimeZoneString(appendTimeString(text, fields), tv))
}

// TimeAndZoneString returns the time of day of a valid Date, with the offset and the name of its zone.
func TimeAndZoneString(tv float64) string {
	// One buffer for the whole string avoids an allocation for each part.
	text := appendTimeString(make([]byte, 0, textSize), FieldsOf(LocalTime(tv)))
	return string(appendTimeZoneString(text, tv))
}

// UTCString returns a time in UTC in the form of the dates of HTTP.
func UTCString(fields Fields) string {
	text := append(append(make([]byte, 0, textSize), dayNames[fields.WeekDay][:shortName]...), ", "...)
	text = append(appendPadded(text, fields.Date, twoDigits), ' ')
	text = append(append(text, monthNames[fields.Month][:shortName]...), ' ')
	text = append(appendPadded(text, fields.Year, yearDigits), ' ')
	return string(append(appendTime(text, fields), " GMT"...))
}
