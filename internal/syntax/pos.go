// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

// Package syntax parses ECMAScript source text into a syntax tree and raises the early errors that need only the
// grammar.
package syntax

import (
	"errors"
	"sort"
	"strconv"
	"sync"
	"unicode/utf8"
)

// Pos is a byte offset into the text of a File.
type Pos uint32

// Span is the source text of a node, from Start up to but not including End.
type Span struct {
	Start, End Pos
}

func (s *Span) GetSpan() Span { return *s }

// File is a source text with its name. It is safe for concurrent use.
type File struct {
	Name string
	Text string

	once  sync.Once
	lines []Pos // The offset where each line starts.
}

func NewFile(name, text string) *File { return &File{Name: name, Text: text} }

// Position is a line and a column, both counted from 1, where a column counts UTF-16 code units as ECMAScript strings
// do.
type Position struct {
	Line, Column int
}

func (p Position) String() string { return strconv.Itoa(p.Line) + ":" + strconv.Itoa(p.Column) }

// Position finds the line and column of an offset. The line terminators are LF, CR, CRLF, LS and PS.
func (f *File) Position(off Pos) Position {
	f.once.Do(f.findLines)
	line := sort.Search(len(f.lines), func(i int) bool { return f.lines[i] > off }) - 1
	end := min(int(off), len(f.Text))
	column := 1
	for _, r := range f.Text[f.lines[line]:end] {
		column++
		if r >= utf8.RuneSelf && r > maxBMP {
			column++
		}
	}
	return Position{Line: line + 1, Column: column}
}

func (f *File) findLines() {
	lines := []Pos{0}
	text := f.Text
	for i := 0; i < len(text); i++ {
		switch {
		case text[i] == '\n':
		case text[i] == '\r':
			if i+1 < len(text) && text[i+1] == '\n' {
				i++
			}
		case isLSOrPSAt(text, i):
			i += len(lineSeparatorUTF8) - 1
		default:
			continue
		}
		lines = append(lines, Pos(i+1))
	}
	f.lines = lines
}

// Error is an early error, which ECMAScript reports as a SyntaxError with Msg as its message. The first one ends the
// parse.
type Error struct {
	File         string
	Line, Column int // Column counts UTF-16 code units.
	Msg          string
	Err          error // The cause, which is the error of re7 for a regular expression literal, or nil.
}

func NewError(f *File, pos Pos, msg string, err error) *Error {
	p := f.Position(pos)
	return &Error{File: f.Name, Line: p.Line, Column: p.Column, Msg: msg, Err: err}
}

// ErrNesting reports code that nests deeper than the parser allows.
var ErrNesting = errors.New("the code nests too deeply")

// ErrTooLarge reports a text longer than a Pos can reach.
var ErrTooLarge = errors.New("the source text is too large")

func (e *Error) Error() string {
	return "syntax error at " + e.File + ":" + Position{Line: e.Line, Column: e.Column}.String() + ": " + e.Msg
}

func (e *Error) Unwrap() error { return e.Err }
