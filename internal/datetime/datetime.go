// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

// Package datetime computes with time values, and writes and reads the strings of dates.
package datetime

import (
	"math"
	"math/big"
)

// Time-related Constants (21.4.1.2).
const (
	hoursPerDay           = 24
	minutesPerHour        = 60
	secondsPerMinute      = 60
	millisecondsPerSecond = 1000
	secondsPerHour        = secondsPerMinute * minutesPerHour
	MillisecondsPerMinute = millisecondsPerSecond * secondsPerMinute
	millisecondsPerHour   = MillisecondsPerMinute * minutesPerHour
	millisecondsPerDay    = millisecondsPerHour * hoursPerDay
)

// maxTimeValue is the largest magnitude of a time value, 10^8 days.
const maxTimeValue = 1e8 * millisecondsPerDay

// Fields are the parts of a time value. The month counts from 0 for January, and the weekday from 0 for Sunday.
type Fields struct {
	Year, Month, Date, WeekDay        int
	Hour, Minute, Second, Millisecond int
}

// FieldsOf returns the parts of a finite time value, which a time zone may have moved out of the range by a day.
func FieldsOf(tv float64) Fields {
	day, time := divide(int64(tv), millisecondsPerDay)
	year := yearFromDay(day)
	month, date := monthAndDate(int(day-int64(dayFromYear(float64(year)))), isLeapYear(float64(year)))
	_, weekDay := divide(day+firstWeekDay, daysPerWeek)
	return Fields{
		Year: int(year), Month: month, Date: date, WeekDay: int(weekDay),
		Hour:        int(time / millisecondsPerHour),
		Minute:      int(time / MillisecondsPerMinute % minutesPerHour),
		Second:      int(time / millisecondsPerSecond % secondsPerMinute),
		Millisecond: int(time % millisecondsPerSecond),
	}
}

const (
	daysPerWeek  = 7
	firstWeekDay = 4 // 1 January 1970 was a Thursday.
)

// divide returns the quotient rounded down, and the remainder, which is not negative.
func divide(a, b int64) (int64, int64) {
	quotient, remainder := a/b, a%b
	if remainder < 0 {
		return quotient - 1, remainder + b
	}
	return quotient, remainder
}

func Day(tv float64) float64 { return math.Floor(tv / millisecondsPerDay) }

func TimeWithinDay(tv float64) float64 { return tv - Day(tv)*millisecondsPerDay }

const (
	epochYear     = 1970
	yearsPerCycle = 400 // After this many years the calendar repeats.
	daysPerCycle  = 146_097
)

//nolint:mnd // the numbers of the algorithm
func dayFromYear(year float64) float64 {
	return 365*(year-epochYear) + math.Floor((year-1969)/4) - math.Floor((year-1901)/100) + math.Floor((year-1601)/400)
}

// yearFromDay is YearFromTime for a day.
func yearFromDay(day int64) int64 {
	years, _ := divide(day*yearsPerCycle, daysPerCycle)
	year := epochYear + years // At most one year off.
	if day < int64(dayFromYear(float64(year))) {
		return year - 1
	}
	if day >= int64(dayFromYear(float64(year+1))) {
		return year + 1
	}
	return year
}

func isLeapYear(year float64) bool {
	// The conversion to an integer holds no larger year. MakeDay counts the days of such a year elsewhere.
	if math.Abs(year) >= 1<<62 {
		return false
	}
	// An integer avoids the slow remainders of floating point numbers.
	y := int64(year)
	return y%4 == 0 && (y%100 != 0 || y%400 == 0)
}

const (
	monthsPerYear = 12
	february      = 1
)

// daysBeforeMonth has the days of a common year before each month.
//
//nolint:gochecknoglobals // a table that nothing writes to
var daysBeforeMonth = [monthsPerYear + 1]int{0, 31, 59, 90, 120, 151, 181, 212, 243, 273, 304, 334, 365}

func firstDayOfMonth(month int, leap bool) int {
	if leap && month > february {
		return daysBeforeMonth[month] + 1
	}
	return daysBeforeMonth[month]
}

func monthAndDate(dayWithinYear int, leap bool) (int, int) {
	month := dayWithinYear / 31 //nolint:mnd // the month or the one before it, as no month is longer
	if dayWithinYear >= firstDayOfMonth(month+1, leap) {
		month++
	}
	return month, dayWithinYear - firstDayOfMonth(month, leap) + 1
}

