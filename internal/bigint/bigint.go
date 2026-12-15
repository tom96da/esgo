// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

// Package bigint computes with integers of any size in steps short enough for the caller to stop between them.
//
// Every function takes poll, which it calls between steps and which may panic to stop the computation. A step on
// math/big stays within the work of one pass over the largest integer that the caller allows, and longer work runs
// on this package's own algorithms, which poll.
package bigint

import (
	"math/big"
	"math/bits"
)

// mulThreshold is the size in bits of the smaller factor from which a product runs through the transform, which is
// about where the transform becomes faster than math/big.
const mulThreshold = 1 << 20

// Mul returns x * y.
func Mul(x, y *big.Int, poll func()) *big.Int {
	if x.Sign() == 0 || y.Sign() == 0 {
		return new(big.Int)
	}
	if x.BitLen() < y.BitLen() {
		x, y = y, x
	}
	var product *big.Int
	switch {
	case y.BitLen() >= mulThreshold:
		product = mulNTT(x, y, poll)
	case x.BitLen() <= mulThreshold:
		return new(big.Int).Mul(x, y)
	default:
		product = mulPieces(x, y, poll)
	}
	if x.Sign() != y.Sign() {
		product.Neg(product)
	}
	return product
}

// mulPieces returns |x| * |y| for a y below mulThreshold bits, by multiplying y with pieces of x of mulThreshold
// bits each on math/big.
func mulPieces(x, y *big.Int, poll func()) *big.Int {
	const pieceWords = mulThreshold / bits.UintSize
	xw := x.Bits()
	ay := new(big.Int).Abs(y)
	out := make([]big.Word, len(xw)+len(y.Bits()))
	piece := new(big.Int)
	product := new(big.Int)
	for at := 0; at < len(xw); at += pieceWords {
		piece.SetBits(xw[at:min(at+pieceWords, len(xw))])
		product.Mul(piece, ay)
		addAt(out, product.Bits(), at)
		poll()
	}
	return new(big.Int).SetBits(out)
}

// addAt adds the magnitude v to z from word at on, where z has room for the sum.
func addAt(z, v []big.Word, at int) {
	var carry uint
	for i, w := range v {
		s, c := bits.Add(uint(z[at+i]), uint(w), carry)
		z[at+i], carry = big.Word(s), c
	}
	for i := at + len(v); carry != 0; i++ {
		s, c := bits.Add(uint(z[i]), 0, carry)
		z[i], carry = big.Word(s), c
	}
}
