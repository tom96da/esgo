// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package datetime

import (
	"math"
	"slices"

	"github.com/tom96da/esgo/internal/chars"
)

// Parse returns the time value of a date in a string, and NaN for a string that is none. It calls poll now and then
// while it reads.
func Parse[T byte | uint16](text []T, poll func()) float64 {
	if tv, ok := parseISO(text, poll); ok {
		return tv
	}
	return parseWords(text, poll)
}

// reader reads a string from its start up to its end.
type reader[T byte | uint16] struct {
	text     []T
	pos, end int
	poll     func()
	nextPoll int
}

// at returns the code unit at i.
func (r *reader[T]) at(i int) rune { return rune(r.text[i]) }

func newReader[T byte | uint16](text []T, poll func()) reader[T] {
	return reader[T]{text: text, end: len(text), poll: poll}
}

// pollBlock is the number of code units read between two calls of poll.
const pollBlock = 1 << 16

// pace calls poll when a block of code units was read since the last call.
func (r *reader[T]) pace() {
	// Calling poll once for each block keeps it out of the reading of each code unit.
	if r.pos >= r.nextPoll {
		r.nextPoll = r.pos + pollBlock
		r.poll()
	}
}

// done reports whether the reader is at its end, which white space after the date may have moved.
func (r *reader[T]) done() bool { return r.pos == r.end }

// peek returns the next code unit, and 0 at the end.
func (r *reader[T]) peek() rune {
	if r.done() {
		return 0
	}
	return r.at(r.pos)
}

// skip goes over the next code unit when it is one of the characters in set.
func (r *reader[T]) skip(set string) bool {
	c := r.peek()
	for i := range len(set) {
		if rune(set[i]) == c && c != 0 {
			r.pos++
			return true
		}
	}
	return false
}

// digits reads as many digits as there are, and returns their number and how many they are. The number stays below 10^9
// for more digits, and is 0 only when every digit is.
func (r *reader[T]) digits() (int, int) {
	const limit, base = 1e8, 10
	n, count := 0, 0
	for c := r.peek(); c >= '0' && c <= '9'; c = r.peek() {
		r.pace()
		if n < limit {
			n = n*base + int(c-'0')
		}
		r.pos++
		count++
	}
	return n, count
}

// fixed reads digits, and reports whether there were exactly count of them.
func (r *reader[T]) fixed(count int) (int, bool) {
	n, got := r.digits()
	return n, got == count
}

// parseISO reports false for a string that is not in the format.
func parseISO[T byte | uint16](text []T, poll func()) (float64, bool) {
	r := newReader(text, poll)
	year, ok := r.isoYear()
	day := calendarDay{year, 1, 1}
	if ok && r.skip("-") {
		if day.month, ok = r.fixed(twoDigits); ok && r.skip("-") {
			day.date, ok = r.fixed(twoDigits)
		}
	}
	if !ok || !day.valid() {
		return 0, false
	}
	daytime := clock{}
	if !r.done() {
		strict := r.peek() != ' '
		if !r.skip("Tt ") {
			return 0, false
		}
		if daytime, ok = r.isoClock(strict); !ok || !r.done() {
			return 0, false
		}
	}
	return daytime.on(day), true
}

// isoYear reads four digits, or six after a sign. The year 0 has no minus sign.
func (r *reader[T]) isoYear() (int, bool) {
	const expandedDigits = 6
	negative := r.peek() == '-'
	if !r.skip("+-") {
		return r.fixed(yearDigits)
	}
	year, ok := r.fixed(expandedDigits)
	if negative {
		return -year, ok && year != 0
	}
	return year, ok
}

// maxDate is the last date of the longest month.
const maxDate = 31

// calendarDay is a day whose month counts from 1.
type calendarDay struct{ year, month, date int }

// valid allows 31 days in every month, and the days after its last one are those of the next month.
func (day calendarDay) valid() bool {
	return day.month >= 1 && day.month <= monthsPerYear && day.date >= 1 && day.date <= maxDate
}

// clock is a time with its offset from UTC in minutes. It is local without one.
type clock struct {
	time    float64
	offset  int
	isLocal bool
}

