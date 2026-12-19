// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package bigint

import (
	"math"
	"math/big"
	"math/bits"
	"strings"

	"github.com/tom96da/esgo/internal/chars"
)

// textThreshold and parseThreshold are the sizes in bits of a number that math/big converts to and from digits in
// one step, faster than one pass over the longest BigInt. A longer conversion splits the number at a power of the
// radix, halving it each time.
const (
	textThreshold  = 1 << 20
	parseThreshold = 1 << 16
)

// powers holds radix^(d 2^i) for the digits d of a piece of half the threshold, computed as they are needed, with
// the divisors that divide by them.
type powers struct {
	radix     int
	threshold int
	digits    int // The d of radix^(d 2^i).
	pw        []*big.Int
	divisors  []*divisorOf
	poll      func()
}

func newPowers(radix, threshold int, poll func()) *powers {
	d := int(float64(threshold>>1) / math.Log2(float64(radix)))
	return &powers{radix: radix, threshold: threshold, digits: d, poll: poll}
}

// divisor returns the divisor by radix^(d 2^i) of numbers below its square.
func (p *powers) divisor(i int) *divisorOf {
	for len(p.divisors) <= i {
		y := p.at(len(p.divisors))
		p.divisors = append(p.divisors, newDivisor(y, y.BitLen()+1, p.poll))
	}
	return p.divisors[i]
}

// at returns radix^(d 2^i).
func (p *powers) at(i int) *big.Int {
	for len(p.pw) <= i {
		if len(p.pw) == 0 {
			p.pw = append(p.pw, new(big.Int).Exp(big.NewInt(int64(p.radix)), big.NewInt(int64(p.digits)), nil))
			continue
		}
		last := p.pw[len(p.pw)-1]
		p.pw = append(p.pw, Mul(last, last, p.poll))
	}
	return p.pw[i]
}

// width returns d 2^i, the digits of radix^(d 2^i) less one.
func (p *powers) width(i int) int { return p.digits << i }

// Text returns x in the radix, from 2 to 36, in lower-case digits with a leading minus sign when negative.
func Text(x *big.Int, radix int, poll func()) string {
	if x.BitLen() <= textThreshold || bits.OnesCount(uint(radix)) == 1 {
		return x.Text(radix) // Avoids splitting, which math/big does not need for a radix that is a power of two.
	}
	p := newPowers(radix, textThreshold, poll)
	s := p.text(new(big.Int).Abs(x))
	if x.Sign() < 0 {
		return "-" + s
	}
	return s
}

// text returns the digits of x without leading zeros.
func (p *powers) text(x *big.Int) string {
	if x.BitLen() <= p.threshold {
		return x.Text(p.radix)
	}
	i := p.split(x.BitLen())
	hi, lo := QuoRem(x, p.at(i), p.poll)
	top := p.text(hi)
	var b strings.Builder
	b.Grow(len(top) + p.width(i))
	b.WriteString(top)
	buf := make([]byte, p.width(i))
	p.fill(buf, lo, i)
	b.Write(buf)
	return b.String()
}

// split returns the i whose power splits a number of n bits about in half, where the low half is d 2^i digits.
func (p *powers) split(n int) int {
	i := 0
	for p.at(i+1).BitLen() <= n/2 {
		i++
	}
	return i
}

// fill writes x, below radix^(d 2^i), into buf as exactly d 2^i digits.
func (p *powers) fill(buf []byte, x *big.Int, i int) {
	if i == 0 {
		s := x.Text(p.radix)
		n := copy(buf[len(buf)-len(s):], s)
		for j := range len(buf) - n {
			buf[j] = '0'
		}
		p.poll()
		return
	}
	hi, lo := p.divisor(i-1).quoRem(x, p.poll)
	half := p.width(i - 1)
	p.fill(buf[:half], hi, i-1)
	p.fill(buf[half:], lo, i-1)
}

// Parse returns the number that digits writes in the radix, from 2 to 36, and false if a character is not a digit
// of the radix. The digits carry no sign.
func Parse(digits string, radix int, poll func()) (*big.Int, bool) {
	if digits == "" {
		return nil, false
	}
	for i := range len(digits) {
		if chars.DigitValue(digits[i]) >= radix {
			return nil, false // Also rejects a sign, which math/big would take at the start of any piece.
		}
	}
	if bits.OnesCount(uint(radix)) == 1 {
		return parseBits(digits, radix, poll), true
	}
	p := newPowers(radix, parseThreshold, poll)
	if len(digits) <= p.digits {
		return new(big.Int).SetString(digits, radix) // Avoids a call and a poll for a short number.
	}
	return p.parse(digits)
}

// parseBits returns the number that digits writes in a radix that is a power of two. The digits are valid in the radix.
// Avoids the multiplications of math/big for some of these, whose time grows with the square of the digits.
func parseBits(digits string, radix int, poll func()) *big.Int {
	const wordBits = bits.UintSize
	width := bits.TrailingZeros(uint(radix))
	words := make([]big.Word, 0, len(digits)/wordBits*width+len(digits)%wordBits*width/wordBits+1)
	word, filled := big.Word(0), 0
	for i := len(digits) - 1; i >= 0; i-- {
		digit := big.Word(chars.DigitValue(digits[i]))
		word |= digit << filled
		filled += width
		if filled < wordBits {
			continue
		}
		words = append(words, word)
		filled -= wordBits
		word = digit >> (width - filled) // The bits of the digit that the last word had no room for.
		if len(words)%(parseThreshold/wordBits) == 0 {
			poll()
		}
	}
	return new(big.Int).SetBits(append(words, word))
}

func (p *powers) parse(digits string) (*big.Int, bool) {
	if len(digits) <= p.digits {
		p.poll()
		return new(big.Int).SetString(digits, p.radix)
	}
	i := 0
	for p.width(i+1) < len(digits) {
		i++
	}
	cut := len(digits) - p.width(i)
	hi, ok := p.parse(digits[:cut])
	if !ok {
		return nil, false
	}
	lo, ok := p.parse(digits[cut:])
	if !ok {
		return nil, false
	}
	return hi.Add(Mul(hi, p.at(i), p.poll), lo), true
}