func MakeTime(hour, minute, second, millisecond float64) float64 {
	if !isFinite(hour) || !isFinite(minute) || !isFinite(second) || !isFinite(millisecond) {
		return math.NaN()
	}
	// The conversions keep the products from being fused with the sums.
	time := float64(math.Trunc(hour)*millisecondsPerHour) + float64(math.Trunc(minute)*MillisecondsPerMinute)
	return time + float64(math.Trunc(second)*millisecondsPerSecond) + math.Trunc(millisecond)
}

// maxExactInteger is the largest integer up to which a Number holds every integer.
const maxExactInteger = 1 << 53

func MakeDay(year, month, date float64) float64 {
	if !isFinite(year) || !isFinite(month) || !isFinite(date) {
		return math.NaN()
	}
	years, balancedMonth := divideMonths(math.Trunc(month))
	balancedYear := math.Trunc(year) + years
	day := dayFromYear(balancedYear) + float64(firstDayOfMonth(int(balancedMonth), isLeapYear(balancedYear)))
	// Every day up to the bound has a time value, which keeps the exact count out of the common case.
	if math.Abs(day) > maxExactInteger/millisecondsPerDay {
		var ok bool
		if day, ok = farDay(balancedYear, int(balancedMonth)); !ok {
			return math.NaN()
		}
	}
	return day + math.Trunc(date) - 1
}

// farDay returns the first day of a month, counted exactly, and false when no time value lies within that day. A time
// value is any integral Number, and far from the epoch two Numbers may be more than a day apart.
func farDay(year float64, month int) (float64, bool) {
	if !isFinite(year) {
		return 0, false
	}
	y, _ := new(big.Float).SetFloat64(year).Int(nil)
	day := exactDayFromYear(y)
	day.Add(day, big.NewInt(int64(firstDayOfMonth(month, exactIsLeapYear(y)))))
	start := new(big.Int).Mul(day, big.NewInt(millisecondsPerDay))
	first, accuracy := new(big.Float).SetInt(start).Float64()
	if accuracy == big.Below {
		first = math.Nextafter(first, math.Inf(1))
	}
	if !isFinite(first) {
		return 0, false
	}
	end := new(big.Int).Add(start, big.NewInt(millisecondsPerDay))
	if firstInt, _ := new(big.Float).SetFloat64(first).Int(nil); firstInt.Cmp(end) >= 0 {
		return 0, false
	}
	days, _ := new(big.Float).SetInt(day).Float64()
	return days, true
}

// exactDayFromYear is DayFromYear in integers.
//
//nolint:mnd // the numbers of the algorithm
func exactDayFromYear(year *big.Int) *big.Int {
	term := func(from, per int64) *big.Int {
		n := new(big.Int).Sub(year, big.NewInt(from))
		return n.Div(n, big.NewInt(per))
	}
	day := new(big.Int).Mul(term(epochYear, 1), big.NewInt(365))
	day.Add(day, term(1969, 4))
	day.Sub(day, term(1901, 100))
	return day.Add(day, term(1601, 400))
}

//nolint:mnd // the numbers of the rule
func exactIsLeapYear(year *big.Int) bool {
	mod := func(n int64) int64 { return new(big.Int).Mod(year, big.NewInt(n)).Int64() }
	return mod(4) == 0 && (mod(100) != 0 || mod(400) == 0)
}

// divideMonths returns floor(month / 12) as a Number, rounded once, and month modulo 12.
func divideMonths(month float64) (float64, float64) {
	if math.Abs(month) >= 1<<62 {
		m, _ := new(big.Float).SetFloat64(month).Int(nil)
		years, within := new(big.Int).DivMod(m, big.NewInt(monthsPerYear), new(big.Int))
		rounded, _ := new(big.Float).SetInt(years).Float64()
		return rounded, float64(within.Int64())
	}
	// An integer avoids the slow remainder of floating point numbers.
	years, within := divide(int64(month), monthsPerYear)
	return float64(years), float64(within)
}

func MakeDate(day, time float64) float64 {
	// The conversion keeps the product from being fused with the sum.
	if tv := float64(day*millisecondsPerDay) + time; isFinite(tv) {
		return tv
	}
	return math.NaN()
}

func MakeFullYear(year float64) float64 {
	const centuryEnd, century = 99, 1900
	if !isFinite(year) {
		return math.NaN()
	}
	if year = math.Trunc(year); year >= 0 && year <= centuryEnd {
		return century + year
	}
	return year
}

func TimeClip(time float64) float64 {
	if !isFinite(time) || math.Abs(time) > maxTimeValue {
		return math.NaN()
	}
	return math.Trunc(time) + 0
}

func isFinite(n float64) bool { return !math.IsNaN(n) && !math.IsInf(n, 0) }