// on returns the time value of the time on a day.
func (daytime clock) on(day calendarDay) float64 {
	tv := MakeDate(MakeDay(float64(day.year), float64(day.month-1), float64(day.date)), daytime.time)
	if daytime.isLocal {
		return TimeClip(UTC(tv))
	}
	return TimeClip(tv - float64(daytime.offset*MillisecondsPerMinute))
}

// isoClock reads a time after its date, with its offset. A strict time is one after T, which keeps more of the rules
// of the format.
func (r *reader[T]) isoClock(strict bool) (clock, bool) {
	hour, ok := r.fixed(twoDigits)
	if !ok || !r.skip(":") {
		return clock{}, false
	}
	daytime := clock{isLocal: true}
	if daytime.time, ok = r.minutesAfter(hour, twoDigits, strict); !ok || r.done() {
		return daytime, ok
	}
	daytime.isLocal = false
	if !r.skip("Zz") {
		daytime.offset, ok = r.offset(strict)
	}
	return daytime, ok
}

// minutesAfter reads the rest of a time after its hour and a colon, in which a part has at least width digits.
func (r *reader[T]) minutesAfter(hour, width int, strict bool) (float64, bool) {
	minute, ok := r.clockPart(width)
	second, millisecond, fractionZero := 0, 0, true
	if ok && r.skip(":") {
		second, ok = r.clockPart(width)
		if ok && r.skip(".,") {
			millisecond, fractionZero, ok = r.fraction()
		}
	}
	endOfDay := hour == hoursPerDay && minute == 0 && second == 0 && millisecond == 0
	// A strict end of the day has only zeros in its fraction, also past the milliseconds.
	if strict && !fractionZero {
		endOfDay = false
	}
	if !ok || hour >= hoursPerDay && !endOfDay || minute >= minutesPerHour || second >= secondsPerMinute {
		return 0, false
	}
	return MakeTime(float64(hour), float64(minute), float64(second), float64(millisecond)), true
}

// clockPart reads the minutes or the seconds of a time.
func (r *reader[T]) clockPart(width int) (int, bool) {
	n, count := r.digits()
	return n, count >= width && count <= twoDigits
}

// fraction reads the digits after a decimal point. It returns the first three as milliseconds, whether all digits are
// zero, and whether there was a digit.
func (r *reader[T]) fraction() (int, bool, bool) {
	const decimal = 10
	start := r.pos
	n, count := r.digits()
	milliseconds := 0
	for i := range millisecondDigits {
		milliseconds *= decimal
		if i < count {
			milliseconds += int(r.at(start+i) - '0')
		}
	}
	return milliseconds, n == 0, count > 0
}

// offset reads a sign and an offset from UTC, as hours and minutes with or without a colon, or as hours alone unless
// withMinutes is set.
func (r *reader[T]) offset(withMinutes bool) (int, bool) {
	negative := r.peek() == '-'
	if !r.skip("+-") {
		return 0, false
	}
	hours, count := r.digits()
	// An offset after T writes its hours with two digits.
	minutes, ok := 0, count == twoDigits || count == 1 && !withMinutes
	switch {
	case count == twoDigits+twoDigits:
		const hundred = 100
		hours, minutes, ok = hours/hundred, hours%hundred, true
	case ok && r.skip(":"):
		minutes, ok = r.fixed(twoDigits)
	case withMinutes:
		ok = false
	}
	if !ok || hours >= hoursPerDay || minutes >= minutesPerHour {
		return 0, false
	}
	offset := hours*minutesPerHour + minutes
	if negative {
		return -offset, true
	}
	return offset, true
}

// words is what a string with words or with numbers in other orders has so far.
type words struct {
	clock

	numbers   [3]number
	count     int
	separator int // Between the numbers of a date without the name of a month.
	month     int // Counted from 1, and 0 without a name.
	hasTime   bool
}

func parseWords[T byte | uint16](text []T, poll func()) float64 {
	r, w := newReader(text, poll), words{clock: clock{isLocal: true}}
	r.trim()
	for !r.done() {
		r.pace()
		if !r.word(&w) {
			return math.NaN()
		}
	}
	day, ok := w.day()
	if !ok || !day.valid() {
		return math.NaN()
	}
	return w.on(day)
}

