// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package bigint

import (
	"math/big"
	"math/bits"
)

const (
	// The number-theoretic transform works modulo this prime, 2^64 - 2^32 + 1, where 2^64 = 2^32 - 1 and 2^96 = -1, so
	// that a product reduces with shifts and additions.
	prime     = 0xFFFFFFFF00000001
	epsilon   = 0xFFFFFFFF // 2^64 mod prime.
	generator = 7          // A generator of the multiplicative group mod prime.
)

const halfWord = 32

// leaf is the length below which a transform runs level by level, as its coefficients stay in the cache, and the
// length of the steps between polls.
const leaf = 1 << leafLog

const leafLog = 12

// addMod returns a + b mod prime for a and b below prime.
func addMod(a, b uint64) uint64 {
	nb := prime - b
	t := a - nb
	if a < nb { // Avoids copying the carry flag into a register, as the compiler makes this a conditional move.
		t = a + b
	}
	return t
}

// subMod returns a - b mod prime for a and b below prime.
func subMod(a, b uint64) uint64 {
	d := a - b
	if a < b { // Avoids copying the carry flag into a register, as the compiler makes this a conditional move.
		d += prime
	}
	return d
}

// reduce returns hi*2^64 + lo mod prime.
func reduce(hi, lo uint64) uint64 {
	hh := hi >> halfWord
	t0 := lo - hh
	if lo < hh { // Avoids copying the carry flag into a register, as the compiler makes this a conditional move.
		t0 -= epsilon
	}
	t1 := (hi&epsilon)<<halfWord - hi&epsilon
	r := t0 + t1
	if r < t1 {
		r += epsilon
	}
	if r >= prime {
		r -= prime
	}
	return r
}

func mulMod(a, b uint64) uint64 {
	hi, lo := bits.Mul64(a, b)
	return reduce(hi, lo)
}

func powMod(a, e uint64) uint64 {
	r := uint64(1)
	for e > 0 {
		if e&1 != 0 {
			r = mulMod(r, a)
		}
		a = mulMod(a, a)
		e >>= 1
	}
	return r
}

// twiddles returns the table whose entries h to 2h-1 hold the powers 0 to h-1 of a root of unity of order 2h, for
// every h from 1 to n/2.
func twiddles(n, logN int) []uint64 {
	table := make([]uint64, n)
	half := n >> 1
	root := powMod(generator, (prime-1)>>logN)
	// Eight chains, each stepping by root^8, keep each multiplication from waiting for the one before it.
	const chains = 8
	var w [chains]uint64
	w[0] = 1
	for j := 1; j < chains; j++ {
		w[j] = mulMod(w[j-1], root)
	}
	step := mulMod(w[chains-1], root)
	k := 0
	for ; k+chains <= half; k += chains {
		for j := range chains {
			table[half+k+j] = w[j]
			w[j] = mulMod(w[j], step)
		}
	}
	for j := 0; k+j < half; j++ {
		table[half+k+j] = w[j]
	}
	for h := half >> 1; h >= 1; h >>= 1 {
		for k := range h {
			table[h+k] = table[(h+k)<<1]
		}
	}
	return table
}

// forwardButterflies is a function of its own, which avoids spilling the butterflies' values to the stack while the
// loop of its caller holds registers.
func forwardButterflies(x, y, w []uint64) {
	y, w = y[:len(x)], w[:len(x)] // Avoids the bounds checks in the loop.
	for k, u := range x {
		v := y[k]
		x[k] = addMod(u, v)
		y[k] = mulMod(subMod(u, v), w[k])
	}
}

// inverseButterflies uses the inverse roots of order 2h, w^-g = -w^(h-g), where w holds the roots of that order and
// x[0] is the butterfly g = from of its block.
func inverseButterflies(x, y, w []uint64, from int) {
	order := len(w)
	y = y[:len(x)] // Avoids the bounds checks in the loop.
	k := 0
	if from == 0 {
		u, v := x[0], y[0]
		x[0], y[0] = addMod(u, v), subMod(u, v)
		k = 1
	}
	for ; k < len(x); k++ {
		u, v := x[k], mulMod(y[k], prime-w[order-from-k])
		x[k] = addMod(u, v)
		y[k] = subMod(u, v)
	}
}

// pairs runs the butterflies of half size 1, whose root is 1.
func pairs(a []uint64) {
	for i := 0; i+1 < len(a); i += 2 {
		u, v := a[i], a[i+1]
		a[i], a[i+1] = addMod(u, v), subMod(u, v)
	}
}

// transform runs forward and inverse transforms of one length, and polls between steps of at most leaf butterflies.
type transform struct {
	tw   []uint64
	poll func()
}

