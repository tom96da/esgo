// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package value

import (
	"bytes"
	"unsafe"
)

// IndexOf returns the first index at or after from at which t occurs in s, and -1 if there is none.
func (s String) IndexOf(t String, from int) int {
	str, t := s.flat(), t.flat()
	n, m := str.Len(), t.Len()
	from = min(max(from, 0), n)
	if m == 0 {
		return from
	}
	if m > n-from {
		return -1
	}
	k := -1
	if !str.isLatin1() {
		k = twoWay(str.units()[from:], t.ToUTF16())
	} else if needle, ok := latin1Needle(t); ok {
		k = twoWay(str.bytes()[from:], needle)
	}
	if k < 0 {
		return -1
	}
	return from + k
}

const pairLetters = 2

// twoWay returns the first index of the nonempty needle in haystack, and -1 if none, by MATCH of Crochemore and Perrin,
// "Two-way string-matching" (1991), Figure 21.
func twoWay[T byte | uint16](haystack, needle []T) int {
	if len(needle) == 1 { // Avoids factorizing a needle of one letter.
		return indexPart(haystack, needle)
	}
	critical, period, periodic := criticalFactorization(needle, false)
	pair := min(critical, len(needle)-pairLetters)
	if periodic {
		return positions(haystack, needle, critical, period, pair)
	}
	return positionsBis(haystack, needle, critical, max(critical, len(needle)-critical)+1, pair)
}

// criticalFactorization returns a critical position of the nonempty x by Theorem 3.1 of Crochemore and Perrin, the
// period of the suffix after it, and whether that is the period of x by SMALL-PERIOD (Figure 19).
func criticalFactorization[T byte | uint16](x []T, fromEnd bool) (int, int, bool) {
	critical, period := maximalSuffix(x, false, fromEnd)
	if other, otherPeriod := maximalSuffix(x, true, fromEnd); other >= critical {
		critical, period = other, otherPeriod
	}
	n := len(x)
	if 2*critical >= n {
		return critical, period, false
	}
	for k := range critical {
		if fromEnd && x[n-1-k] != x[n-1-period-k] || !fromEnd && x[k] != x[period+k] {
			return critical, period, false
		}
	}
	return critical, period, true
}

// maximalSuffix returns the position and the period of the alphabetically maximal suffix of x by MAXIMAL-SUFFIX of
// Crochemore and Perrin (Figure 17).
func maximalSuffix[T byte | uint16](x []T, descending, fromEnd bool) (int, int) {
	n := len(x)
	at := func(i int) T { // The paper counts letters from 1.
		if fromEnd {
			return x[n-i]
		}
		return x[i-1]
	}
	i, j, k, period := 0, 1, 1, 1
	for j+k <= n {
		before, a := at(i+k), at(j+k)
		if descending {
			before, a = a, before
		}
		switch {
		case a < before:
			j += k
			k = 1
			period = j - i
		case a == before && k == period:
			j += period
			k = 1
		case a == before:
			k++
		default:
			i = j
			j = i + 1
			k = 1
			period = 1
		}
	}
	return i, period
}

// positions returns the first index of needle in haystack, and -1 if none, by POSITIONS of Crochemore and Perrin
// (Figure 8) for a needle whose period is period.
func positions[T byte | uint16](haystack, needle []T, critical, period, pair int) int {
	n := len(needle)
	for pos, s := 0, 0; pos+n <= len(haystack); {
		if s == 0 { // Avoids comparing letter by letter where the two letters from pair do not occur.
			pos = nextPair(haystack, needle, pos, pair)
		}
		if pos < 0 {
			return -1
		}
		i := max(critical, s)
		for i < n && needle[i] == haystack[pos+i] {
			i++
		}
		if i < n {
			pos += max(i+1-critical, s-period+1)
			s = 0
			continue
		}
		j := critical - 1
		for j >= s && needle[j] == haystack[pos+j] {
			j--
		}
		if j < s {
			return pos
		}
		pos += period
		s = n - period
	}
	return -1
}

// positionsBis returns the first index of needle in haystack, and -1 if none, by POSITIONS-BIS of Crochemore and Perrin
// (Figure 20) with a shift no longer than the period of needle.
func positionsBis[T byte | uint16](haystack, needle []T, critical, shift, pair int) int {
	n := len(needle)
	for pos := 0; pos+n <= len(haystack); {
		// Avoids comparing letter by letter where the two letters from pair do not occur.
		if pos = nextPair(haystack, needle, pos, pair); pos < 0 {
			return -1
		}
		i := critical
		for i < n && needle[i] == haystack[pos+i] {
			i++
		}
		if i < n {
			pos += i + 1 - critical
			continue
		}
		j := critical - 1
		for j >= 0 && needle[j] == haystack[pos+j] {
			j--
		}
		if j < 0 {
			return pos
		}
		pos += shift
	}
	return -1
}

// nextPair returns the first index at or after pos at which needle may occur in haystack by the two letters of needle
// from pair, and -1 if none.
func nextPair[T byte | uint16](haystack, needle []T, pos, pair int) int {
	k := indexPart(haystack[pos+pair:len(haystack)-len(needle)+pair+pairLetters], needle[pair:pair+pairLetters])
	if k < 0 {
		return -1
	}
	return pos + k
}

