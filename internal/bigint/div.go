// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package bigint

import (
	"math/big"
	"math/bits"
)

// divThreshold is the size in bits of a dividend that math/big divides in one step, as quickly as one pass over the
// longest BigInt. A longer division runs in steps.
const divThreshold = 1 << 21

// digitBits is the size of a digit of the long division by a short divisor, half of divThreshold, so that each step
// divides a number below 2^divThreshold.
const digitBits = divThreshold >> 1

// quotientGuard is how many bits beyond the quotient a truncated division or a reciprocal carries, which keeps the
// quotient it gives within two of the true one.
const quotientGuard = 64

// QuoRem returns the quotient of x by y truncated toward zero, and the remainder, whose sign is that of x. The
// divisor y must not be zero.
func QuoRem(x, y *big.Int, poll func()) (*big.Int, *big.Int) {
	dividend, divisor := new(big.Int).Abs(x), new(big.Int).Abs(y)
	quotientBits := dividend.BitLen() - divisor.BitLen() + 1
	var quotient, remainder *big.Int
	switch {
	case quotientBits <= 0:
		quotient, remainder = new(big.Int), dividend
	case dividend.BitLen() <= divThreshold:
		quotient, remainder = new(big.Int).QuoRem(dividend, divisor, new(big.Int))
	case quotientBits+quotientGuard <= digitBits:
		quotient, remainder = quoRemShort(dividend, divisor, quotientBits, poll)
	case divisor.BitLen() <= digitBits:
		quotient, remainder = quoRemDigits(dividend, divisor, poll)
	default:
		d := &divisorOf{y: divisor, k: quotientBits + quotientGuard}
		d.recip = reciprocal(divisor, d.k, poll)
		quotient, remainder = d.quoRem(dividend, poll)
	}
	if x.Sign() != y.Sign() {
		quotient.Neg(quotient)
	}
	if x.Sign() < 0 {
		remainder.Neg(remainder)
	}
	return quotient, remainder
}

// quoRemShort divides a long x by a long y when the quotient is short, as the quotient depends only on the top bits
// of both. It returns the quotient and the remainder.
func quoRemShort(x, y *big.Int, quotientBits int, poll func()) (*big.Int, *big.Int) {
	q := new(big.Int)
	if s := y.BitLen() - quotientBits - quotientGuard; s > 0 {
		q.Quo(new(big.Int).Rsh(x, uint(s)), new(big.Int).Rsh(y, uint(s)))
	} else {
		q.Quo(x, y)
	}
	return q, correct(x, y, q, poll)
}

// quoRemDigits divides a long x by a y of at most digitBits bits one digit of digitBits at a time. It returns the
// quotient and the remainder.
func quoRemDigits(x, y *big.Int, poll func()) (*big.Int, *big.Int) {
	const digitWords = digitBits / bits.UintSize
	xWords := x.Bits()
	quotientWords := make([]big.Word, len(xWords))
	r := new(big.Int)
	digit, qd := new(big.Int), new(big.Int)
	top := (len(xWords) + digitWords - 1) / digitWords * digitWords
	for at := top - digitWords; at >= 0; at -= digitWords {
		digit.SetBits(xWords[at:min(at+digitWords, len(xWords))])
		r.Lsh(r, digitBits)
		r.Add(r, digit)
		qd.QuoRem(r, y, r)
		copy(quotientWords[at:], qd.Bits()) // Below 2^digitBits, as r was below y times that.
		poll()
	}
	return new(big.Int).SetBits(quotientWords), r
}

// correct moves q, which must lie within a few of the quotient of x by y, onto it and returns the remainder.
func correct(x, y, q *big.Int, poll func()) *big.Int {
	one := big.NewInt(1)
	r := new(big.Int).Sub(x, Mul(q, y, poll))
	for r.Sign() < 0 {
		q.Sub(q, one)
		r.Add(r, y)
	}
	for r.Cmp(y) >= 0 {
		q.Add(q, one)
		r.Sub(r, y)
	}
	return r
}

// reciprocal returns about 2^(n+k) / y for y of n bits, within a few units. It depends only on the top k + 4 bits of
// y, and doubles its precision by Newton's iteration x' = x + x(1 - y x).
func reciprocal(y *big.Int, k int, poll func()) *big.Int {
	const yGuard, newtonGuard = 4, 16
	n := y.BitLen()
	if t := k + yGuard; n > t {
		y = new(big.Int).Rsh(y, uint(n-t))
		n = t
	}
	whole := new(big.Int).Lsh(big.NewInt(1), uint(n+k))
	if n+k <= divThreshold {
		return whole.Quo(whole, y)
	}
	h := k>>1 + newtonGuard
	x := reciprocal(y, h, poll)
	x.Lsh(x, uint(k-h)) // About 2^(n+k) / y, good to about h bits.
	// With e = 2^(n+k) - y x, about 2^(n+k-h), the next x is x + x e / 2^(n+k). The correction, about 2^(k-h), needs
	// only the top k-h+newtonGuard bits of x.
	e := whole.Sub(whole, Mul(y, x, poll))
	t := max(0, x.BitLen()-(k-h+newtonGuard))
	correction := Mul(new(big.Int).Rsh(x, uint(t)), e, poll)
	correction.Rsh(correction, uint(n+k-t))
	return x.Add(x, correction)
}

// divisorOf divides by one y many times, with its reciprocal computed once.
type divisorOf struct {
	y     *big.Int
	recip *big.Int // Nil where division by y runs on math/big.
	k     int
}

// newDivisor prepares division by y, which must be positive, of numbers whose quotients have at most quotientBits.
func newDivisor(y *big.Int, quotientBits int, poll func()) *divisorOf {
	d := &divisorOf{y: y}
	if y.BitLen() > digitBits && quotientBits+quotientGuard > digitBits {
		d.k = quotientBits + quotientGuard
		d.recip = reciprocal(y, d.k, poll)
	}
	return d
}

// quoRem returns the quotient of x, not negative, by the divisor, and the remainder.
func (d *divisorOf) quoRem(x *big.Int, poll func()) (*big.Int, *big.Int) {
	if d.recip == nil {
		return QuoRem(x, d.y, poll)
	}
	// The quotient needs only the top bits of x, as dropping the bits below 2^t moves x / y by less than 2^(t-n+1).
	n := d.y.BitLen()
	t := max(0, n-quotientGuard)
	q := Mul(new(big.Int).Rsh(x, uint(t)), d.recip, poll)
	q.Rsh(q, uint(n+d.k-t))
	return q, correct(x, d.y, q, poll)
}