// forward is the transform in decimation in frequency, from natural order to bit-reversed order.
func (t *transform) forward(coeffs []uint64) {
	n := len(coeffs)
	if n <= leaf {
		for h := n >> 1; h > 1; h >>= 1 {
			w := t.tw[h : h<<1]
			for start := 0; start < n; start += h << 1 {
				forwardButterflies(coeffs[start:start+h], coeffs[start+h:start+h<<1], w)
			}
		}
		pairs(coeffs)
		t.poll()
		return
	}
	h := n >> 1
	for k := 0; k < h; k += leaf {
		forwardButterflies(coeffs[k:k+leaf], coeffs[h+k:h+k+leaf], t.tw[h+k:h+k+leaf])
		t.poll()
	}
	t.forward(coeffs[:h])
	t.forward(coeffs[h:])
}

// inverse is the transform in decimation in time, from bit-reversed order to natural order, without the division
// by the length.
func (t *transform) inverse(coeffs []uint64) {
	n := len(coeffs)
	if n <= leaf {
		pairs(coeffs)
		for h := 1 << 1; h < n; h <<= 1 {
			w := t.tw[h : h<<1]
			for start := 0; start < n; start += h << 1 {
				inverseButterflies(coeffs[start:start+h], coeffs[start+h:start+h<<1], w, 0)
			}
		}
		t.poll()
		return
	}
	h := n >> 1
	t.inverse(coeffs[:h])
	t.inverse(coeffs[h:])
	w := t.tw[h:n]
	for k := 0; k < h; k += leaf {
		inverseButterflies(coeffs[k:k+leaf], coeffs[h+k:h+k+leaf], w, k)
		t.poll()
	}
}

// coefficientBits returns the most bits per coefficient that keep every coefficient of the product of numbers of
// n1 and n2 bits below the prime, given how many products of coefficients add up in one.
func coefficientBits(n1, n2 int) int {
	const maxBits, sumBits = 30, 63
	for b := maxBits; b > 1; b-- {
		terms := (min(n1, n2) + b - 1) / b
		if bits.Len(uint(terms))+2*b <= sumBits {
			return b
		}
	}
	return 1
}

// split cuts the magnitude of x into n coefficients of b bits, the lowest first.
func split(x *big.Int, b, n int) []uint64 {
	out := make([]uint64, n)
	mask := uint64(1)<<b - 1
	var acc uint64
	accBits, i := 0, 0
	for _, word := range x.Bits() {
		w := uint64(word)
		wBits := bits.UintSize
		for wBits > 0 {
			take := min(b-accBits, wBits)
			acc |= (w & (1<<take - 1)) << accBits
			w >>= take
			wBits -= take
			accBits += take
			if accBits == b {
				if i == len(out) {
					return out // The rest of the top word is zero.
				}
				out[i] = acc & mask
				i++
				acc, accBits = 0, 0
			}
		}
	}
	if accBits > 0 && i < len(out) {
		out[i] = acc
	}
	return out
}

// join adds up the coefficients a[i] * scale, each b bits above the last, into the magnitude of an integer of at most
// size bits.
func join(a []uint64, b int, scale uint64, size int) *big.Int {
	out := make([]big.Word, (size+bits.UintSize-1)/bits.UintSize+1)
	// Together low and high hold what lies above the bits written so far, less than 2^(64-b) plus a coefficient.
	var low, high uint64
	pos := 0
	for _, c := range a {
		c = mulMod(c, scale)
		var carry uint64
		low, carry = bits.Add64(low, c, 0)
		high += carry
		v := low & (1<<b - 1)
		word, off := pos/bits.UintSize, pos%bits.UintSize
		out[word] |= big.Word(v << off)
		if off+b > bits.UintSize {
			out[word+1] |= big.Word(v >> (bits.UintSize - off))
		}
		pos += b
		low = low>>b | high<<(bits.UintSize-b)
		high >>= b
	}
	for low != 0 || high != 0 {
		word, off := pos/bits.UintSize, pos%bits.UintSize
		if word >= len(out) {
			break
		}
		out[word] |= big.Word(low << off)
		if off > 0 && word+1 < len(out) {
			out[word+1] |= big.Word(low >> (bits.UintSize - off))
		}
		pos += bits.UintSize
		low, high = high, 0
	}
	return new(big.Int).SetBits(out)
}

// mulNTT returns |x| * |y| through the transform, x and y both non-zero.
func mulNTT(x, y *big.Int, poll func()) *big.Int {
	xBits, yBits := x.BitLen(), y.BitLen()
	b := coefficientBits(xBits, yBits)
	terms := (xBits+b-1)/b + (yBits+b-1)/b
	n, logN := leaf, leafLog
	for n < terms {
		n, logN = n<<1, logN+1
	}
	t := &transform{tw: twiddles(n, logN), poll: poll}
	coeffs := split(x, b, n)
	t.forward(coeffs)
	if x == y { // Avoids a second transform for a square.
		for i, c := range coeffs {
			coeffs[i] = mulMod(c, c)
		}
	} else {
		others := split(y, b, n)
		t.forward(others)
		for i, c := range coeffs {
			coeffs[i] = mulMod(c, others[i])
		}
	}
	poll()
	t.inverse(coeffs)
	inverseN := uint64(prime) - uint64(prime-1)>>logN // As n (p - (p-1)/n) = 1 mod p.
	return join(coeffs[:terms], b, inverseN, xBits+yBits)
}