// indexPart returns the first index of part in s, and -1 if none. It skips a match of the bytes of part that splits a
// unit.
func indexPart[T byte | uint16](s, part []T) int {
	haystack, needle, size := unitBytes(s), unitBytes(part), int(unsafe.Sizeof(part[0]))
	for off := 0; ; {
		k := bytes.Index(haystack[off:], needle) // Avoids a compare per unit by searching bytes.
		if k < 0 {
			return -1
		}
		if (off+k)%size == 0 {
			return (off + k) / size
		}
		off += k + 1
	}
}

// latin1Needle returns the units of the flat t as bytes, and false when one of them is not Latin-1, so that t occurs
// in no Latin-1 string.
func latin1Needle(t String) ([]byte, bool) {
	if t.isLatin1() {
		return t.bytes(), true
	}
	if t.w&flagWide != 0 {
		return nil, false
	}
	needle := narrowBytes(t.units())
	return needle, needle != nil
}

// LastIndexOf returns the last index at or before from at which t occurs in s, and -1 if there is none.
func (s String) LastIndexOf(t String, from int) int {
	str, t := s.flat(), t.flat()
	limit := min(from, str.Len()-t.Len()) + t.Len() // The end of the last place where t may occur.
	if limit < t.Len() {
		return -1
	}
	if t.Len() == 0 {
		return limit
	}
	if !str.isLatin1() {
		return twoWayLast(str.units()[:limit], t.ToUTF16())
	}
	if needle, ok := latin1Needle(t); ok {
		return twoWayLast(str.bytes()[:limit], needle)
	}
	return -1
}

// twoWayLast returns the last index of the nonempty needle in haystack, and -1 if none, by MATCH of Crochemore and
// Perrin, "Two-way string-matching" (1991), Figure 21, on the two words read from their ends.
func twoWayLast[T byte | uint16](haystack, needle []T) int {
	if len(needle) == 1 { // Avoids factorizing a needle of one letter.
		return lastIndexLetter(haystack, needle[0])
	}
	critical, period, periodic := criticalFactorization(needle, true)
	if periodic {
		return lastPositions(haystack, needle, critical, period)
	}
	return lastPositionsBis(haystack, needle, critical, max(critical, len(needle)-critical)+1)
}

// lastPositions returns the last index of needle in haystack, and -1 if none, by POSITIONS of Crochemore and Perrin
// (Figure 8) on the two words read from their ends, for a needle whose period is period.
func lastPositions[T byte | uint16](haystack, needle []T, critical, period int) int {
	n, end := len(needle), len(haystack)-1
	for pos, s := 0, 0; pos+n <= len(haystack); {
		if s == 0 { // Avoids comparing letter by letter where the letter at the critical position does not occur.
			pos = lastLetter(haystack, needle, pos, critical)
		}
		if pos < 0 {
			return -1
		}
		i := max(critical, s)
		for i < n && needle[n-1-i] == haystack[end-pos-i] {
			i++
		}
		if i < n {
			pos += max(i+1-critical, s-period+1)
			s = 0
			continue
		}
		j := critical - 1
		for j >= s && needle[n-1-j] == haystack[end-pos-j] {
			j--
		}
		if j < s {
			return len(haystack) - pos - n
		}
		pos += period
		s = n - period
	}
	return -1
}

// lastPositionsBis returns the last index of needle in haystack, and -1 if none, by POSITIONS-BIS of Crochemore and
// Perrin (Figure 20) on the two words read from their ends, with a shift no longer than the period of needle.
func lastPositionsBis[T byte | uint16](haystack, needle []T, critical, shift int) int {
	n, end := len(needle), len(haystack)-1
	for pos := 0; pos+n <= len(haystack); {
		// Avoids comparing letter by letter where the letter at the critical position does not occur.
		if pos = lastLetter(haystack, needle, pos, critical); pos < 0 {
			return -1
		}
		i := critical
		for i < n && needle[n-1-i] == haystack[end-pos-i] {
			i++
		}
		if i < n {
			pos += i + 1 - critical
			continue
		}
		j := critical - 1
		for j >= 0 && needle[n-1-j] == haystack[end-pos-j] {
			j--
		}
		if j < 0 {
			return len(haystack) - pos - n
		}
		pos += shift
	}
	return -1
}

// lastLetter returns the first position at or after pos, counted from the end of haystack, at which needle may occur by
// its letter at critical from its end, and -1 if none.
func lastLetter[T byte | uint16](haystack, needle []T, pos, critical int) int {
	n := len(needle)
	k := lastIndexLetter(haystack[n-1-critical:len(haystack)-pos-critical], needle[n-1-critical])
	if k < 0 {
		return -1
	}
	return len(haystack) - n - k
}

func lastIndexLetter[T byte | uint16](s []T, c T) int {
	//nolint:modernize // avoids the state check that slices.Backward adds to each letter
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] == c {
			return i
		}
	}
	return -1
}
