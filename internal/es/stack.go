// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import "github.com/tom96da/esgo/internal/value"

// The numbers of values in the chunks of the value stack. The first is smaller, which keeps an agent small that runs
// little.
const (
	firstStackChunk = 256
	stackChunk      = 1 << 12
)

// Stack holds call frames in chunks that never move, so a frame stays valid while the stack
// grows. The zero Stack is empty.
type Stack struct {
	chunks [][]value.Value
	top    []value.Value // The chunk in use, nil before the first.
	chunk  int           // The index of top in chunks.
	used   int           // The values in use in top.
}

// StackMark is a position of the stack to release back to.
type StackMark struct {
	chunk, used int
}

func (s *Stack) Mark() StackMark { return StackMark{chunk: s.chunk, used: s.used} }

// Alloc returns n values on top of the stack, which are +0 until the caller sets them.
func (s *Stack) Alloc(n int) []value.Value {
	if end := s.used + n; end <= len(s.top) { // Avoids a call for an allocation that fits.
		frame := s.top[s.used:end:end]
		s.used = end
		return frame
	}
	return s.grow(n)
}

// Release frees everything above mark and clears it, so that no released frame keeps its values from the collector.
func (s *Stack) Release(mark StackMark) {
	if len(s.chunks) == 0 {
		return
	}
	if mark.chunk == s.chunk {
		clear(s.top[mark.used:s.used])
		s.used = mark.used
		return
	}
	clear(s.top[:s.used])
	for i := mark.chunk + 1; i < s.chunk; i++ {
		clear(s.chunks[i])
	}
	clear(s.chunks[mark.chunk][mark.used:])
	s.top, s.chunk, s.used = s.chunks[mark.chunk], mark.chunk, mark.used
}

// grow moves to the next chunk, making it large enough for n values.
func (s *Stack) grow(n int) []value.Value {
	next := s.chunk + 1
	if len(s.chunks) == 0 {
		next = 0
	}
	if next == len(s.chunks) {
		s.chunks = append(s.chunks, nil)
	}
	if len(s.chunks[next]) < n {
		size := stackChunk
		if next == 0 {
			size = firstStackChunk
		}
		s.chunks[next] = make([]value.Value, max(n, size))
	}
	s.top, s.chunk, s.used = s.chunks[next], next, n
	return s.top[:n:n]
}