// trim moves the start and the end of the reader past white space and line terminators.
func (r *reader[T]) trim() {
	for !r.done() && chars.IsStrWhiteSpaceChar(r.peek()) {
		r.pace()
		r.pos++
	}
	for read := 0; r.end > r.pos && chars.IsStrWhiteSpaceChar(r.at(r.end-1)); read++ {
		if read%pollBlock == 0 {
			r.poll()
		}
		r.end--
	}
}

// word reads the next part of a string, and reports false when it has no place in a date.
func (r *reader[T]) word(w *words) bool {
	switch c := r.peek(); {
	case c == ',' || chars.IsStrWhiteSpaceChar(c):
		r.pos++
		return true
	case c == '(':
		return r.comment()
	case c >= '0' && c <= '9':
		return r.dateNumber(w, 0)
	case c == '.':
		return r.periods()
	case c == '+' || c == '-':
		if w.hasTime || !w.isLocal {
			return r.zoneOffset(w)
		}
		if r.pos > 0 {
			if before := r.at(r.pos - 1); before != ',' && !chars.IsStrWhiteSpaceChar(before) {
				return false
			}
		}
		r.pos++
		return r.dateNumber(w, int(c))
	}
	return r.name(w)
}

// comment goes over text in parentheses, which the name of a time zone is in.
func (r *reader[T]) comment() bool {
	for depth := 0; !r.done(); {
		r.pace()
		switch r.peek() {
		case '(':
			depth++
		case ')':
			depth--
		}
		r.pos++
		if depth == 0 {
			return true
		}
	}
	return false
}

// dateNumber reads a number of a date, or the hour of a time when a colon follows. A number after a sign that starts a
// word is a year.
func (r *reader[T]) dateNumber(w *words, sign int) bool {
	n, count := r.digits()
	if count == 0 {
		return false
	}
	if sign == 0 && r.skip(":") {
		return r.timeOfDay(w, n, count)
	}
	if w.count == len(w.numbers) || sign != 0 && count < yearDigits {
		return false
	}
	if sign == '-' {
		if n == 0 {
			return false
		}
		n = -n
	}
	w.numbers[w.count] = number{n, count}
	w.count++
	if c := r.peek(); c == '/' || c == '-' || c == '.' && !r.endsAfterPeriods() {
		return r.separate(w, int(c))
	}
	return true
}

// timeOfDay reads a time after its hour and a colon. A comma or a period right after it has no place in a date.
func (r *reader[T]) timeOfDay(w *words, hour, digits int) bool {
	if w.hasTime || digits > twoDigits {
		return false
	}
	var ok bool
	w.time, ok = r.minutesAfter(hour, 1, false)
	w.hasTime = true
	return ok && !r.skip(",.")
}

// endsAfterPeriods reports whether white space or the end of the string follows the periods at the reader.
func (r *reader[T]) endsAfterPeriods() bool {
	i := r.pos
	for i < r.end && r.at(i) == '.' {
		i++
	}
	return i > r.pos && (i == r.end || chars.IsStrWhiteSpaceChar(r.at(i)))
}

// separate reads what is between two numbers, or between a number and the name of a month.
func (r *reader[T]) separate(w *words, c int) bool {
	r.pos++
	if w.separator != 0 && w.separator != c {
		return false
	}
	w.separator = c
	return !r.done() && !chars.IsStrWhiteSpaceChar(r.peek())
}

// periods goes over periods that end a word, which white space or the end of the string follows.
func (r *reader[T]) periods() bool {
	if !r.endsAfterPeriods() {
		return false
	}
	for r.skip(".") {
	}
	return true
}

// zoneOffset reads an offset after a time or after the name of a zone. The last offset or name counts.
func (r *reader[T]) zoneOffset(w *words) bool {
	var ok bool
	w.offset, ok = r.offset(false)
	w.isLocal = false
	return ok
}

