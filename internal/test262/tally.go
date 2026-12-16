// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package test262

import (
	"fmt"
	"strings"
)

// counts are the numbers of test files or of cases by how they ended. A case that did not end as the baseline expects
// is failed, and one that did not pass as the baseline expects is an expected failure. A test file is failed when one
// of its cases is, skipped when all its cases are, and passed otherwise.
type counts struct {
	failed       int
	passed       int
	expectedFail int
	skipped      int
	total        int // With those that have not ended.
}

func (c *counts) format(p palette) string {
	if c.total == 0 {
		return p.dim("no tests")
	}
	parts := countParts(
		countPart{c.failed, "failed", func(s string) string { return p.bold(p.red(s)) }},
		countPart{c.passed, "passed", func(s string) string { return p.bold(p.green(s)) }},
		countPart{c.expectedFail, "expected fail", p.cyan},
		countPart{c.skipped, "skipped", p.yellow},
	)
	if parts == nil {
		parts = append(parts, p.dim("0 passed"))
	}
	return strings.Join(parts, p.dim(" | ")) + p.gray(fmt.Sprintf(" (%d)", c.total))
}

// count counts a case that ended.
func (c *counts) count(r *result) {
	switch {
	case r.unexpected:
		c.failed++
	case r.Status == Skip:
		c.skipped++
	case r.Status == Pass:
		c.passed++
	default:
		c.expectedFail++
	}
}

func (c *counts) ended() int { return c.failed + c.passed + c.expectedFail + c.skipped }

// countPart is a number with what it counts, in a style.
type countPart struct {
	n     int
	word  string
	style func(string) string
}

// countParts returns the texts of the parts that are not 0.
func countParts(parts ...countPart) []string {
	var texts []string
	for _, part := range parts {
		if part.n > 0 {
			texts = append(texts, part.style(fmt.Sprintf("%d %s", part.n, part.word)))
		}
	}
	return texts
}

// tally counts test files and cases as the cases end. A test file counts once all its cases have ended.
type tally struct {
	files, cases counts
	byPath       map[string]*fileTally
}

type fileTally struct {
	left        int // The cases that have not ended.
	failed, ran bool
}

func newTally() *tally { return &tally{byPath: map[string]*fileTally{}} }

// expect announces a case of the test file at path. Every case is announced before the first one ends.
func (t *tally) expect(path string) {
	f := t.byPath[path]
	if f == nil {
		f = &fileTally{}
		t.byPath[path] = f
		t.files.total++
	}
	f.left++
	t.cases.total++
}

func (t *tally) end(r *result) {
	t.cases.count(r)
	file := t.byPath[r.Path]
	file.failed = file.failed || r.unexpected
	file.ran = file.ran || r.Status != Skip
	file.left--
	switch {
	case file.left > 0:
	case file.failed:
		t.files.failed++
	case !file.ran:
		t.files.skipped++
	default:
		t.files.passed++
	}
}

// tally counts the test files and the cases that keep selects, with those that have not ended.
func (s *summary) tally(keep func(*testCase) bool) *tally {
	t := newTally()
	for _, c := range s.cases {
		if keep(c) {
			t.expect(c.path)
		}
	}
	for _, r := range s.results {
		if keep(r.testCase) {
			t.end(r)
		}
	}
	return t
}