// name reads the name of a day, a month or a time zone, or the half of a day.
func (r *reader[T]) name(w *words) bool {
	var word letters
	for c := r.peek() | ('a' - 'A'); c >= 'a' && c <= 'z'; c = r.peek() | ('a' - 'A') {
		// Giving up on a word longer than any name keeps a long word from being read whole.
		if word.n == len(word.text) {
			return false
		}
		word.text[word.n] = c
		word.n++
		r.pos++
	}
	if month := indexOfName(&word, monthNames[:]); month >= 0 {
		if w.month != 0 {
			return false
		}
		w.month = month + 1
		r.skip(".")
		r.skip("-/")
		return true
	}
	if indexOfName(&word, dayNames[:]) >= 0 {
		r.skip(".")
		return true
	}
	return w.halfDay(&word) || w.zoneAbbreviation(&word)
}

// letters is a word of ASCII letters in lower case, which is no longer than the longest name.
type letters struct {
	text [len("September")]rune
	n    int
}

// is reports whether the word is a name, whatever the case of the name.
func (word *letters) is(name string) bool {
	if len(name) != word.n {
		return false
	}
	for i := range word.n {
		if word.text[i] != rune(name[i]|('a'-'A')) {
			return false
		}
	}
	return true
}

// indexOfName returns the index of the name that starts with a word of at least three letters, and -1 for another
// word.
func indexOfName(word *letters, names []string) int {
	return slices.IndexFunc(names, func(name string) bool {
		return word.n >= shortNameLength && word.n <= len(name) && word.is(name[:word.n])
	})
}

// halfDay takes AM or PM after a time of at most 12 hours.
func (w *words) halfDay(word *letters) bool {
	const half = hoursPerDay / 2 * millisecondsPerHour
	afternoon := word.is("pm")
	if !w.hasTime || !afternoon && !word.is("am") || w.time >= half+millisecondsPerHour {
		return false
	}
	if w.time >= half {
		w.time -= half
	}
	if afternoon {
		w.time += half
	}
	return true
}

// zoneAbbreviation takes UTC and the names of zones of RFC 822. The last offset or name counts.
func (w *words) zoneAbbreviation(word *letters) bool {
	i := slices.IndexFunc(abbreviatedZones[:], func(zone abbreviatedZone) bool { return word.is(zone.name) })
	if i < 0 {
		return false
	}
	w.offset, w.isLocal = abbreviatedZones[i].hours*minutesPerHour, false
	return true
}

type abbreviatedZone struct {
	name  string
	hours int
}

//nolint:gochecknoglobals // a table that nothing writes to
var abbreviatedZones = [...]abbreviatedZone{
	{"ut", 0},
	{"utc", 0},
	{"gmt", 0},
	{"z", 0},
	{"edt", -4},
	{"est", -5},
	{"cdt", -5},
	{"cst", -6},
	{"mdt", -6},
	{"mst", -7},
	{"pdt", -7},
	{"pst", -8},
}

// day returns the day that the numbers and the name of a month give.
func (w *words) day() (calendarDay, bool) {
	first, second, third := w.numbers[0], w.numbers[1], w.numbers[2]
	if w.month != 0 {
		switch {
		case w.count == 1:
			return calendarDay{first.year(), w.month, 1}, first.isYear()
		case w.count == len(w.numbers):
			return calendarDay{}, false
		case first.isYear():
			return calendarDay{first.year(), w.month, second.value}, !second.isYear()
		}
		return calendarDay{second.year(), w.month, first.value}, w.count > 1
	}
	if w.count < len(w.numbers) {
		// A year of four digits or more stands alone, or with its month after it.
		if first.digits < yearDigits || second.isYear() {
			return calendarDay{}, false
		}
		if w.count == 1 {
			return calendarDay{first.value, 1, 1}, true
		}
		return calendarDay{first.value, second.value, 1}, true
	}
	if w.separator == 0 || second.isYear() {
		return calendarDay{}, false
	}
	if first.isYear() {
		return calendarDay{first.year(), second.value, third.value}, !third.isYear()
	}
	return calendarDay{third.year(), first.value, second.value}, true
}

// number is a number of a date with how many digits it has.
type number struct{ value, digits int }

// isYear reports whether a number can only be a year.
func (n number) isYear() bool { return n.digits > twoDigits || n.value > maxDate }

// year takes two digits as a year from 1950 to 2049.
func (n number) year() int {
	const pivot, twentieth, twentyFirst = 50, 1900, 2000
	switch {
	case n.digits > twoDigits:
		return n.value
	case n.value < pivot:
		return n.value + twentyFirst
	}
	return n.value + twentieth
}
